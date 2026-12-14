package service

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/pkg/gemini"
)

// Anthropic groups may include mixed-scheduling Antigravity accounts. Only
// mappings that actually forward to Claude belong in their smart catalog.
func gatewaySmartRoutingAccountModels(account *Account) []string {
	models := smartRoutingAccountModels(account)
	if account.Platform != PlatformAntigravity {
		return models
	}
	filtered := make([]string, 0, len(models))
	for _, model := range models {
		if strings.HasPrefix(mapAntigravityModel(account, model), "claude-") {
			filtered = append(filtered, model)
		}
	}
	return filtered
}

func gatewaySmartRoutingAccountClaims(account *Account, model string) bool {
	if account == nil {
		return false
	}
	if account.Platform != PlatformAntigravity {
		return smartRoutingAccountClaims(account, model)
	}
	for _, id := range gatewaySmartRoutingAccountModels(account) {
		if id == model {
			return true
		}
	}
	return false
}

func (s *GatewayService) SmartRoutingModels(ctx context.Context, key *APIKey) ([]string, error) {
	ctx = context.WithValue(ctx, ctxkey.Group, key.Group)
	if key.Group.Platform == PlatformComposite {
		models, err := s.GetCompositeRouteModels(ctx, key.GroupID, CompositeRouteEndpointAny, false)
		if err != nil {
			return nil, err
		}
		models = append(models, s.GetAvailableModels(ctx, key.GroupID, "")...)
		return key.Group.ModelAllowlist.FilterForListing(dedupeAndSortModelIDs(models)), nil
	}
	if key.Group.Platform == PlatformGemini || key.Group.Platform == PlatformAntigravity {
		return s.SmartGeminiModels(ctx, key)
	}
	accounts, _, err := s.listSchedulableAccounts(ctx, key.GroupID, PlatformAnthropic, false)
	if err != nil {
		return nil, err
	}
	models := make([]string, 0)
	for i := range accounts {
		for _, model := range gatewaySmartRoutingAccountModels(&accounts[i]) {
			if key.Group.ModelAllowlist.Allows(model) {
				models = append(models, model)
			}
		}
	}
	return dedupeAndSortModelIDs(models), nil
}

func (s *GatewayService) ResolveSmartComposite(ctx context.Context, groupID int64, model, endpoint string) (CompositeRouteDecision, error) {
	return s.compositeResolver.Resolve(ctx, groupID, model, endpoint)
}

func (s *GatewayService) SmartPlatformAvailable(ctx context.Context, key *APIKey, platform, model string) bool {
	ctx = context.WithValue(ctx, ctxkey.Group, key.Group)
	public, ok := RequestedPublicModelFromContext(ctx)
	if !ok {
		public = model
	}
	if !key.Group.ModelAllowlist.Allows(public) {
		return false
	}
	mapping, _ := s.ResolveChannelMappingAndRestrict(ctx, key.GroupID, model)
	model = mapping.MappedModel
	if s.checkChannelPricingRestriction(ctx, key.GroupID, model) {
		return false
	}
	accounts, _, err := s.listSchedulableAccounts(ctx, key.GroupID, platform, false)
	if err != nil {
		slog.WarnContext(ctx, "smart_route.accounts_failed", "group_id", key.Group.ID, "error", err)
		return false
	}
	checkUpstream := s.needsUpstreamChannelRestrictionCheck(ctx, key.GroupID)
	for i := range accounts {
		account := &accounts[i]
		if checkUpstream && s.isUpstreamModelRestrictedByChannel(ctx, key.Group.ID, account, model) {
			continue
		}
		if (platform == PlatformGemini || platform == PlatformAntigravity) && !smartRoutingAccountClaims(account, model) {
			continue
		}
		if account.IsSchedulableForModelWithContext(ctx, model) && s.isModelSupportedByAccountWithContext(ctx, account, model) {
			return true
		}
	}
	return false
}

// 有指定模型时只检查该公开名，复用列表的权限、渠道和账号映射规则。
func (s *GatewayService) SmartGeminiModels(ctx context.Context, key *APIKey, requested ...string) ([]string, error) {
	group := key.Group
	ctx = context.WithValue(ctx, ctxkey.Group, group)
	forced, _ := ctx.Value(ctxkey.ForcePlatform).(string)
	platforms := []string{group.Platform}
	if group.Platform == PlatformComposite {
		platforms = []string{PlatformGemini, PlatformAntigravity}
		if target, ok := ResolvedTargetPlatformFromContext(ctx); ok {
			platforms = []string{target}
		}
	}
	var channel *channelLookup
	var err error
	if s.channelService != nil {
		channel, err = s.channelService.lookupGroupChannel(ctx, group.ID)
		if err != nil {
			return nil, err
		}
	}
	list := len(requested) == 0 || requested[0] == ""
	ids := requested
	if list && group.Platform == PlatformComposite {
		ids, err = s.GetCompositeRouteModels(ctx, key.GroupID, CompositeRouteEndpointGemini, false)
		if err != nil {
			return nil, err
		}
	}
	byPlatform := make(map[string][]Account)
	for _, platform := range platforms {
		if (platform != PlatformGemini && platform != PlatformAntigravity) || (forced != "" && forced != platform) {
			continue
		}
		accounts, _, err := s.listSchedulableAccounts(ctx, key.GroupID, platform, forced != "")
		if err != nil {
			return nil, err
		}
		byPlatform[platform] = accounts
		if !list {
			continue
		}
		if channel != nil {
			for alias := range channel.channel.ModelMapping[platform] {
				ids = append(ids, alias)
			}
		}
		for i := range accounts {
			account := &accounts[i]
			ids = append(ids, smartRoutingAccountModels(account)...)
			if account.Platform == PlatformGemini && len(account.GetModelMapping()) == 0 {
				for _, model := range gemini.DefaultModels() {
					ids = append(ids, strings.TrimPrefix(model.Name, "models/"))
				}
			}
		}
	}
	var available []string
	for _, public := range dedupeAndSortModelIDs(ids) {
		if !IsSafeGeminiModelPathSegment(public) || !group.ModelAllowlist.Allows(public) {
			continue
		}
		routeCtx, platform, model := ctx, group.Platform, public
		if group.Platform == PlatformComposite {
			if list {
				decision, err := s.ResolveSmartComposite(ctx, group.ID, public, CompositeRouteEndpointGemini)
				if err != nil {
					return nil, err
				}
				routeCtx = WithCompositeRouteDecision(ctx, decision)
			}
			platform, _ = ResolvedTargetPlatformFromContext(routeCtx)
			model, _ = ResolvedUpstreamModelFromContext(routeCtx)
		}
		if channel != nil {
			channel.platform = platform
			mapping := resolveMapping(channel, group.ID, model)
			billingModel := billingModelForRestriction(mapping.BillingModelSource, model, mapping.MappedModel)
			if billingModel != "" && checkRestricted(channel, group.ID, billingModel) {
				continue
			}
			model = mapping.MappedModel
		}
		for i := range byPlatform[platform] {
			account := &byPlatform[platform][i]
			if !account.IsSchedulableForModelWithContext(routeCtx, model) || !smartRoutingAccountClaims(account, model) ||
				!s.isModelSupportedByAccountWithContext(routeCtx, account, model) {
				continue
			}
			upstream := resolveAccountUpstreamModel(account, model)
			if target, known := DetectModelPlatform(upstream); (known || account.Platform == PlatformAntigravity) && target != PlatformGemini {
				continue
			}
			if channel != nil && channel.channel.BillingModelSource == BillingModelSourceUpstream && checkRestricted(channel, group.ID, upstream) {
				continue
			}
			available = append(available, public)
			break
		}
	}
	return available, nil
}

// smartRoutingSessionHashContextKey carries the request-level affinity chosen
// by the API-key smart-routing middleware into the normal schedulers.
type smartRoutingSessionHashContextKey struct{}

func WithSmartRoutingSessionHash(ctx context.Context, sessionHash string) context.Context {
	if strings.TrimSpace(sessionHash) == "" {
		return ctx
	}
	return context.WithValue(ctx, smartRoutingSessionHashContextKey{}, strings.TrimSpace(sessionHash))
}

func SmartRoutingSessionHashFromContext(ctx context.Context) string {
	hash, _ := ctx.Value(smartRoutingSessionHashContextKey{}).(string)
	return strings.TrimSpace(hash)
}

// PrepareSmartRouting uses the real Claude scheduler, including sticky and
// session limits. Count-tokens selects an account without acquiring a generation
// slot. The handler consumes this selection once; retries stay in this group.
func (s *GatewayService) PrepareSmartRouting(ctx context.Context, key *APIKey, parsed *ParsedRequest, countTokens bool) (context.Context, bool, error) {
	// The middleware checks the public model before applying a channel alias.
	if key.Group.ClaudeCodeOnly && !IsClaudeCodeClient(ctx) {
		return ctx, false, nil
	}
	ctx = context.WithValue(ctx, ctxkey.UserID, key.UserID)
	ctx = context.WithValue(ctx, ctxkey.Group, key.Group)
	ctx = WithSmartRouting(ctx)
	sessionHash := SmartRoutingSessionHashFromContext(ctx)
	if sessionHash == "" {
		sessionHash = s.GenerateSessionHash(parsed)
	}
	ctx = context.WithValue(ctx, smartRoutingSessionsContextKey{}, &smartRoutingSessions{
		gateway: s, sessionHash: sessionHash, accounts: make(map[int64]*Account),
	})
	ctx, _ = WithGatewayTokenRequestPricing(ctx)
	excluded := make(map[int64]struct{})
	for {
		var selection *AccountSelectionResult
		var err error
		if countTokens {
			var account *Account
			account, err = s.SelectAccountForModelWithExclusions(ctx, key.GroupID, sessionHash, parsed.Model, excluded)
			if account != nil {
				selection = &AccountSelectionResult{Account: account}
			}
		} else {
			selection, err = s.SelectAccountWithLoadAwareness(ctx, key.GroupID, sessionHash, parsed.Model, excluded, parsed.MetadataUserID, key.UserID)
		}
		if err != nil {
			FinishSmartRouting(ctx)
			if errors.Is(err, ErrNoAvailableAccounts) || errors.Is(err, ErrClaudeCodeOnly) {
				return ctx, false, nil
			}
			return ctx, false, err
		}
		if selection == nil || selection.Account == nil {
			FinishSmartRouting(ctx)
			return ctx, false, nil
		}
		account := selection.Account
		// Revalidate the hydrated account: a snapshot must not resurrect a
		// removed mapping or a paused account after the scheduler selected it.
		if !s.isAccountInGroup(account, key.GroupID) ||
			!s.isAccountSchedulableForModelSelection(ctx, account, parsed.Model) ||
			!s.isModelSupportedByAccountWithContext(ctx, account, parsed.Model) {
			if selection.ReleaseFunc != nil {
				selection.ReleaseFunc()
			}
			s.ReleaseAccountSession(context.Background(), account, sessionHash)
			excluded[account.ID] = struct{}{}
			continue
		}
		if release := selection.ReleaseFunc; release != nil {
			var once sync.Once
			selection.ReleaseFunc = func() { once.Do(release) }
		}
		return context.WithValue(ctx, smartRoutingSelectionContextKey{}, &smartRoutingSelection{
			selection: selection, groupID: *key.GroupID, model: parsed.Model,
		}), true, nil
	}
}

type smartRoutingSessionsContextKey struct{}

type smartRoutingSessions struct {
	mu          sync.Mutex
	once        sync.Once
	gateway     *GatewayService
	sessionHash string
	accounts    map[int64]*Account
	served      bool
}

func trackSmartRoutingSession(ctx context.Context, account *Account) {
	if state, ok := ctx.Value(smartRoutingSessionsContextKey{}).(*smartRoutingSessions); ok {
		state.mu.Lock()
		state.accounts[account.ID] = account
		state.mu.Unlock()
	}
}

func MarkSmartRoutingSessionServed(ctx context.Context) {
	if state, ok := ctx.Value(smartRoutingSessionsContextKey{}).(*smartRoutingSessions); ok {
		state.mu.Lock()
		state.served = true
		state.mu.Unlock()
	}
}

// FinishSmartRouting also covers auth rejection and handler early returns,
// before the handler had a chance to install its own session cleanup.
func FinishSmartRouting(ctx context.Context) {
	ReleaseSmartRoutingSelection(ctx)
	if state, ok := ctx.Value(smartRoutingSessionsContextKey{}).(*smartRoutingSessions); ok {
		state.once.Do(func() {
			state.mu.Lock()
			defer state.mu.Unlock()
			if !state.served {
				for _, account := range state.accounts {
					state.gateway.ReleaseAccountSession(context.Background(), account, state.sessionHash)
				}
			}
		})
	}
}
