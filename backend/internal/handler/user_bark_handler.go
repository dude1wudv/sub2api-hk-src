package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/notify"
	"github.com/Wei-Shaw/sub2api/internal/notify/bark"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"

	"github.com/gin-gonic/gin"
)

// UserBarkHandler exposes the user's Bark push settings. The device key is
// write-only from the client's perspective: reads return only whether a key
// is configured, never the key itself.
type UserBarkHandler struct {
	service *notify.UserBarkService
	config  *config.Config
}

func NewUserBarkHandler(barkService *notify.UserBarkService, cfg *config.Config) *UserBarkHandler {
	return &UserBarkHandler{service: barkService, config: cfg}
}

func barkNoStore(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("Pragma", "no-cache")
}

func barkAllowsHTTP() bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv("SUB2API_ALLOW_HTTP_BARK")))
	return v == "1" || v == "true" || v == "yes"
}

func isSecureBarkTransport(req *http.Request, cfg *config.Config) bool {
	if req == nil {
		return false
	}
	if req.TLS != nil {
		return true
	}
	if strings.EqualFold(strings.TrimSpace(req.Header.Get("X-Forwarded-Proto")), "https") {
		return true
	}
	if cfg != nil && strings.EqualFold(strings.TrimSpace(cfg.Server.Mode), "debug") {
		return true
	}
	return false
}

// GetBarkSettings returns the configuration status.
// GET /api/v1/user/bark
func (h *UserBarkHandler) GetBarkSettings(c *gin.Context) {
	barkNoStore(c)
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	if h == nil || h.service == nil {
		response.ErrorWithDetails(c, http.StatusServiceUnavailable, "Bark notification service is unavailable", "BARK_UNAVAILABLE", nil)
		return
	}
	configured, enabled, err := h.service.Status(c.Request.Context(), subject.UserID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{
		"configured": configured,
		"enabled":    enabled,
	})
}

// UpdateBarkSettings stores or clears the device key.
// PUT /api/v1/user/bark
func (h *UserBarkHandler) UpdateBarkSettings(c *gin.Context) {
	barkNoStore(c)
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	if h == nil || h.service == nil {
		response.ErrorWithDetails(c, http.StatusServiceUnavailable, "Bark notification service is unavailable", "BARK_UNAVAILABLE", nil)
		return
	}
	var req struct {
		DeviceKey *string `json:"device_key"`
		Enabled   *bool   `json:"enabled"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 4<<10))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&req) != nil || decoder.Decode(new(any)) != io.EOF || req.Enabled == nil {
		response.BadRequest(c, "Invalid request payload")
		return
	}
	if !barkAllowsHTTP() && !isSecureBarkTransport(c.Request, h.config) {
		response.ErrorWithDetails(c, http.StatusForbidden, "HTTPS is required to change notification settings", "BARK_HTTPS_REQUIRED", nil)
		return
	}
	err := h.service.UpdateSettings(c.Request.Context(), subject.UserID, req.DeviceKey, *req.Enabled)
	if err != nil {
		if errors.Is(err, notify.ErrBarkKeyRequired) || errors.Is(err, notify.ErrBarkInvalidKey) {
			response.BadRequest(c, err.Error())
			return
		}
		if errors.Is(err, notify.ErrBarkOriginalNotificationFailed) {
			response.ErrorWithDetails(c, http.StatusServiceUnavailable, "原 Bark 设备通知失败，配置未修改，请恢复原通知通道后重试", "BARK_ORIGINAL_NOTIFICATION_FAILED", nil)
			return
		}
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"saved": true})
}

// TestBarkPush sends a test push to the user's configured Bark device.
// POST /api/v1/user/bark/test
func (h *UserBarkHandler) TestBarkPush(c *gin.Context) {
	barkNoStore(c)
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	if h == nil || h.service == nil {
		response.ErrorWithDetails(c, http.StatusServiceUnavailable, "Bark notification service is unavailable", "BARK_UNAVAILABLE", nil)
		return
	}
	configured, enabled, err := h.service.Status(c.Request.Context(), subject.UserID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	if !configured || !enabled {
		response.BadRequest(c, "请先保存并启用 Bark 设备 Key")
		return
	}
	if err := h.service.SendToUser(c.Request.Context(), subject.UserID, bark.Notification{
		Title: "Bark 测试通知",
		Body:  "您的 Sub2API Bark 推送已配置成功，余额不足与分组变动告警将实时送达。",
		Group: "account-security",
		Level: "active",
	}); err != nil {
		response.ErrorWithDetails(c, http.StatusBadGateway, "Bark 推送测试失败，请检查设备 Key 是否正确", "BARK_TEST_FAILED", nil)
		return
	}
	response.Success(c, gin.H{"sent": true})
}
