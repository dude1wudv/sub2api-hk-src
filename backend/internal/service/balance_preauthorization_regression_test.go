//go:build unit

package service

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestBalancePreauthorizationLargeRequest(t *testing.T) {
	body := []byte(`{"model":"claude-3-haiku","max_output_tokens":100000,"opaque":"` + strings.Repeat("a", 31<<20) + `"}`)
	estimate := EstimateBalancePreauthorizationTokensForStream(body, true)
	require.Equal(t, (len(body)+3)/4, estimate.InputTokens)
	require.Equal(t, "bytes_div_4", estimate.InputSource)
	require.Equal(t, DefaultBalancePreauthorizationOutputWindow, estimate.OutputTokens)

	defaultWindow := EstimateBalancePreauthorizationTokensForStream([]byte(`{"input":"hi","max_output_tokens":100000}`), false)
	require.Equal(t, DefaultBalancePreauthorizationNonStreamOutputWindow, defaultWindow.OutputTokens)
	smallWindow := EstimateBalancePreauthorizationTokensForStream([]byte(`{"input":"hi","max_output_tokens":64}`), false)
	require.Equal(t, 64, smallWindow.OutputTokens)
}

func TestBalancePreauthorizationUsesEstimatedCacheReadPricing(t *testing.T) {
	billing := NewBillingService(&config.Config{}, nil)
	preauth := BalancePreauthorizationService{costCalculator: billing}
	costInput := CostInput{Model: "claude-3-haiku", RateMultiplier: 2}
	prices, err := billing.GetModelPricing(costInput.Model)
	require.NoError(t, err)
	require.Positive(t, prices.CacheReadPricePerToken)
	require.Less(t, prices.CacheReadPricePerToken, prices.InputPricePerToken)

	const inputTokens, outputTokens = 470778, 256
	hold, err := preauth.estimateHold(context.Background(), BalancePreauthorizationRequest{
		CostInput:                 costInput,
		EstimatedInputTokens:      inputTokens,
		InitialOutputWindowTokens: outputTokens,
	})
	require.NoError(t, err)
	require.InDelta(t, 2*(inputTokens*prices.CacheReadPricePerToken+outputTokens*prices.OutputPricePerToken), hold.HoldAmount, 1e-8)
	require.InDelta(t, 2*prices.OutputPricePerToken, hold.OutputUnitPrice, 1e-12)

	costInput.Tokens = UsageTokens{InputTokens: inputTokens, OutputTokens: outputTokens}
	actual, err := billing.CalculateCostUnified(costInput)
	require.NoError(t, err)
	require.Greater(t, actual.ActualCost, hold.HoldAmount)
}

func TestBalancePreauthorizationStillRejectsInsufficientFunds(t *testing.T) {
	ctx := context.Background()
	for _, available := range []float64{0.01, 0.10} {
		t.Run(strconv.FormatFloat(available, 'f', 2, 64), func(t *testing.T) {
			wallet := &preauthorizationTestWallet{available: available}
			repo := &preauthorizationTestRepository{}
			preauth := BalancePreauthorizationService{
				costCalculator:  NewBillingService(&config.Config{}, nil),
				wallet:          wallet,
				watermarkWallet: wallet,
				snapshotReader:  repo,
				repo:            repo,
			}
			guard, err := preauth.Preauthorize(ctx, BalancePreauthorizationRequest{
				RequestID: "preauth-test", UserID: 1, APIKeyID: 2, AuthorizationFingerprint: "test",
				CostInput:                 CostInput{Model: "claude-3-haiku", RateMultiplier: 1},
				EstimatedInputTokens:      470778,
				InitialOutputWindowTokens: 256,
			})
			if available == 0.01 {
				require.ErrorIs(t, err, ErrBalanceWithholdingFailed)
				require.Nil(t, guard)
				require.True(t, repo.refunded)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, guard)
			require.False(t, repo.refunded)
		})
	}
}

type preauthorizationTestWallet struct {
	balancePreauthorizationWallet
	balancePreauthorizationWatermarkedWallet
	available float64
}

func (wallet *preauthorizationTestWallet) AuthorizeExistingLiveBalance(_ context.Context, _ int64, _ string, amount float64) (LiveBalanceResult, error) {
	if wallet.available < amount {
		return LiveBalanceResult{Outcome: LiveBalanceOutcomeInsufficient, AvailableBalance: wallet.available}, nil
	}
	return LiveBalanceResult{Outcome: LiveBalanceOutcomeApplied, State: LiveBalanceAttemptAuthorized, ReservedAmount: amount}, nil
}

func (wallet *preauthorizationTestWallet) RefundLiveBalance(context.Context, int64, string) (LiveBalanceResult, error) {
	return LiveBalanceResult{Outcome: LiveBalanceOutcomeNotFound}, nil
}

type preauthorizationTestRepository struct {
	balancePreauthorizationRepository
	balancePreauthorizationSnapshotReader
	refunded bool
}

func (repo *preauthorizationTestRepository) PrepareBalancePreauthorization(_ context.Context, cmd *BalancePreauthorizationCommand) (*BalancePreauthorizationRecord, error) {
	return &BalancePreauthorizationRecord{
		RequestID: cmd.RequestID, UserID: cmd.UserID, APIKeyID: cmd.APIKeyID,
		HoldAmount: cmd.HoldAmount, Status: BalanceSettlementPrepared,
	}, nil
}

func (repo *preauthorizationTestRepository) MarkBalancePreauthorizationAuthorized(context.Context, string, int64) error {
	return nil
}

func (repo *preauthorizationTestRepository) BeginBalancePreauthorizationRefund(context.Context, string, int64) error {
	return nil
}

func (repo *preauthorizationTestRepository) CompleteBalancePreauthorizationRefund(context.Context, string, int64) error {
	repo.refunded = true
	return nil
}
