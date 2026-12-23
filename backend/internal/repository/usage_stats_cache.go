package repository

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	gocache "github.com/patrickmn/go-cache"
	"golang.org/x/sync/singleflight"
)

// Keep the concrete repository embedded so optional HK query interfaces and
// rollup settings remain available. Cache only user/key scoped read aggregates.
type usageStatsRepository struct {
	*usageLogRepository
	cache *usageStatsCache
}

func withUsageStatsCache(repo *usageLogRepository) *usageStatsRepository {
	return &usageStatsRepository{usageLogRepository: repo, cache: &usageStatsCache{
		entries: gocache.New(30*time.Second, time.Minute),
		gate:    newUsageStatsGate(16, 2*time.Second),
	}}
}

type usageStatsCache struct {
	entries  *gocache.Cache
	requests singleflight.Group
	gate     *usageStatsGate
}

// Hash the entire filter object, including team, personal scope, key scope,
// request ID and optional bools. Nil is distinct from an explicit false.
type usageStatsCacheKey struct {
	Query      string
	Filters    UsageLogFilters
	Start, End time.Time
	Dimension  string
}

func (k usageStatsCacheKey) owner() string {
	if k.Filters.UserID > 0 {
		return "u" + strconv.FormatInt(k.Filters.UserID, 10)
	}
	if k.Filters.APIKeyID > 0 {
		return "k" + strconv.FormatInt(k.Filters.APIKeyID, 10)
	}
	return ""
}

func loadUsageStatsCached[T any](ctx context.Context, cache *usageStatsCache, key usageStatsCacheKey, load func(context.Context) (T, error)) (T, error) {
	var zero T
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	owner := key.owner()
	if cache == nil || owner == "" {
		return load(ctx)
	}
	raw, err := json.Marshal(key)
	if err != nil {
		return zero, err
	}
	digest := sha256.Sum256(raw)
	id := string(digest[:])
	// Serialized entries also give every caller its own slices and pointers.
	decode := func(entry any) (T, error) {
		raw, ok := entry.([]byte)
		if !ok {
			return zero, errors.New("unexpected usage stats cache entry type")
		}
		var value T
		err := json.Unmarshal(raw, &value)
		return value, err
	}
	if hit, ok := cache.entries.Get(id); ok {
		return decode(hit)
	}
	pending := cache.requests.DoChan(id, func() (any, error) {
		if hit, ok := cache.entries.Get(id); ok {
			return hit, nil
		}
		// Cancellation of a single waiter must not cancel a shared query.
		shared, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
		defer cancel()
		release, err := cache.gate.acquire(shared, owner)
		if err != nil {
			return nil, err
		}
		defer release()
		value, err := load(shared)
		if err != nil {
			return nil, err
		}
		encoded, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		if len(encoded) <= 128*1024 && cache.entries.ItemCount() < 512 {
			cache.entries.SetDefault(id, encoded)
		}
		return encoded, nil
	})
	select {
	case <-ctx.Done():
		return zero, ctx.Err()
	case res := <-pending:
		if res.Err != nil {
			return zero, res.Err
		}
		return decode(res.Val)
	}
}

func (r *usageStatsRepository) GetStatsWithFilters(ctx context.Context, filters UsageLogFilters) (*UsageStats, error) {
	return loadUsageStatsCached(ctx, r.cache, usageStatsCacheKey{Query: "stats", Filters: filters}, func(ctx context.Context) (*UsageStats, error) {
		return r.usageLogRepository.GetStatsWithFilters(ctx, filters)
	})
}

func (r *usageStatsRepository) GetUsageTrendWithUsageFilters(ctx context.Context, start, end time.Time, granularity string, filters UsageLogFilters) ([]TrendDataPoint, error) {
	return loadUsageStatsCached(ctx, r.cache, usageStatsCacheKey{Query: "trend", Filters: filters, Start: start, End: end, Dimension: granularity}, func(ctx context.Context) ([]TrendDataPoint, error) {
		return r.usageLogRepository.GetUsageTrendWithUsageFilters(ctx, start, end, granularity, filters)
	})
}

func (r *usageStatsRepository) GetModelStatsWithUsageFiltersBySource(ctx context.Context, start, end time.Time, filters UsageLogFilters, source string) ([]ModelStat, error) {
	return loadUsageStatsCached(ctx, r.cache, usageStatsCacheKey{Query: "models", Filters: filters, Start: start, End: end, Dimension: source}, func(ctx context.Context) ([]ModelStat, error) {
		return r.usageLogRepository.GetModelStatsWithUsageFiltersBySource(ctx, start, end, filters, source)
	})
}

func (r *usageStatsRepository) GetGroupStatsWithUsageFilters(ctx context.Context, start, end time.Time, filters UsageLogFilters) ([]usagestats.GroupStat, error) {
	return loadUsageStatsCached(ctx, r.cache, usageStatsCacheKey{Query: "groups", Filters: filters, Start: start, End: end}, func(ctx context.Context) ([]usagestats.GroupStat, error) {
		return r.usageLogRepository.GetGroupStatsWithUsageFilters(ctx, start, end, filters)
	})
}
