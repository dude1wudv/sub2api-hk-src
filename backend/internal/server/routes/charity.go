package routes

import (
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
)

// RegisterCharityRoutes 注册公益站的查询、登录与个人 Key 路由。
func RegisterCharityRoutes(
	v1 *gin.RouterGroup,
	h *handler.Handlers,
	panelRateLimiter *middleware.PanelRateLimiter,
) {
	if config.BranchSiteEnabled() || h == nil || h.Charity == nil {
		return
	}
	charity := v1.Group("/charity")
	charity.Use(h.Charity.RequireCharityHost)
	if panelRateLimiter != nil {
		charity.Use(panelRateLimiter.PublicIP())
	}
	{
		charity.GET("/overview", h.Charity.GetOverview)
		charity.POST("/key-status", h.Charity.LookupKeyStatus)
		charity.GET("/auth/github/start", h.Charity.GitHubAuthStart)
		charity.GET("/auth/callback", h.Charity.GitHubAuthCallback)
		charity.POST("/auth/logout", h.Charity.RequireSameOrigin, h.Charity.Logout)
		charity.POST("/keys/claim", h.Charity.RequireSameOrigin, h.Charity.ClaimGroupKey)
		charity.POST("/keys/:group_id/reset", h.Charity.RequireSameOrigin, h.Charity.ResetGroupKey)
	}
}
