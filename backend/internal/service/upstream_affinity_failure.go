package service

import (
	"context"
	"slices"
	"sync"
)

type routeUpstreamFailureFlagKey struct{}

type requestRouteState struct {
	mu       sync.Mutex
	failed   bool
	failures map[routeHealthKey]int
	attempt  *requestRouteAttempt
}

type requestRouteAttempt struct {
	health *routeGroupHealth
	model  string
	probes map[int64]*routeProbe
	chosen int64
	stop   func() bool
}

// EnsureRequestUpstreamFailureTracker shares route outcomes across the
// selection, forward and retry contexts of one request.
func EnsureRequestUpstreamFailureTracker(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if requestRoutes(ctx) != nil {
		return ctx
	}
	return context.WithValue(ctx, routeUpstreamFailureFlagKey{}, &requestRouteState{})
}

func requestRoutes(ctx context.Context) *requestRouteState {
	if ctx == nil {
		return nil
	}
	state, _ := ctx.Value(routeUpstreamFailureFlagKey{}).(*requestRouteState)
	return state
}

func requestHasUpstreamFailure(ctx context.Context) bool {
	state := requestRoutes(ctx)
	if state == nil {
		return false
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	return state.failed
}

// The callback commits selection only. Passing zero abandons an unselected
// plan, including probes reserved for candidates rejected by the handler.
func planRequestRoutes(ctx context.Context, health *routeGroupHealth, order []int64, model string) ([]int64, func(int64) bool) {
	state := requestRoutes(ctx)
	if state == nil || health == nil {
		return order, func(id int64) bool { return id > 0 }
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	state.releaseLocked()
	order, probes := health.rank(order, model, state.failures)
	attempt := &requestRouteAttempt{health: health, model: model, probes: probes}
	state.attempt = attempt
	if len(probes) > 0 {
		attempt.stop = context.AfterFunc(ctx, func() {
			state.mu.Lock()
			defer state.mu.Unlock()
			if state.attempt == attempt {
				state.releaseLocked()
			}
		})
	}
	return order, func(id int64) bool {
		state.mu.Lock()
		defer state.mu.Unlock()
		if state.attempt != attempt || attempt.chosen != 0 {
			return false
		}
		if ctx.Err() != nil || id <= 0 || !slices.Contains(order, id) {
			state.releaseLocked()
			return false
		}
		attempt.chosen = id
		for other, probe := range probes {
			if other != id {
				health.release(routeHealthKey{other, model}, probe)
				delete(probes, other)
			}
		}
		return true
	}
}

func (s *requestRouteState) releaseLocked() {
	if a := s.attempt; a != nil {
		if a.stop != nil {
			a.stop()
		}
		for id, probe := range a.probes {
			a.health.release(routeHealthKey{id, a.model}, probe)
		}
		s.attempt = nil
	}
}

// ReleaseRequestRouteProbe abandons a local skip without recording an outcome.
func ReleaseRequestRouteProbe(ctx context.Context) {
	if state := requestRoutes(ctx); state != nil {
		state.mu.Lock()
		defer state.mu.Unlock()
		state.releaseLocked()
	}
}

// MarkRequestUpstreamFailure records a real upstream failure before retrying.
func MarkRequestUpstreamFailure(ctx context.Context) {
	recordRequestRouteOutcome(ctx, true)
}

// MarkRequestUpstreamSuccess records a completed forward before usage is queued.
func MarkRequestUpstreamSuccess(ctx context.Context) {
	recordRequestRouteOutcome(ctx, false)
}

func recordRequestRouteOutcome(ctx context.Context, failed bool) {
	state := requestRoutes(ctx)
	if state == nil {
		return
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	if ctx.Err() != nil {
		state.releaseLocked()
		return
	}
	if failed {
		state.failed = true
	}
	attempt := state.attempt
	if attempt == nil || attempt.chosen == 0 {
		return
	}
	key := routeHealthKey{attempt.chosen, attempt.model}
	if failed {
		if state.failures == nil {
			state.failures = make(map[routeHealthKey]int)
		}
		state.failures[key]++
	}
	attempt.health.record(key, attempt.probes[attempt.chosen], failed)
	delete(attempt.probes, attempt.chosen)
	state.releaseLocked()
}
