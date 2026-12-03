package service

import (
	"context"
	"strings"
	"time"
)

func ResolveBalancePreauthorizationRequestID(ctx context.Context) string {
	return resolveUsageBillingRequestID(ctx, "")
}

func BalancePreauthorizationBillingType(apiKey *APIKey, subscription *UserSubscription) int8 {
	if subscription != nil && apiKey != nil && apiKey.TeamID == nil && apiKey.Group != nil && apiKey.Group.IsSubscriptionType() {
		return BillingTypeSubscription
	}
	return BillingTypeBalance
}

func BalancePreauthorizationBillingModel(requestedModel string, mapping ChannelMappingResult) string {
	requestedModel = strings.TrimSpace(requestedModel)
	switch mapping.BillingModelSource {
	case BillingModelSourceRequested:
		return requestedModel
	case BillingModelSourceChannelMapped:
		if mapped := strings.TrimSpace(mapping.MappedModel); mapped != "" {
			return mapped
		}
	}
	if mapping.Mapped {
		if mapped := strings.TrimSpace(mapping.MappedModel); mapped != "" {
			return mapped
		}
	}
	return requestedModel
}

func (s *GatewayService) BalancePreauthorizationCostInput(
	ctx context.Context,
	apiKey *APIKey,
	model string,
	pricingAt time.Time,
	serviceTier string,
) CostInput {
	multiplier := 1.0
	if s != nil && s.cfg != nil {
		multiplier = s.cfg.Default.RateMultiplier
	}
	if s != nil && apiKey != nil && apiKey.GroupID != nil && apiKey.Group != nil {
		multiplier = s.resolveAPIKeyRateMultiplier(ctx, apiKey, *apiKey.GroupID, apiKey.Group.RateMultiplier)
	}
	multiplier, _ = computePeakAwareMultipliers(apiKey, multiplier, pricingAt)
	return CostInput{
		Ctx:            ctx,
		Model:          strings.TrimSpace(model),
		GroupID:        apiKeyGroupID(apiKey),
		Group:          balancePreauthorizationAPIKeyGroup(apiKey),
		RateMultiplier: multiplier,
		PricingAt:      pricingAt,
		ServiceTier:    strings.TrimSpace(serviceTier),
		Resolver:       s.gatewayPricingResolver(),
	}
}

func (s *OpenAIGatewayService) BalancePreauthorizationCostInput(
	ctx context.Context,
	apiKey *APIKey,
	model string,
	pricingAt time.Time,
	serviceTier string,
) CostInput {
	multiplier := 1.0
	if s != nil && s.cfg != nil {
		multiplier = s.cfg.Default.RateMultiplier
	}
	if s != nil && apiKey != nil && apiKey.GroupID != nil && apiKey.Group != nil {
		multiplier = s.resolveAPIKeyRateMultiplier(ctx, apiKey, *apiKey.GroupID, apiKey.Group.RateMultiplier)
	}
	multiplier, _ = computePeakAwareMultipliers(apiKey, multiplier, pricingAt)
	return CostInput{
		Ctx:            ctx,
		Model:          strings.TrimSpace(model),
		GroupID:        apiKeyGroupID(apiKey),
		Group:          balancePreauthorizationAPIKeyGroup(apiKey),
		RateMultiplier: multiplier,
		PricingAt:      pricingAt,
		ServiceTier:    strings.TrimSpace(serviceTier),
		Resolver:       s.openAIGatewayPricingResolver(),
	}
}

func (s *GatewayService) gatewayPricingResolver() *ModelPricingResolver {
	if s == nil {
		return nil
	}
	return s.resolver
}

func (s *OpenAIGatewayService) openAIGatewayPricingResolver() *ModelPricingResolver {
	if s == nil {
		return nil
	}
	return s.resolver
}

func apiKeyGroupID(apiKey *APIKey) *int64 {
	if apiKey == nil {
		return nil
	}
	return apiKey.GroupID
}

func balancePreauthorizationAPIKeyGroup(apiKey *APIKey) *Group {
	if apiKey == nil {
		return nil
	}
	return apiKey.Group
}

func TransferBalancePreauthorizationToUsageTask(
	guard *BalancePreauthorizationGuard,
	task UsageRecordTask,
) (UsageRecordTask, bool) {
	if task == nil {
		return nil, false
	}
	if guard == nil {
		return task, true
	}
	workerGuard, ok := guard.TransferToWorker()
	if !ok {
		return func(ctx context.Context) {
			task(ContextWithBalancePreauthorizationGuard(ctx, guard))
		}, false
	}
	return func(ctx context.Context) {
		task(ContextWithBalancePreauthorizationGuard(ctx, workerGuard))
	}, true
}

func (s *GatewayService) resolveAPIKeyRateMultiplier(ctx context.Context, key *APIKey, groupID int64, rate float64) float64 {
	if key == nil || key.TeamID != nil {
		return rate
	}
	return s.ResolveUserGroupRateMultiplier(ctx, key.UserID, groupID, rate)
}

func (s *OpenAIGatewayService) resolveAPIKeyRateMultiplier(ctx context.Context, key *APIKey, groupID int64, rate float64) float64 {
	if key == nil || key.TeamID != nil {
		return rate
	}
	return s.ResolveUserGroupRateMultiplier(ctx, key.UserID, groupID, rate)
}
