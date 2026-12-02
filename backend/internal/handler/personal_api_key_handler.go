package handler

import (
	"errors"
	"io"
	"net/http"
	"strings"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
)

const createPersonalAPIKeyBodyMaxBytes = 8 << 10

type personalAPIKeyVerificationRequest struct {
	Password string `json:"password,omitempty"`
	TotpCode string `json:"totp_code,omitempty"`
}

type createPersonalAPIKeyRequest struct {
	Verification     *personalAPIKeyVerificationRequest `json:"verification,omitempty"`
	AllowAPIKeyWrite bool                               `json:"allow_api_key_write"`
}

type updatePersonalAPIKeyPermissionsRequest struct {
	AllowAPIKeyWrite *bool                              `json:"allow_api_key_write"`
	Verification     *personalAPIKeyVerificationRequest `json:"verification,omitempty"`
}

type createPersonalAPIKeyResponse struct {
	Key         string                            `json:"key"`
	Regenerated bool                              `json:"regenerated"`
	Status      *service.UserPersonalAPIKeyStatus `json:"status"`
}

func (h *APIKeyHandler) requirePersonalAPIKeyService(c *gin.Context) *service.UserPersonalAPIKeyService {
	if h == nil || h.personalAPIKeyService == nil {
		response.ErrorFrom(c, service.ErrUserPersonalAPIKeyUnavailable)
		return nil
	}
	return h.personalAPIKeyService
}

// verifyStrictPersonalKeyIdentity enforces strong re-authentication before issuing/rotating a uak_
// or elevating allow_api_key_write=true.
func (h *APIKeyHandler) verifyStrictPersonalKeyIdentity(
	c *gin.Context,
	userID int64,
	v *personalAPIKeyVerificationRequest,
) (factor string, err error) {
	ctx := c.Request.Context()
	// 1. Accept an active Passkey/TOTP step-up grant for the current JWT session.
	if h.totpService != nil {
		sessionKey := strings.TrimSpace(c.GetString(middleware2.ContextKeySessionID))
		if sessionKey != "" {
			if granted, checkErr := h.totpService.HasStepUpGrant(ctx, userID, sessionKey); checkErr == nil && granted {
				return "step_up", nil
			}
		}
	}

	totpEnabled := false
	if h.totpService != nil {
		enabled, checkErr := h.totpService.IsTotpEnabledForUser(ctx, userID)
		if checkErr != nil {
			return "", checkErr
		}
		totpEnabled = enabled
	}

	if totpEnabled {
		code := ""
		if v != nil {
			code = strings.TrimSpace(v.TotpCode)
		}
		if code == "" {
			return "", infraerrors.Forbidden("VERIFICATION_REQUIRED", "请完成 2FA / 通行密钥二次验证后再执行此操作")
		}
		if err := h.totpService.VerifyCode(ctx, userID, code); err != nil {
			return "", infraerrors.Forbidden("INVALID_VERIFICATION_CODE", "动态验证码无效或已过期")
		}
		return "totp", nil
	}

	if h.userService != nil {
		user, loadErr := h.userService.GetByID(ctx, userID)
		if loadErr != nil {
			return "", loadErr
		}
		if user != nil && strings.TrimSpace(user.PasswordHash) != "" {
			password := ""
			if v != nil {
				password = v.Password
			}
			if strings.TrimSpace(password) == "" {
				return "", infraerrors.Forbidden("VERIFICATION_REQUIRED", "请输入账户登录密码以确认身份")
			}
			if !user.CheckPassword(password) {
				return "", infraerrors.Forbidden("INVALID_PASSWORD", "账户登录密码错误")
			}
			return "password", nil
		}
	}

	return "skipped_no_factor", nil
}

// GetPersonalAPIKey 返回当前用户的个人接口密钥状态（仅脱敏前缀与元信息，永不返回明文）。
// GET /api/v1/user/personal-api-key
func (h *APIKeyHandler) GetPersonalAPIKey(c *gin.Context) {
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	svc := h.requirePersonalAPIKeyService(c)
	if svc == nil {
		return
	}
	status, err := svc.GetStatus(c.Request.Context(), subject.UserID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	response.Success(c, status)
}

// CreateOrRegeneratePersonalAPIKey 为当前用户生成或重置个人接口密钥。
// POST /api/v1/user/personal-api-key
func (h *APIKeyHandler) CreateOrRegeneratePersonalAPIKey(c *gin.Context) {
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	svc := h.requirePersonalAPIKeyService(c)
	if svc == nil {
		return
	}

	var req createPersonalAPIKeyRequest
	if c.Request != nil && c.Request.Body != nil && c.Request.Body != http.NoBody {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, createPersonalAPIKeyBodyMaxBytes)
		if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
			response.BadRequest(c, "Invalid request")
			return
		}
	}

	factor, err := h.verifyStrictPersonalKeyIdentity(c, subject.UserID, req.Verification)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}

	plaintext, status, regenerated, err := svc.CreateOrRegenerate(c.Request.Context(), subject.UserID, req.AllowAPIKeyWrite)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}

	if regenerated {
		middleware2.SetAuditAction(c, service.AuditActionUserPersonalAPIKeyRegenerate)
	} else {
		middleware2.SetAuditAction(c, service.AuditActionUserPersonalAPIKeyCreate)
	}
	prefix := ""
	allowWrite := req.AllowAPIKeyWrite
	if status != nil {
		prefix = status.KeyPrefix
		allowWrite = status.AllowAPIKeyWrite
	}
	middleware2.SetAuditExtra(c, map[string]any{
		"personal_api_key_prefix":              prefix,
		"personal_api_key_regenerated":         regenerated,
		"personal_api_key_allow_api_key_write": allowWrite,
		"verification_factor":                  factor,
	})

	c.Header("Cache-Control", "no-store")
	response.Success(c, createPersonalAPIKeyResponse{
		Key:         plaintext,
		Regenerated: regenerated,
		Status:      status,
	})
}

// UpdatePersonalAPIKeyPermissions 在不轮换密钥的前提下切换当前个人接口密钥的写权限开关。
// PUT /api/v1/user/personal-api-key
func (h *APIKeyHandler) UpdatePersonalAPIKeyPermissions(c *gin.Context) {
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	svc := h.requirePersonalAPIKeyService(c)
	if svc == nil {
		return
	}

	var req updatePersonalAPIKeyPermissionsRequest
	if c.Request == nil || c.Request.Body == nil || c.Request.Body == http.NoBody {
		response.BadRequest(c, "Invalid request")
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, createPersonalAPIKeyBodyMaxBytes)
	if err := c.ShouldBindJSON(&req); err != nil || req.AllowAPIKeyWrite == nil {
		response.BadRequest(c, "Invalid request")
		return
	}

	current, err := svc.GetStatus(c.Request.Context(), subject.UserID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	if current == nil || !current.Exists {
		response.ErrorFrom(c, service.ErrUserPersonalAPIKeyNotFound)
		return
	}

	desired := *req.AllowAPIKeyWrite
	if desired == current.AllowAPIKeyWrite {
		c.Header("Cache-Control", "no-store")
		response.Success(c, current)
		return
	}

	factor := "downgrade_no_verify"
	if desired {
		var verifyErr error
		factor, verifyErr = h.verifyStrictPersonalKeyIdentity(c, subject.UserID, req.Verification)
		if verifyErr != nil {
			response.ErrorFrom(c, verifyErr)
			return
		}
	}

	updated, err := svc.UpdatePermissions(c.Request.Context(), subject.UserID, desired)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}

	middleware2.SetAuditAction(c, service.AuditActionUserPersonalAPIKeyUpdate)
	prefix := ""
	if updated != nil {
		prefix = updated.KeyPrefix
	}
	middleware2.SetAuditExtra(c, map[string]any{
		"personal_api_key_prefix":              prefix,
		"personal_api_key_allow_api_key_write": desired,
		"previous_allow_api_key_write":         current.AllowAPIKeyWrite,
		"verification_factor":                  factor,
	})

	c.Header("Cache-Control", "no-store")
	response.Success(c, updated)
}

// DeletePersonalAPIKey 立即吊销并删除当前用户的个人接口密钥。
// DELETE /api/v1/user/personal-api-key
func (h *APIKeyHandler) DeletePersonalAPIKey(c *gin.Context) {
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	svc := h.requirePersonalAPIKeyService(c)
	if svc == nil {
		return
	}
	deleted, err := svc.Delete(c.Request.Context(), subject.UserID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	middleware2.SetAuditAction(c, service.AuditActionUserPersonalAPIKeyDelete)
	response.Success(c, gin.H{
		"deleted": deleted,
		"message": "Personal API key deleted successfully",
	})
}
