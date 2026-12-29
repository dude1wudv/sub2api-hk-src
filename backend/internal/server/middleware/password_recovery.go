package middleware

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
)

func (p *PanelRateLimiter) PasswordRecovery() gin.HandlerFunc {
	return p.fixedUserTier("password_recovery", 5)
}

// Limit by the sending administrator across all recipients, including admins
// exempt from the normal panel limit.
func (p *PanelRateLimiter) AdminPasswordReset() gin.HandlerFunc {
	return func(c *gin.Context) {
		subject, ok := GetAuthSubjectFromContext(c)
		if !ok || subject.UserID <= 0 {
			AbortWithError(c, 401, "UNAUTHORIZED", "Authorization required")
			return
		}
		if p == nil || p.limiter == nil {
			AbortWithError(c, 503, "SERVICE_UNAVAILABLE", "Rate limiter unavailable")
			return
		}
		for _, tier := range []struct {
			window time.Duration
			limit  int
		}{{time.Minute, 3}, {time.Hour, 20}} {
			key := "panel:admin_password_reset:" + tier.window.String() + ":" + strconv.FormatInt(subject.UserID, 10)
			result, err := p.limiter.Allow(c.Request.Context(), key, tier.limit, tier.window)
			if err != nil {
				AbortWithError(c, 503, "SERVICE_UNAVAILABLE", "Rate limiter unavailable")
				return
			}
			if !result.Allowed {
				abortPanelRateLimited(c, result.RetryAfter)
				return
			}
		}
		c.Next()
	}
}
