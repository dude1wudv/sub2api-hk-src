package service

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"golang.org/x/sync/singleflight"
)

const (
	// CompositeRouteReasonAmbiguous marks a model whose explicit account
	// mappings span several provider platforms.
	CompositeRouteReasonAmbiguous = "model is exposed by multiple provider platforms"
	// CompositeRouteReasonOAuthAmbiguous is the ambiguous case where a claimant
	// holds an OAuth / setup-token credential that only the OpenAI gateway can
	// carry, and the model-name fallback would also pick an OpenAI-gateway
	// platform. The unresolved request would land in the Anthropic gateway
	// handler and select those credentials, so this group misconfiguration must
	// be rejected instead of guessing a platform from the model name.
	CompositeRouteReasonOAuthAmbiguous = "model is exposed by multiple provider platforms including OAuth accounts"

	defaultCompositeRouteCacheTTL        = 30 * time.Second
	defaultCompositeRouteStaleTTL        = 2 * time.Minute
	defaultCompositeRouteRefreshTimeout  = 5 * time.Second
	defaultCompositeRouteFailureBackoff  = 5 * time.Second
	defaultCompositeRoutePrewarmDeadline = 10 * time.Second
)

// OAuthAmbiguous reports whether the request must be rejected because the
// cross-platform ownership involves OpenAI-gateway OAuth credentials.
func (d CompositeRouteDecision) OAuthAmbiguous() bool {
	return !d.Matched && d.Reason == CompositeRouteReasonOAuthAmbiguous
}

// AmbiguousMessage is the client-facing rejection for an OAuthAmbiguous decision.
func (d CompositeRouteDecision) AmbiguousMessage() string {
	return fmt.Sprintf("Model %q is mapped on multiple provider platforms in this group; configure an explicit composite route", d.PublicModel)
}

type compositeRouteCacheEntry struct {
	routes     []CompositeModelRoute
	fetchedAt  time.Time
	generation uint64
}

type compositeRouteRefreshState struct {
	nextTry    time.Time
	generation uint64
}

type CompositeRouteResolver struct {
	repo                   CompositeModelRouteRepository
	modelOwnershipResolver CompositeModelOwnershipResolver

	cacheMu        sync.RWMutex
	cache          map[int64]compositeRouteCacheEntry
	generations    map[int64]uint64
	refreshStateMu sync.Mutex
	refreshState   map[int64]compositeRouteRefreshState
	refreshSF      singleflight.Group
	cacheTTL       time.Duration
	staleTTL       time.Duration
	now            func() time.Time
}

func NewCompositeRouteResolver(repo CompositeModelRouteRepository) *CompositeRouteResolver {
	return &CompositeRouteResolver{
		repo:         repo,
		cache:        make(map[int64]compositeRouteCacheEntry),
		generations:  make(map[int64]uint64),
		refreshState: make(map[int64]compositeRouteRefreshState),
		cacheTTL:     defaultCompositeRouteCacheTTL,
		staleTTL:     defaultCompositeRouteStaleTTL,
		now:          time.Now,
	}
}

func (r *CompositeRouteResolver) clock() time.Time {
	if r != nil && r.now != nil {
		return r.now()
	}
	return time.Now()
}

func (r *CompositeRouteResolver) currentGeneration(groupID int64) uint64 {
	r.cacheMu.RLock()
	gen := r.generations[groupID]
	r.cacheMu.RUnlock()
	return gen
}

// InvalidateGroup bumps the group's generation and triggers a zero-gap
// background reload so active readers never stall on a cold cache miss (#859).
func (r *CompositeRouteResolver) InvalidateGroup(groupID int64) {
	if r == nil || groupID <= 0 {
		return
	}
	r.cacheMu.Lock()
	if r.generations == nil {
		r.generations = make(map[int64]uint64)
	}
	r.generations[groupID]++
	newGen := r.generations[groupID]
	delete(r.cache, groupID)
	r.cacheMu.Unlock()

	r.refreshStateMu.Lock()
	if r.refreshState != nil {
		delete(r.refreshState, groupID)
	}
	r.refreshStateMu.Unlock()

	if r.repo != nil {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), defaultCompositeRouteRefreshTimeout)
			defer cancel()
			_, _ = r.loadRoutesForGroup(ctx, groupID, newGen)
		}()
	}
}

// Prewarm eagerly populates the route cache for composite groups at startup
// with a bounded deadline so the first gateway requests hit warm memory (#859).
func (r *CompositeRouteResolver) Prewarm(ctx context.Context, groupIDs []int64) {
	if r == nil || r.repo == nil || len(groupIDs) == 0 {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	warmCtx, cancel := context.WithTimeout(ctx, defaultCompositeRoutePrewarmDeadline)
	defer cancel()
	for _, groupID := range groupIDs {
		if groupID <= 0 || warmCtx.Err() != nil {
			continue
		}
		if _, err := r.listRoutes(warmCtx, groupID); err != nil {
			slog.Warn("composite_route_prewarm_failed", "group_id", groupID, "error", err)
		}
	}
}

func (r *CompositeRouteResolver) shouldTryBackgroundRefresh(groupID int64, curGen uint64, now time.Time) bool {
	r.refreshStateMu.Lock()
	defer r.refreshStateMu.Unlock()
	if r.refreshState == nil {
		r.refreshState = make(map[int64]compositeRouteRefreshState)
	}
	state, ok := r.refreshState[groupID]
	if !ok || state.generation != curGen {
		return true
	}
	return state.nextTry.IsZero() || !now.Before(state.nextTry)
}

func (r *CompositeRouteResolver) recordRefreshFailure(groupID int64, generation uint64) {
	if r == nil || groupID <= 0 || r.currentGeneration(groupID) != generation {
		return
	}
	r.refreshStateMu.Lock()
	defer r.refreshStateMu.Unlock()
	if r.refreshState == nil {
		r.refreshState = make(map[int64]compositeRouteRefreshState)
	}
	r.refreshState[groupID] = compositeRouteRefreshState{
		nextTry:    r.clock().Add(defaultCompositeRouteFailureBackoff),
		generation: generation,
	}
}

func (r *CompositeRouteResolver) loadRoutesForGroup(ctx context.Context, groupID int64, gen uint64) ([]CompositeModelRoute, error) {
	key := strconv.FormatInt(groupID, 10) + ":" + strconv.FormatUint(gen, 10)
	v, err, _ := r.refreshSF.Do(key, func() (any, error) {
		routes, err := r.repo.ListByGroup(ctx, groupID, false)
		if err != nil {
			r.recordRefreshFailure(groupID, gen)
			return nil, err
		}
		cp := make([]CompositeModelRoute, len(routes))
		copy(cp, routes)
		r.cacheMu.Lock()
		if r.generations == nil {
			r.generations = make(map[int64]uint64)
		}
		if r.generations[groupID] == gen {
			if r.cache == nil {
				r.cache = make(map[int64]compositeRouteCacheEntry)
			}
			r.cache[groupID] = compositeRouteCacheEntry{
				routes:     cp,
				fetchedAt:  r.clock(),
				generation: gen,
			}
		}
		r.cacheMu.Unlock()
		return cp, nil
	})
	if err != nil {
		return nil, err
	}
	routes, _ := v.([]CompositeModelRoute)
	return routes, nil
}

func (r *CompositeRouteResolver) listRoutes(ctx context.Context, groupID int64) ([]CompositeModelRoute, error) {
	if r == nil || r.repo == nil || groupID <= 0 {
		return nil, nil
	}
	ttl := r.cacheTTL
	if ttl <= 0 {
		ttl = defaultCompositeRouteCacheTTL
	}
	staleTTL := r.staleTTL
	if staleTTL < ttl {
		staleTTL = defaultCompositeRouteStaleTTL
	}
	now := r.clock()
	r.cacheMu.RLock()
	entry, ok := r.cache[groupID]
	curGen := r.generations[groupID]
	r.cacheMu.RUnlock()

	if ok && entry.generation == curGen {
		age := now.Sub(entry.fetchedAt)
		if age < ttl {
			return entry.routes, nil
		}
		if age < staleTTL {
			if r.shouldTryBackgroundRefresh(groupID, curGen, now) {
				go func() {
					bgCtx, cancel := context.WithTimeout(context.Background(), defaultCompositeRouteRefreshTimeout)
					defer cancel()
					_, _ = r.loadRoutesForGroup(bgCtx, groupID, curGen)
				}()
			}
			return entry.routes, nil
		}
	}
	return r.loadRoutesForGroup(ctx, groupID, curGen)
}

func (r *CompositeRouteResolver) SetModelOwnershipResolver(resolver CompositeModelOwnershipResolver) {
	if r != nil {
		r.modelOwnershipResolver = resolver
	}
}

// ListExactPublicModels returns enabled, concrete route IDs suitable for a model catalog.
func (r *CompositeRouteResolver) ListExactPublicModels(ctx context.Context, groupID int64, endpoint string, includeSystemOne bool) ([]string, error) {
	if r == nil || r.repo == nil || groupID <= 0 {
		return nil, nil
	}
	routes, err := r.listRoutes(ctx, groupID)
	if err != nil {
		return nil, err
	}
	models := make([]string, 0, len(routes))
	for _, route := range routes {
		if route.Enabled && route.MatchType == CompositeRouteMatchExact &&
			(endpoint == "" || normalizeCompositeRouteEndpoint(route.Endpoint) == CompositeRouteEndpointAny || normalizeCompositeRouteEndpoint(route.Endpoint) == endpoint) {
			if model := strings.TrimSpace(route.PublicModel); model != "" {
				models = append(models, model)
			}
		}
	}
	if !includeSystemOne {
		models = filterSystemOneRouteModels(routes, models, endpoint)
	}
	return models, nil
}

func (r *CompositeRouteResolver) FilterCodexModels(ctx context.Context, groupID int64, models []string) ([]string, error) {
	if r == nil || r.repo == nil || groupID <= 0 {
		return models, nil
	}
	routes, err := r.listRoutes(ctx, groupID)
	if err != nil {
		return nil, err
	}
	return filterSystemOneRouteModels(routes, models, CompositeRouteEndpointResponses), nil
}

func filterSystemOneRouteModels(routes []CompositeModelRoute, models []string, endpoint string) []string {
	filtered := make([]string, 0, len(models))
	for _, model := range models {
		route, matched := matchCompositeRoute(routes, model, normalizeCompositeRouteEndpoint(endpoint))
		if !matched || route.TargetPlatform != PlatformTypeSafe {
			filtered = append(filtered, model)
		}
	}
	return filtered
}

func (r *CompositeRouteResolver) Resolve(ctx context.Context, groupID int64, model, endpoint string) (CompositeRouteDecision, error) {
	model = strings.TrimSpace(model)
	endpoint = normalizeCompositeRouteEndpoint(endpoint)
	decision := CompositeRouteDecision{
		GroupID:     groupID,
		PublicModel: model,
		Endpoint:    endpoint,
	}
	if model == "" {
		decision.Reason = "model is required"
		return decision, nil
	}

	if r != nil && r.repo != nil && groupID > 0 {
		routes, err := r.listRoutes(ctx, groupID)
		if err != nil {
			return decision, fmt.Errorf("list composite routes: %w", err)
		}
		if route, ok := matchCompositeRoute(routes, model, endpoint); ok {
			upstreamModel := strings.TrimSpace(route.UpstreamModel)
			if upstreamModel == "" {
				upstreamModel = model
			}
			return CompositeRouteDecision{
				Matched:        true,
				Source:         CompositeRouteSourceExplicit,
				GroupID:        groupID,
				PublicModel:    model,
				TargetPlatform: route.TargetPlatform,
				UpstreamModel:  upstreamModel,
				Endpoint:       endpoint,
				Route:          &route,
			}, nil
		}
	}

	if r != nil && r.modelOwnershipResolver != nil && groupID > 0 {
		ownership, err := r.modelOwnershipResolver(ctx, groupID, model)
		if err != nil {
			// A recognizable model can still use the existing detector when the
			// account catalog is temporarily unavailable. Unknown aliases cannot.
			if _, detectable := DetectModelPlatform(model); !detectable {
				return decision, fmt.Errorf("resolve account model ownership: %w", err)
			}
		} else if len(normalizeCompositeCandidatePlatforms(ownership.CandidatePlatforms)) > 1 {
			// 稳定候选池：同一公开模型由多个平台同时提供。Matched=true 且
			// TargetPlatform 为空，不回退 generic/detector，也不在此猜单平台；
			// 选择期由统一 OpenAI 兼容 selector 按既有 priority/load/sticky 决定。
			return CompositeRouteDecision{
				Matched:               true,
				Source:                CompositeRouteSourceAccountPool,
				GroupID:               groupID,
				PublicModel:           model,
				CandidatePlatforms:    normalizeCompositeCandidatePlatforms(ownership.CandidatePlatforms),
				Endpoint:              endpoint,
				RequiredClaimStrength: ownership.RequiredClaimStrength,
			}, nil
		} else if ownership.Ambiguous {
			// 旧形态保护：Ambiguous=true 但未携带候选集合（老 mock / 异常输入）
			// 仍明确失败，不伪造 pool，也不让 detector 猜单平台。
			decision.Reason = CompositeRouteReasonAmbiguous
			// 未解析的请求由下游 handler 按模型名前缀兜底选平台；只有兜底落在
			// OpenAI 网关族时，OpenAI 网关 OAuth 声明方才会被误送进 Anthropic 管线。
			if guessed, ok := DetectModelPlatform(model); ok && ownership.OpenAIGatewayOAuthClaimed && domain.UsesOpenAIGateway(guessed) {
				decision.Reason = CompositeRouteReasonOAuthAmbiguous
			}
			return decision, nil
		} else if ownership.Matched {
			platform := strings.TrimSpace(ownership.TargetPlatform)
			if !isConcreteRequestPlatform(platform) {
				decision.Reason = "account model ownership has no concrete target platform"
				return decision, nil
			}
			return CompositeRouteDecision{
				Matched:               true,
				Source:                CompositeRouteSourceAccount,
				GroupID:               groupID,
				PublicModel:           model,
				TargetPlatform:        platform,
				UpstreamModel:         model,
				Endpoint:              endpoint,
				RequiredClaimStrength: ownership.RequiredClaimStrength,
			}, nil
		}
	}

	if platform, ok := DetectModelPlatform(model); ok {
		return CompositeRouteDecision{
			Matched:        true,
			Source:         CompositeRouteSourceDetector,
			GroupID:        groupID,
			PublicModel:    model,
			TargetPlatform: platform,
			UpstreamModel:  model,
			Endpoint:       endpoint,
		}, nil
	}
	decision.Reason = "no explicit route or built-in detector match"
	return decision, nil
}

func matchCompositeRoute(routes []CompositeModelRoute, model, endpoint string) (CompositeModelRoute, bool) {
	if len(routes) == 0 {
		return CompositeModelRoute{}, false
	}

	type candidate struct {
		route          CompositeModelRoute
		matchStrength  int
		endpointWeight int
		prefixLen      int
	}
	candidates := make([]candidate, 0, len(routes))
	for _, route := range routes {
		route.Endpoint = normalizeCompositeRouteEndpoint(route.Endpoint)
		if route.Endpoint != endpoint && route.Endpoint != CompositeRouteEndpointAny {
			continue
		}
		route.MatchType = normalizeCompositeRouteMatchType(route.MatchType)
		publicModel := strings.TrimSpace(route.PublicModel)
		if publicModel == "" {
			continue
		}

		matchStrength := 0
		prefixLen := len(publicModel)
		switch route.MatchType {
		case CompositeRouteMatchExact:
			if publicModel != model {
				continue
			}
			matchStrength = 2
		case CompositeRouteMatchPrefix:
			if !strings.HasPrefix(model, publicModel) {
				continue
			}
			matchStrength = 1
		default:
			continue
		}
		endpointWeight := 0
		if route.Endpoint == endpoint {
			endpointWeight = 1
		}
		candidates = append(candidates, candidate{
			route:          route,
			matchStrength:  matchStrength,
			endpointWeight: endpointWeight,
			prefixLen:      prefixLen,
		})
	}
	if len(candidates) == 0 {
		return CompositeModelRoute{}, false
	}

	sort.SliceStable(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		if a.matchStrength != b.matchStrength {
			return a.matchStrength > b.matchStrength
		}
		if a.endpointWeight != b.endpointWeight {
			return a.endpointWeight > b.endpointWeight
		}
		if a.prefixLen != b.prefixLen {
			return a.prefixLen > b.prefixLen
		}
		if a.route.Priority != b.route.Priority {
			return a.route.Priority < b.route.Priority
		}
		return a.route.ID < b.route.ID
	})
	return candidates[0].route, true
}
