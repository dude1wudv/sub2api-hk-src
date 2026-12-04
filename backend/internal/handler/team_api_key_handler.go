package handler

import (
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/handler/dto"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// TeamAPIKeyHandler handles team-scoped API key endpoints (/api/v1/teams/:id/api-keys*).
type TeamAPIKeyHandler struct {
	apiKeyService *service.TeamAPIKeyService
	teamHandler   *TeamHandler
}

func NewTeamAPIKeyHandler(apiKeyService *service.TeamAPIKeyService, teamHandler *TeamHandler) *TeamAPIKeyHandler {
	return &TeamAPIKeyHandler{apiKeyService: apiKeyService, teamHandler: teamHandler}
}

type teamAPIKeyCreateRequest struct {
	CreateAPIKeyRequest
	GroupIDs          []int64                    `json:"group_ids"`
	Verification      *apiKeyVerificationRequest `json:"verification"`
	DownstreamEnabled *bool                      `json:"downstream_enabled"`
}

type teamAPIKeyUpdateRequest struct {
	UpdateAPIKeyRequest
	GroupIDs          *[]int64                   `json:"group_ids"`
	RegenerateKey     bool                       `json:"regenerate_key"`
	Verification      *apiKeyVerificationRequest `json:"verification"`
	DownstreamEnabled *bool                      `json:"downstream_enabled"`
}

type teamAPIKeyResponse struct {
	*dto.APIKey
	TeamID    *int64 `json:"team_id"`
	KeyPrefix string `json:"key_prefix"`
	Secret    string `json:"secret,omitempty"`
}

func teamAPIKeyDTO(key *service.APIKey, includeSecret bool, acceptLanguage string) teamAPIKeyResponse {
	out := teamAPIKeyResponse{APIKey: dto.APIKeyFromService(key).Localized(acceptLanguage), TeamID: key.TeamID}
	out.Key = ""
	out.User = nil
	if len(key.Key) >= 16 {
		out.KeyPrefix = key.Key[:6] + "..."
	} else if prefix := key.DisplayPrefix(); prefix != "" {
		if len(prefix) > 6 {
			out.KeyPrefix = prefix[:6] + "..."
		} else {
			out.KeyPrefix = prefix + "..."
		}
	}
	if includeSecret {
		out.Secret = key.Key
	}
	return out
}

func (h *TeamAPIKeyHandler) requireInteractiveUser(c *gin.Context) (int64, bool) {
	if c == nil || c.Request == nil {
		return 0, false
	}
	authMethod := strings.TrimSpace(c.GetString("auth_method"))
	if authMethod == service.AuditAuthMethodUserAPIKey || (authMethod != "" && authMethod != service.AuditAuthMethodJWT) {
		response.ErrorFrom(c, infraerrors.Forbidden(
			"PERSONAL_API_KEY_FORBIDDEN",
			"Personal API key cannot access team endpoints",
		))
		return 0, false
	}
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "User not authenticated")
		return 0, false
	}
	if h == nil || h.apiKeyService == nil {
		response.ErrorFrom(c, service.ErrServiceUnavailable)
		return 0, false
	}
	return subject.UserID, true
}

// List handles listing API keys belonging to a team.
// GET /api/v1/teams/:id/api-keys
func (h *TeamAPIKeyHandler) List(c *gin.Context) {
	userID, ok := h.requireInteractiveUser(c)
	if !ok {
		return
	}
	teamID, ok := parseTeamPathID(c, "id")
	if !ok {
		return
	}

	page, pageSize := response.ParsePagination(c)
	params := pagination.PaginationParams{
		Page:      page,
		PageSize:  pageSize,
		SortBy:    c.DefaultQuery("sort_by", "created_at"),
		SortOrder: c.DefaultQuery("sort_order", "desc"),
	}

	var filters service.APIKeyListFilters
	if search := strings.TrimSpace(c.Query("search")); search != "" {
		if len(search) > 100 {
			search = search[:100]
		}
		filters.Search = search
	}
	filters.Status = c.Query("status")
	if groupIDStr := c.Query("group_id"); groupIDStr != "" {
		gid, err := strconv.ParseInt(groupIDStr, 10, 64)
		if err == nil {
			filters.GroupID = &gid
		}
	}

	keys, result, err := h.apiKeyService.ListTeamAPIKeys(c.Request.Context(), teamID, userID, params, filters)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	out := make([]teamAPIKeyResponse, 0, len(keys))
	for i := range keys {
		out = append(out, teamAPIKeyDTO(&keys[i], false, c.GetHeader("Accept-Language")))
	}
	response.Paginated(c, out, result.Total, page, pageSize)
}

// Create handles creating a new team API key.
// POST /api/v1/teams/:id/api-keys
func (h *TeamAPIKeyHandler) Create(c *gin.Context) {
	userID, ok := h.requireInteractiveUser(c)
	if !ok {
		return
	}
	teamID, ok := parseTeamPathID(c, "id")
	if !ok {
		return
	}

	var req teamAPIKeyCreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	if err := validateAPIKeyCreateRequest(req.CreateAPIKeyRequest); err != nil {
		response.BadRequest(c, "Invalid request: numeric limits must be finite and non-negative, and expires_in_days must be greater than zero")
		return
	}

	svcReq := service.CreateAPIKeyRequest{
		Name:             req.Name,
		GroupID:          req.GroupID,
		CustomKey:        req.CustomKey,
		IPWhitelist:      req.IPWhitelist,
		IPBlacklist:      req.IPBlacklist,
		ExpiresInDays:    req.ExpiresInDays,
		ConcurrencyLimit: req.ConcurrencyLimit,
	}
	svcReq.RoutingGroupIDs = req.RoutingGroupIDs
	if req.AnthropicCacheTTLMode != nil {
		svcReq.AnthropicCacheTTLMode = *req.AnthropicCacheTTLMode
	}
	if len(req.GroupIDs) != 0 {
		if len(req.RoutingGroupIDs) != 0 {
			response.ErrorFrom(c, service.ErrTeamAPIKeyRoutingNotSupported)
			return
		}
		svcReq.RoutingGroupIDs = req.GroupIDs
	}
	if req.DownstreamEnabled != nil {
		response.ErrorFrom(c, service.ErrTeamDownstreamNotSupported)
		return
	}
	if req.Quota != nil {
		svcReq.Quota = *req.Quota
	}
	if req.RateLimit5h != nil {
		svcReq.RateLimit5h = *req.RateLimit5h
	}
	if req.RateLimit1d != nil {
		svcReq.RateLimit1d = *req.RateLimit1d
	}
	if req.RateLimit7d != nil {
		svcReq.RateLimit7d = *req.RateLimit7d
	}

	c.Header("Cache-Control", "no-store")
	if !h.teamHandler.requireSensitiveVerification(c, userID, req.Verification, "") {
		return
	}

	key, err := h.apiKeyService.CreateTeamAPIKey(c.Request.Context(), teamID, userID, svcReq)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, teamAPIKeyDTO(key, true, c.GetHeader("Accept-Language")))
}

// Update handles updating or rotating a team API key.
// PUT /api/v1/teams/:id/api-keys/:key_id
func (h *TeamAPIKeyHandler) Update(c *gin.Context) {
	userID, ok := h.requireInteractiveUser(c)
	if !ok {
		return
	}
	teamID, ok := parseTeamPathID(c, "id")
	if !ok {
		return
	}
	keyID, ok := parseTeamPathID(c, "key_id")
	if !ok {
		return
	}

	var req teamAPIKeyUpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	if err := validateAPIKeyUpdateRequest(req.UpdateAPIKeyRequest); err != nil {
		response.BadRequest(c, "Invalid request: numeric limits must be finite and non-negative")
		return
	}

	_, _, targetKey, authErr := h.apiKeyService.AuthorizeTeamAPIKeyEdit(c.Request.Context(), teamID, keyID, userID)
	if authErr != nil {
		response.ErrorFrom(c, authErr)
		return
	}
	if req.RegenerateKey && targetKey.UserID != userID {
		response.ErrorFrom(c, service.ErrTeamForbidden)
		return
	}

	svcReq := service.UpdateAPIKeyRequest{
		IPWhitelist:         req.IPWhitelist,
		IPBlacklist:         req.IPBlacklist,
		Quota:               req.Quota,
		ResetQuota:          req.ResetQuota,
		RateLimit5h:         req.RateLimit5h,
		RateLimit1d:         req.RateLimit1d,
		RateLimit7d:         req.RateLimit7d,
		ResetRateLimitUsage: req.ResetRateLimitUsage,
		ConcurrencyLimit:    req.ConcurrencyLimit,
		GroupID:             req.GroupID,
	}
	svcReq.RoutingGroupIDs = req.RoutingGroupIDs
	svcReq.AnthropicCacheTTLMode = req.AnthropicCacheTTLMode
	if req.GroupIDs != nil {
		if req.RoutingGroupIDs != nil {
			response.ErrorFrom(c, service.ErrTeamAPIKeyRoutingNotSupported)
			return
		}
		svcReq.RoutingGroupIDs = req.GroupIDs
	}
	if req.DownstreamEnabled != nil {
		response.ErrorFrom(c, service.ErrTeamDownstreamNotSupported)
		return
	}
	if req.Name != "" {
		svcReq.Name = &req.Name
	}
	if req.Status != "" {
		svcReq.Status = &req.Status
	}
	if req.ExpiresAt != nil {
		if *req.ExpiresAt == "" {
			svcReq.ExpiresAt = nil
			svcReq.ClearExpiration = true
		} else {
			t, err := time.Parse(time.RFC3339, *req.ExpiresAt)
			if err != nil {
				response.BadRequest(c, "Invalid expires_at format: "+err.Error())
				return
			}
			svcReq.ExpiresAt = &t
		}
	}

	if req.RegenerateKey {
		c.Header("Cache-Control", "no-store")
		if !h.teamHandler.requireSensitiveVerification(c, userID, req.Verification, "") {
			return
		}
	}

	key, err := h.apiKeyService.UpdateTeamAPIKey(c.Request.Context(), teamID, keyID, userID, svcReq, req.RegenerateKey)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, teamAPIKeyDTO(key, req.RegenerateKey, c.GetHeader("Accept-Language")))
}

// Delete handles deleting a team API key.
// DELETE /api/v1/teams/:id/api-keys/:key_id
func (h *TeamAPIKeyHandler) Delete(c *gin.Context) {
	userID, ok := h.requireInteractiveUser(c)
	if !ok {
		return
	}
	teamID, ok := parseTeamPathID(c, "id")
	if !ok {
		return
	}
	keyID, ok := parseTeamPathID(c, "key_id")
	if !ok {
		return
	}

	if err := h.apiKeyService.DeleteTeamAPIKey(c.Request.Context(), teamID, keyID, userID); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"message": "API key deleted successfully"})
}
