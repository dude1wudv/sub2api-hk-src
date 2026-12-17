package handler

import (
	"context"
	"errors"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/domain"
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
	SmartRouteMapping(context.Context, *int64, string) (service.ChannelMappingResult, bool)
	RebindSmartRoutingProfitContext(context.Context, *service.APIKey) context.Context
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
	// Only the scheduler sees the pool narrowed by previous platform denials.
	PoolSelectionCtx context.Context
	Key              **service.APIKey
	Subscription     **service.UserSubscription
	Mapping          *service.ChannelMappingResult
	InflightDone     *func()
	Model            string
	FixedModel       string
	Body             []byte
	Accept           func(*service.APIKey) bool
	ResolveModel     func(*service.APIKey, service.ChannelMappingResult) string
}

type smartRouteSelect func(context.Context, *service.APIKey, string) (*service.AccountSelectionResult, service.OpenAIAccountScheduleDecision, error)

func selectAcrossSmartRoutes(c *gin.Context, keys *service.APIKeyService, billing *service.BillingCacheService, gateway smartRouteGateway, binding smartRouteBinding, selectAccount smartRouteSelect) (*service.AccountSelectionResult, service.OpenAIAccountScheduleDecision, error) {
	current := *binding.Key
	if binding.PoolSelectionCtx != nil && compositePoolAttemptPolicyApplies(c, current) {
		// A composite pool already belongs to a resolved group. The selected
		// account determines the platform and channel mapping for each attempt.
		model := binding.Model
		if binding.FixedModel != "" {
			model = binding.FixedModel
		}
		return selectAccount(binding.PoolSelectionCtx, current, model)
	}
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
	c.Request = c.Request.WithContext(service.EnsureRequestUpstreamFailureTracker(c.Request.Context()))
	rememberGroup := func(int64) {}
	if gateway != nil {
		candidates, rememberGroup = gateway.PlanSmartRoutingCandidates(c.Request.Context(), current, candidates, binding.Model, sessionHash)
		defer rememberGroup(0)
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
	publicModel := clientRequestedModel(c, binding.Model)
	imageIntent := service.IsExplicitImageGenerationIntent(c.Request.URL.Path, binding.Model, binding.Body)
	var lastErr error
	for _, candidate := range candidates {
		if err := c.Request.Context().Err(); err != nil {
			return nil, service.OpenAIAccountScheduleDecision{}, err
		}
		// Composite aliases are resolved against one group's route table. A
		// rewritten model must never leak into another group's scheduler.
		if current.Group == nil || current.GroupID == nil || candidate.Group == nil || candidate.GroupID == nil {
			continue
		}
		if current.Group.Platform == service.PlatformComposite || candidate.Group.Platform == service.PlatformComposite {
			if *candidate.GroupID != *current.GroupID {
				continue
			}
		} else if current.Group.Platform != candidate.Group.Platform &&
			(!domain.UsesOpenAIGateway(current.Group.Platform) || !domain.UsesOpenAIGateway(candidate.Group.Platform)) {
			continue
		} else if binding.Accept != nil && !binding.Accept(candidate) {
			continue
		}
		if imageIntent && (!service.GroupAllowsImageGeneration(candidate.Group) ||
			(candidate.Group.Platform != service.PlatformOpenAI && candidate.Group.Platform != service.PlatformComposite)) {
			continue
		}
		if !candidate.Group.ModelAllowlist.Allows(publicModel) {
			continue
		}
		ctx := gateway.RebindSmartRoutingProfitContext(c.Request.Context(), candidate)
		mapping, restricted := gateway.SmartRouteMapping(ctx, candidate.GroupID, binding.Model)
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
		// The scheduler checks the hydrated account's mapping, retirement
		// and capabilities. A display catalog can omit aliases and new models.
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
