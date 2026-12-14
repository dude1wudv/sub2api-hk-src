package service

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type routeTestBinding struct{ id int64 }

func (b *routeTestBinding) GetRouteGroup(context.Context, int64, string, string) (int64, error) {
	return b.id, nil
}

func (b *routeTestBinding) SetRouteGroup(_ context.Context, _ int64, _, _ string, id int64, _ time.Duration) error {
	b.id = id
	return nil
}

func testRouteOrder(ctx context.Context, deps routeGroupDeps, model string, ids ...int64) ([]int64, func(int64)) {
	key := &APIKey{ID: 42}
	var candidates []*APIKey
	for _, id := range ids {
		group := &Group{ID: id, Status: StatusActive, RateMultiplier: 1}
		candidates = append(candidates, &APIKey{GroupID: &group.ID, Group: group})
	}
	keys, choose := orderSmartRoutingCandidates(ctx, deps, key, candidates, model, "session")
	var order []int64
	for _, candidate := range keys {
		order = append(order, *candidate.GroupID)
	}
	return order, choose
}

func TestRouteHealthSharedGatewayRanking(t *testing.T) {
	model := "test-route-health-shared"
	var candidates []*APIKey
	for i, rate := range []float64{10, 1, 10} {
		group := &Group{ID: int64(901 + i), Status: StatusActive, RateMultiplier: rate}
		candidates = append(candidates, &APIKey{GroupID: &group.ID, Group: group})
	}
	t.Cleanup(func() {
		defaultRouteHealth.mu.Lock()
		defer defaultRouteHealth.mu.Unlock()
		delete(defaultRouteHealth.entries, routeHealthKey{902, model})
	})
	gateway := &GatewayService{}
	openAI := &OpenAIGatewayService{}
	for range 3 {
		ctx := EnsureRequestUpstreamFailureTracker(t.Context())
		order, choose := gateway.PlanSmartRoutingCandidates(ctx, candidates[0], candidates, model, "")
		require.Same(t, candidates[1], order[0])
		choose(902)
		MarkRequestUpstreamFailure(ctx)
	}
	ctx := EnsureRequestUpstreamFailureTracker(t.Context())
	order, _ := openAI.PlanSmartRoutingCandidates(ctx, candidates[0], candidates, model, "")
	require.Equal(t, []*APIKey{candidates[0], candidates[2], candidates[1]}, order)
	// With just two groups, HK's priority term outweighs the price difference.
	order, _ = openAI.PlanSmartRoutingCandidates(ctx, candidates[0], candidates[:2], "another-model", "")
	require.Same(t, candidates[0], order[0])
}

func TestRouteHealthRetryAndSession(t *testing.T) {
	binding := &routeTestBinding{id: 2}
	deps := routeGroupDeps{health: newRouteGroupHealth(time.Now), bindings: binding}
	ctx := EnsureRequestUpstreamFailureTracker(t.Context())
	order, choose := testRouteOrder(ctx, deps, " M ", 1, 2, 3)
	require.Equal(t, []int64{2, 1, 3}, order)
	choose(2)
	MarkRequestUpstreamFailure(ctx)
	MarkRequestUpstreamFailure(ctx)
	MarkRequestUpstreamSuccess(ctx)
	ctx = EnsureRequestUpstreamFailureTracker(WithRouteSessionHash(ctx, "session"))
	order, choose = testRouteOrder(ctx, deps, "m", 1, 2, 3)
	require.Equal(t, []int64{1, 3, 2}, order)
	choose(1)
	MarkRequestUpstreamFailure(ctx)
	order, choose = testRouteOrder(ctx, deps, "m", 1, 2, 3)
	require.Equal(t, []int64{3, 1, 2}, order)
	choose(3)
	MarkRequestUpstreamSuccess(ctx)
	require.Equal(t, int64(3), binding.id)
	require.Len(t, deps.health.entries[routeHealthKey{2, "m"}].events, 1)

	fresh := EnsureRequestUpstreamFailureTracker(t.Context())
	order, _ = testRouteOrder(fresh, deps, "m", 1, 2, 3)
	require.Equal(t, []int64{3, 1, 2}, order)
}

func TestRouteHealthCooldownAndRecovery(t *testing.T) {
	now := time.Now()
	health := newRouteGroupHealth(func() time.Time { return now })
	deps := routeGroupDeps{health: health, bindings: &routeTestBinding{id: 1}}
	plan := func(model string) (context.Context, []int64) {
		ctx := EnsureRequestUpstreamFailureTracker(t.Context())
		order, choose := testRouteOrder(ctx, deps, model, 1, 2)
		choose(order[0])
		return ctx, order
	}
	for range 3 {
		ctx, order := plan(" M ")
		require.Equal(t, int64(1), order[0])
		MarkRequestUpstreamFailure(ctx)
	}
	for _, seconds := range []int{15, 30, 60, 120, 240, 300, 300} {
		now = now.Add(time.Duration(seconds)*time.Second - time.Millisecond)
		_, order := plan("other")
		require.Equal(t, []int64{1, 2}, order)
		order, abandon := testRouteOrder(EnsureRequestUpstreamFailureTracker(t.Context()), deps, "m", 1, 2)
		require.Equal(t, []int64{2, 1}, order)
		abandon(0)
		now = now.Add(time.Millisecond)
		probe, order := plan("m")
		require.Equal(t, []int64{1, 2}, order)
		order, abandon = testRouteOrder(EnsureRequestUpstreamFailureTracker(t.Context()), deps, "m", 1, 2)
		require.Equal(t, []int64{2}, order)
		abandon(0)
		MarkRequestUpstreamFailure(probe)
	}
	now = now.Add(5 * time.Minute)
	probe, _ := plan("m")
	MarkRequestUpstreamSuccess(probe)
	for range 2 {
		_, order := plan("m")
		require.Equal(t, []int64{1, 2}, order)
	}
}

func TestRouteHealthWindowAndFallback(t *testing.T) {
	now := time.Now()
	health := newRouteGroupHealth(func() time.Time { return now })
	key := routeHealthKey{2, "m"}
	for _, failed := range []bool{true, true, false, true, false} {
		health.record(key, nil, failed)
	}
	require.Zero(t, health.entries[key].cooldown)
	health.record(key, nil, true)
	require.Equal(t, 15*time.Second, health.entries[key].cooldown)
	now = now.Add(time.Second)
	for range 3 {
		health.record(routeHealthKey{1, "m"}, nil, true)
	}
	ctx := EnsureRequestUpstreamFailureTracker(t.Context())
	order, choose := testRouteOrder(ctx, routeGroupDeps{health: health}, "m", 1, 2)
	require.Equal(t, []int64{2, 1}, order)
	choose(2)
	MarkRequestUpstreamFailure(ctx)
	order, _ = testRouteOrder(ctx, routeGroupDeps{health: health}, "m", 1, 2)
	require.Equal(t, []int64{1, 2}, order)

	key = routeHealthKey{3, "m"}
	health.record(key, nil, true)
	health.record(key, nil, true)
	now = now.Add(time.Minute)
	health.record(key, nil, true)
	require.Zero(t, health.entries[key].cooldown)
	require.Len(t, health.entries[key].events, 1)
}

func TestRouteHealthConcurrentProbeAndExpiry(t *testing.T) {
	now := time.Now()
	health := newRouteGroupHealth(func() time.Time { return now })
	key := routeHealthKey{1, "m"}
	for range 3 {
		health.record(key, nil, true)
	}
	now = now.Add(15 * time.Second)
	const callers = 32
	owners := make(chan context.Context, callers)
	var wg sync.WaitGroup
	for range callers {
		wg.Go(func() {
			ctx := EnsureRequestUpstreamFailureTracker(t.Context())
			order, choose := testRouteOrder(ctx, routeGroupDeps{health: health}, "m", 1)
			if len(order) > 0 {
				choose(1)
				owners <- ctx
			}
		})
	}
	wg.Wait()
	require.Len(t, owners, 1)
	stale := <-owners
	now = now.Add(time.Minute)
	current := EnsureRequestUpstreamFailureTracker(t.Context())
	order, choose := testRouteOrder(current, routeGroupDeps{health: health}, "m", 1)
	require.Equal(t, []int64{1}, order)
	choose(1)
	MarkRequestUpstreamSuccess(stale)
	health.record(key, nil, false)
	order, _ = testRouteOrder(EnsureRequestUpstreamFailureTracker(t.Context()), routeGroupDeps{health: health}, "m", 1)
	require.Empty(t, order)
	MarkRequestUpstreamFailure(current)
	require.Equal(t, 30*time.Second, health.entries[key].cooldown)
}

func TestRouteHealthReleaseUnusedAndCancelledProbes(t *testing.T) {
	now := time.Now()
	health := newRouteGroupHealth(func() time.Time { return now })
	for _, id := range []int64{1, 2} {
		for range 3 {
			health.record(routeHealthKey{id, "m"}, nil, true)
		}
	}
	now = now.Add(15 * time.Second)
	plan := func(ctx context.Context) ([]int64, func(int64)) {
		return testRouteOrder(ctx, routeGroupDeps{health: health}, "m", 1, 2)
	}
	ctx, cancel := context.WithCancel(EnsureRequestUpstreamFailureTracker(t.Context()))
	defer cancel()
	_, choose := plan(ctx)
	choose(1)
	choose(0) // deferred cleanup after successful selection
	other := EnsureRequestUpstreamFailureTracker(t.Context())
	order, abandon := plan(other)
	require.Equal(t, []int64{2}, order)
	abandon(0)
	cancel()
	require.Eventually(t, func() bool {
		order, abandon := plan(other)
		abandon(0)
		return len(order) == 2
	}, time.Second, time.Millisecond)
	_, choose = plan(other)
	choose(2)
	ReleaseRequestRouteProbe(other)
	order, abandon = plan(EnsureRequestUpstreamFailureTracker(t.Context()))
	require.Equal(t, []int64{1, 2}, order)
	abandon(0)
}
