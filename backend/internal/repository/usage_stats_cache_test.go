package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

var _ service.UsageLogRepository = (*usageStatsRepository)(nil)

func TestUsageStatsCacheScopesAndIndependentResults(t *testing.T) {
	cache := withUsageStatsCache(nil).cache
	ctx := context.Background()
	id := int64(42)
	disabled := false
	filters := UsageLogFilters{UserID: id}
	key := usageStatsCacheKey{Query: "stats", Filters: filters}
	calls := 0
	load := func(context.Context) ([]int, error) { calls++; return []int{calls}, nil }
	first, err := loadUsageStatsCached(ctx, cache, key, load)
	require.NoError(t, err)
	first[0] = 1000
	again, err := loadUsageStatsCached(ctx, cache, key, load)
	require.NoError(t, err)
	require.Equal(t, []int{1}, again)
	for i, k := range []usageStatsCacheKey{
		{Query: "stats", Filters: UsageLogFilters{UserID: 43}},
		{Query: "stats", Filters: UsageLogFilters{UserID: id, TeamID: &id}},
		{Query: "stats", Filters: UsageLogFilters{UserID: id, PersonalOnly: true}},
		{Query: "stats", Filters: UsageLogFilters{UserID: id, APIKeyID: id}},
		{Query: "stats", Filters: UsageLogFilters{UserID: id, KeyScope: "downstream"}},
		{Query: "stats", Filters: UsageLogFilters{UserID: id, RequestID: "request"}},
		{Query: "stats", Filters: UsageLogFilters{UserID: id, Stream: &disabled}},
		{Query: "models", Filters: filters, Dimension: "requested"},
		{Query: "models", Filters: filters, Dimension: "upstream"},
		{Query: "trend", Filters: filters, End: time.Unix(1, 0)},
		{Query: "trend", Filters: filters, End: time.Unix(2, 0)},
	} {
		got, err := loadUsageStatsCached(ctx, cache, k, load)
		require.NoError(t, err)
		require.Equal(t, []int{i + 2}, got)
	}
	admin := usageStatsCacheKey{Query: "stats"}
	before := calls
	for range 2 {
		_, err := loadUsageStatsCached(ctx, cache, admin, load)
		require.NoError(t, err)
	}
	require.Equal(t, before+2, calls)
}

func TestUsageStatsCacheCanceledWaiterAndRetry(t *testing.T) {
	cache := withUsageStatsCache(nil).cache
	key := usageStatsCacheKey{Query: "stats", Filters: UsageLogFilters{UserID: 1}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started := make(chan struct{})
	finish := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		_, err := loadUsageStatsCached(ctx, cache, key, func(shared context.Context) (int, error) { close(started); <-finish; return 1, shared.Err() })
		done <- err
	}()
	<-started
	cancel()
	err := <-done
	close(finish)
	require.ErrorIs(t, err, context.Canceled)
	failed := errors.New("query error")
	fail := func(context.Context) (int, error) { return 0, failed }
	got, err := loadUsageStatsCached(context.Background(), cache, key, fail)
	require.NoError(t, err)
	require.Equal(t, 1, got)
	key.Filters.UserID = 2
	_, err = loadUsageStatsCached(context.Background(), cache, key, fail)
	require.ErrorIs(t, err, failed)
	got, err = loadUsageStatsCached(context.Background(), cache, key, func(context.Context) (int, error) { return 2, nil })
	require.NoError(t, err)
	require.Equal(t, 2, got)
}

func TestUsageStatsGateProtectsOtherOwners(t *testing.T) {
	gate := newUsageStatsGate(8, 0)
	ctx := context.Background()
	for range 4 {
		release, err := gate.acquire(ctx, "u1")
		require.NoError(t, err)
		defer release()
	}
	_, err := gate.acquire(ctx, "u1")
	require.ErrorIs(t, err, ErrUsageStatsBusy)
	release, err := gate.acquire(ctx, "u2")
	require.NoError(t, err)
	release()
	release()
	require.Len(t, gate.slots, 4)
}

func TestUsageStatsCacheWiredAtRepositoryBoundary(t *testing.T) {
	cached, ok := NewUsageLogRepository(nil, nil).(*usageStatsRepository)
	require.True(t, ok)
	require.NotNil(t, cached.cache.gate)
	require.NotNil(t, cached.usageLogRepository)
}
