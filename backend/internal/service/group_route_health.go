package service

import (
	"cmp"
	"slices"
	"sync"
	"time"
)

const (
	routeHealthWindow       = time.Minute
	routeHealthCooldownBase = 15 * time.Second
	routeHealthCooldownCap  = 5 * time.Minute
	routeHealthProbeTimeout = time.Minute
	routeHealthMaxEntries   = 5000
	routeHealthMaxEvents    = 64
)

type routeHealthKey struct {
	groupID int64
	model   string
}

type routeHealthEvent struct {
	at     time.Time
	failed bool
}

// Each claim has a distinct identity, even after expiry and replacement.
type routeProbe struct{ expires time.Time }

type routeHealthEntry struct {
	events   []routeHealthEvent
	cooldown time.Duration
	until    time.Time
	probe    *routeProbe
}

type routeGroupHealth struct {
	mu      sync.Mutex
	entries map[routeHealthKey]*routeHealthEntry
	now     func() time.Time
}

var defaultRouteHealth = newRouteGroupHealth(time.Now)

func newRouteGroupHealth(now func() time.Time) *routeGroupHealth {
	return &routeGroupHealth{entries: make(map[routeHealthKey]*routeHealthEntry), now: now}
}

// Preserve the existing score and session order within each tier. Cooling
// groups are fallback candidates, but a live probe is exclusive.
func (h *routeGroupHealth) rank(order []int64, model string, failed map[routeHealthKey]int) ([]int64, map[int64]*routeProbe) {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.now()
	var probes map[int64]*routeProbe
	var cooling map[int64]time.Time
	out := order[:0]
	for _, id := range order {
		entry := h.entries[routeHealthKey{id, model}]
		if entry != nil && entry.cooldown > 0 {
			switch {
			case now.Before(entry.until):
				if cooling == nil {
					cooling = make(map[int64]time.Time)
				}
				cooling[id] = entry.until
			case entry.probe != nil && now.Before(entry.probe.expires):
				continue
			default:
				if probes == nil {
					probes = make(map[int64]*routeProbe)
				}
				entry.probe = &routeProbe{expires: now.Add(routeHealthProbeTimeout)}
				probes[id] = entry.probe
			}
		}
		out = append(out, id)
	}
	if len(failed) > 0 || len(cooling) > 0 {
		slices.SortStableFunc(out, func(a, b int64) int {
			if n := cmp.Compare(failed[routeHealthKey{a, model}], failed[routeHealthKey{b, model}]); n != 0 {
				return n
			}
			return cooling[a].Compare(cooling[b])
		})
	}
	return out, probes
}

func (h *routeGroupHealth) release(key routeHealthKey, probe *routeProbe) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if entry := h.entries[key]; entry != nil && entry.probe == probe {
		entry.probe = nil
	}
}

func (h *routeGroupHealth) record(key routeHealthKey, probe *routeProbe, failed bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.now()
	entry := h.entries[key]
	if probe != nil {
		if entry == nil || entry.probe != probe || !now.Before(probe.expires) {
			return
		}
		entry.probe = nil
		if failed {
			entry.cooldown = min(2*entry.cooldown, routeHealthCooldownCap)
			entry.until = now.Add(entry.cooldown)
			return
		}
		*entry = routeHealthEntry{}
	} else if entry != nil && entry.cooldown > 0 {
		// A late forward or a fallback during cooldown cannot settle a probe.
		return
	}
	if entry == nil {
		if len(h.entries) >= routeHealthMaxEntries && !h.evict(now) {
			return
		}
		entry = &routeHealthEntry{}
		h.entries[key] = entry
	}
	if entry.addEvent(now, failed) {
		entry.cooldown = routeHealthCooldownBase
		entry.until = now.Add(entry.cooldown)
	}
}

// Called under h.mu. Preserve active cooldowns and probes under key churn.
func (h *routeGroupHealth) evict(now time.Time) bool {
	var oldest routeHealthKey
	var at time.Time
	for key, entry := range h.entries {
		if now.Before(entry.until) || (entry.probe != nil && now.Before(entry.probe.expires)) {
			continue
		}
		last := entry.events[len(entry.events)-1].at
		if at.IsZero() || last.Before(at) {
			oldest, at = key, last
		}
	}
	if at.IsZero() {
		return false
	}
	delete(h.entries, oldest)
	return true
}

// Trip on three consecutive failures, or at least half of six or more
// attempts in the last minute. Include successes before the first failure.
func (e *routeHealthEntry) addEvent(now time.Time, failed bool) bool {
	for len(e.events) > 0 && (len(e.events) >= routeHealthMaxEvents || now.Sub(e.events[0].at) >= routeHealthWindow) {
		e.events = e.events[1:]
	}
	e.events = append(e.events, routeHealthEvent{now, failed})
	if !failed {
		return false
	}
	var failures, streak int
	for _, event := range e.events {
		if event.failed {
			failures++
			streak++
		} else {
			streak = 0
		}
	}
	return streak >= 3 || (len(e.events) >= 6 && 2*failures >= len(e.events))
}
