package middleware

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

const ContextKeyDownstreamAPIKey ContextKey = "downstream_api_key"

// DownstreamPortalAuthMiddleware authenticates downstream portal JWTs against the route :slug
// and enforces real-time key status, expiration, owner active status, and credential version.
type DownstreamPortalAuthMiddleware gin.HandlerFunc

func NewDownstreamPortalAuthMiddleware(portalService *service.DownstreamPortalService) DownstreamPortalAuthMiddleware {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		if portalService == nil {
			AbortWithError(c, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "Downstream portal unavailable")
			return
		}
		authHeader := strings.TrimSpace(c.GetHeader("Authorization"))
		if authHeader == "" {
			AbortWithError(c, http.StatusUnauthorized, "DOWNSTREAM_UNAUTHORIZED", "Authorization header is required")
			return
		}
		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || strings.TrimSpace(parts[1]) == "" {
			AbortWithError(c, http.StatusUnauthorized, "DOWNSTREAM_UNAUTHORIZED", "Invalid authorization header")
			return
		}

		slug := strings.TrimSpace(c.Param("slug"))
		apiKey, err := portalService.AuthenticateSession(c.Request.Context(), slug, strings.TrimSpace(parts[1]))
		if err != nil {
			switch {
			case errors.Is(err, service.ErrDownstreamPortalUnavailable):
				AbortWithError(c, http.StatusForbidden, "DOWNSTREAM_PORTAL_UNAVAILABLE", "Dedicated downstream portal is unavailable or key is disabled/expired")
			case errors.Is(err, service.ErrDownstreamTokenInvalid):
				AbortWithError(c, http.StatusUnauthorized, "DOWNSTREAM_TOKEN_INVALID", "Invalid or expired downstream session")
			default:
				response.ErrorFrom(c, err)
				c.Abort()
			}
			return
		}

		c.Set(string(ContextKeyDownstreamAPIKey), apiKey)
		c.Next()
	}
}

func GetDownstreamAPIKeyFromContext(c *gin.Context) (*service.APIKey, bool) {
	if c == nil {
		return nil, false
	}
	v, ok := c.Get(string(ContextKeyDownstreamAPIKey))
	if !ok {
		return nil, false
	}
	key, ok := v.(*service.APIKey)
	return key, ok && key != nil
}

// DownstreamHeavy uses the panel's configured heavy-query limit with an independent API key bucket.
func (p *PanelRateLimiter) DownstreamHeavy() gin.HandlerFunc {
	return func(c *gin.Context) {
		key, ok := GetDownstreamAPIKeyFromContext(c)
		if !ok {
			AbortWithError(c, http.StatusUnauthorized, "DOWNSTREAM_TOKEN_INVALID", "Invalid or expired downstream session")
			return
		}
		if p == nil || p.limiter == nil || p.settingService == nil {
			c.Next()
			return
		}
		settings := p.settingService.GetPanelRateLimitSettingsCached(c.Request.Context())
		if settings.Enabled && settings.HeavyRPM > 0 {
			bucket := "panel:heavy:downstream-key:" + strconv.FormatInt(key.ID, 10)
			result, err := p.limiter.Allow(c.Request.Context(), bucket, settings.HeavyRPM, panelRateLimitWindow)
			if err != nil {
				slog.Warn("downstream panel rate limit check failed", "error", err)
			} else if !result.Allowed {
				abortPanelRateLimited(c, result.RetryAfter)
				return
			}
		}
		c.Next()
	}
}
