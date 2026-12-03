package handler

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

const (
	keyAccountSchemaVersion = 1
	keyAccountUnit          = "USD"
	keyAccountQueryBudget   = 4 * time.Second
)

type keyAccountBalance struct {
	Wallet float64 `json:"wallet"`
	Frozen float64 `json:"frozen"`
	Unit   string  `json:"unit"`
}

type keyAccountSubscription struct {
	GroupID   int64     `json:"group_id"`
	GroupName string    `json:"group_name"`
	ExpiresAt time.Time `json:"expires_at"`
	Remaining *float64  `json:"remaining,omitempty"`
	Unlimited bool      `json:"unlimited"`
}

type keyAccountUsageBlock struct {
	Label string `json:"label"`
	Start string `json:"start"`
	End   string `json:"end"`
	service.KeyAccountDayUsage
}

type keyAccountResponse struct {
	Team          *teamKeyView              `json:"team,omitempty"`
	Object        string                    `json:"object"`
	SchemaVersion int                       `json:"schema_version"`
	Timezone      string                    `json:"timezone"`
	Balance       *keyAccountBalance        `json:"balance,omitempty"`
	Subscriptions *[]keyAccountSubscription `json:"subscriptions,omitempty"`
	Today         *keyAccountUsageBlock     `json:"today,omitempty"`
	Partial       []string                  `json:"partial,omitempty"`
	ObservedAt    time.Time                 `json:"observed_at"`
}

// KeyAccount returns sanitized wallet balance, active subscriptions remaining quota,
// and today's aggregate usage for the owner of the authenticated API key.
// GET /v1/sub2api/account[?timezone=Area/City]
func (h *GatewayHandler) KeyAccount(c *gin.Context) {
	apiKey, ok := middleware2.GetAPIKeyFromContext(c)
	if !ok || apiKey == nil {
		h.errorResponse(c, http.StatusUnauthorized, "authentication_error", "Invalid API key")
		return
	}
	if h.cfg != nil && h.cfg.RunMode == config.RunModeSimple {
		h.errorResponse(c, http.StatusNotFound, "not_found_error", "Account information is not supported in simple mode")
		return
	}
	if apiKey.IsExpired() {
		h.errorResponse(c, http.StatusUnauthorized, "authentication_error", "API key has expired")
		return
	}
	if apiKey.Status == service.StatusAPIKeyQuotaExhausted || apiKey.IsQuotaExhausted() {
		h.errorResponse(c, http.StatusTooManyRequests, "rate_limit_error", "API key quota exhausted")
		return
	}
	if h.apiKeyService == nil || h.usageService == nil {
		h.errorResponse(c, http.StatusInternalServerError, "api_error", "Account information is unavailable")
		return
	}

	loc, now := resolveKeyAccountFrame(c.Query("timezone"))
	ctx, cancel := context.WithTimeout(c.Request.Context(), keyAccountQueryBudget)
	defer cancel()

	resp := keyAccountResponse{
		Object:        "sub2api.account",
		SchemaVersion: keyAccountSchemaVersion,
		Timezone:      loc.String(),
		ObservedAt:    now.UTC(),
	}
	if apiKey.TeamID != nil {
		resp.Team = teamKeyMetadata(apiKey)
		if wallet, err := h.apiKeyService.GetTeamWallet(ctx, *apiKey.TeamID); err == nil && wallet != nil {
			resp.Balance = &keyAccountBalance{Wallet: wallet.Balance, Frozen: wallet.Frozen, Unit: keyAccountUnit}
		} else {
			resp.Partial = append(resp.Partial, "balance")
		}
		if summary, err := h.apiKeyService.GetTeamDayUsageSummary(ctx, *apiKey.TeamID, now); err == nil && summary != nil {
			resp.Today = &keyAccountUsageBlock{Label: "today", Start: summary.Date, End: summary.Date,
				KeyAccountDayUsage: service.KeyAccountDayUsage{
					Requests: summary.Requests, InputTokens: summary.InputTokens, OutputTokens: summary.OutputTokens,
					CacheReadTokens: summary.CacheReadTokens, CacheWriteTokens: summary.CacheWriteTokens,
					TotalTokens: summary.TotalTokens, Cost: summary.Cost, ActualCost: summary.ActualCost,
				},
			}
		} else {
			resp.Partial = append(resp.Partial, "today")
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, resp)
		return
	}
	partial := make([]string, 0, 3)

	if wallet, err := h.apiKeyService.GetAccountWallet(ctx, apiKey.UserID); err == nil && wallet != nil {
		resp.Balance = &keyAccountBalance{
			Wallet: wallet.Balance,
			Frozen: wallet.Frozen,
			Unit:   keyAccountUnit,
		}
	} else {
		partial = append(partial, "balance")
	}

	if subs, err := h.apiKeyService.ListActiveSubscriptions(ctx, apiKey.UserID); err == nil {
		list := h.keyAccountSubscriptions(subs, now)
		resp.Subscriptions = &list
	} else {
		partial = append(partial, "subscriptions")
	}

	localNow := now.In(loc)
	dayStart := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, loc)
	dayEnd := dayStart.AddDate(0, 0, 1)
	if summary, err := h.usageService.GetUserDayUsageSummary(ctx, apiKey.UserID, now, dayStart, dayEnd); err == nil && summary != nil {
		resp.Today = &keyAccountUsageBlock{
			Label:              "today",
			Start:              dayStart.Format("2006-01-02"),
			End:                dayEnd.AddDate(0, 0, -1).Format("2006-01-02"),
			KeyAccountDayUsage: *summary,
		}
	} else {
		partial = append(partial, "today")
	}

	if len(partial) > 0 {
		resp.Partial = partial
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, resp)
}

func resolveKeyAccountFrame(rawTZ string) (*time.Location, time.Time) {
	now := timezone.Now()
	loc := timezone.Location()
	if tz := strings.TrimSpace(rawTZ); tz != "" {
		if parsed, err := time.LoadLocation(tz); err == nil && parsed != nil {
			loc = parsed
		}
	}
	if loc == nil {
		loc = time.UTC
	}
	return loc, now
}

func (h *GatewayHandler) keyAccountSubscriptions(subs []service.UserSubscription, now time.Time) []keyAccountSubscription {
	out := make([]keyAccountSubscription, 0, len(subs))
	for i := range subs {
		sub := subs[i]
		if sub.Group == nil || !sub.IsActive() {
			continue
		}
		if sub.NeedsDailyResetAt(now) {
			sub.DailyUsageUSD = 0
		}
		if reset := sub.WeeklyResetTime(); reset != nil && !now.Before(*reset) {
			sub.WeeklyUsageUSD = 0
		}
		if reset := sub.MonthlyResetTime(); reset != nil && !now.Before(*reset) {
			sub.MonthlyUsageUSD = 0
		}
		item := keyAccountSubscription{
			GroupID:   sub.GroupID,
			GroupName: sub.Group.Name,
			ExpiresAt: sub.ExpiresAt.UTC(),
		}
		if remaining := h.calculateSubscriptionRemaining(sub.Group, &sub); remaining < 0 {
			item.Unlimited = true
		} else {
			item.Remaining = &remaining
		}
		out = append(out, item)
	}
	return out
}
