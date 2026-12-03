package service

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/shopspring/decimal"
)

const (
	DefaultBalancePreauthorizationOutputWindow          = 256
	DefaultBalancePreauthorizationNonStreamOutputWindow = 4096
	balancePreauthorizationCompensationTimeout          = 3 * time.Second
	balancePreauthorizationWalletTimeout                = 3 * time.Second
)

var (
	ErrBalanceWithholdingFailed = infraerrors.Forbidden(
		"BALANCE_WITHHOLDING_FAILED",
		"Insufficient balance, withholding failed",
	)
)

type balancePreauthorizationCostCalculator interface {
	CalculateCostUnified(input CostInput) (*CostBreakdown, error)
}

type balancePreauthorizationSnapshotReader interface {
	LoadLiveBalanceInitializationSnapshot(ctx context.Context, userID int64) (LiveBalanceInitializationSnapshot, error)
}

type balancePreauthorizationWallet interface {
	AuthorizeLiveBalance(ctx context.Context, userID int64, attemptID string, fallbackBalance, holdAmount float64) (LiveBalanceResult, error)
	TopUpLiveBalance(ctx context.Context, userID int64, attemptID string, targetHoldAmount float64) (LiveBalanceResult, error)
	FinalizeLiveBalance(ctx context.Context, userID int64, attemptID string, actualAmount float64) (LiveBalanceResult, error)
	RefundLiveBalance(ctx context.Context, userID int64, attemptID string) (LiveBalanceResult, error)
}

type balancePreauthorizationAttemptReader interface {
	ReadLiveBalanceAttempt(ctx context.Context, userID int64, attemptID string) (LiveBalanceResult, error)
}

type balancePreauthorizationHoldRepository interface {
	AdvanceBalancePreauthorizationHold(ctx context.Context, requestID string, apiKeyID int64, holdAmount float64) error
}

type balancePreauthorizationWatermarkedWallet interface {
	AuthorizeExistingLiveBalance(
		ctx context.Context,
		userID int64,
		attemptID string,
		holdAmount float64,
	) (LiveBalanceResult, error)
	AuthorizeLiveBalanceAtWatermark(
		ctx context.Context,
		userID int64,
		attemptID string,
		fallbackBalance float64,
		fallbackWatermark int64,
		holdAmount float64,
	) (LiveBalanceResult, error)
	AuthorizeLiveBalanceAtWatermarkIfSafe(
		ctx context.Context,
		userID int64,
		attemptID string,
		fallbackBalance float64,
		fallbackWatermark int64,
		holdAmount float64,
		allowInitialize bool,
	) (LiveBalanceResult, error)
}

type balancePreauthorizationRepository interface {
	PrepareBalancePreauthorization(ctx context.Context, cmd *BalancePreauthorizationCommand) (*BalancePreauthorizationRecord, error)
	MarkBalancePreauthorizationAuthorized(ctx context.Context, requestID string, apiKeyID int64) error
	BeginBalancePreauthorizationFinalization(ctx context.Context, requestID string, apiKeyID int64, amount float64, requestFingerprint string) error
	CompleteBalancePreauthorizationSettlement(ctx context.Context, requestID string, apiKeyID int64) error
	BeginBalancePreauthorizationRefund(ctx context.Context, requestID string, apiKeyID int64) error
	CompleteBalancePreauthorizationRefund(ctx context.Context, requestID string, apiKeyID int64) error
}

// BalancePreauthorizationService owns the durable request hold lifecycle.
type BalancePreauthorizationService struct {
	cfg             *config.Config
	costCalculator  balancePreauthorizationCostCalculator
	snapshotReader  balancePreauthorizationSnapshotReader
	wallet          balancePreauthorizationWallet
	watermarkWallet balancePreauthorizationWatermarkedWallet
	repo            balancePreauthorizationRepository
	switchSource    *BillingCacheService
}

func NewBalancePreauthorizationService(
	cfg *config.Config,
	billingService *BillingService,
	billingCacheService *BillingCacheService,
	repo UsageBillingRepository,
) *BalancePreauthorizationService {
	service := &BalancePreauthorizationService{
		cfg:            cfg,
		costCalculator: billingService,
	}
	service.repo, _ = repo.(balancePreauthorizationRepository)
	service.snapshotReader, _ = repo.(balancePreauthorizationSnapshotReader)
	service.switchSource = billingCacheService
	if billingCacheService != nil && billingCacheService.cache != nil {
		service.wallet, _ = billingCacheService.cache.(balancePreauthorizationWallet)
		service.watermarkWallet, _ = billingCacheService.cache.(balancePreauthorizationWatermarkedWallet)
	}
	return service
}

type PreauthorizationEstimateKind uint8

const (
	PreauthorizationEstimateTokenUpperBound PreauthorizationEstimateKind = iota
	PreauthorizationEstimatePerRequest
)

type PerRequestPreauthorizationEstimate struct {
	RequestCount int
	UsageUnits   float64
	SizeTier     string
}

type BalancePreauthorizationRequest struct {
	TeamID                    *int64
	RequestID                 string
	APIKeyID                  int64
	UserID                    int64
	AuthorizationFingerprint  string
	BillingType               int8
	BillableInputBytes        int
	EstimatedInputTokens      int
	InitialOutputWindowTokens int
	CostInput                 CostInput
	EstimateKind              PreauthorizationEstimateKind
	PerRequestEstimate        PerRequestPreauthorizationEstimate
}

func (s *BalancePreauthorizationService) RequiresPreauthorization(billingType int8) bool {
	if s == nil || billingType != BillingTypeBalance {
		return false
	}
	return s.balanceHoldRuntimeEnabled(context.Background())
}

func (s *BalancePreauthorizationService) RequiresPreauthorizationForContext(ctx context.Context, billingType int8) bool {
	if s == nil || billingType != BillingTypeBalance {
		return false
	}
	return s.balanceHoldRuntimeEnabled(ctx)
}

func (s *BalancePreauthorizationService) balanceHoldRuntimeEnabled(ctx context.Context) bool {
	if s == nil {
		return false
	}
	if s.cfg == nil {
		return true
	}
	if s.cfg.RunMode == config.RunModeSimple {
		return false
	}
	if s.switchSource != nil {
		return s.switchSource.BalanceHoldEnabled(ctx)
	}
	return s.cfg.Billing.BalancePreauthorizationEnabled
}

func (s *BalancePreauthorizationService) Preauthorize(
	ctx context.Context,
	request BalancePreauthorizationRequest,
) (*BalancePreauthorizationGuard, error) {
	if s == nil {
		return nil, balancePreauthorizationUnavailable(errors.New("balance preauthorization service is nil"))
	}
	if !s.balanceHoldRuntimeEnabled(ctx) {
		return nil, nil
	}
	if request.BillingType == BillingTypeSubscription {
		return nil, nil
	}
	if err := validateBalancePreauthorizationRequest(&request); err != nil {
		return nil, balancePreauthorizationUnavailable(err)
	}
	if request.TeamID != nil {
		var err error
		s, err = s.forTeamPreauthorization(*request.TeamID)
		if err != nil {
			return nil, err
		}
	}
	if s.costCalculator == nil || s.snapshotReader == nil || s.wallet == nil || s.watermarkWallet == nil || s.repo == nil {
		return nil, balancePreauthorizationUnavailable(errors.New("balance preauthorization dependency is unavailable"))
	}
	ctx = nonNilContext(ctx)

	estimate, err := s.estimateHold(ctx, request)
	if err != nil {
		return nil, balancePreauthorizationUnavailable(err)
	}
	holdAmount := estimate.HoldAmount
	outputWindow := estimate.OutputWindow
	requestID := strings.TrimSpace(request.RequestID)
	fingerprint := strings.TrimSpace(request.AuthorizationFingerprint)
	record, err := s.repo.PrepareBalancePreauthorization(ctx, &BalancePreauthorizationCommand{
		RequestID:                requestID,
		APIKeyID:                 request.APIKeyID,
		UserID:                   request.UserID,
		TeamID:                   request.TeamID,
		AuthorizationFingerprint: fingerprint,
		HoldAmount:               holdAmount,
	})
	if err != nil {
		return nil, balancePreauthorizationUnavailable(err)
	}
	if record == nil || record.RequestID != requestID || record.APIKeyID != request.APIKeyID ||
		record.UserID != request.UserID || !samePreauthorizationTeam(record.TeamID, request.TeamID) ||
		record.HoldAmount != holdAmount ||
		(record.Status != BalanceSettlementPrepared && record.Status != BalanceSettlementAuthorized) {
		return nil, balancePreauthorizationUnavailable(fmt.Errorf("unexpected balance preauthorization state: %v", balancePreauthorizationRecordStatus(record)))
	}

	attemptID := BalancePreauthorizationAttemptID(requestID, request.APIKeyID)
	authorized, err := s.authorizePreauthWallet(ctx, request.UserID, attemptID, record.HoldAmount)
	if err != nil {
		s.compensateAuthorizationFailure(requestID, request.APIKeyID, request.UserID)
		return nil, balancePreauthorizationUnavailable(fmt.Errorf("authorize live balance: %w", err))
	}
	if authorized.Outcome == LiveBalanceOutcomeInsufficient {
		s.compensateAuthorizationFailure(requestID, request.APIKeyID, request.UserID)
		return nil, ErrBalanceWithholdingFailed
	}
	if !liveBalanceAuthorizationSucceeded(authorized, record.HoldAmount) {
		s.compensateAuthorizationFailure(requestID, request.APIKeyID, request.UserID)
		return nil, balancePreauthorizationUnavailable(fmt.Errorf(
			"authorize live balance returned outcome=%d state=%d",
			authorized.Outcome,
			authorized.State,
		))
	}
	if err := s.repo.MarkBalancePreauthorizationAuthorized(ctx, requestID, request.APIKeyID); err != nil {
		s.compensateAuthorizationFailure(requestID, request.APIKeyID, request.UserID)
		return nil, balancePreauthorizationUnavailable(err)
	}

	core := &balancePreauthorizationGuardCore{
		service:       s,
		teamID:        cloneInt64Pointer(request.TeamID),
		requestID:     requestID,
		apiKeyID:      request.APIKeyID,
		userID:        request.UserID,
		attemptID:     attemptID,
		holdAmount:    record.HoldAmount,
		outputWindow:  outputWindow,
		ownerToken:    1,
		terminalState: balancePreauthorizationGuardActive,
	}
	core.outputHoldTracker = NewBillingOutputHoldTracker(
		outputWindow,
		outputWindow,
		record.HoldAmount,
		estimate.OutputUnitPrice,
		1,
	)
	return &BalancePreauthorizationGuard{core: core, ownerToken: 1}, nil
}

type balancePreauthorizationEstimate struct {
	HoldAmount      float64
	OutputWindow    int
	OutputUnitPrice float64
}

func (s *BalancePreauthorizationService) estimateHold(
	ctx context.Context,
	request BalancePreauthorizationRequest,
) (balancePreauthorizationEstimate, error) {
	switch request.EstimateKind {
	case PreauthorizationEstimatePerRequest:
		return s.estimatePerRequestHold(ctx, request)
	default:
		return s.estimateTokenUpperBoundHold(ctx, request)
	}
}

func (s *BalancePreauthorizationService) estimateTokenUpperBoundHold(
	ctx context.Context,
	request BalancePreauthorizationRequest,
) (balancePreauthorizationEstimate, error) {
	outputWindow := request.InitialOutputWindowTokens
	if outputWindow == 0 {
		if isStream, hasHint := BalancePreauthorizationStreamHintFromContext(ctx); hasHint && !isStream {
			outputWindow = DefaultBalancePreauthorizationNonStreamOutputWindow
		} else {
			outputWindow = DefaultBalancePreauthorizationOutputWindow
		}
	}
	base, err := s.resolvedPricingCostInput(ctx, request.CostInput)
	if err != nil {
		return balancePreauthorizationEstimate{}, err
	}
	inputTokens := request.EstimatedInputTokens
	if inputTokens <= 0 {
		inputTokens = request.BillableInputBytes
	}
	input := base
	input.Tokens = UsageTokens{InputTokens: inputTokens, OutputTokens: outputWindow}
	breakdown, err := s.costCalculator.CalculateCostUnified(input)
	if err != nil {
		return balancePreauthorizationEstimate{}, err
	}
	if breakdown == nil || invalidNonnegativeMoney(breakdown.ActualCost) {
		return balancePreauthorizationEstimate{}, ErrInvalidBillingPreauthorizationEstimate
	}
	outputUnitPrice, err := s.estimateOutputUnitPrice(base, inputTokens, outputWindow, breakdown)
	if err != nil {
		return balancePreauthorizationEstimate{}, err
	}
	return balancePreauthorizationEstimate{
		HoldAmount:      quantizeBillingHoldUpFromFloat(breakdown.ActualCost),
		OutputWindow:    outputWindow,
		OutputUnitPrice: outputUnitPrice,
	}, nil
}

func (s *BalancePreauthorizationService) estimateOutputUnitPrice(
	base CostInput,
	inputTokens int,
	outputWindow int,
	windowedBreakdown *CostBreakdown,
) (float64, error) {
	if outputWindow <= 0 {
		return 0, nil
	}
	if windowedBreakdown == nil || invalidNonnegativeMoney(windowedBreakdown.ActualCost) {
		return 0, ErrInvalidBillingPreauthorizationEstimate
	}
	baseline := base
	baseline.Tokens = UsageTokens{InputTokens: inputTokens, OutputTokens: 0}
	baselineCost, err := s.costCalculator.CalculateCostUnified(baseline)
	if err != nil {
		return 0, err
	}
	if baselineCost == nil || invalidNonnegativeMoney(baselineCost.ActualCost) {
		return 0, ErrInvalidBillingPreauthorizationEstimate
	}
	delta := windowedBreakdown.ActualCost - baselineCost.ActualCost
	if delta <= 0 {
		return 0, nil
	}
	return delta / float64(outputWindow), nil
}

func (s *BalancePreauthorizationService) estimatePerRequestHold(
	ctx context.Context,
	request BalancePreauthorizationRequest,
) (balancePreauthorizationEstimate, error) {
	base, err := s.resolvedPricingCostInput(ctx, request.CostInput)
	if err != nil {
		return balancePreauthorizationEstimate{}, err
	}
	base.RequestCount = request.PerRequestEstimate.RequestCount
	base.UsageUnits = request.PerRequestEstimate.UsageUnits
	base.SizeTier = request.PerRequestEstimate.SizeTier

	breakdown, err := s.costCalculator.CalculateCostUnified(base)
	if err != nil {
		return balancePreauthorizationEstimate{}, err
	}
	if breakdown == nil || invalidNonnegativeMoney(breakdown.ActualCost) {
		return balancePreauthorizationEstimate{}, ErrInvalidBillingPreauthorizationEstimate
	}
	return balancePreauthorizationEstimate{
		HoldAmount:   quantizeBillingHoldUpFromFloat(breakdown.ActualCost),
		OutputWindow: 0,
	}, nil
}

func (s *BalancePreauthorizationService) resolvedPricingCostInput(
	ctx context.Context,
	base CostInput,
) (CostInput, error) {
	base.Ctx = ctx
	if base.Resolved == nil && base.Resolver != nil {
		base.Resolved = base.Resolver.Resolve(ctx, PricingInput{
			Model:   base.Model,
			GroupID: base.GroupID,
			Group:   base.Group,
		})
		if base.Resolved == nil {
			return CostInput{}, ErrModelPricingUnavailable
		}
	}
	return base, nil
}

func (s *BalancePreauthorizationService) authorizePreauthWallet(
	ctx context.Context,
	userID int64,
	attemptID string,
	holdAmount float64,
) (LiveBalanceResult, error) {
	authorized, err := s.watermarkWallet.AuthorizeExistingLiveBalance(
		ctx,
		userID,
		attemptID,
		holdAmount,
	)
	if err == nil && authorized.Outcome == LiveBalanceOutcomeNotFound {
		var snapshot LiveBalanceInitializationSnapshot
		snapshot, err = s.snapshotReader.LoadLiveBalanceInitializationSnapshot(ctx, userID)
		if err == nil {
			authorized, err = s.watermarkWallet.AuthorizeLiveBalanceAtWatermarkIfSafe(
				ctx,
				userID,
				attemptID,
				snapshot.Balance,
				snapshot.Watermark,
				holdAmount,
				!snapshot.HasUnsettled,
			)
		}
	}
	return authorized, err
}

func (s *BalancePreauthorizationService) compensateAuthorizationFailure(requestID string, apiKeyID, userID int64) {
	ctx, cancel := context.WithTimeout(context.Background(), balancePreauthorizationCompensationTimeout)
	defer cancel()
	beginErr := s.repo.BeginBalancePreauthorizationRefund(ctx, requestID, apiKeyID)
	result, refundErr := s.wallet.RefundLiveBalance(ctx, userID, BalancePreauthorizationAttemptID(requestID, apiKeyID))
	if beginErr != nil || refundErr != nil {
		return
	}
	if result.Outcome == LiveBalanceOutcomeNotFound || liveBalanceRefundSucceeded(result) {
		_ = s.repo.CompleteBalancePreauthorizationRefund(ctx, requestID, apiKeyID)
	}
}

func validateBalancePreauthorizationRequest(request *BalancePreauthorizationRequest) error {
	if request == nil || strings.TrimSpace(request.RequestID) == "" ||
		strings.TrimSpace(request.AuthorizationFingerprint) == "" ||
		request.APIKeyID <= 0 || request.UserID <= 0 ||
		request.BillableInputBytes < 0 || request.EstimatedInputTokens < 0 || request.InitialOutputWindowTokens < 0 {
		return ErrInvalidBillingPreauthorizationEstimate
	}
	if request.BillingType != BillingTypeBalance {
		return fmt.Errorf("unsupported billing type %d", request.BillingType)
	}
	return nil
}

func liveBalanceOperationSucceeded(result LiveBalanceResult, expected LiveBalanceAttemptState) bool {
	return (result.Outcome == LiveBalanceOutcomeApplied || result.Outcome == LiveBalanceOutcomeIdempotent) &&
		result.State == expected
}

func liveBalanceAuthorizationSucceeded(result LiveBalanceResult, holdAmount float64) bool {
	return liveBalanceOperationSucceeded(result, LiveBalanceAttemptAuthorized) &&
		!invalidNonnegativeMoney(result.ReservedAmount) &&
		QuantizeUsageBillingAmount(result.ReservedAmount) >= QuantizeUsageBillingAmount(holdAmount)
}

func liveBalanceFinalizationSucceeded(result LiveBalanceResult, actualAmount float64) bool {
	return liveBalanceOperationSucceeded(result, LiveBalanceAttemptFinalized) &&
		!invalidNonnegativeMoney(result.ActualAmount) &&
		QuantizeUsageBillingAmount(result.ActualAmount) == QuantizeUsageBillingAmount(actualAmount)
}

func liveBalanceRefundSucceeded(result LiveBalanceResult) bool {
	return liveBalanceOperationSucceeded(result, LiveBalanceAttemptRefunded) &&
		!invalidNonnegativeMoney(result.ActualAmount) &&
		QuantizeUsageBillingAmount(result.ActualAmount) == 0
}

func balancePreauthorizationRecordStatus(record *BalancePreauthorizationRecord) any {
	if record == nil {
		return nil
	}
	return record.Status
}

func balancePreauthorizationUnavailable(cause error) error {
	if cause == nil {
		cause = errors.New("unknown balance preauthorization failure")
	}
	return ErrBillingServiceUnavailable.WithCause(cause)
}

func quantizeBillingHoldUpFromFloat(value float64) float64 {
	return quantizeBillingHoldUp(decimal.NewFromFloat(value))
}

func BalancePreauthorizationAttemptID(requestID string, apiKeyID int64) string {
	return strings.TrimSpace(requestID) + ":" + strconv.FormatInt(apiKeyID, 10)
}
