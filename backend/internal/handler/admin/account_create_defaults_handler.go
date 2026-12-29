package admin

import (
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *SettingHandler) GetAPIKeyAccountCreateDefaults(c *gin.Context) {
	cfg, err := h.settingService.GetAPIKeyAccountCreateDefaults(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, cfg)
}
func (h *SettingHandler) UpdateAPIKeyAccountCreateDefaults(c *gin.Context) {
	var cfg *service.APIKeyAccountCreateDefaults
	if err := c.ShouldBindJSON(&cfg); err != nil || cfg == nil {
		response.BadRequest(c, "Invalid settings")
		return
	}
	if err := h.settingService.SetAPIKeyAccountCreateDefaults(c.Request.Context(), cfg); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, cfg)
}
func (h *SettingHandler) GetModelWhitelistAutoSyncSettings(c *gin.Context) {
	cfg, err := h.settingService.GetModelWhitelistAutoSyncSettings(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, cfg)
}
func (h *SettingHandler) UpdateModelWhitelistAutoSyncSettings(c *gin.Context) {
	var cfg *service.ModelWhitelistAutoSyncSettings
	if err := c.ShouldBindJSON(&cfg); err != nil || cfg == nil {
		response.BadRequest(c, "Invalid settings")
		return
	}
	if err := h.settingService.SetModelWhitelistAutoSyncSettings(c.Request.Context(), cfg); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, cfg)
}

func (h *AccountHandler) ApplyModelWhitelistAutoSyncDefaults(c *gin.Context) {
	h.resetAccountSync(c, true)
}
func (h *AccountHandler) ApplyUpstreamBillingProbeDefaults(c *gin.Context) {
	h.resetAccountSync(c, false)
}
func (h *AccountHandler) resetAccountSync(c *gin.Context, models bool) {
	var req struct {
		ResetOverrides bool `json:"reset_overrides"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || !req.ResetOverrides {
		response.BadRequest(c, "reset_overrides confirmation required")
		return
	}
	n, err := h.upstreamBillingProbe.ResetAccountSyncOverrides(c.Request.Context(), models)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"affected": n})
}
