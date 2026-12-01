package admin

import (
	"net/http"
	"strconv"
	"strings"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// CharityHandler 管理公益池配置、分组和 GitHub 账户。
type CharityHandler struct {
	charityService *service.CharityService
}

// NewCharityHandler 创建管理端公益池 handler。
func NewCharityHandler(charityService *service.CharityService) *CharityHandler {
	return &CharityHandler{charityService: charityService}
}

// GetOverview GET /api/v1/admin/charity/overview
func (h *CharityHandler) GetOverview(c *gin.Context) {
	overview, err := h.charityService.GetAdminOverview(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, overview)
}

// UpdateSettings PUT /api/v1/admin/charity/settings
func (h *CharityHandler) UpdateSettings(c *gin.Context) {
	var req service.UpdateCharitySettingsInput
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "无效的公益池配置参数: "+err.Error())
		return
	}
	updated, err := h.charityService.UpdateSettings(c.Request.Context(), &req)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, updated)
}

// AddGroup POST /api/v1/admin/charity/groups
func (h *CharityHandler) AddGroup(c *gin.Context) {
	var req service.CreateCharityGroupInput
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "无效的公益分组参数: "+err.Error())
		return
	}
	created, err := h.charityService.AddGroup(c.Request.Context(), &req)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, created)
}

// UpdateGroup PUT /api/v1/admin/charity/groups/:id
func (h *CharityHandler) UpdateGroup(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "无效的公益分组 ID")
		return
	}
	var req service.UpdateCharityGroupInput
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "无效的公益分组更新参数: "+err.Error())
		return
	}
	updated, err := h.charityService.UpdateGroup(c.Request.Context(), id, &req)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, updated)
}

// RemoveGroup DELETE /api/v1/admin/charity/groups/:id
func (h *CharityHandler) RemoveGroup(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "无效的公益分组 ID")
		return
	}
	if err := h.charityService.RemoveGroup(c.Request.Context(), id); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"deleted": true})
}

// ListAccounts GET /api/v1/admin/charity/accounts
func (h *CharityHandler) ListAccounts(c *gin.Context) {
	page, pageSize := response.ParsePagination(c)
	accounts, err := h.charityService.ListAdminAccounts(c.Request.Context(), service.CharityAccountFilter{
		Search: strings.TrimSpace(c.Query("search")), Status: strings.TrimSpace(c.Query("status")),
		Page: page, PageSize: pageSize,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, accounts)
}

// UpdateAccount PUT /api/v1/admin/charity/accounts/:id
func (h *CharityHandler) UpdateAccount(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "无效的公益账户 ID")
		return
	}
	var req *service.UpdateCharityAccountInput
	if err := c.ShouldBindJSON(&req); err != nil || req == nil {
		response.BadRequest(c, "无效的公益账户更新参数")
		return
	}
	account, err := h.charityService.UpdateAdminAccount(c.Request.Context(), id, req)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, account)
}

// RevokeAccountKeys POST /api/v1/admin/charity/accounts/:id/revoke-keys
func (h *CharityHandler) RevokeAccountKeys(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "无效的公益账户 ID")
		return
	}
	if err := h.charityService.RevokeAdminAccountKeys(c.Request.Context(), id); err != nil {
		// Revocation errors may wrap raw API keys.
		code, status := infraerrors.ToHTTP(err)
		response.ErrorWithDetails(c, code, status.Message, status.Reason, nil)
		return
	}
	c.Status(http.StatusNoContent)
}
