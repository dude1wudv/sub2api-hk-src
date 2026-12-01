package routes

import (
	"time"

	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/middleware"
	servermiddleware "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

// RegisterDownstreamRoutes mounts the public and downstream-authenticated portal routes
// under /api/v1/downstream/:slug, isolated from main user auth and BackendModeUserGuard.
func RegisterDownstreamRoutes(
	v1 *gin.RouterGroup,
	h *handler.Handlers,
	downstreamAuth servermiddleware.DownstreamPortalAuthMiddleware,
	panelRateLimiter *servermiddleware.PanelRateLimiter,
	redisClient *redis.Client,
) {
	if h == nil || h.Downstream == nil || downstreamAuth == nil {
		return
	}

	rateLimiter := middleware.NewRateLimiter(redisClient)
	loginLimiter := middleware.NewDownstreamLoginLimiter(redisClient)

	downstream := v1.Group("/downstream/:slug")
	downstream.Use(func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Header("Referrer-Policy", "no-referrer")
		c.Next()
	})
	{
		downstream.GET("/meta",
			rateLimiter.LimitWithOptions("downstream-meta", 60, time.Minute, middleware.RateLimitOptions{
				FailureMode: middleware.RateLimitFailOpen,
			}),
			h.Downstream.GetMeta,
		)
		downstream.POST("/login",
			rateLimiter.LimitWithOptions("downstream-login-ip", 15, time.Minute, middleware.RateLimitOptions{
				FailureMode:    middleware.RateLimitFailClose,
				IPv6PrefixBits: 64,
			}),
			rateLimiter.LimitWithOptions("downstream-login-global", 60, time.Minute, middleware.RateLimitOptions{
				FailureMode: middleware.RateLimitFailClose,
				Global:      true,
			}),
			loginLimiter.Middleware(),
			h.Downstream.Login,
		)

		protected := downstream.Group("")
		protected.Use(gin.HandlerFunc(downstreamAuth))
		if panelRateLimiter != nil {
			protected.Use(panelRateLimiter.DownstreamHeavy())
		}
		{
			protected.GET("/summary", h.Downstream.GetSummary)
			protected.GET("/analytics", h.Downstream.GetAnalytics)
			protected.GET("/logs", h.Downstream.ListLogs)
			protected.GET("/logs/:id", h.Downstream.GetLogDetail)
			protected.GET("/errors", h.Downstream.ListErrors)
			protected.GET("/errors/:id", h.Downstream.GetErrorDetail)
		}
	}
}
