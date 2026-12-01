package handler

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ip"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// CharityHandler 处理公益站的公开查询、GitHub 登录和个人 Key。
type CharityHandler struct {
	charityService charityWebService
	cfg            *config.Config
	settingSvc     *service.SettingService
}

type charityWebService interface {
	IsCharityHost(ctx context.Context, rawHost string) bool
	GetPublicOverview(ctx context.Context, clientIP string, accountID *int64) (*service.CharityPublicOverview, error)
	LookupPublicKeyStatus(ctx context.Context, rawKey string) (*service.CharityKeyLookupResult, error)
	SaveOAuthState(ctx context.Context, token string, payload service.CharityOAuthStatePayload) error
	ConsumeOAuthState(ctx context.Context, token string) (*service.CharityOAuthStatePayload, error)
	IssueOAuthTicket(ctx context.Context, payload service.CharityOAuthTicketPayload) (string, error)
	ConsumeOAuthTicket(ctx context.Context, token string) (*service.CharityOAuthTicketPayload, error)
	UpsertGitHubAccount(ctx context.Context, profile service.CharityGitHubProfile, clientIP string) (*service.CharityAccount, error)
	CreateSession(ctx context.Context, accountID int64) (string, error)
	ResolveSessionAccount(ctx context.Context, token string) (*service.CharityAccount, error)
	LogoutSession(ctx context.Context, token string) error
	ClaimUserGroupKey(ctx context.Context, accountID, groupID int64) (*service.CharityAccountKey, error)
	ResetUserGroupKey(ctx context.Context, accountID, groupID int64) (*service.CharityAccountKey, error)
}

func NewCharityHandler(charityService *service.CharityService, cfg *config.Config) *CharityHandler {
	h := &CharityHandler{cfg: cfg}
	if charityService != nil {
		h.charityService = charityService
	}
	return h
}

// RequireCharityHost runs before the route's IP rate limiter.
func (h *CharityHandler) RequireCharityHost(c *gin.Context) {
	charityPrivateResponse(c)
	// The server-level CORS policy may allow sibling sites to send cookies.
	c.Writer.Header().Del("Access-Control-Allow-Origin")
	c.Writer.Header().Del("Access-Control-Allow-Credentials")
	if h.requestOrigin(c) == "" {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	c.Next()
}

func (h *CharityHandler) requestOrigin(c *gin.Context) string {
	if !middleware.IsCharityHostRequest(c) || h == nil || h.charityService == nil {
		return ""
	}
	origin := charityHTTPSOrigin(c.Request.Host)
	if !h.isAllowedOrigin(c.Request.Context(), origin) {
		return ""
	}
	return origin
}

func (h *CharityHandler) clientIP(c *gin.Context) string {
	return ip.GetSecurityClientIP(c, h.cfg != nil && h.cfg.TrustForwardedIPForAPIKeyACL())
}

// RequireSameOrigin protects cookie-authenticated mutations even on sibling domains.
func (h *CharityHandler) RequireSameOrigin(c *gin.Context) {
	origins := c.Request.Header.Values("Origin")
	if len(origins) != 1 || origins[0] != charityHTTPSOrigin(c.Request.Host) || origins[0] == "" {
		c.Abort()
		response.ErrorWithDetails(c, http.StatusForbidden, "请求必须来自当前公益站", "CHARITY_ORIGIN_MISMATCH", nil)
		return
	}
	c.Next()
}

func (h *CharityHandler) resolveAccount(c *gin.Context) (*service.CharityAccount, error) {
	token, _ := c.Cookie(charitySessionCookie)
	if token == "" {
		return nil, nil
	}
	return h.charityService.ResolveSessionAccount(c.Request.Context(), token)
}

func writeCharityError(c *gin.Context, err error) {
	code, status := infraerrors.ToHTTP(err)
	// Service error causes and metadata may contain credentials.
	response.ErrorWithDetails(c, code, status.Message, status.Reason, nil)
}

// GetOverview GET /api/v1/charity/overview
func (h *CharityHandler) GetOverview(c *gin.Context) {
	c.Writer.Header().Add("Vary", "Cookie")
	account, err := h.resolveAccount(c)
	if err != nil {
		writeCharityError(c, err)
		return
	}
	var accountID *int64
	if account != nil {
		accountID = &account.ID
	}
	overview, err := h.charityService.GetPublicOverview(c.Request.Context(), h.clientIP(c), accountID)
	if err != nil {
		writeCharityError(c, err)
		return
	}
	response.Success(c, overview)
}

type charityKeyLookupRequest struct {
	APIKey string `json:"api_key" binding:"required"`
}

// LookupKeyStatus POST /api/v1/charity/key-status
func (h *CharityHandler) LookupKeyStatus(c *gin.Context) {
	var req charityKeyLookupRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请输入有效的 API Key")
		return
	}
	result, err := h.charityService.LookupPublicKeyStatus(c.Request.Context(), req.APIKey)
	if err != nil {
		writeCharityError(c, err)
		return
	}
	response.Success(c, result)
}

func (h *CharityHandler) Logout(c *gin.Context) {
	if token, _ := c.Cookie(charitySessionCookie); token != "" {
		if err := h.charityService.LogoutSession(c.Request.Context(), token); err != nil {
			writeCharityError(c, err)
			return
		}
	}
	setCharityCookie(c, charitySessionCookie, "", -1)
	setCharityCookie(c, charityNonceCookie, "", -1)
	c.Status(http.StatusNoContent)
}

func (h *CharityHandler) ClaimGroupKey(c *gin.Context) {
	var req struct {
		GroupID int64 `json:"group_id" binding:"gt=0"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "无效的公益分组 ID")
		return
	}
	h.issueGroupKey(c, req.GroupID, h.charityService.ClaimUserGroupKey)
}

func (h *CharityHandler) ResetGroupKey(c *gin.Context) {
	groupID, err := strconv.ParseInt(c.Param("group_id"), 10, 64)
	if err != nil || groupID <= 0 {
		response.BadRequest(c, "无效的公益分组 ID")
		return
	}
	h.issueGroupKey(c, groupID, h.charityService.ResetUserGroupKey)
}

func (h *CharityHandler) issueGroupKey(c *gin.Context, groupID int64, issue func(context.Context, int64, int64) (*service.CharityAccountKey, error)) {
	account, err := h.resolveAccount(c)
	if err != nil {
		writeCharityError(c, err)
		return
	}
	if account == nil {
		writeCharityError(c, service.ErrCharityAuthRequired)
		return
	}
	key, err := issue(c.Request.Context(), account.ID, groupID)
	if err != nil {
		writeCharityError(c, err)
		return
	}
	response.Success(c, struct {
		APIKey    string    `json:"api_key"`
		CreatedAt time.Time `json:"created_at"`
	}{APIKey: key.APIKey, CreatedAt: key.CreatedAt})
}
