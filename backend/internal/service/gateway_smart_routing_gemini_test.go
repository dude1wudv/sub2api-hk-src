//go:build unit

package service

import (
	"context"
	"errors"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/stretchr/testify/require"
)

type geminiRoutingAccounts struct {
	AccountRepository
	accounts []Account
	err      error
}

func (r geminiRoutingAccounts) ListSchedulableByGroupIDAndPlatforms(context.Context, int64, []string) ([]Account, error) {
	return r.accounts, r.err
}

func (r geminiRoutingAccounts) ListSchedulableByGroupIDAndPlatform(_ context.Context, _ int64, platform string) ([]Account, error) {
	var accounts []Account
	for _, account := range r.accounts {
		if account.Platform == platform {
			accounts = append(accounts, account)
		}
	}
	return accounts, r.err
}

func TestSmartGeminiModelsChannelPermissions(t *testing.T) {
	group := &Group{ID: 17, Platform: PlatformGemini, ModelAllowlist: GroupModelAllowlist{Enabled: true, Models: []string{"public", "unpriced", "mixed"}}}
	key := &APIKey{Group: group, GroupID: &group.ID}
	repo := &geminiRoutingAccounts{accounts: []Account{
		{Status: StatusActive, Schedulable: true, Platform: PlatformGemini, Credentials: map[string]any{"model_mapping": map[string]any{
			"internal": "gemini-2.5-pro", "unpriced": "gemini-2.5-flash", "*": "gemini-2.5-pro",
		}}},
		{Status: StatusActive, Schedulable: true, Platform: PlatformAntigravity, Credentials: map[string]any{"model_mapping": map[string]any{"mixed": "gemini-2.5-pro"}}},
	}}
	ch := Channel{ID: 1, Status: StatusActive, GroupIDs: []int64{group.ID}, RestrictModels: true, BillingModelSource: BillingModelSourceUpstream,
		ModelMapping: map[string]map[string]string{PlatformGemini: {"public": "internal"}},
		ModelPricing: []ChannelModelPricing{{Platform: PlatformGemini, Models: []string{"gemini-2.5-pro"}}}}
	svc := &GatewayService{accountRepo: repo, channelService: newTestChannelService(makeStandardRepo(ch, map[int64]string{group.ID: group.Platform}))}
	ctx := context.Background()
	models, err := svc.SmartGeminiModels(ctx, key)
	require.NoError(t, err)
	require.Equal(t, []string{"public"}, models)
	require.True(t, svc.SmartPlatformAvailable(ctx, key, group.Platform, "public"))
	require.False(t, svc.SmartPlatformAvailable(ctx, key, group.Platform, "internal"))
	require.False(t, svc.SmartPlatformAvailable(ctx, key, group.Platform, "unpriced"))
	require.False(t, svc.SmartPlatformAvailable(ctx, key, group.Platform, "mixed"))
	repo.accounts[1].Extra = map[string]any{"mixed_scheduling": true}
	models, err = svc.SmartGeminiModels(ctx, key)
	require.NoError(t, err)
	require.Equal(t, []string{"mixed", "public"}, models)
}

func TestSmartGeminiModelsCompositeTargets(t *testing.T) {
	group := &Group{ID: 17, Platform: PlatformComposite}
	key := &APIKey{Group: group, GroupID: &group.ID}
	route := func(public, platform, target string) CompositeModelRoute {
		return CompositeModelRoute{GroupID: group.ID, Enabled: true, Endpoint: CompositeRouteEndpointAny,
			PublicModel: public, MatchType: CompositeRouteMatchExact, TargetPlatform: platform, UpstreamModel: target}
	}
	svc := &GatewayService{compositeResolver: NewCompositeRouteResolver(&compositeRouteRepoStub{routes: []CompositeModelRoute{
		route("native", PlatformGemini, "gemini-2.5-flash"), route("alias", PlatformAntigravity, "ag"),
		route("wrong", PlatformOpenAI, "gpt-5"), route("misleading", PlatformAntigravity, "gemini-wrong"),
		route("missing", PlatformGemini, "gemini-missing"),
	}}), accountRepo: geminiRoutingAccounts{accounts: []Account{
		{Status: StatusActive, Schedulable: true, Platform: PlatformGemini, Credentials: map[string]any{"model_mapping": map[string]any{"gemini-2.5-flash": "gemini-2.5-flash"}}},
		{Status: StatusActive, Schedulable: true, Platform: PlatformAntigravity, Credentials: map[string]any{"model_mapping": map[string]any{"ag": "gemini-2.5-pro", "gemini-wrong": "claude-sonnet-4-5"}}},
	}}}
	models, err := svc.SmartGeminiModels(context.Background(), key)
	require.NoError(t, err)
	require.Equal(t, []string{"alias", "gemini-2.5-flash", "native"}, models)
	ctx := context.WithValue(context.Background(), ctxkey.ForcePlatform, PlatformAntigravity)
	models, err = svc.SmartGeminiModels(ctx, key)
	require.NoError(t, err)
	require.Equal(t, []string{"alias"}, models)
}

func TestSmartGeminiModelsReadFailure(t *testing.T) {
	group := &Group{ID: 17, Platform: PlatformGemini}
	key := &APIKey{Group: group, GroupID: &group.ID}
	failure := errors.New("data unavailable")
	svc := &GatewayService{accountRepo: geminiRoutingAccounts{err: failure}}
	for _, model := range []string{"", "gemini-2.5-pro"} {
		_, err := svc.SmartGeminiModels(context.Background(), key, model)
		require.ErrorIs(t, err, failure)
	}
	svc.channelService = newTestChannelService(&mockChannelRepository{listAllFn: func(context.Context) ([]Channel, error) {
		return nil, errors.New("channel unavailable")
	}})
	_, err := svc.SmartGeminiModels(context.Background(), key)
	require.ErrorContains(t, err, "channel unavailable")
}
