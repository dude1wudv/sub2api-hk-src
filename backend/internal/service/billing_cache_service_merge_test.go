//go:build unit

package service

import (
	"context"
	"errors"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
	"testing"
)

type mergeBalanceReaderStub struct {
	UserRepository
	err error
}

func (r mergeBalanceReaderStub) GetUserEffectiveBalance(context.Context, int64) (float64, error) {
	return 3.5, r.err
}
func (r mergeBalanceReaderStub) GetByID(context.Context, int64) (*User, error) {
	return &User{Balance: 10}, nil
}

type mergeCacheStub struct {
	BillingCache
	filled, debited float64
	invalidations   int
	err             error
}

func (*mergeCacheStub) GetUserBalance(context.Context, int64) (float64, error) {
	return 0, errors.New("miss")
}
func (c *mergeCacheStub) SetUserBalance(_ context.Context, _ int64, v float64) error {
	c.filled = v
	return nil
}
func (c *mergeCacheStub) DeductUserBalance(_ context.Context, _ int64, v float64) error {
	c.debited += v
	return c.err
}
func (c *mergeCacheStub) InvalidateUserBalance(context.Context, int64) error {
	c.invalidations++
	return nil
}

func TestMergeSettlementEffectiveBalanceOnMissAndFallback(t *testing.T) {
	ctx := context.Background()
	cfg := &config.Config{}
	svc := &BillingCacheService{cfg: cfg, userRepo: mergeBalanceReaderStub{}}
	balance, err := svc.GetUserBalance(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, 10., balance)
	cfg.Billing.BalanceMergeSettlementEnabled = true
	balance, err = svc.GetUserBalance(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, 3.5, balance)
	cache := &mergeCacheStub{}
	svc.cache = cache
	balance, err = svc.GetUserBalance(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, 3.5, balance)
	require.Equal(t, balance, cache.filled)
	unavailable := errors.New("read failure")
	svc.userRepo = mergeBalanceReaderStub{err: unavailable}
	_, err = svc.GetUserBalance(ctx, 1)
	require.ErrorIs(t, err, unavailable)
	deps := &billingDeps{billingCacheService: svc}
	p := &postUsageBillingParams{Cost: &CostBreakdown{ActualCost: .000078125}, User: &User{ID: 1}}
	for _, deferred := range []bool{true, false} {
		cache.debited = 0
		result := &UsageBillingApplyResult{Applied: true, BalanceSettlementDeferred: deferred}
		syncBalanceCacheAfterDeduction(ctx, p, deps, result)
		require.Equal(t, .00007813, cache.debited)
	}
	cache.err = unavailable
	cache.debited = 0
	syncBalanceCacheAfterDeduction(ctx, p, deps, &UsageBillingApplyResult{Applied: true})
	require.Equal(t, .00007813, cache.debited)
	require.Equal(t, 1, cache.invalidations)
}
