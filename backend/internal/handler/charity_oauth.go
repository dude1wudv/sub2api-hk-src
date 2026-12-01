package handler

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/oauth"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

const (
	charityOAuthStatePrefix = "charity_"
	charityNonceCookie      = "__Host-charity_oauth_nonce"
	charitySessionCookie    = "__Host-charity_session"
	charityNonceMaxAge      = 10 * 60
	charitySessionMaxAge    = 7 * 24 * 60 * 60
	charityMainCallbackPath = "/api/v1/auth/oauth/github/callback"
	charityCallbackPath     = "/api/v1/charity/auth/callback"
)

var charityHostname = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)

func charityHTTPSOrigin(authority string) string {
	host := strings.TrimSuffix(strings.ToLower(authority), ":443")
	if len(host) > 253 || !charityHostname.MatchString(host) {
		return ""
	}
	return "https://" + host
}

func (h *CharityHandler) isAllowedOrigin(ctx context.Context, origin string) bool {
	host, ok := strings.CutPrefix(origin, "https://")
	return ok && charityHTTPSOrigin(host) == origin && h.charityService.IsCharityHost(ctx, host)
}

func (h *CharityHandler) githubConfig(ctx context.Context) (config.EmailOAuthProviderConfig, string, error) {
	if h.settingSvc == nil {
		return config.EmailOAuthProviderConfig{}, "", service.ErrCharityGitHubOAuthNotReady
	}
	cfg, err := h.settingSvc.GetEmailOAuthProviderConfig(ctx, "github")
	if err != nil {
		return config.EmailOAuthProviderConfig{}, "", err
	}
	callback, err := url.Parse(cfg.RedirectURL)
	if err != nil || callback.Scheme != "https" || callback.EscapedPath() != charityMainCallbackPath ||
		callback.User != nil || callback.ForceQuery || callback.RawQuery != "" || strings.Contains(cfg.RedirectURL, "#") {
		return config.EmailOAuthProviderConfig{}, "", service.ErrCharityGitHubOAuthNotReady
	}
	origin := charityHTTPSOrigin(callback.Host)
	if origin == "" || origin == "https://"+service.CharityDefaultHost || h.isAllowedOrigin(ctx, origin) {
		return config.EmailOAuthProviderConfig{}, "", service.ErrCharityGitHubOAuthNotReady
	}
	return cfg, origin, nil
}

func (h *CharityHandler) GitHubAuthStart(c *gin.Context) {
	ctx := c.Request.Context()
	origin := charityHTTPSOrigin(c.Request.Host)
	cfg, _, err := h.githubConfig(ctx)
	if err != nil {
		charityAuthError(c, origin, "oauth_unavailable")
		return
	}
	state, err := oauth.GenerateState()
	if err != nil {
		charityAuthError(c, origin, "oauth_failed")
		return
	}
	state = charityOAuthStatePrefix + state
	nonce, err := oauth.GenerateState()
	if err != nil {
		charityAuthError(c, origin, "oauth_failed")
		return
	}
	verifier, err := oauth.GenerateCodeVerifier()
	if err != nil {
		charityAuthError(c, origin, "oauth_failed")
		return
	}
	authURL, err := buildEmailOAuthAuthorizeURL(cfg, state, oauth.GenerateCodeChallenge(verifier))
	if err != nil {
		charityAuthError(c, origin, "oauth_unavailable")
		return
	}
	hash := sha256.Sum256([]byte(nonce))
	if err := h.charityService.SaveOAuthState(ctx, state, service.CharityOAuthStatePayload{
		Origin: origin, NonceHash: hex.EncodeToString(hash[:]), ClientIP: h.clientIP(c), CodeVerifier: verifier,
	}); err != nil {
		charityAuthError(c, origin, "oauth_failed")
		return
	}
	setCharityCookie(c, charityNonceCookie, nonce, charityNonceMaxAge)
	charityRedirect(c, authURL)
}

func (h *CharityHandler) handleGitHubOAuthCallback(c *gin.Context, query url.Values) {
	charityPrivateResponse(c)
	clearCharityCallbackQuery(c)
	state := strings.TrimSpace(query.Get("state"))
	if h == nil || h.charityService == nil || len(query["state"]) != 1 || state == charityOAuthStatePrefix {
		charityAuthError(c, "", "login_expired")
		return
	}
	ctx := c.Request.Context()
	cfg, callbackOrigin, cfgErr := h.githubConfig(ctx)
	if cfgErr != nil {
		c.Status(http.StatusServiceUnavailable)
		return
	}
	if charityHTTPSOrigin(c.Request.Host) != callbackOrigin {
		c.Status(http.StatusNotFound)
		return
	}
	saved, err := h.charityService.ConsumeOAuthState(ctx, state)
	if err != nil && !errors.Is(err, service.ErrCharityAuthRequired) {
		c.Status(http.StatusServiceUnavailable)
		return
	}
	if err != nil || saved == nil || !h.isAllowedOrigin(ctx, saved.Origin) {
		charityAuthError(c, "", "login_expired")
		return
	}
	code := strings.TrimSpace(query.Get("code"))
	if query.Has("error") || len(query["code"]) != 1 || code == "" || saved.CodeVerifier == "" {
		charityAuthError(c, saved.Origin, "oauth_failed")
		return
	}

	oauthCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	token, err := exchangeEmailOAuthCode(oauthCtx, cfg, code, saved.CodeVerifier)
	if err != nil {
		charityAuthError(c, saved.Origin, "oauth_failed")
		return
	}
	profile, err := fetchCharityGitHubProfile(oauthCtx, cfg, token)
	if err != nil {
		charityAuthError(c, saved.Origin, "oauth_failed")
		return
	}
	account, err := h.charityService.UpsertGitHubAccount(ctx, profile, saved.ClientIP)
	if err != nil || account == nil || account.ID <= 0 {
		charityAuthError(c, saved.Origin, charityOAuthFailure(err))
		return
	}
	ticket, err := h.charityService.IssueOAuthTicket(ctx, service.CharityOAuthTicketPayload{
		AccountID: account.ID, Origin: saved.Origin, NonceHash: saved.NonceHash,
	})
	if err != nil || ticket == "" {
		charityAuthError(c, saved.Origin, "oauth_failed")
		return
	}
	charityRedirect(c, saved.Origin+charityCallbackPath+"?"+url.Values{"ticket": {ticket}}.Encode())
}

func (h *CharityHandler) GitHubAuthCallback(c *gin.Context) {
	query := c.Request.URL.Query()
	clearCharityCallbackQuery(c)
	origin := charityHTTPSOrigin(c.Request.Host)
	ctx := c.Request.Context()
	ticket := query.Get("ticket")
	if len(query["ticket"]) != 1 || ticket == "" {
		charityAuthError(c, origin, "login_expired")
		return
	}
	saved, err := h.charityService.ConsumeOAuthTicket(ctx, ticket)
	if err != nil && !errors.Is(err, service.ErrCharityAuthRequired) {
		charityAuthError(c, origin, charityOAuthFailure(err))
		return
	}
	nonce, _ := c.Cookie(charityNonceCookie)
	if err != nil || saved == nil || saved.AccountID <= 0 || saved.Origin != origin || !charityNonceMatches(nonce, saved.NonceHash) {
		charityAuthError(c, origin, "login_expired")
		return
	}
	setCharityCookie(c, charityNonceCookie, "", -1)
	sid, err := h.charityService.CreateSession(ctx, saved.AccountID)
	if err != nil || sid == "" {
		charityAuthError(c, origin, charityOAuthFailure(err))
		return
	}
	setCharityCookie(c, charitySessionCookie, sid, charitySessionMaxAge)
	charityRedirect(c, "/")
}

func fetchCharityGitHubProfile(ctx context.Context, cfg config.EmailOAuthProviderConfig, token *emailOAuthTokenResponse) (service.CharityGitHubProfile, error) {
	var profile service.CharityGitHubProfile
	body, err := fetchEmailOAuthUserInfo(ctx, cfg, token)
	if err != nil {
		return profile, err
	}
	var user struct {
		ID        int64     `json:"id"`
		Login     string    `json:"login"`
		Name      string    `json:"name"`
		AvatarURL string    `json:"avatar_url"`
		CreatedAt time.Time `json:"created_at"`
	}
	if err := json.Unmarshal([]byte(body), &user); err != nil {
		return profile, err
	}
	if user.ID <= 0 || strings.TrimSpace(user.Login) == "" || user.CreatedAt.IsZero() {
		return profile, errors.New("incomplete github user profile")
	}
	profile = service.CharityGitHubProfile{
		UserID: user.ID, Login: strings.TrimSpace(user.Login), Name: strings.TrimSpace(user.Name),
		AvatarURL: strings.TrimSpace(user.AvatarURL), CreatedAt: user.CreatedAt,
	}
	if emailsURL := strings.TrimSpace(cfg.EmailsURL); emailsURL != "" {
		emailCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		if email, err := fetchGitHubPrimaryVerifiedEmail(emailCtx, emailsURL, token.AccessToken); err == nil {
			profile.Email = email
		}
	}
	return profile, nil
}

func charityNonceMatches(nonce, savedHash string) bool {
	if nonce == "" || len(savedHash) != sha256.Size*2 {
		return false
	}
	var expected [sha256.Size]byte
	if _, err := hex.Decode(expected[:], []byte(savedHash)); err != nil {
		return false
	}
	actual := sha256.Sum256([]byte(nonce))
	return subtle.ConstantTimeCompare(expected[:], actual[:]) == 1
}

func charityOAuthFailure(err error) string {
	switch {
	case errors.Is(err, service.ErrCharityAccountTooNew):
		return "account_too_new"
	case errors.Is(err, service.ErrCharityAccountBanned):
		return "account_banned"
	case errors.Is(err, service.ErrCharityGitHubOAuthNotReady):
		return "oauth_unavailable"
	case infraerrors.Code(err) == http.StatusUnauthorized:
		return "login_expired"
	default:
		return "oauth_failed"
	}
}

func setCharityCookie(c *gin.Context, name, value string, maxAge int) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name: name, Value: value, Path: "/", MaxAge: maxAge,
		Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode,
	})
}

func charityPrivateResponse(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	c.Header("Referrer-Policy", "no-referrer")
}

func clearCharityCallbackQuery(c *gin.Context) {
	c.Request.URL.RawQuery = ""
	c.Request.URL.ForceQuery = false
	c.Request.RequestURI = c.Request.URL.RequestURI()
}

func charityAuthError(c *gin.Context, origin, reason string) {
	if origin == "" {
		c.Status(http.StatusBadRequest)
		return
	}
	charityRedirect(c, origin+"/?"+url.Values{"auth_error": {reason}}.Encode())
}

func charityRedirect(c *gin.Context, location string) {
	// An empty redirect body keeps callback credentials out of response HTML.
	c.Header("Location", location)
	c.Status(http.StatusFound)
}
