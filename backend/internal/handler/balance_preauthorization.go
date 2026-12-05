package handler

import (
	"context"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type balancePreauthorizer interface {
	Preauthorize(context.Context, service.BalancePreauthorizationRequest) (*service.BalancePreauthorizationGuard, error)
}

type balancePreauthorizationPricingProvider interface {
	BalancePreauthorizationCostInput(context.Context, *service.APIKey, string, time.Time, string) service.CostInput
}

type balancePreauthorizationRequirement interface {
	RequiresPreauthorization(billingType int8) bool
}

type balancePreauthorizationContextRequirement interface {
	RequiresPreauthorizationForContext(ctx context.Context, billingType int8) bool
}

func requiresGatewayPreauthorization(ctx context.Context, preauthorizer balancePreauthorizer, billingType int8) bool {
	if ctxReq, ok := preauthorizer.(balancePreauthorizationContextRequirement); ok {
		return ctxReq.RequiresPreauthorizationForContext(ctx, billingType)
	}
	if req, ok := preauthorizer.(balancePreauthorizationRequirement); ok {
		return req.RequiresPreauthorization(billingType)
	}
	return true
}

func preauthorizeTextGatewayRequest(
	ctx context.Context,
	preauthorizer balancePreauthorizer,
	pricing balancePreauthorizationPricingProvider,
	apiKey *service.APIKey,
	subscription *service.UserSubscription,
	body []byte,
	billingModel string,
	pricingAt time.Time,
	serviceTier string,
) (*service.BalancePreauthorizationGuard, error) {
	if preauthorizer == nil || pricing == nil || apiKey == nil {
		return nil, nil
	}
	if service.CharityAdmittedKey(ctx, apiKey) {
		return nil, nil
	}
	billingType := service.BalancePreauthorizationBillingType(apiKey, subscription)
	if !requiresGatewayPreauthorization(ctx, preauthorizer, billingType) {
		return nil, nil
	}
	userID := apiKey.UserID
	if userID <= 0 && apiKey.User != nil {
		userID = apiKey.User.ID
	}
	reqID := service.ResolveBalancePreauthorizationRequestID(ctx)
	payloadHash := service.HashUsageRequestPayload(body)
	if payloadHash == "" {
		payloadHash = service.HashUsageRequestPayload([]byte(reqID))
	}
	tokenEstimate := service.EstimateBalancePreauthorizationTokensForContext(ctx, body)
	return preauthorizer.Preauthorize(ctx, service.BalancePreauthorizationRequest{
		RequestID:                 reqID,
		APIKeyID:                  apiKey.ID,
		UserID:                    userID,
		TeamID:                    apiKey.TeamID,
		AuthorizationFingerprint:  payloadHash,
		BillingType:               billingType,
		BillableInputBytes:        len(body),
		EstimatedInputTokens:      tokenEstimate.InputTokens,
		InputEstimateSource:       tokenEstimate.InputSource,
		InitialOutputWindowTokens: tokenEstimate.OutputTokens,
		CostInput:                 pricing.BalancePreauthorizationCostInput(ctx, apiKey, billingModel, pricingAt, serviceTier),
	})
}

func preauthorizeTextGatewayForGin(
	c *gin.Context,
	preauthorizer balancePreauthorizer,
	pricing balancePreauthorizationPricingProvider,
	apiKey *service.APIKey,
	subscription *service.UserSubscription,
	body []byte,
	billingModel string,
	pricingAt time.Time,
	serviceTier string,
	reqLog *zap.Logger,
) (func(), error) {
	if c == nil || c.Request == nil || preauthorizer == nil {
		return func() {}, nil
	}
	guard, err := preauthorizeTextGatewayRequest(
		c.Request.Context(),
		preauthorizer,
		pricing,
		apiKey,
		subscription,
		body,
		strings.TrimSpace(billingModel),
		pricingAt,
		serviceTier,
	)
	if err != nil {
		return func() {}, err
	}
	if guard == nil {
		return func() {}, nil
	}
	c.Request = c.Request.WithContext(service.ContextWithBalancePreauthorizationGuard(c.Request.Context(), guard))
	return func() { deferBalancePreauthorizationRefund(reqLog, guard) }, nil
}

func deferBalancePreauthorizationRefund(reqLog *zap.Logger, guard *service.BalancePreauthorizationGuard) {
	if guard == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := guard.Refund(ctx); err != nil &&
		err != service.ErrBalancePreauthorizationAlreadyFinalized {
		if reqLog != nil {
			reqLog.Error("billing.balance_preauthorization_refund_failed", zap.Error(err))
		}
	}
}

func transferBalancePreauthorizationUsageTask(
	parent context.Context,
	task service.UsageRecordTask,
) (service.UsageRecordTask, bool) {
	guard, ok := service.BalancePreauthorizationGuardFromContext(parent)
	if !ok {
		return task, task != nil
	}
	return service.TransferBalancePreauthorizationToUsageTask(guard, task)
}
