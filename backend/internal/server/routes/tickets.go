package routes

import (
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
)

func registerTicketRoutes(parent *gin.RouterGroup, h *handler.TicketHandler, admin bool, limiter *middleware.PanelRateLimiter) {
	if h == nil {
		return
	}
	tickets := parent.Group("/tickets", h.Scope(admin))
	formLimit := middleware.RequestBodyLimit(handler.TicketFormMaxBytes)
	jsonLimit := middleware.RequestBodyLimit(1024)
	tickets.GET("", h.List)
	tickets.GET("/unread-count", h.UnreadCount)
	tickets.POST("", limiter.Heavy(), formLimit, h.Create)
	tickets.GET("/:id", h.Detail)
	tickets.POST("/:id/read", jsonLimit, h.MarkRead)
	tickets.POST("/:id/replies", limiter.Heavy(), formLimit, h.Reply)
	tickets.PATCH("/:id", jsonLimit, h.SetStatus)
	tickets.GET("/:id/attachments/:messageID", h.Image)
}
