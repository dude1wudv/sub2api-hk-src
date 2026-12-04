package handler

import (
	"context"
	"errors"
	"strings"

	middleware "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// Adapted from kiss-kedaya/sub2api AlongKeyRoutes + #633 5-factor scoring and
// 1h session group stickiness. Keep the local API/storage contract, and choose
// again from quality+price+priority ordered eligible groups on each retryable,
// uncommitted attempt.
type smartRouteGateway interface {
	inflightReservationEstimator
	ResolveChannelMappingAndRestrict(context.Context, *int64, string) (service.ChannelMappingResult, bool)
	RebindSmartRoutingProfitContext(context.Context, *service.APIKey) context.Context
	SmartRoutingModels(context.Context, *service.APIKey) ([]string, error)
	PlanSmartRoutingCandidates(context.Context, *service.APIKey, []*service.APIKey, string, string) ([]*service.APIKey, func(groupID int64))
}

func extractSmartRouteSessionHash(c *gin.Context, body []byte) string {
	if c != nil && c.Request != nil {
		if hash := service.RouteSessionHashFromContext(c.Request.Context()); hash != "" {
			return hash
		}
		for _, hdr := range []string{"session_id", "x-session-id", "anthropic-session-id", "x-claude-code-session-id"} {
			if v := strings.TrimSpace(c.GetHeader(hdr)); v != "" {
				return v
			}
		}
	}
	if len(body) > 0 {
		for _, path := range []string{"prompt_cache_key", "metadata.user_id", "user"} {
			if v := strings.TrimSpace(gjson.GetBytes(body, path).String()); v != "" {
				return v
			}
		}
	}
	return ""
}

type smartRouteBinding struct {
	Key          **service.APIKey
	Subscription **service.UserSubscription
	Mapping      *service.ChannelMappingResult
	InflightDone *func()
	Model        string
	FixedModel   string
	Body         []byte
	Accept       func(*service.APIKey) bool
	ResolveModel func(*service.APIKey, service.ChannelMappingResult) string
}

type smartRouteSelect func(context.Context, *service.APIKey, string) (*service.AccountSelectionResult, service.OpenAIAccountScheduleDecision, error)

func selectAcrossSmartRoutes(c *gin.Context, keys *service.APIKeyService, billing *service.BillingCacheService, gateway smartRouteGateway, binding smartRouteBinding, selectAccount smartRouteSelect) (*service.AccountSelectionResult, service.OpenAIAccountScheduleDecision, error) {
	current := *binding.Key
	if len(current.RoutingGroupIDs) == 0 || keys == nil {
		model := binding.Model
		if binding.Mapping != nil && binding.Mapping.Mapped {
			model = binding.Mapping.MappedModel
		}
		if binding.FixedModel != "" {
			model = binding.FixedModel
		}
		return selectAccount(c.Request.Context(), current, model)
	}
	candidates, err := keys.SmartRoutingKeys(c.Request.Context(), current)
	if err != nil {
		return nil, service.OpenAIAccountScheduleDecision{}, err
	}
	sessionHash := extractSmartRouteSessionHash(c, binding.Body)
	rememberGroup := func(int64) {}
	if gateway != nil {
		candidates, rememberGroup = gateway.PlanSmartRoutingCandidates(c.Request.Context(), current, candidates, binding.Model, sessionHash)
	}
	// Billing eligibility increments RPM. Charge admission once per group, not
	// once per account retry; the handler already checked the original group.
	const checkedKey = "smart_route_checked_billing_groups"
	value, _ := c.Get(checkedKey)
	checked, _ := value.(map[int64]bool)
	if checked == nil {
		checked = map[int64]bool{}
		if current.GroupID != nil {
			checked[*current.GroupID] = true
		}
		c.Set(checkedKey, checked)
	}
	var lastErr error
	for _, candidate := range candidates {
		if err := c.Request.Context().Err(); err != nil {
			return nil, service.OpenAIAccountScheduleDecision{}, err
		}
		if binding.Accept != nil && !binding.Accept(candidate) {
			continue
		}
		if !candidate.Group.ModelAllowlist.Allows(binding.Model) {
			continue
		}
		ctx := gateway.RebindSmartRoutingProfitContext(c.Request.Context(), candidate)
		mapping, restricted := gateway.ResolveChannelMappingAndRestrict(ctx, candidate.GroupID, binding.Model)
		if restricted {
			continue
		}
		model := binding.Model
		if mapping.Mapped {
			model = mapping.MappedModel
		}
		if binding.ResolveModel != nil {
			model = binding.ResolveModel(candidate, mapping)
		}
		models, catalogErr := gateway.SmartRoutingModels(ctx, candidate)
		if catalogErr != nil {
			return nil, service.OpenAIAccountScheduleDecision{}, catalogErr
		}
		claimed := false
		for _, id := range models {
			if strings.EqualFold(id, model) {
				claimed = true
				break
			}
		}
		if !claimed {
			continue
		}
		subscription, subErr := keys.ResolveSmartRoutingSubscription(ctx, candidate)
		if subErr != nil {
			lastErr = subErr
			continue
		}
		selection, decision, selectErr := selectAccount(ctx, candidate, model)
		if selectErr != nil {
			lastErr = selectErr
			if errors.Is(selectErr, service.ErrNoAvailableAccounts) || errors.Is(selectErr, service.ErrNoAvailableCompactAccounts) {
				continue
			}
			return nil, decision, selectErr
		}
		if selection == nil || selection.Account == nil {
			continue
		}
		release := func() {
			if selection.ReleaseFunc != nil {
				selection.ReleaseFunc()
			}
		}
		if !checked[*candidate.GroupID] && billing != nil {
			if err := billing.CheckBillingEligibility(ctx, candidate.User, candidate, candidate.Group, subscription, service.QuotaPlatform(ctx, candidate)); err != nil {
				release()
				lastErr = err
				continue
			}
			checked[*candidate.GroupID] = true
		}
		changed := current.GroupID == nil || *current.GroupID != *candidate.GroupID
		if changed {
			// No forward has started for this selection; release the previous
			// reservation before repricing the request against the chosen group.
			if binding.InflightDone != nil && *binding.InflightDone != nil {
				(*binding.InflightDone)()
				*binding.InflightDone = inflightNoop
			}
			if billing != nil && binding.InflightDone != nil {
				reservedCtx, done, err := reserveInflightBalanceCtx(ctx, billing, gateway, candidate, subscription, tokenInflightEstimate(binding.Model, binding.Body))
				if err != nil {
					release()
					return nil, decision, err
				}
				ctx = reservedCtx
				*binding.InflightDone = done
			}
		} else {
			// Preserve the live reservation already acquired by the handler.
			if existing := service.InflightReservationFromContext(c.Request.Context()); existing != nil {
				ctx = service.WithInflightReservation(ctx, existing)
			}
		}
		if binding.Mapping != nil {
			*binding.Mapping = mapping
		}
		if binding.Subscription != nil {
			*binding.Subscription = subscription
		}
		*binding.Key = candidate
		c.Set(string(middleware.ContextKeyAPIKey), candidate)
		c.Set(string(middleware.ContextKeySubscription), subscription)
		c.Request = c.Request.WithContext(ctx)
		if candidate.GroupID != nil && *candidate.GroupID > 0 {
			rememberGroup(*candidate.GroupID)
		}
		return selection, decision, nil
	}
	if lastErr == nil {
		lastErr = service.ErrNoAvailableAccounts
	}
	return nil, service.OpenAIAccountScheduleDecision{}, lastErr
}
