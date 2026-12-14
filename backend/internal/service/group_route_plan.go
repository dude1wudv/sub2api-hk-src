package service

import (
	"context"
	"log/slog"
	"math"
	"strings"
	"time"
)

// Smart routing: which of a key's groups is tried first.
//
// The rules:
//  1. Every candidate group is scored for the requested model from five things:
//     success rate (30%), cache rate (20%), first-token time (10%), price (20%,
//     the user's effective rate multiplier) and the owner's own priority (20%,
//     the group's place in the key's list).
//  2. A session is bound to the group that served it (per API key + model + session).
//     A bound session goes to its group first. It is judged again only when:
//     - that group cannot supply an account for this request,
//     - this request has already failed upstream once (failover retry), or
//     - the monitor shows that group failing most of its requests (< 50% success).
//  3. Live failures demote cooling groups and put this request's failed groups
//     last. Only the holder of a half-open probe may try that group.
const (
	routeWeightSuccess  = 0.30
	routeWeightCache    = 0.20
	routeWeightTTFT     = 0.10
	routeWeightCost     = 0.20
	routeWeightPriority = 0.20

	routeScoreResolution     = 0.02
	routeBoundMinSuccessRate = 0.5
	routeGroupBindingTimeout = 250 * time.Millisecond
	defaultRouteGroupTTL     = time.Hour
)

// RouteGroupBindingCache remembers which of a key's groups served a session.
type RouteGroupBindingCache interface {
	GetRouteGroup(ctx context.Context, apiKeyID int64, model, sessionHash string) (int64, error)
	SetRouteGroup(ctx context.Context, apiKeyID int64, model, sessionHash string, groupID int64, ttl time.Duration) error
}

type routeGroupDeps struct {
	quality  map[int64]GroupRouteQualitySnapshot
	health   *routeGroupHealth
	bindings RouteGroupBindingCache
	ttl      time.Duration
	group    func(id int64) *Group
	rate     func(userID, groupID int64, groupDefault float64) float64
}

type routeGroupPlan struct {
	Order []int64
	Bound int64

	bindings RouteGroupBindingCache
	ttl      time.Duration
	apiKeyID int64
	model    string
	session  string
}

func planRouteGroups(ctx context.Context, deps routeGroupDeps, apiKey *APIKey, groupIDs []int64, model, sessionHash string) routeGroupPlan {
	plan := routeGroupPlan{Order: groupIDs}
	if apiKey == nil || len(groupIDs) < 2 {
		return plan
	}
	model = normalizeRouteModel(model)
	userID := apiKey.UserID
	if userID <= 0 && apiKey.User != nil {
		userID = apiKey.User.ID
	}

	groups := make(map[int64]*Group, len(groupIDs))
	rates := make(map[int64]float64, len(groupIDs))
	for _, id := range groupIDs {
		if deps.group == nil {
			break
		}
		group := deps.group(id)
		if group == nil {
			continue
		}
		groups[id] = group
		if deps.rate != nil {
			if rate := deps.rate(userID, id, group.RateMultiplier); rate >= 0 && !math.IsNaN(rate) && !math.IsInf(rate, 0) {
				rates[id] = rate
			}
		}
	}

	cost := routeCostTerms(groupIDs, groups, rates, model)
	scores := make(map[int64]float64, len(groupIDs))
	last := float64(len(groupIDs) - 1)
	for i, id := range groupIDs {
		quality, known := deps.quality[id].lookup(model)
		success, cache, ttft := routeQualityTerms(quality, known)
		priority := 1 - float64(i)/last
		scores[id] = routeWeightSuccess*success + routeWeightCache*cache + routeWeightTTFT*ttft +
			routeWeightCost*cost[id] + routeWeightPriority*priority
	}
	plan.Order = rankRouteGroups(groupIDs, scores)

	if deps.bindings == nil || sessionHash == "" || apiKey.ID <= 0 {
		return plan
	}
	plan.bindings, plan.ttl = deps.bindings, deps.ttl
	if plan.ttl <= 0 {
		plan.ttl = defaultRouteGroupTTL
	}
	plan.apiKeyID, plan.model, plan.session = apiKey.ID, model, sessionHash

	if requestHasUpstreamFailure(ctx) {
		return plan
	}
	bound := plan.readBinding(ctx)
	if bound <= 0 || !containsGroupID(groupIDs, bound) || routeBoundGroupFailing(deps.quality, bound, model) {
		return plan
	}
	plan.Bound = bound
	plan.Order = moveGroupToFront(plan.Order, bound)
	return plan
}

func (p *routeGroupPlan) readBinding(ctx context.Context) int64 {
	readCtx, cancel := context.WithTimeout(ctx, routeGroupBindingTimeout)
	defer cancel()
	id, err := p.bindings.GetRouteGroup(readCtx, p.apiKeyID, p.model, p.session)
	if err != nil {
		return 0
	}
	return id
}

func (p routeGroupPlan) remember(ctx context.Context, groupID int64) {
	if p.bindings == nil || p.session == "" || groupID <= 0 {
		return
	}
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*routeGroupBindingTimeout)
	defer cancel()
	if err := p.bindings.SetRouteGroup(writeCtx, p.apiKeyID, p.model, p.session, groupID, p.ttl); err != nil {
		slog.Debug("route_group.bind_failed", "api_key_id", p.apiKeyID, "group_id", groupID, "error", err)
		return
	}
	if p.Bound != 0 && p.Bound != groupID {
		slog.Debug("route_group.rebound", "api_key_id", p.apiKeyID, "from", p.Bound, "to", groupID)
	}
}

func routeQualityTerms(q GroupRouteQuality, known bool) (success, cache, ttft float64) {
	if !known {
		return groupRouteQualityNeutralScore, groupRouteQualityNeutralScore, groupRouteQualityNeutralScore
	}
	success, cache = clampUnit(q.SuccessRate), clampUnit(q.CacheRate)
	ttft = groupRouteQualityNeutralScore
	if q.TTFTMs > 0 {
		ttft = clampUnit(1 - q.TTFTMs/groupRouteQualityTTFTTargetMs)
	}
	return success, cache, ttft
}

func routeGroupComparableByRate(group *Group, model string) bool {
	if group == nil || !group.IsActive() || group.IsSubscriptionType() {
		return false
	}
	if model != "" && !group.ModelAllowlist.Allows(model) {
		return false
	}
	return true
}

func routeCostTerms(groupIDs []int64, groups map[int64]*Group, rates map[int64]float64, model string) map[int64]float64 {
	terms := make(map[int64]float64, len(groupIDs))
	comparable := 0
	minRate := math.Inf(1)
	for _, id := range groupIDs {
		terms[id] = groupRouteQualityNeutralScore
		rate, ok := rates[id]
		if !ok || !routeGroupComparableByRate(groups[id], model) {
			continue
		}
		comparable++
		if rate > 0 && rate < minRate {
			minRate = rate
		}
	}
	if comparable < 2 {
		return terms
	}
	for _, id := range groupIDs {
		rate, ok := rates[id]
		if !ok || !routeGroupComparableByRate(groups[id], model) {
			continue
		}
		if rate <= 0 || math.IsInf(minRate, 1) {
			terms[id] = 1
			continue
		}
		terms[id] = clampUnit(minRate / rate)
	}
	return terms
}

func rankRouteGroups(groupIDs []int64, scores map[int64]float64) []int64 {
	remaining := append([]int64(nil), groupIDs...)
	out := make([]int64, 0, len(groupIDs))
	for len(remaining) > 0 {
		best := math.Inf(-1)
		for _, id := range remaining {
			if scores[id] > best {
				best = scores[id]
			}
		}
		pick := 0
		for i, id := range remaining {
			if scores[id] >= best-routeScoreResolution {
				pick = i
				break
			}
		}
		out = append(out, remaining[pick])
		remaining = append(remaining[:pick], remaining[pick+1:]...)
	}
	return out
}

func routeBoundGroupFailing(quality map[int64]GroupRouteQualitySnapshot, groupID int64, model string) bool {
	q, known := quality[groupID].lookup(model)
	return known && q.SuccessRate < routeBoundMinSuccessRate
}

func containsGroupID(ids []int64, id int64) bool {
	for _, candidate := range ids {
		if candidate == id {
			return true
		}
	}
	return false
}

func moveGroupToFront(ids []int64, id int64) []int64 {
	out := make([]int64, 0, len(ids))
	out = append(out, id)
	for _, candidate := range ids {
		if candidate != id {
			out = append(out, candidate)
		}
	}
	return out
}

type routeSessionContextKey struct{}

// WithRouteSessionHash carries the client's session hash down to group selection.
func WithRouteSessionHash(ctx context.Context, sessionHash string) context.Context {
	sessionHash = strings.TrimSpace(sessionHash)
	if sessionHash == "" {
		return ctx
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, routeSessionContextKey{}, sessionHash)
}

// RouteSessionHashFromContext extracts the session hash stored by WithRouteSessionHash.
func RouteSessionHashFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	hash, _ := ctx.Value(routeSessionContextKey{}).(string)
	return hash
}

func orderSmartRoutingCandidates(
	ctx context.Context,
	deps routeGroupDeps,
	apiKey *APIKey,
	candidates []*APIKey,
	model, sessionHash string,
) ([]*APIKey, func(groupID int64)) {
	ids := make([]int64, 0, len(candidates))
	byID := make(map[int64]*APIKey, len(candidates))
	groupMap := make(map[int64]*Group, len(candidates))
	for _, cand := range candidates {
		if cand == nil || cand.GroupID == nil || *cand.GroupID <= 0 {
			continue
		}
		id := *cand.GroupID
		if _, dup := byID[id]; dup {
			continue
		}
		ids = append(ids, id)
		byID[id] = cand
		if cand.Group != nil {
			groupMap[id] = cand.Group
		}
	}
	if len(ids) == 0 {
		return candidates, func(int64) {}
	}
	baseLookup := deps.group
	deps.group = func(id int64) *Group {
		if g := groupMap[id]; g != nil {
			return g
		}
		if baseLookup != nil {
			return baseLookup(id)
		}
		return nil
	}
	plan := planRouteGroups(ctx, deps, apiKey, ids, model, sessionHash)
	// Even a single eligible group can be recovering or have a live probe.
	order, selected := planRequestRoutes(ctx, deps.health, plan.Order, normalizeRouteModel(model))
	ordered := make([]*APIKey, 0, len(plan.Order))
	for _, id := range order {
		if cand := byID[id]; cand != nil {
			ordered = append(ordered, cand)
		}
	}
	return ordered, func(chosenGroupID int64) {
		if selected(chosenGroupID) {
			plan.remember(ctx, chosenGroupID)
		}
	}
}

// PlanSmartRoutingCandidates ranks smart-routing candidates using 5-factor scoring
// and 1h sticky session group binding for the Anthropic/Gemini gateway.
func (s *GatewayService) PlanSmartRoutingCandidates(
	ctx context.Context,
	apiKey *APIKey,
	candidates []*APIKey,
	model, sessionHash string,
) ([]*APIKey, func(groupID int64)) {
	if s == nil {
		return candidates, func(int64) {}
	}
	deps := routeGroupDeps{
		quality: s.groupRouteQualityCache().Current(ctx),
		health:  defaultRouteHealth,
		ttl:     stickySessionTTL,
		rate: func(userID, groupID int64, groupDefault float64) float64 {
			if apiKey != nil && apiKey.TeamID != nil && *apiKey.TeamID > 0 {
				return groupDefault
			}
			return s.userGroupRateResolver.ResolveSnapshotOnly(userID, groupID, groupDefault)
		},
	}
	if bindings, ok := s.cache.(RouteGroupBindingCache); ok {
		deps.bindings = bindings
	}
	return orderSmartRoutingCandidates(ctx, deps, apiKey, candidates, model, sessionHash)
}

// PlanSmartRoutingCandidates ranks smart-routing candidates using 5-factor scoring
// and 1h sticky session group binding for the OpenAI-compatible gateway.
func (s *OpenAIGatewayService) PlanSmartRoutingCandidates(
	ctx context.Context,
	apiKey *APIKey,
	candidates []*APIKey,
	model, sessionHash string,
) ([]*APIKey, func(groupID int64)) {
	if s == nil {
		return candidates, func(int64) {}
	}
	ttl := openaiStickySessionTTL
	if s.cfg != nil && s.cfg.Gateway.OpenAIWS.StickySessionTTLSeconds > 0 {
		ttl = time.Duration(s.cfg.Gateway.OpenAIWS.StickySessionTTLSeconds) * time.Second
	}
	deps := routeGroupDeps{
		quality: DefaultGroupRouteQualityCache().Current(ctx),
		health:  defaultRouteHealth,
		ttl:     ttl,
		rate: func(userID, groupID int64, groupDefault float64) float64 {
			if apiKey != nil && apiKey.TeamID != nil && *apiKey.TeamID > 0 {
				return groupDefault
			}
			return s.userGroupRateResolver.ResolveSnapshotOnly(userID, groupID, groupDefault)
		},
	}
	if bindings, ok := s.cache.(RouteGroupBindingCache); ok {
		deps.bindings = bindings
	}
	return orderSmartRoutingCandidates(ctx, deps, apiKey, candidates, model, sessionHash)
}
