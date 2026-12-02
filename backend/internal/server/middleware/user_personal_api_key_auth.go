package middleware

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"path"
	"strings"
	"time"

	intmw "github.com/Wei-Shaw/sub2api/internal/middleware"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

const (
	// ContextKeyPersonalAPIKeyPrefix 记录当前请求使用的个人接口密钥脱敏前缀（不含完整明文）。
	ContextKeyPersonalAPIKeyPrefix = "personal_api_key_prefix"
	// ContextKeyPersonalAPIKeyAllowWrite 标识当前个人接口密钥是否经用户显式授权开启了 /api/v1/keys* 写权限。
	ContextKeyPersonalAPIKeyAllowWrite = "personal_api_key_allow_api_key_write"

	personalAPIKeyInvalidWindowPrefix = "personal_key:invalid:ip:"
	personalAPIKeyBadFmtWindowPrefix  = "personal_key:badfmt:ip:"
	personalAPIKeyInvalidBlockPrefix  = "rate_limit:personal_key:invalid_block:ip:"
	personalAPIKeyMinBlockDuration    = 30 * time.Second
)

// IsUserPersonalAPIKeyAuth reports whether the current request was authenticated with a uak_ personal API key.
func IsUserPersonalAPIKeyAuth(c *gin.Context) bool {
	if c == nil {
		return false
	}
	return c.GetString("auth_method") == service.AuditAuthMethodUserAPIKey
}

type userPersonalAPIKeyAuthenticator interface {
	Authenticate(ctx context.Context, rawKey, clientIP string) (*service.UserPersonalAPIKey, error)
}

type personalAPIKeyInvalidAttemptGuard interface {
	IsBlocked(ctx context.Context, clientIP string) (blocked bool, retryAfter time.Duration)
	RecordBadFormat(ctx context.Context, clientIP string) (blocked bool, retryAfter time.Duration)
	RecordInvalid(ctx context.Context, clientIP string) (blocked bool, retryAfter time.Duration)
}

type redisPersonalAPIKeyInvalidGuard struct {
	redis   *redis.Client
	limiter *intmw.RateLimiter
}

func newPersonalAPIKeyInvalidGuard(redisClient *redis.Client) personalAPIKeyInvalidAttemptGuard {
	if redisClient == nil {
		return nil
	}
	return &redisPersonalAPIKeyInvalidGuard{
		redis:   redisClient,
		limiter: intmw.NewRateLimiter(redisClient),
	}
}

func (g *redisPersonalAPIKeyInvalidGuard) IsBlocked(ctx context.Context, clientIP string) (bool, time.Duration) {
	if g == nil || g.redis == nil || !isPubliclyRoutableClientIP(clientIP) {
		return false, 0
	}
	ttl, err := g.redis.PTTL(ctx, personalAPIKeyInvalidBlockPrefix+clientIP).Result()
	if err != nil {
		return false, 0
	}
	if ttl > 0 {
		return true, ttl
	}
	return false, 0
}

func (g *redisPersonalAPIKeyInvalidGuard) RecordBadFormat(ctx context.Context, clientIP string) (bool, time.Duration) {
	if g == nil || g.limiter == nil || !isPubliclyRoutableClientIP(clientIP) {
		return false, 0
	}
	res, err := g.limiter.AllowSliding(
		ctx,
		personalAPIKeyBadFmtWindowPrefix+clientIP,
		service.UserPersonalAPIKeyInvalidIPMaxAttempts,
		service.UserPersonalAPIKeyInvalidIPWindow,
	)
	if err != nil {
		slog.Warn("personal api key bad-format rate limit check failed", "error", err)
		return false, 0
	}
	if !res.Allowed {
		return true, res.RetryAfter
	}
	return false, 0
}

func (g *redisPersonalAPIKeyInvalidGuard) RecordInvalid(ctx context.Context, clientIP string) (bool, time.Duration) {
	if g == nil || g.limiter == nil || !isPubliclyRoutableClientIP(clientIP) {
		return false, 0
	}
	res, err := g.limiter.AllowSliding(
		ctx,
		personalAPIKeyInvalidWindowPrefix+clientIP,
		service.UserPersonalAPIKeyInvalidIPMaxAttempts,
		service.UserPersonalAPIKeyInvalidIPWindow,
	)
	if err != nil {
		slog.Warn("personal api key invalid-attempt rate limit check failed", "error", err)
		return false, 0
	}
	if !res.Allowed {
		blockTTL := res.RetryAfter
		if blockTTL < personalAPIKeyMinBlockDuration {
			blockTTL = personalAPIKeyMinBlockDuration
		}
		if g.redis != nil {
			_ = g.redis.Set(ctx, personalAPIKeyInvalidBlockPrefix+clientIP, "1", blockTTL).Err()
		}
		return true, blockTTL
	}
	return false, 0
}

func hasConflictingPersonalAPIKeyHeaders(c *gin.Context) bool {
	if c == nil {
		return false
	}
	xAPIKey := strings.TrimSpace(c.GetHeader("X-API-Key"))
	if xAPIKey == "" || !service.IsUserPersonalAPIKeyPrefix(xAPIKey) {
		return false
	}
	authHeader := strings.TrimSpace(c.GetHeader("Authorization"))
	if authHeader == "" {
		return false
	}
	parts := strings.SplitN(authHeader, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return true
	}
	token := strings.TrimSpace(parts[1])
	return token != "" && token != xAPIKey
}

func extractPersonalAPIKeyFromRequest(c *gin.Context) (rawKey string, isPersonalAttempt bool) {
	if c == nil {
		return "", false
	}
	xAPIKey := strings.TrimSpace(c.GetHeader("X-API-Key"))
	authHeader := strings.TrimSpace(c.GetHeader("Authorization"))

	if xAPIKey != "" {
		if service.IsUserPersonalAPIKeyPrefix(xAPIKey) {
			return xAPIKey, true
		}
		if authHeader == "" {
			return xAPIKey, true
		}
	}

	if authHeader != "" {
		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
			token := strings.TrimSpace(parts[1])
			if service.IsUserPersonalAPIKeyPrefix(token) {
				return token, true
			}
		}
	}
	return "", false
}

func authenticatePersonalAPIKey(
	c *gin.Context,
	rawKey string,
	authenticator userPersonalAPIKeyAuthenticator,
	invalidGuard personalAPIKeyInvalidAttemptGuard,
	userService jwtUserReader,
	activityToucher userActivityToucher,
	auditService *service.AuditLogService,
) {
	if authenticator == nil {
		AbortWithError(c, http.StatusUnauthorized, "INVALID_PERSONAL_API_KEY", "Invalid personal API key")
		return
	}

	clientIP := SecurityClientIP(c)
	if !service.IsUserPersonalAPIKeyFormat(rawKey) {
		if invalidGuard != nil {
			if blocked, retryAfter := invalidGuard.RecordBadFormat(c.Request.Context(), clientIP); blocked {
				abortPanelRateLimited(c, retryAfter)
				return
			}
		}
		AbortWithError(c, http.StatusUnauthorized, "INVALID_PERSONAL_API_KEY", "Invalid personal API key")
		return
	}

	if invalidGuard != nil {
		if blocked, retryAfter := invalidGuard.IsBlocked(c.Request.Context(), clientIP); blocked {
			abortPanelRateLimited(c, retryAfter)
			return
		}
	}

	record, err := authenticator.Authenticate(c.Request.Context(), rawKey, clientIP)
	if err != nil {
		if errors.Is(err, service.ErrUserPersonalAPIKeyInvalid) {
			if invalidGuard != nil {
				if blocked, retryAfter := invalidGuard.RecordInvalid(c.Request.Context(), clientIP); blocked {
					abortPanelRateLimited(c, retryAfter)
					return
				}
			}
			AbortWithError(c, http.StatusUnauthorized, "INVALID_PERSONAL_API_KEY", "Invalid personal API key")
			return
		}
		if errors.Is(err, service.ErrUserPersonalAPIKeyUnavailable) {
			AbortWithError(c, http.StatusServiceUnavailable, "PERSONAL_API_KEY_UNAVAILABLE", "Personal API key service is unavailable")
			return
		}
		AbortWithError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to verify personal API key")
		return
	}

	user, err := userService.GetByID(c.Request.Context(), record.UserID)
	if err != nil {
		if errors.Is(err, service.ErrUserNotFound) {
			AbortWithError(c, http.StatusUnauthorized, "USER_NOT_FOUND", "User not found")
		} else {
			AbortWithError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to load user")
		}
		return
	}
	if user == nil || !user.IsActive() {
		AbortWithError(c, http.StatusUnauthorized, "USER_INACTIVE", "User account is not active")
		return
	}

	c.Set(string(ContextKeyUser), AuthSubject{
		UserID:      user.ID,
		Concurrency: user.Concurrency,
	})
	c.Set(string(ContextKeyUserRole), user.Role)
	c.Set(ContextKeyAuthEmail, user.Email)
	c.Set("auth_method", service.AuditAuthMethodUserAPIKey)
	c.Set(ContextKeyPersonalAPIKeyPrefix, record.KeyPrefix)
	c.Set(ContextKeyPersonalAPIKeyAllowWrite, record.AllowAPIKeyWrite)

	if forbidden, denyReason, denyMessage := checkPersonalAPIKeyRouteAccess(
		c.Request.Method,
		c.FullPath(),
		c.Request.URL.Path,
		record.AllowAPIKeyWrite,
	); forbidden {
		recordPersonalAPIKeyForbiddenAudit(c, auditService, user, record.KeyPrefix, denyReason)
		AbortWithError(
			c,
			http.StatusForbidden,
			"PERSONAL_API_KEY_FORBIDDEN",
			denyMessage,
		)
		return
	}

	if activityToucher != nil {
		activityToucher.TouchLastActiveForUser(c.Request.Context(), user)
	}
	c.Next()
}

// checkPersonalAPIKeyRouteAccess 判断某个用户端路由是否禁止由个人接口密钥调用，并返回拒绝原因与错误文案。
func checkPersonalAPIKeyRouteAccess(method, fullPath, rawPath string, allowAPIKeyWrite bool) (forbidden bool, denyReason, message string) {
	if matchPersonalAPIKeyForbiddenPath(fullPath) || matchPersonalAPIKeyForbiddenPath(rawPath) {
		return true, "security_route", "Personal API key cannot access account security or credential management endpoints"
	}
	if strings.EqualFold(method, http.MethodGet) || strings.EqualFold(method, http.MethodHead) {
		return false, "", ""
	}
	if isPersonalAPIKeyAllowedReadOnlyWrite(method, fullPath, rawPath) {
		return false, "", ""
	}
	if isPersonalAPIKeyKeysWriteRoute(method, fullPath, rawPath) {
		if allowAPIKeyWrite {
			return false, "", ""
		}
		return true, "write_scope_disabled", "Personal API key is read-only; enable API key write permission in Account > Personal API Key to create, update, or delete API keys"
	}
	return true, "write_not_permitted", "Personal API key does not permit write operations on this endpoint"
}

func isASCIIPositiveDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func matchPersonalAPIKeyKeysWriteTarget(method, target string, allowParam bool) bool {
	cleaned := normalizePersonalAPIKeyRoutePath(target)
	if cleaned == "" {
		return false
	}
	switch {
	case strings.EqualFold(method, http.MethodPost):
		return cleaned == "/api/v1/keys"
	case strings.EqualFold(method, http.MethodPut), strings.EqualFold(method, http.MethodDelete):
		if !strings.HasPrefix(cleaned, "/api/v1/keys/") {
			return false
		}
		idPart := strings.TrimPrefix(cleaned, "/api/v1/keys/")
		if allowParam && idPart == ":id" {
			return true
		}
		return isASCIIPositiveDigits(idPart)
	default:
		return false
	}
}

func isPersonalAPIKeyKeysWriteRoute(method, fullPath, rawPath string) bool {
	cleanFull := normalizePersonalAPIKeyRoutePath(fullPath)
	cleanRaw := normalizePersonalAPIKeyRoutePath(rawPath)
	if cleanFull == "" && cleanRaw == "" {
		return false
	}
	if cleanFull != "" && !matchPersonalAPIKeyKeysWriteTarget(method, cleanFull, true) {
		return false
	}
	if cleanRaw != "" && !matchPersonalAPIKeyKeysWriteTarget(method, cleanRaw, false) {
		return false
	}
	return true
}

func normalizePersonalAPIKeyRoutePath(target string) string {
	target = strings.TrimSpace(target)
	if target == "" {
		return ""
	}
	cleaned := path.Clean(target)
	if !strings.HasPrefix(cleaned, "/") {
		cleaned = "/" + cleaned
	}
	return cleaned
}

func isPersonalAPIKeyAllowedReadOnlyWrite(method, fullPath, rawPath string) bool {
	if !strings.EqualFold(method, http.MethodPost) {
		return false
	}
	const allowedReadOnlyPostPath = "/api/v1/usage/dashboard/api-keys-usage"
	cleanFull := normalizePersonalAPIKeyRoutePath(fullPath)
	cleanRaw := normalizePersonalAPIKeyRoutePath(rawPath)
	if cleanFull == "" && cleanRaw == "" {
		return false
	}
	if cleanFull != "" && cleanFull != allowedReadOnlyPostPath {
		return false
	}
	if cleanRaw != "" && cleanRaw != allowedReadOnlyPostPath {
		return false
	}
	return true
}

func matchPersonalAPIKeyForbiddenPath(target string) bool {
	cleaned := normalizePersonalAPIKeyRoutePath(target)
	if cleaned == "" {
		return false
	}

	forbiddenPrefixes := []string{
		"/api/v1/user/personal-api-key",
		"/api/v1/user/password",
		"/api/v1/user/account-bindings",
		"/api/v1/user/auth-identities",
		"/api/v1/user/totp",
		"/api/v1/user/passkeys",
		"/api/v1/user/step-up",
		"/api/v1/user/2fa",
		"/api/v1/user/notify-email",
		"/api/v1/user/bark",
		"/api/v1/user/mcp",
		"/api/v1/user/security",
		"/api/v1/user/aff/transfer",
		"/api/v1/auth/revoke-all-sessions",
		"/api/v1/auth/oauth/bind-token",
		"/api/v1/redeem",
		"/api/v1/teams",
		"/api/v1/workbench",
		"/api/v1/chat",
	}
	for _, prefix := range forbiddenPrefixes {
		if cleaned == prefix || strings.HasPrefix(cleaned, prefix+"/") {
			return true
		}
	}

	return false
}

func recordPersonalAPIKeyForbiddenAudit(c *gin.Context, auditService *service.AuditLogService, user *service.User, keyPrefix, denyReason string) {
	if c == nil || auditService == nil {
		return
	}
	p := c.FullPath()
	if p == "" && c.Request != nil && c.Request.URL != nil {
		p = c.Request.URL.Path
	}
	var actorID *int64
	actorEmail := ""
	actorRole := ""
	if user != nil {
		id := user.ID
		actorID = &id
		actorEmail = user.Email
		actorRole = user.Role
	}
	extra := map[string]any{
		"personal_api_key_prefix": keyPrefix,
		"error_code":              "PERSONAL_API_KEY_FORBIDDEN",
	}
	if denyReason != "" {
		extra["deny_reason"] = denyReason
	}
	entry := &service.AuditLog{
		CreatedAt:        time.Now().UTC(),
		ActorUserID:      actorID,
		ActorEmail:       actorEmail,
		ActorRole:        actorRole,
		AuthMethod:       service.AuditAuthMethodUserAPIKey,
		CredentialMasked: MaskedRequestCredential(c),
		Action:           service.AuditActionUserPersonalAPIKeyForbidden,
		Method:           c.Request.Method,
		Path:             p,
		ClientIP:         SecurityClientIP(c),
		UserAgent:        c.Request.UserAgent(),
		StatusCode:       http.StatusForbidden,
		Extra:            extra,
	}
	if requestID, ok := c.Request.Context().Value(ctxkey.RequestID).(string); ok {
		entry.RequestID = requestID
	}
	auditService.Record(entry)
}
