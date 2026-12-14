package handler

import (
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

const keyBillingInfoSchemaVersion = 1

type keyBillingInfoResponse struct {
	*service.BillingGroupInfo
	Object                  string         `json:"object"`
	SchemaVersion           int            `json:"schema_version"`
	BillingScope            string         `json:"billing_scope"`
	GroupRateMultiplier     float64        `json:"group_rate_multiplier"`
	UserRateMultiplier      *float64       `json:"user_rate_multiplier,omitempty"`
	ResolvedRateMultiplier  float64        `json:"resolved_rate_multiplier"`
	PeakRateEnabled         bool           `json:"peak_rate_enabled"`
	PeakStart               *string        `json:"peak_start,omitempty"`
	PeakEnd                 *string        `json:"peak_end,omitempty"`
	PeakRateMultiplier      *float64       `json:"peak_rate_multiplier,omitempty"`
	AppliedPeakMultiplier   *float64       `json:"applied_peak_multiplier,omitempty"`
	EffectiveRateMultiplier float64        `json:"effective_rate_multiplier"`
	Timezone                *string        `json:"timezone,omitempty"`
	ObservedAt              time.Time      `json:"observed_at"`
	Groups                  []keyInfoGroup `json:"groups,omitempty"`
}

// KeyBillingInfo returns the token billing multiplier effective for the authenticated API key.
// GET /v1/sub2api/billing (include=group also returns the group's display name and description).
func (h *GatewayHandler) KeyBillingInfo(c *gin.Context) {
	apiKey, ok := middleware2.GetAPIKeyFromContext(c)
	if !ok || apiKey == nil {
		h.errorResponse(c, http.StatusUnauthorized, "authentication_error", "Invalid API key")
		return
	}
	if apiKey.BlocksDirectUsageLookup() {
		h.errorResponse(c, http.StatusForbidden, "permission_error", "Direct API key usage lookup is disabled for this key. Please sign in via the dedicated downstream portal link.")
		return
	}
	if apiKey.Status == service.StatusAPIKeyExpired || apiKey.IsExpired() {
		h.errorResponse(c, http.StatusForbidden, "permission_error", "API key has expired")
		return
	}
	if h.cfg != nil && h.cfg.RunMode == config.RunModeSimple {
		h.errorResponse(c, http.StatusNotFound, "not_found_error", "Billing information is not supported in simple mode")
		return
	}
	if apiKey.GroupID == nil {
		h.errorResponse(c, http.StatusForbidden, "permission_error", "API key is not assigned to a group")
		return
	}
	if apiKey.Group == nil {
		h.errorResponse(c, http.StatusInternalServerError, "api_error", "Billing information is unavailable")
		return
	}

	now := timezone.Now()
	var info keyBillingInfoResponse
	if len(apiKey.RoutingGroupIDs) > 1 {
		if apiKey.TeamID != nil {
			h.errorResponse(c, http.StatusForbidden, "permission_error", "Routing group billing is unavailable")
			return
		}
		if h.apiKeyService == nil {
			h.errorResponse(c, http.StatusServiceUnavailable, "api_error", "Routing group billing is unavailable")
			return
		}
		groups, err := h.apiKeyService.RoutingBillingGroups(c.Request.Context(), apiKey)
		if err != nil || len(groups) == 0 || groups[0].ID != *apiKey.GroupID {
			h.errorResponse(c, http.StatusServiceUnavailable, "api_error", "Routing group billing is unavailable")
			return
		}
		rates, err := h.apiKeyService.GetUserGroupRates(c.Request.Context(), apiKey.UserID)
		if err != nil {
			h.errorResponse(c, http.StatusServiceUnavailable, "api_error", "Routing group rates are unavailable")
			return
		}
		info = routingBillingInfo(groups, rates, now)
	} else {
		resolvedRate, ok := h.resolveKeyBillingRate(c, apiKey)
		if !ok {
			h.errorResponse(c, http.StatusInternalServerError, "api_error", "Billing information is unavailable")
			return
		}
		info = buildKeyBillingInfo(apiKey, resolvedRate, now)
	}
	if h.apiKeyService != nil && keyBillingIncludes(c, "group") {
		group, err := h.apiKeyService.GetBillingGroupInfo(c.Request.Context(), *apiKey.GroupID, c.GetHeader("Accept-Language"))
		if err != nil {
			slog.WarnContext(c.Request.Context(), "billing group display text unavailable", "group_id", *apiKey.GroupID, "error", err)
		} else {
			info.BillingGroupInfo = group
		}
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, info)
}

func routingBillingInfo(groups []*service.Group, rates map[int64]float64, now time.Time) keyBillingInfoResponse {
	var info keyBillingInfoResponse
	for i, g := range groups {
		rate, ok := rates[g.ID]
		if !ok {
			rate = g.RateMultiplier
		}
		billing := buildKeyBillingInfo(&service.APIKey{Group: g}, rate, now)
		if i == 0 {
			info = billing
		}
		info.Groups = append(info.Groups, keyInfoGroup{
			ID: g.ID, Name: g.Name, Description: g.Description, Platform: g.Platform, Status: g.Status,
			BoundToKey: true, Primary: i == 0, SubscriptionType: g.SubscriptionType,
			RateMultiplier: g.RateMultiplier, UserRateMultiplier: billing.UserRateMultiplier,
			ResolvedRateMultiplier: rate, EffectiveRateMultiplier: billing.EffectiveRateMultiplier,
			PeakRateEnabled: billing.PeakRateEnabled, PeakStart: billing.PeakStart,
			PeakEnd: billing.PeakEnd, PeakRateMultiplier: billing.PeakRateMultiplier,
		})
	}
	return info
}

// keyBillingIncludes reports whether the caller asked for an optional response section.
// include is a comma-separated list and may be repeated, so a client can request several
// sections in one call (include=group,other or include=group&include=other); unknown sections
// are ignored. An exact-match comparison would stop returning the group as soon as a second
// section exists.
func keyBillingIncludes(c *gin.Context, section string) bool {
	for _, value := range c.QueryArray("include") {
		for _, item := range strings.Split(value, ",") {
			if strings.TrimSpace(item) == section {
				return true
			}
		}
	}
	return false
}

func (h *GatewayHandler) resolveKeyBillingRate(c *gin.Context, apiKey *service.APIKey) (float64, bool) {
	groupRate := apiKey.Group.RateMultiplier
	if apiKey.TeamID != nil {
		return groupRate, true
	}
	switch apiKey.Group.Platform {
	case service.PlatformOpenAI, service.PlatformGrok:
		if h.openAIGatewayService == nil {
			return 0, false
		}
		return h.openAIGatewayService.ResolveUserGroupRateMultiplier(c.Request.Context(), apiKey.UserID, *apiKey.GroupID, groupRate), true
	default:
		if h.gatewayService == nil {
			return 0, false
		}
		return h.gatewayService.ResolveUserGroupRateMultiplier(c.Request.Context(), apiKey.UserID, *apiKey.GroupID, groupRate), true
	}
}

func buildKeyBillingInfo(apiKey *service.APIKey, resolvedRate float64, now time.Time) keyBillingInfoResponse {
	groupRate := apiKey.Group.RateMultiplier
	var userRate *float64
	if resolvedRate != groupRate {
		userRate = &resolvedRate
	}
	appliedPeak := apiKey.Group.PeakMultiplierAt(now)

	response := keyBillingInfoResponse{
		Object:                  "sub2api.key_billing",
		SchemaVersion:           keyBillingInfoSchemaVersion,
		BillingScope:            "token",
		GroupRateMultiplier:     groupRate,
		UserRateMultiplier:      userRate,
		ResolvedRateMultiplier:  resolvedRate,
		PeakRateEnabled:         apiKey.Group.PeakRateEnabled,
		EffectiveRateMultiplier: resolvedRate * appliedPeak,
		ObservedAt:              now.UTC(),
	}
	if apiKey.Group.PeakRateEnabled {
		response.PeakStart = &apiKey.Group.PeakStart
		response.PeakEnd = &apiKey.Group.PeakEnd
		response.PeakRateMultiplier = &apiKey.Group.PeakRateMultiplier
		response.AppliedPeakMultiplier = &appliedPeak
		tz := timezone.Location().String()
		response.Timezone = &tz
	}
	return response
}
