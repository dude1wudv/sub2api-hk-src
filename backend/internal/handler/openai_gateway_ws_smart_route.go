package handler

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/service"
	coderws "github.com/coder/websocket"
	"github.com/tidwall/gjson"
)

var errWSPreviousResponseOwner = errors.New("previous_response_id is not available for this user")

func wsSlotFailure(err error) (coderws.StatusCode, string) {
	switch {
	case service.IsAPIKeyQueueErrorKind(err, service.APIKeyQueueErrorAuthRejected):
		return coderws.StatusPolicyViolation, "API key permissions changed, please reconnect"
	case service.IsAPIKeyQueueErrorKind(err, service.APIKeyQueueErrorFull),
		service.IsAPIKeyQueueErrorKind(err, service.APIKeyQueueErrorTimeout):
		return coderws.StatusTryAgainLater, "too many concurrent requests, please retry later"
	default:
		return coderws.StatusInternalError, "failed to acquire user concurrency slot"
	}
}

func wsRoutePermissions(ctx context.Context, models []string, image bool) context.Context {
	permissions := service.APIKeyQueueRequestPermissions{
		Models:       models,
		Capabilities: service.APIKeyQueueCapabilityForbiddenWhenClaudeCodeOnly,
	}
	if image {
		permissions.Capabilities |= service.APIKeyQueueCapabilityImageGeneration
	}
	return service.WithAPIKeyQueueRequestPermissions(ctx, permissions)
}

func wsRouteAllowed(key *service.APIKey, models []string, image bool) bool {
	group := key.Group
	return !group.ClaudeCodeOnly && blockedModelAllowlistCandidate(group, models) == "" &&
		(!image || service.GroupAllowsImageGeneration(group)) &&
		(group.Platform == service.PlatformComposite || isResponsesWebSocketCompositePlatform(group.Platform))
}

func (h *OpenAIGatewayHandler) wsResponseOwner(ctx context.Context, key *service.APIKey, id string) error {
	if id == "" {
		return nil
	}
	owned, err := h.gatewayService.ValidateOpenAIHTTPResponseOwner(ctx, key.Group.ID, id, key.UserID, key.ID)
	if err != nil {
		return err
	}
	if !owned {
		return errWSPreviousResponseOwner
	}
	return nil
}

func wsContinuationID(result *service.OpenAIForwardResult) string {
	if result == nil || !result.SucceededForScheduling() {
		return ""
	}
	if id := strings.TrimSpace(result.ResponseID); id != "" {
		return id
	}
	// The passthrough relay reports response.id as RequestID.
	if service.ClassifyOpenAIPreviousResponseIDKind(result.RequestID) == service.OpenAIPreviousResponseIDKindResponseID {
		return strings.TrimSpace(result.RequestID)
	}
	return ""
}

type wsSmartRoute struct {
	ctx          context.Context
	key          *service.APIKey
	subscription *service.UserSubscription
	model        string
	mapping      service.ChannelMappingResult
	selection    *service.AccountSelectionResult
	decision     service.OpenAIAccountScheduleDecision
}

// The handshake group is only a placeholder. Resolve each candidate from the
// original context so a rejected composite route cannot affect the next one.
func (h *OpenAIGatewayHandler) selectWSSmartRoute(
	ctx context.Context, key *service.APIKey, model, previousID, sessionHash string,
	models []string, image bool, excluded map[int64]struct{}, checked map[int64]bool,
) (*wsSmartRoute, error) {
	candidates, err := h.apiKeyService.SmartRoutingKeys(ctx, key)
	if err != nil {
		return nil, err
	}
	candidates, remember := h.gatewayService.PlanSmartRoutingCandidates(ctx, key, candidates, model, sessionHash)
	defer remember(0)
	lastErr := errOpenAIWSGroupUnauthorized
	if previousID != "" {
		lastErr = errWSPreviousResponseOwner
	}
	for _, candidate := range candidates {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !wsRouteAllowed(candidate, models, image) || service.CheckSecurityPenaltySelectedGroup(ctx, candidate) != nil {
			continue
		}
		if err := h.wsResponseOwner(ctx, candidate, previousID); err != nil {
			if errors.Is(err, errWSPreviousResponseOwner) {
				continue
			}
			return nil, err
		}
		group := candidate.Group
		routeCtx := service.ContextWithSmartRoutingGroup(ctx, candidate)
		routeModel := model
		platform := group.Platform
		if platform == service.PlatformComposite {
			decision, err := h.compositeResolver.Resolve(routeCtx, group.ID, model, service.CompositeRouteEndpointResponses)
			if err != nil {
				return nil, err
			}
			if !decision.Matched || decision.OAuthAmbiguous() || !isResponsesWebSocketCompositePlatform(decision.TargetPlatform) {
				continue
			}
			routeCtx = service.WithCompositeRouteDecision(routeCtx, decision)
			routeModel, platform = decision.UpstreamModel, decision.TargetPlatform
		}
		mapping, restricted := h.gatewayService.SmartRouteMapping(routeCtx, candidate.GroupID, routeModel)
		if restricted {
			continue
		}
		sub, err := h.apiKeyService.ResolveSmartRoutingSubscription(routeCtx, candidate)
		if err != nil {
			lastErr = err
			continue
		}
		forwardModel := openAIChannelForwardModel(mapping, routeModel)
		routeCtx = service.WithOpenAIForwardModel(routeCtx, forwardModel, false)
		routeCtx, _ = h.gatewayService.WithOpenAIRequestPricingContext(routeCtx, candidate.GroupID)
		transport := service.OpenAIUpstreamTransportResponsesWebsocketV2Ingress
		if platform == service.PlatformGrok {
			transport = service.OpenAIUpstreamTransportHTTPSSE
		}
		selection, decision, err := h.gatewayService.SelectAccountWithSchedulerForCapability(
			routeCtx, candidate.GroupID, previousID, sessionHash, forwardModel, excluded, transport,
			openAIResponsesRequiredCapability(image, platform), false, false, !image, platform)
		if err != nil || selection == nil || selection.Account == nil {
			if selection != nil && selection.ReleaseFunc != nil {
				selection.ReleaseFunc()
			}
			if err != nil && !errors.Is(err, service.ErrNoAvailableAccounts) {
				return nil, err
			}
			lastErr = service.ErrNoAvailableAccounts
			continue
		}
		if !checked[group.ID] {
			if err := h.billingCacheService.CheckBillingEligibility(routeCtx, candidate.User, candidate, group, sub, service.QuotaPlatform(routeCtx, candidate)); err != nil {
				if selection.ReleaseFunc != nil {
					selection.ReleaseFunc()
				}
				lastErr = err
				continue
			}
			checked[group.ID] = true
		}
		remember(group.ID)
		return &wsSmartRoute{
			ctx: routeCtx, key: candidate, subscription: sub, model: routeModel,
			mapping: mapping, selection: selection, decision: decision,
		}, nil
	}
	return nil, lastErr
}

// The upstream connection stays pinned. Reload the credential and intersect
// its current route list with the bound group before applying turn policy.
func (h *OpenAIGatewayHandler) refreshWSSmartRoute(ctx context.Context, conn *service.APIKey, payload []byte, models []string, image bool) (*service.APIKey, *service.UserSubscription, error) {
	latest, err := h.apiKeyService.GetByKeyUncached(ctx, conn.Key)
	if err != nil || latest == nil || latest.ID != conn.ID || latest.UserID != conn.UserID || !openAIWSInt64PtrEqual(latest.TeamID, conn.TeamID) {
		return nil, nil, errOpenAIWSKeyInactive
	}
	if !slices.Contains(latest.RoutingGroupIDs, conn.Group.ID) {
		return nil, nil, errOpenAIWSGroupUnauthorized
	}
	onlyBound := *latest
	onlyBound.RoutingGroupIDs = []int64{conn.Group.ID}
	candidates, err := h.apiKeyService.SmartRoutingKeys(ctx, &onlyBound)
	if err != nil || len(candidates) != 1 {
		return nil, nil, errOpenAIWSGroupUnauthorized
	}
	key := candidates[0]
	key.RoutingGroupIDs = latest.RoutingGroupIDs
	group := key.Group
	if !wsRouteAllowed(key, models, image) || group.Platform != conn.Group.Platform ||
		group.SubscriptionType != conn.Group.SubscriptionType || group.MaxReasoningEffort != conn.Group.MaxReasoningEffort ||
		group.MaxReasoningEffortOverLimit != conn.Group.MaxReasoningEffortOverLimit ||
		!slices.Equal(group.ReasoningEffortMappings, conn.Group.ReasoningEffortMappings) {
		return nil, nil, errOpenAIWSGroupUnauthorized
	}
	if err := validateOpenAIWSTurnTeamKey(key); err != nil {
		return nil, nil, err
	}
	if group.Platform == service.PlatformComposite {
		decision, err := h.compositeResolver.Resolve(ctx, group.ID, models[0], service.CompositeRouteEndpointResponses)
		upstream, _ := service.ResolvedUpstreamModelFromContext(ctx)
		platform, _ := service.ResolvedTargetPlatformFromContext(ctx)
		if err != nil || !decision.Matched || decision.OAuthAmbiguous() || decision.UpstreamModel != upstream || decision.TargetPlatform != platform {
			return nil, nil, errOpenAIWSGroupUnauthorized
		}
	}
	previousID := strings.TrimSpace(gjson.GetBytes(payload, "previous_response_id").String())
	if err := h.wsResponseOwner(ctx, key, previousID); err != nil {
		return nil, nil, errWSPreviousResponseOwner
	}
	sub, err := h.apiKeyService.ResolveSmartRoutingSubscription(ctx, key)
	if err != nil {
		return nil, nil, errOpenAIWSGroupUnauthorized
	}
	return key, sub, nil
}
