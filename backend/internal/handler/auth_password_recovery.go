package handler

import (
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func passwordActor(c *gin.Context) (int64, bool) {
	c.Header("Cache-Control", "no-store")
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "User not authenticated")
		return 0, false
	}
	if reason, machine := middleware.MachineCredentialReason(c); machine {
		middleware.AbortWithError(c, 403, reason, "Interactive session required")
		return 0, false
	}
	return subject.UserID, true
}

func (h *AuthHandler) SendPasswordEmailCode(c *gin.Context) {
	id, ok := passwordActor(c)
	if !ok {
		return
	}
	result, err := h.authService.SendOAuthPasswordSetCode(c.Request.Context(), id, c.GetHeader("Accept-Language"))
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}

// Reuse the session-bound grant for both TOTP and Passkey users. Check the
// grant before consuming the email proof so the browser can retry after step-up.
func (h *Handlers) SetPasswordByEmail(c *gin.Context) {
	id, ok := passwordActor(c)
	if !ok {
		return
	}
	var req struct {
		VerifyCode  string `json:"verify_code" binding:"required,len=6,numeric"`
		NewPassword string `json:"new_password" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid password or verification code")
		return
	}
	ctx := c.Request.Context()
	user, err := h.Auth.userService.GetByID(ctx, id)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	stepUp := user.TotpEnabled
	if !stepUp && h.Passkey != nil && h.Passkey.passkeys != nil && h.Passkey.passkeys.Enabled() {
		enabled, err := h.Passkey.settingSvc.PasskeyEnabled(ctx)
		if err != nil {
			response.ErrorFrom(c, service.ErrServiceUnavailable)
			return
		}
		if enabled {
			stepUp, err = h.Passkey.passkeys.HasPasskeys(ctx, id)
			if err != nil {
				response.ErrorFrom(c, service.ErrServiceUnavailable)
				return
			}
		}
	}
	if stepUp {
		if h.Auth.totpService == nil {
			response.ErrorFrom(c, service.ErrServiceUnavailable)
			return
		}
		if !middleware.EnforceStepUpAlways(c, h.Auth.totpService, h.Auth.userService) {
			return
		}
	}
	if err = h.Auth.authService.SetPasswordByEmailCode(ctx, id, req.VerifyCode, req.NewPassword, stepUp); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"message": "Password set successfully"})
}

// Mounted only under the audited admin group, after its step-up middleware.
func (h *AuthHandler) AdminSendPasswordResetLink(c *gin.Context) {
	actor, ok := passwordActor(c)
	if !ok {
		return
	}
	if role, ok := middleware.GetUserRoleFromContext(c); !ok || role != service.RoleAdmin || c.GetString("auth_method") != service.AuditAuthMethodJWT {
		response.Forbidden(c, "Administrator session required")
		return
	}
	target, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || target <= 0 {
		response.BadRequest(c, "Invalid user ID")
		return
	}
	result, err := h.authService.AdminSendPasswordResetLink(c.Request.Context(), actor, target, c.GetHeader("Accept-Language"))
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}
