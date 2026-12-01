package repository

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestCharityCache_DailyCostsConcurrencyAndRPM(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })

	cache := NewCharityCache(rdb)
	ctx := context.Background()

	// 1. 每日分组折前费用：未初始化时 miss，初始化后原子累加
	_, hit, err := cache.GetDailyGroupCosts(ctx, "2026-11-28")
	require.NoError(t, err)
	require.False(t, hit)

	require.NoError(t, cache.SetDailyGroupCosts(ctx, "2026-11-28", map[int64]float64{10: 12.5}))
	require.NoError(t, cache.IncrDailyGroupCost(ctx, "2026-11-28", 10, 2.25))
	require.NoError(t, cache.IncrDailyGroupCost(ctx, "2026-11-28", 20, 0.75))

	costs, hit, err := cache.GetDailyGroupCosts(ctx, "2026-11-28")
	require.NoError(t, err)
	require.True(t, hit)
	require.InDelta(t, 14.75, costs[10], 1e-6)
	require.InDelta(t, 0.75, costs[20], 1e-6)

	// 2. 单 IP 日消耗缓存
	require.NoError(t, cache.SetDailyIPCost(ctx, "2026-11-28", "10.0.0.1", 1.0))
	require.NoError(t, cache.IncrDailyIPCost(ctx, "2026-11-28", "10.0.0.1", 0.5))
	ipCost, hit, err := cache.GetDailyIPCost(ctx, "2026-11-28", "10.0.0.1")
	require.NoError(t, err)
	require.True(t, hit)
	require.InDelta(t, 1.5, ipCost, 1e-6)

	// 3. 并发租约（全局 2、分组 1、单 IP 2）
	ok, reason, err := cache.AcquireConcurrencySlots(ctx, "req-1", 2, 10, 1, "10.0.0.1", 2, 0, 0)
	require.NoError(t, err)
	require.True(t, ok)
	require.Empty(t, reason)

	// 同分组上限 1 → 拒绝且不泄漏全局/IP 租约
	ok, reason, err = cache.AcquireConcurrencySlots(ctx, "req-2", 2, 10, 1, "10.0.0.1", 2, 0, 0)
	require.NoError(t, err)
	require.False(t, ok)
	require.Equal(t, "group", reason)

	// 另一分组 20 可获取第 2 个全局并发槽
	ok, reason, err = cache.AcquireConcurrencySlots(ctx, "req-3", 2, 20, 2, "10.0.0.1", 2, 0, 0)
	require.NoError(t, err)
	require.True(t, ok)
	require.Empty(t, reason)

	live, err := cache.GetLiveConcurrency(ctx, []int64{10, 20})
	require.NoError(t, err)
	require.Equal(t, 2, live.Global)
	require.Equal(t, 1, live.ByGroup[10])
	require.Equal(t, 1, live.ByGroup[20])

	// 释放 req-1 后，分组 10 恢复可进入
	require.NoError(t, cache.ReleaseConcurrencySlots(ctx, "req-1", 10, "10.0.0.1", 0))
	ok, _, err = cache.AcquireConcurrencySlots(ctx, "req-4", 2, 10, 1, "10.0.0.2", 2, 0, 0)
	require.NoError(t, err)
	require.True(t, ok)

	// 4. 单 IP 滑动窗口 RPM
	ok, err = cache.CheckAndIncrIPRPM(ctx, "10.0.0.9", 2)
	require.NoError(t, err)
	require.True(t, ok)
	ok, err = cache.CheckAndIncrIPRPM(ctx, "10.0.0.9", 2)
	require.NoError(t, err)
	require.True(t, ok)
	ok, err = cache.CheckAndIncrIPRPM(ctx, "10.0.0.9", 2)
	require.NoError(t, err)
	require.False(t, ok)
}

func TestCharityCache_ConfiguredLimitsRequireRedis(t *testing.T) {
	cache := NewCharityCache(nil)
	ctx := context.Background()
	allowed, err := cache.CheckAndIncrIPRPM(ctx, "10.0.0.1", 1)
	require.Error(t, err)
	require.False(t, allowed)
	acquired, _, err := cache.AcquireConcurrencySlots(ctx, "req", 1, 10, 0, "10.0.0.1", 0, 0, 0)
	require.Error(t, err)
	require.False(t, acquired)
	acquired, _, err = cache.AcquireConcurrencySlots(ctx, "req", 0, 10, 0, "10.0.0.1", 0, 0, 0)
	require.NoError(t, err)
	require.True(t, acquired)
}

func TestCharityCache_AccountConcurrency(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	cache := NewCharityCache(rdb)
	ctx := context.Background()

	const accountID int64 = 21
	acquired, _, err := cache.AcquireConcurrencySlots(ctx, "first", 3, 10, 1, "10.0.0.1", 1, accountID, 1)
	require.NoError(t, err)
	require.True(t, acquired)

	acquired, reason, err := cache.AcquireConcurrencySlots(ctx, "second", 3, 11, 1, "10.0.0.2", 1, accountID, 1)
	require.NoError(t, err)
	require.False(t, acquired)
	require.Equal(t, "account", reason)
	require.NoError(t, rdb.ZAdd(ctx, charityAccountConcKey(22),
		redis.Z{Score: float64(time.Now().Add(-charityConcurrencySlotTT - time.Second).UnixMilli()), Member: "expired"}).Err())

	counts, err := cache.GetLiveAccountConcurrencies(ctx, []int64{accountID, 22, accountID})
	require.NoError(t, err)
	require.Equal(t, map[int64]int{accountID: 1, 22: 0}, counts)
	live, err := cache.GetLiveConcurrency(ctx, []int64{10, 11})
	require.NoError(t, err)
	require.Equal(t, 1, live.Global)
	require.Zero(t, live.ByGroup[11])
	ipCount, err := cache.GetLiveIPConcurrency(ctx, "10.0.0.2")
	require.NoError(t, err)
	require.Zero(t, ipCount)

	require.NoError(t, cache.ReleaseConcurrencySlots(ctx, "first", 10, "10.0.0.1", accountID))
	require.NoError(t, cache.ReleaseConcurrencySlots(ctx, "first", 10, "10.0.0.1", accountID))
	count, err := cache.GetLiveAccountConcurrency(ctx, accountID)
	require.NoError(t, err)
	require.Zero(t, count)

	acquired, _, err = cache.AcquireConcurrencySlots(ctx, "unlimited", 0, 11, 0, "", 0, accountID, 0)
	require.NoError(t, err)
	require.True(t, acquired)
	count, err = cache.GetLiveAccountConcurrency(ctx, accountID)
	require.NoError(t, err)
	require.Equal(t, 1, count)
}

func TestCharityCache_AccountRateLimits(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	cache := NewCharityCache(rdb)
	ctx := context.Background()

	const limit = 3
	var admitted atomic.Int32
	var group sync.WaitGroup
	errs := make(chan error, 12)
	for i := 0; i < cap(errs); i++ {
		group.Go(func() {
			ok, err := cache.CheckAndIncrAccountRPM(ctx, 21, limit)
			errs <- err
			if ok {
				admitted.Add(1)
			}
		})
	}
	group.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
	require.EqualValues(t, limit, admitted.Load())
	ok, err := cache.CheckAndIncrAccountRPM(ctx, 22, limit)
	require.NoError(t, err)
	require.True(t, ok)

	window := time.Hour
	for i := 0; i < 2; i++ {
		ok, err = cache.CheckAndIncrKeyResetRateLimit(ctx, 21, 1, window)
		require.NoError(t, err)
		require.Equal(t, i == 0, ok)
	}
	mr.FastForward(window)
	ok, err = cache.CheckAndIncrKeyResetRateLimit(ctx, 21, 1, window)
	require.NoError(t, err)
	require.True(t, ok)
}

func TestCharityCache_OAuthValuesAreSingleUse(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	cache := NewCharityCache(rdb)
	ctx := context.Background()

	require.NoError(t, cache.SaveOAuthState(ctx, "token", "state", time.Minute))
	require.NoError(t, cache.SaveOAuthTicket(ctx, "token", "ticket", time.Minute))
	var group sync.WaitGroup
	results := make(chan string, 8)
	errs := make(chan error, cap(results))
	for i := 0; i < cap(results); i++ {
		group.Go(func() {
			value, err := cache.ConsumeOAuthState(ctx, "token")
			results <- value
			errs <- err
		})
	}
	group.Wait()
	close(errs)
	close(results)
	var consumed []string
	for err := range errs {
		require.NoError(t, err)
	}
	for value := range results {
		if value != "" {
			consumed = append(consumed, value)
		}
	}
	require.Equal(t, []string{"state"}, consumed)
	value, err := cache.ConsumeOAuthTicket(ctx, "token")
	require.NoError(t, err)
	require.Equal(t, "ticket", value)
	value, err = cache.ConsumeOAuthTicket(ctx, "token")
	require.NoError(t, err)
	require.Empty(t, value)
	require.NoError(t, cache.SaveOAuthTicket(ctx, "expires", "ticket", time.Second))
	mr.FastForward(time.Second)
	value, err = cache.ConsumeOAuthTicket(ctx, "expires")
	require.NoError(t, err)
	require.Empty(t, value)
}

func TestCharityCache_SessionExpiryDeleteAndRevoke(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	cache := NewCharityCache(rdb)
	ctx := context.Background()
	assertSession := func(hash string, expected int64) {
		t.Helper()
		id, err := cache.GetSession(ctx, hash)
		require.NoError(t, err)
		require.Equal(t, expected, id)
	}

	for i := 1; i <= 2; i++ {
		require.NoError(t, cache.CreateSession(ctx, fmt.Sprintf("long%d", i), 21, time.Hour))
	}
	require.NoError(t, cache.CreateSession(ctx, "short", 21, time.Minute))
	require.NoError(t, cache.CreateSession(ctx, "other", 22, time.Hour))
	require.Error(t, cache.CreateSession(ctx, "long1", 22, time.Hour))
	assertSession("long1", 21)
	require.NoError(t, cache.DeleteSession(ctx, "long1"))
	require.NoError(t, cache.DeleteSession(ctx, "long1"))
	assertSession("long1", 0)
	mr.FastForward(time.Minute)
	assertSession("short", 0)
	require.NoError(t, cache.CreateSession(ctx, "short", 22, time.Hour))
	require.NoError(t, cache.RevokeAccountSessions(ctx, 21))
	assertSession("long2", 0)
	assertSession("short", 22)
	assertSession("other", 22)
}
