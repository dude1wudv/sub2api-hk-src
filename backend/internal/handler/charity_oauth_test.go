package handler

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/pkg/oauth"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

const (
	testCharityOrigin = "https://free.xjtu.shop"
	testMainCallback  = "https://app.example" + charityMainCallbackPath
)

func TestBranchRejectsCharityGitHubCallback(t *testing.T) {
	t.Setenv("BRANCH_SITE", "true")
	r := gin.New()
	r.GET(charityMainCallbackPath, (&AuthHandler{}).GitHubOAuthCallback)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, testMainCallback+"?state=charity_example", nil))
	require.Equal(t, http.StatusNotFound, rec.Code)
	require.Empty(t, rec.Header().Get("Location"))
}

type charityWebServiceStub struct {
	charityWebService
	states        map[string]service.CharityOAuthStatePayload
	tickets       map[string]service.CharityOAuthTicketPayload
	profile       service.CharityGitHubProfile
	cacheErr      error
	overviewCalls int
}

func (*charityWebServiceStub) IsCharityHost(_ context.Context, host string) bool {
	return host == "free.xjtu.shop" || host == "charity.example"
}

func (s *charityWebServiceStub) SaveOAuthState(_ context.Context, token string, data service.CharityOAuthStatePayload) error {
	s.states[token] = data
	return nil
}

func (s *charityWebServiceStub) ConsumeOAuthState(_ context.Context, token string) (*service.CharityOAuthStatePayload, error) {
	data, ok := s.states[token]
	delete(s.states, token)
	if !ok {
		return nil, nil
	}
	return &data, nil
}

func (s *charityWebServiceStub) IssueOAuthTicket(_ context.Context, data service.CharityOAuthTicketPayload) (string, error) {
	const token = "single-use-ticket"
	s.tickets[token] = data
	return token, nil
}

func (s *charityWebServiceStub) ConsumeOAuthTicket(_ context.Context, token string) (*service.CharityOAuthTicketPayload, error) {
	data, ok := s.tickets[token]
	delete(s.tickets, token)
	if !ok {
		return nil, nil
	}
	return &data, nil
}

func (s *charityWebServiceStub) UpsertGitHubAccount(_ context.Context, profile service.CharityGitHubProfile, _ string) (*service.CharityAccount, error) {
	s.profile = profile
	return &service.CharityAccount{ID: 41}, nil
}

func (*charityWebServiceStub) CreateSession(_ context.Context, _ int64) (string, error) {
	return "charity-session", nil
}

func (s *charityWebServiceStub) ResolveSessionAccount(_ context.Context, token string) (*service.CharityAccount, error) {
	if s.cacheErr != nil {
		return nil, s.cacheErr
	}
	if token != "charity-session" {
		return nil, nil
	}
	return &service.CharityAccount{ID: 41}, nil
}

func (s *charityWebServiceStub) GetPublicOverview(_ context.Context, _ string, accountID *int64) (*service.CharityPublicOverview, error) {
	s.overviewCalls++
	result := &service.CharityPublicOverview{}
	if accountID != nil && *accountID == 41 {
		result.Groups = []service.CharityPublicGroupView{{UserAPIKey: "personal-key"}}
	}
	return result, nil
}

func (*charityWebServiceStub) ClaimUserGroupKey(_ context.Context, accountID, groupID int64) (*service.CharityAccountKey, error) {
	if accountID != 41 || groupID != 17 {
		return nil, service.ErrCharityAuthRequired
	}
	return &service.CharityAccountKey{GroupID: groupID, APIKey: "personal-key", CreatedAt: time.Unix(10, 0).UTC()}, nil
}

func beginCharityTestRequest(method, target, body string, onCharityHost bool) *http.Request {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	return req.WithContext(context.WithValue(req.Context(), ctxkey.CharityHost, onCharityHost))
}

func sendCharityTestRequest(engine http.Handler, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec
}

func TestCharityOAuthBridge(t *testing.T) {
	tokenForms := make(chan url.Values, 1)
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			_ = r.ParseForm()
			tokenForms <- r.PostForm
			_, _ = io.WriteString(w, `{"access_token":"provider-token"}`)
		case "/user":
			if r.Header.Get("Authorization") != "Bearer provider-token" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = io.WriteString(w, `{"id":9007199254740993,"login":"octocat","name":"Octo Cat","created_at":"2018-09-01T00:00:00Z"}`)
		case "/emails":
			http.Error(w, "private-provider-error", http.StatusForbidden)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer provider.Close()

	cfg := &config.Config{GitHubOAuth: config.EmailOAuthProviderConfig{
		Enabled: true, ClientID: "client-id", ClientSecret: "client-secret",
		AuthorizeURL: provider.URL + "/authorize", TokenURL: provider.URL + "/token",
		UserInfoURL: provider.URL + "/user", EmailsURL: provider.URL + "/emails", RedirectURL: testMainCallback,
	}}
	settings := service.NewSettingService(&oauthPendingFlowSettingRepoStub{}, cfg)
	svc := &charityWebServiceStub{
		states: make(map[string]service.CharityOAuthStatePayload), tickets: make(map[string]service.CharityOAuthTicketPayload),
	}
	h := &CharityHandler{charityService: svc, settingSvc: settings}
	auth := &AuthHandler{settingSvc: settings, charityOAuth: h}
	r := gin.New()
	r.GET(charityMainCallbackPath, auth.GitHubOAuthCallback)
	r.GET("/api/v1/charity/auth/github/start", h.RequireCharityHost, h.GitHubAuthStart)
	r.GET(charityCallbackPath, h.RequireCharityHost, h.GitHubAuthCallback)

	start := sendCharityTestRequest(r, beginCharityTestRequest(http.MethodGet, testCharityOrigin+"/api/v1/charity/auth/github/start", "", true))
	require.Equal(t, http.StatusFound, start.Code)
	require.Contains(t, start.Header().Get("Cache-Control"), "no-store")
	nonce := findCookie(start.Result().Cookies(), charityNonceCookie)
	require.NotNil(t, nonce)
	require.True(t, nonce.Secure && nonce.HttpOnly)
	require.Empty(t, nonce.Domain)
	require.Equal(t, http.SameSiteLaxMode, nonce.SameSite)
	authorizeURL, err := url.Parse(start.Header().Get("Location"))
	require.NoError(t, err)
	state := authorizeURL.Query().Get("state")
	require.True(t, strings.HasPrefix(state, charityOAuthStatePrefix))
	savedState := svc.states[state]
	require.True(t, charityNonceMatches(nonce.Value, savedState.NonceHash))
	require.False(t, charityNonceMatches(nonce.Value, savedState.NonceHash+"00"))
	require.Equal(t, "S256", authorizeURL.Query().Get("code_challenge_method"))
	require.Equal(t, oauth.GenerateCodeChallenge(savedState.CodeVerifier), authorizeURL.Query().Get("code_challenge"))

	query := url.Values{"code": {"provider-code"}, "state": {state}}.Encode()
	wrongHost := sendCharityTestRequest(r, httptest.NewRequest(http.MethodGet, "https://other.example"+charityMainCallbackPath+"?"+query, nil))
	require.Equal(t, http.StatusNotFound, wrongHost.Code)
	require.Contains(t, svc.states, state)
	mainReq := httptest.NewRequest(http.MethodGet, testMainCallback+"?"+query, nil)
	main := sendCharityTestRequest(r, mainReq)
	require.Equal(t, http.StatusFound, main.Code)
	require.Empty(t, main.Body.String())
	require.Empty(t, mainReq.URL.RawQuery)
	require.Equal(t, "no-referrer", main.Header().Get("Referrer-Policy"))
	require.Equal(t, testCharityOrigin+charityCallbackPath+"?ticket=single-use-ticket", main.Header().Get("Location"))
	require.Equal(t, savedState.CodeVerifier, (<-tokenForms).Get("code_verifier"))
	require.EqualValues(t, 9007199254740993, svc.profile.UserID)
	require.Empty(t, svc.profile.Email)
	require.NotContains(t, svc.states, state)

	ticketReq := beginCharityTestRequest(http.MethodGet, main.Header().Get("Location"), "", true)
	ticketReq.AddCookie(nonce)
	finish := sendCharityTestRequest(r, ticketReq)
	require.Equal(t, "/", finish.Header().Get("Location"))
	require.Empty(t, finish.Body.String())
	require.Empty(t, ticketReq.URL.RawQuery)
	requireCookieCleared(t, finish, charityNonceCookie)
	session := findCookie(finish.Result().Cookies(), charitySessionCookie)
	require.NotNil(t, session)
	require.True(t, session.Secure && session.HttpOnly)
	require.Equal(t, charitySessionMaxAge, session.MaxAge)
	require.Equal(t, http.SameSiteLaxMode, session.SameSite)

	replay := beginCharityTestRequest(http.MethodGet, main.Header().Get("Location"), "", true)
	replay.AddCookie(nonce)
	replayed := sendCharityTestRequest(r, replay)
	require.Equal(t, testCharityOrigin+"/?auth_error=login_expired", replayed.Header().Get("Location"))
	require.Empty(t, replayed.Result().Cookies())

	svc.tickets["wrong-nonce"] = service.CharityOAuthTicketPayload{AccountID: 41, Origin: testCharityOrigin, NonceHash: savedState.NonceHash}
	mismatch := beginCharityTestRequest(http.MethodGet, testCharityOrigin+charityCallbackPath+"?ticket=wrong-nonce", "", true)
	mismatch.AddCookie(&http.Cookie{Name: charityNonceCookie, Value: "different-browser"})
	invalidNonce := sendCharityTestRequest(r, mismatch)
	require.Equal(t, testCharityOrigin+"/?auth_error=login_expired", invalidNonce.Header().Get("Location"))
	require.Empty(t, invalidNonce.Result().Cookies())
	require.NotContains(t, svc.tickets, "wrong-nonce")

	svc.states[state] = service.CharityOAuthStatePayload{Origin: "https://free.xjtu.shop.evil.example"}
	rejected := sendCharityTestRequest(r, httptest.NewRequest(http.MethodGet, testMainCallback+"?"+query, nil))
	require.Equal(t, http.StatusBadRequest, rejected.Code)
	require.Empty(t, rejected.Header().Get("Location"))

	ordinary := sendCharityTestRequest(r, httptest.NewRequest(http.MethodGet, testMainCallback+"?state=ordinary", nil))
	require.Equal(t, "missing_params", parseOAuthRedirectFragment(t, ordinary.Header().Get("Location")).Get("error"))
}

func TestCharitySessionResponsesDoNotFallBackOnCacheFailure(t *testing.T) {
	svc := &charityWebServiceStub{}
	h := &CharityHandler{charityService: svc}
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "https://charity.example")
		c.Header("Access-Control-Allow-Credentials", "true")
	})
	r.GET("/overview", h.RequireCharityHost, h.GetOverview)
	r.POST("/claim", h.RequireCharityHost, h.RequireSameOrigin, h.ClaimGroupKey)

	overview := beginCharityTestRequest(http.MethodGet, testCharityOrigin+"/overview", "", true)
	overview.AddCookie(&http.Cookie{Name: charitySessionCookie, Value: "charity-session"})
	user := sendCharityTestRequest(r, overview)
	require.Equal(t, http.StatusOK, user.Code)
	require.Contains(t, user.Body.String(), "personal-key")
	require.Contains(t, user.Header().Get("Cache-Control"), "no-store")
	require.Contains(t, user.Header().Values("Vary"), "Cookie")
	require.Empty(t, user.Header().Get("Access-Control-Allow-Origin"))
	require.Empty(t, user.Header().Get("Access-Control-Allow-Credentials"))

	anon := sendCharityTestRequest(r, beginCharityTestRequest(http.MethodGet, testCharityOrigin+"/overview", "", true))
	require.Equal(t, http.StatusOK, anon.Code)
	require.NotContains(t, anon.Body.String(), "personal-key")
	require.Contains(t, anon.Header().Get("Cache-Control"), "no-store")

	svc.cacheErr = errors.New("cache error with private session value")
	failed := sendCharityTestRequest(r, overview)
	require.Equal(t, http.StatusInternalServerError, failed.Code)
	require.NotContains(t, failed.Body.String(), "private session value")
	require.NotContains(t, failed.Body.String(), "personal-key")
	require.Equal(t, 2, svc.overviewCalls)
	svc.cacheErr = nil

	for _, test := range []struct {
		host   string
		marker bool
		origin string
		code   int
	}{
		{testCharityOrigin, false, testCharityOrigin, http.StatusNotFound},
		{"https://free.xjtu.shop:8443", true, "https://free.xjtu.shop:8443", http.StatusNotFound},
		{testCharityOrigin, true, "https://charity.example", http.StatusForbidden},
		{testCharityOrigin, true, "", http.StatusForbidden},
		{testCharityOrigin, true, testCharityOrigin, http.StatusOK},
	} {
		req := beginCharityTestRequest(http.MethodPost, test.host+"/claim", `{"group_id":17}`, test.marker)
		req.AddCookie(&http.Cookie{Name: charitySessionCookie, Value: "charity-session"})
		if test.origin != "" {
			req.Header.Set("Origin", test.origin)
		}
		result := sendCharityTestRequest(r, req)
		require.Equal(t, test.code, result.Code)
		require.Contains(t, result.Header().Get("Cache-Control"), "no-store")
		if test.code == http.StatusOK {
			require.JSONEq(t, `{"code":0,"message":"success","data":{"api_key":"personal-key","created_at":"1970-01-01T00:00:10Z"}}`, result.Body.String())
		} else {
			require.NotContains(t, result.Body.String(), "personal-key")
		}
	}
}
