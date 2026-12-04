// Adapted from kiss-kedaya/sub2api (#633), LGPL-3.0-or-later.
package service

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"
)

// Smart routing picks among the groups bound to an API key. This file keeps the
// channel monitor's numbers (success rate, cache rate, first-token time) per group
// and per model in a cached snapshot, so choosing a group never waits on the
// monitor query. How the numbers, the group's price and the user's own order are
// combined is in group_route_plan.go.
const (
	groupRouteQualityNeutralScore = 0.5
	groupRouteQualityTTL          = 2 * time.Minute
	groupRouteQualityWindow       = time.Hour
	groupRouteQualityBucket       = 5 * time.Minute
	groupRouteQualityMinSamples   = int64(20)
	groupRouteQualityTTFTTargetMs = 5000.0
	groupRouteQualityWeightSum    = 0.5 + 0.3 + 0.2
)

// GroupRouteQuality is the monitor's aggregate for one group, either for one
// model (Model set) or across all of the group's models (Model empty).
type GroupRouteQuality struct {
	GroupID     int64
	Model       string
	SuccessRate float64
	CacheRate   float64
	TTFTMs      float64
	Samples     int64
	Score       float64
}

// GroupRouteQualitySnapshot is everything the monitor knows about one group.
type GroupRouteQualitySnapshot struct {
	Overall GroupRouteQuality
	// ByModel is keyed by normalizeRouteModel(model).
	ByModel map[string]GroupRouteQuality
}

// lookup returns the numbers to judge `model` by: the group's own numbers for
// that model when there are enough samples, else the group-wide ones, else
// nothing (the caller treats the group as unknown, which scores neutral).
func (s GroupRouteQualitySnapshot) lookup(model string) (GroupRouteQuality, bool) {
	if q, ok := s.ByModel[normalizeRouteModel(model)]; ok && q.Samples >= groupRouteQualityMinSamples {
		return q, true
	}
	if s.Overall.Samples >= groupRouteQualityMinSamples {
		return s.Overall, true
	}
	return GroupRouteQuality{}, false
}

func normalizeRouteModel(model string) string {
	return strings.ToLower(strings.TrimSpace(model))
}

// GroupRouteQualitySource loads the latest quality snapshot for all groups.
type GroupRouteQualitySource interface {
	Snapshot(ctx context.Context) (map[int64]GroupRouteQualitySnapshot, error)
}

// GroupRouteQualityCache keeps the last successful snapshot and refreshes it in
// the background. Callers never block on the monitor query.
type GroupRouteQualityCache struct {
	source GroupRouteQualitySource
	ttl    time.Duration
	now    func() time.Time

	mu          sync.Mutex
	snapshot    map[int64]GroupRouteQualitySnapshot
	fetchedAt   time.Time
	lastAttempt time.Time
	refreshing  bool
	lastErr     error
}

func NewGroupRouteQualityCache(source GroupRouteQualitySource) *GroupRouteQualityCache {
	return &GroupRouteQualityCache{
		source:   source,
		ttl:      groupRouteQualityTTL,
		now:      time.Now,
		snapshot: map[int64]GroupRouteQualitySnapshot{},
	}
}

func (c *GroupRouteQualityCache) clock() time.Time {
	if c == nil || c.now == nil {
		return time.Now()
	}
	return c.now()
}

// Current returns the latest snapshot (nil when there is no monitor) and starts a
// background refresh when it is stale. The returned map is never modified after it
// is published, so callers may read it without holding any lock.
func (c *GroupRouteQualityCache) Current(ctx context.Context) map[int64]GroupRouteQualitySnapshot {
	if c == nil || c.source == nil {
		return nil
	}
	c.ensureAsync(ctx)
	c.mu.Lock()
	snapshot := c.snapshot
	c.mu.Unlock()
	return snapshot
}

// Scores returns one overall score per requested group for backwards compatibility.
func (c *GroupRouteQualityCache) Scores(ctx context.Context, groupIDs []int64) map[int64]float64 {
	scores := make(map[int64]float64, len(groupIDs))
	for _, id := range groupIDs {
		scores[id] = groupRouteQualityNeutralScore
	}
	snapshot := c.Current(ctx)
	if len(snapshot) == 0 || len(groupIDs) == 0 {
		return scores
	}
	for _, id := range groupIDs {
		if snap, ok := snapshot[id]; ok {
			scores[id] = scoreGroupRouteQuality(snap.Overall.SuccessRate, snap.Overall.CacheRate, snap.Overall.TTFTMs, snap.Overall.Samples)
		}
	}
	return scores
}

// Refresh loads a new snapshot; a failed load keeps the previous one.
func (c *GroupRouteQualityCache) Refresh(ctx context.Context) error {
	if c == nil || c.source == nil {
		return nil
	}
	c.mu.Lock()
	if c.refreshing {
		c.mu.Unlock()
		return nil
	}
	c.refreshing = true
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		c.refreshing = false
		c.mu.Unlock()
	}()

	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	snapshot, err := c.source.Snapshot(ctx)
	if err != nil {
		c.mu.Lock()
		c.lastErr = err
		c.mu.Unlock()
		return err
	}
	c.mu.Lock()
	c.snapshot = snapshot
	c.fetchedAt = c.clock()
	c.lastErr = nil
	c.mu.Unlock()
	return nil
}

func (c *GroupRouteQualityCache) ensureAsync(ctx context.Context) {
	if c == nil || c.source == nil {
		return
	}
	now := c.clock()
	c.mu.Lock()
	fresh := !c.fetchedAt.IsZero() && now.Sub(c.fetchedAt) < c.ttl
	busy := c.refreshing
	retryBlocked := !c.lastAttempt.IsZero() && now.Sub(c.lastAttempt) < 30*time.Second
	if fresh || busy || retryBlocked {
		c.mu.Unlock()
		return
	}
	// Record the attempt before spawning so a failing source cannot start one
	// refresh per request when the monitor is disabled or unreachable.
	c.lastAttempt = now
	c.mu.Unlock()
	fetchCtx := context.Background()
	if ctx != nil {
		fetchCtx = context.WithoutCancel(ctx)
	}
	go func() { _ = c.Refresh(fetchCtx) }()
}

// scoreGroupRouteQuality blends the three monitor signals into 0..1.
func scoreGroupRouteQuality(successRate, cacheRate, ttftMs float64, samples int64) float64 {
	if samples < groupRouteQualityMinSamples {
		return groupRouteQualityNeutralScore
	}
	success := clampUnit(successRate)
	cache := clampUnit(cacheRate)
	ttft := 1.0
	if ttftMs > 0 {
		ttft = clampUnit(1 - ttftMs/groupRouteQualityTTFTTargetMs)
	}
	return clampUnit((0.5*success + 0.3*cache + 0.2*ttft) / groupRouteQualityWeightSum)
}

func clampUnit(value float64) float64 {
	switch {
	case value < 0:
		return 0
	case value > 1:
		return 1
	default:
		return value
	}
}

// channelMonitorRouteQualitySource adapts the channel-monitor matrix into the
// cache's per-group & per-model snapshot type.
type channelMonitorRouteQualitySource struct {
	monitor *ChannelMonitorV2Service
	now     func() time.Time
}

func NewChannelMonitorRouteQualitySource(monitor *ChannelMonitorV2Service) GroupRouteQualitySource {
	return &channelMonitorRouteQualitySource{monitor: monitor, now: time.Now}
}

func (s *channelMonitorRouteQualitySource) clock() time.Time {
	if s != nil && s.now != nil {
		return s.now().UTC()
	}
	return time.Now().UTC()
}

func (s *channelMonitorRouteQualitySource) Snapshot(ctx context.Context) (map[int64]GroupRouteQualitySnapshot, error) {
	if s == nil || s.monitor == nil {
		return map[int64]GroupRouteQualitySnapshot{}, nil
	}
	end := s.clock().Truncate(groupRouteQualityBucket).Add(groupRouteQualityBucket)
	filter := ChannelMonitorV2Filter{
		Start:  end.Add(-groupRouteQualityWindow),
		End:    end,
		Bucket: groupRouteQualityBucket,
	}
	matrix, err := s.monitor.Matrix(ctx, filter, ChannelMonitorV2GroupByPlatformGroupModel, true)
	if err != nil {
		return nil, err
	}
	if matrix == nil || len(matrix.Items) == 0 {
		return map[int64]GroupRouteQualitySnapshot{}, nil
	}
	return aggregateRouteQualityRows(matrix.Items), nil
}

// aggregateRouteQualityRows turns group x model monitor rows into per-group
// snapshots. Group-wide rates are request-count weighted averages of the model rows.
func aggregateRouteQualityRows(rows []ChannelMonitorV2MatrixRow) map[int64]GroupRouteQualitySnapshot {
	type sums struct {
		requests             int64
		success, cache, ttft float64
		ttftRequests         int64
		models               map[string]GroupRouteQuality
	}
	acc := map[int64]*sums{}
	for _, row := range rows {
		if row.GroupID == nil || *row.GroupID <= 0 {
			continue
		}
		n := row.Metrics.RequestCount
		if n <= 0 {
			continue
		}
		id := *row.GroupID
		s := acc[id]
		if s == nil {
			s = &sums{models: map[string]GroupRouteQuality{}}
			acc[id] = s
		}
		quality := GroupRouteQuality{
			GroupID:     id,
			Model:       normalizeRouteModel(row.Model),
			SuccessRate: row.Metrics.SuccessRate,
			CacheRate:   row.Metrics.CacheRate,
			Samples:     n,
		}
		if row.Metrics.TTFT.P50Ms != nil {
			quality.TTFTMs = float64(*row.Metrics.TTFT.P50Ms)
		}
		quality.Score = scoreGroupRouteQuality(quality.SuccessRate, quality.CacheRate, quality.TTFTMs, quality.Samples)
		s.requests += n
		s.success += quality.SuccessRate * float64(n)
		s.cache += quality.CacheRate * float64(n)
		if quality.TTFTMs > 0 {
			s.ttft += quality.TTFTMs * float64(n)
			s.ttftRequests += n
		}
		if quality.Model != "" {
			if prev, exists := s.models[quality.Model]; exists {
				total := prev.Samples + n
				prev.SuccessRate = (prev.SuccessRate*float64(prev.Samples) + quality.SuccessRate*float64(n)) / float64(total)
				prev.CacheRate = (prev.CacheRate*float64(prev.Samples) + quality.CacheRate*float64(n)) / float64(total)
				if prev.TTFTMs > 0 && quality.TTFTMs > 0 {
					prev.TTFTMs = (prev.TTFTMs*float64(prev.Samples) + quality.TTFTMs*float64(n)) / float64(total)
				} else if quality.TTFTMs > 0 {
					prev.TTFTMs = quality.TTFTMs
				}
				prev.Samples = total
				prev.Score = scoreGroupRouteQuality(prev.SuccessRate, prev.CacheRate, prev.TTFTMs, prev.Samples)
				s.models[quality.Model] = prev
			} else {
				s.models[quality.Model] = quality
			}
		}
	}

	out := make(map[int64]GroupRouteQualitySnapshot, len(acc))
	for id, s := range acc {
		overall := GroupRouteQuality{
			GroupID:     id,
			SuccessRate: s.success / float64(s.requests),
			CacheRate:   s.cache / float64(s.requests),
			Samples:     s.requests,
		}
		if s.ttftRequests > 0 {
			overall.TTFTMs = s.ttft / float64(s.ttftRequests)
		}
		overall.Score = scoreGroupRouteQuality(overall.SuccessRate, overall.CacheRate, overall.TTFTMs, overall.Samples)
		out[id] = GroupRouteQualitySnapshot{
			Overall: overall,
			ByModel: s.models,
		}
	}
	return out
}

var (
	defaultRouteQualityMu  sync.RWMutex
	defaultRouteQualitySvc *GroupRouteQualityCache
)

// SetDefaultGroupRouteQualityCache lets the application wiring publish the
// monitor-backed cache without threading it through every constructor.
func SetDefaultGroupRouteQualityCache(cache *GroupRouteQualityCache) {
	defaultRouteQualityMu.Lock()
	defaultRouteQualitySvc = cache
	defaultRouteQualityMu.Unlock()
}

func DefaultGroupRouteQualityCache() *GroupRouteQualityCache {
	defaultRouteQualityMu.RLock()
	defer defaultRouteQualityMu.RUnlock()
	return defaultRouteQualitySvc
}

// orderGroupIDsByQuality sorts candidates by score, highest first, keeping the
// original order for ties and unknown groups. It never removes a group.
func orderGroupIDsByQuality(scores map[int64]float64, groupIDs []int64) []int64 {
	if len(groupIDs) < 2 || len(scores) == 0 {
		return groupIDs
	}
	out := append([]int64(nil), groupIDs...)
	sort.SliceStable(out, func(i, j int) bool {
		return scores[out[i]] > scores[out[j]]
	})
	return out
}

func (s *GatewayService) SetRouteQualityCache(cache *GroupRouteQualityCache) {
	if s != nil {
		s.routeQuality = cache
	}
}

func (s *GatewayService) groupRouteQualityCache() *GroupRouteQualityCache {
	if s != nil && s.routeQuality != nil {
		return s.routeQuality
	}
	return DefaultGroupRouteQualityCache()
}

func orderGroupIDsByQualityWithCache(cache *GroupRouteQualityCache, ctx context.Context, groupIDs []int64) []int64 {
	if cache == nil || len(groupIDs) < 2 {
		return groupIDs
	}
	return orderGroupIDsByQuality(cache.Scores(ctx, groupIDs), groupIDs)
}

// OrderSmartRoutingKeysByQuality applies the monitor-backed route policy to
// smart-routing candidates while preserving their original order on ties.
func OrderSmartRoutingKeysByQuality(ctx context.Context, keys []*APIKey) []*APIKey {
	if len(keys) < 2 {
		return keys
	}
	ids := make([]int64, 0, len(keys))
	byID := make(map[int64]*APIKey, len(keys))
	for _, key := range keys {
		if key == nil || key.GroupID == nil {
			continue
		}
		ids = append(ids, *key.GroupID)
		byID[*key.GroupID] = key
	}
	ids = orderGroupIDsByQualityWithCache(DefaultGroupRouteQualityCache(), ctx, ids)
	ordered := make([]*APIKey, 0, len(ids))
	for _, id := range ids {
		ordered = append(ordered, byID[id])
	}
	return ordered
}
