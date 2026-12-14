//go:build unit

package service

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestAPIKeyAuthSnapshotSmartRoutingRoundtrip(t *testing.T) {
	first, second := int64(101), int64(202)
	apiKey := &APIKey{
		ID:              82,
		UserID:          40,
		Key:             "sk-smart-routing-cache",
		Name:            "smart routing",
		GroupID:         &first,
		RoutingGroupIDs: []int64{first, second},
		Status:          StatusActive,
		User:            &User{ID: 40, Status: StatusActive},
		Group:           &Group{ID: first, Name: "first", Platform: PlatformOpenAI, Status: StatusActive},
	}
	svc := &APIKeyService{}

	payload, err := json.Marshal(&APIKeyAuthCacheEntry{Snapshot: svc.snapshotFromAPIKey(context.Background(), apiKey)})
	require.NoError(t, err)
	var cached APIKeyAuthCacheEntry
	require.NoError(t, json.Unmarshal(payload, &cached))

	materialized, used, err := svc.applyAuthCacheEntry(apiKey.Key, &cached)
	require.NoError(t, err)
	require.True(t, used)
	require.Equal(t, []int64{first, second}, materialized.RoutingGroupIDs)
}

func TestSmartRoutingAccountModelsUsesStrictCatalog(t *testing.T) {
	account := &Account{
		Platform: PlatformOpenAI,
		Credentials: map[string]any{
			"model_mapping": map[string]any{
				"gpt-4o":      "gpt-4o-mini",
				"deepseek-v3": "deepseek-chat",
				"*":           "fallback",
				"":            "invalid",
			},
		},
	}

	require.ElementsMatch(t, []string{"gpt-4o", "deepseek-v3"}, smartRoutingAccountModels(account))
	require.True(t, smartRoutingAccountClaims(account, "gpt-4o"))
	require.False(t, smartRoutingAccountClaims(account, "gpt-5.6"), "wildcard mappings must not turn the catalog into passthrough")
}

func TestSmartRoutingSelectionReleaseIsIdempotent(t *testing.T) {
	released := 0
	var once sync.Once
	selection := &AccountSelectionResult{Account: &Account{ID: 9}, ReleaseFunc: func() {
		once.Do(func() { released++ })
	}}
	ctx := context.WithValue(context.Background(), smartRoutingSelectionContextKey{}, &smartRoutingSelection{
		selection: selection,
		groupID:   1,
		model:     "gpt-4o",
	})

	got := takeSmartRoutingSelection(ctx, func() *int64 { id := int64(1); return &id }(), "gpt-4o")
	require.Same(t, selection, got)
	ReleaseSmartRoutingSelection(ctx)
	ReleaseSmartRoutingSelection(ctx)
	require.Equal(t, 1, released, "middleware and handler cleanup must tolerate double release")
}

type smartRoutingUserRepoForTest struct {
	userRepoStub
	user *User
}

func (s *smartRoutingUserRepoForTest) GetByID(context.Context, int64) (*User, error) {
	return s.user, nil
}

type smartRoutingGroupRepoForTest struct {
	groupRepoStub
	groups map[int64]*Group
}

type smartRoutingBatchGroupRepoForTest struct {
	GroupRepository
	groups map[int64]*Group
	calls  int
}

func (s *smartRoutingBatchGroupRepoForTest) GetRoutingGroups(_ context.Context, ids []int64) (map[int64]*Group, error) {
	s.calls++
	out := make(map[int64]*Group, len(ids))
	for _, id := range ids {
		if group := s.groups[id]; group != nil {
			out[id] = group
		}
	}
	return out, nil
}

type routingBatchSubscriptions struct {
	UserSubscriptionRepository
	calls int
}

func (s *routingBatchSubscriptions) ListActiveByUserID(context.Context, int64) ([]UserSubscription, error) {
	s.calls++
	return []UserSubscription{{GroupID: 7}}, nil
}

type routingBatchRates struct {
	UserGroupRateRepository
	calls int
}

func (r *routingBatchRates) GetRoutingRPMOverrides(_ context.Context, _ int64, ids []int64) (map[int64]*int, error) {
	r.calls++
	return map[int64]*int{ids[0]: new(0), ids[1]: new(25)}, nil
}

func TestSmartRoutingKeysSupportsMoreThanTenGroupsWithOneBatchLookup(t *testing.T) {
	groups := make(map[int64]*Group, 12)
	ids := make([]int64, 12)
	for i := range ids {
		id := int64(12 - i)
		ids[i] = id
		groups[id] = &Group{ID: id, Name: "group", Platform: PlatformOpenAI, Status: StatusActive}
	}
	groups[1].Platform, groups[2].Platform, groups[3].Platform = PlatformGemini, PlatformAntigravity, PlatformComposite
	groups[7].SubscriptionType = SubscriptionTypeSubscription
	user := &User{ID: 7, Status: StatusActive, AllowedGroups: ids, RestrictPublicGroups: true}
	repo := &smartRoutingBatchGroupRepoForTest{groups: groups}
	subs, rates := &routingBatchSubscriptions{}, &routingBatchRates{}
	keys, cache := newCreateLimitStubs()
	svc := newCreateLimitService(keys, cache, 0, 0)
	svc.userRepo, svc.groupRepo = &smartRoutingUserRepoForTest{user: user}, repo
	svc.userSubRepo, svc.userGroupRateRepo = subs, rates
	key, err := svc.Create(t.Context(), user.ID, CreateAPIKeyRequest{Name: "ordered", RoutingGroupIDs: ids})
	require.NoError(t, err)
	require.Equal(t, ids, key.RoutingGroupIDs)
	require.Equal(t, ids[0], *key.GroupID)
	require.Equal(t, 1, repo.calls)
	require.Equal(t, 1, subs.calls)
	got, err := svc.SmartRoutingKeys(t.Context(), key)
	require.NoError(t, err)
	require.Len(t, got, 12)
	require.Equal(t, 2, repo.calls)
	require.Equal(t, 2, subs.calls)
	require.Equal(t, 1, rates.calls)
	for i := range got {
		require.Equal(t, ids[i], *got[i].GroupID)
	}
	require.Zero(t, *got[0].User.UserGroupRPMOverride)
	require.Equal(t, 25, *got[1].User.UserGroupRPMOverride)
	require.Nil(t, got[2].User.UserGroupRPMOverride)
	require.Nil(t, user.UserGroupRPMOverride)

	user.AllowedGroups = ids[1:]
	groups[11].SubscriptionType = SubscriptionTypeSubscription
	groups[10].Status = StatusDisabled
	delete(groups, 9)
	got, err = svc.SmartRoutingKeys(t.Context(), key)
	require.NoError(t, err)
	require.Len(t, got, 8)
	require.Equal(t, int64(8), *got[0].GroupID)
	_, err = svc.Create(t.Context(), user.ID, CreateAPIKeyRequest{Name: "revoked", RoutingGroupIDs: ids})
	require.ErrorIs(t, err, ErrGroupNotAllowed)
}

func TestAPIKeyUpdate_LegacySingleAndSmartBindings(t *testing.T) {
	old := &Group{ID: 8, Platform: PlatformOpenAI, Status: StatusActive}
	next := &Group{ID: 9, Platform: PlatformGemini, Status: StatusActive}
	fixedOnly := &Group{ID: 10, Platform: "fixed-only", Status: StatusActive}
	for _, tc := range []struct {
		name   string
		before []int64
		req    UpdateAPIKeyRequest
		want   *Group
		routes []int64
	}{
		{"legacy change", []int64{8}, UpdateAPIKeyRequest{GroupID: &next.ID}, next, nil},
		{"single alias", []int64{8, 9}, UpdateAPIKeyRequest{RoutingGroupIDs: &[]int64{10}}, fixedOnly, nil},
		{"clear", []int64{8, 9}, UpdateAPIKeyRequest{RoutingGroupIDs: &[]int64{}}, old, nil},
		{"reorder", []int64{8, 9}, UpdateAPIKeyRequest{RoutingGroupIDs: &[]int64{9, 8}}, next, []int64{9, 8}},
		{"ambiguous", []int64{8, 9}, UpdateAPIKeyRequest{GroupID: &next.ID}, nil, nil},
		{"duplicate", nil, UpdateAPIKeyRequest{RoutingGroupIDs: &[]int64{8, 8}}, nil, nil},
		{"unsupported", nil, UpdateAPIKeyRequest{RoutingGroupIDs: &[]int64{8, 10}}, nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, keys := newUpdateFieldsAPIKeyService(&APIKey{ID: 1, UserID: 7, GroupID: &old.ID, Group: old, RoutingGroupIDs: tc.before})
			svc.userRepo = &smartRoutingUserRepoForTest{user: &User{ID: 7, Status: StatusActive}}
			groups := &smartRoutingBatchGroupRepoForTest{groups: map[int64]*Group{8: old, 9: next, 10: fixedOnly}}
			svc.groupRepo = groups
			got, err := svc.Update(t.Context(), 1, 7, tc.req)
			if tc.want == nil {
				require.Error(t, err)
				require.Empty(t, keys.updateFields)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.want.ID, *got.GroupID)
			require.Same(t, tc.want, got.Group)
			require.Equal(t, append([]int64{}, tc.routes...), got.RoutingGroupIDs)
			require.Equal(t, []APIKeyUpdateFields{{GroupID: true, RoutingGroupIDs: true}}, keys.updateFields)
			require.Equal(t, 1, groups.calls)
		})
	}
}

func (s *smartRoutingGroupRepoForTest) GetByID(_ context.Context, id int64) (*Group, error) {
	group, ok := s.groups[id]
	if !ok {
		return nil, ErrGroupNotFound
	}
	return group, nil
}

func TestSmartRoutingKeysPreservesOrderAndFiltersCurrentPermissions(t *testing.T) {
	first := &Group{ID: 101, Name: "first", Platform: PlatformOpenAI, Status: StatusActive}
	second := &Group{ID: 102, Name: "second", Platform: PlatformGrok, Status: StatusActive}
	disabled := &Group{ID: 103, Name: "disabled", Platform: PlatformOpenAI, Status: "disabled"}
	unsupported := &Group{ID: 104, Name: "unsupported", Platform: PlatformGemini, Status: StatusActive}
	forbidden := &Group{ID: 105, Name: "forbidden", Platform: PlatformOpenAI, Status: StatusActive, IsExclusive: true}
	user := &User{
		ID:                   7,
		Status:               StatusActive,
		AllowedGroups:        []int64{first.ID, second.ID},
		RestrictPublicGroups: true,
	}
	svc := &APIKeyService{
		userRepo: &smartRoutingUserRepoForTest{user: user},
		groupRepo: &smartRoutingGroupRepoForTest{groups: map[int64]*Group{
			first.ID: first, second.ID: second, disabled.ID: disabled,
			unsupported.ID: unsupported, forbidden.ID: forbidden,
		}},
	}
	key := &APIKey{UserID: user.ID, RoutingGroupIDs: []int64{
		first.ID, disabled.ID, forbidden.ID, 999, second.ID, unsupported.ID,
	}}

	got, err := svc.SmartRoutingKeys(context.Background(), key)
	require.NoError(t, err)
	require.Len(t, got, 2)
	require.Equal(t, []int64{first.ID, second.ID}, []int64{*got[0].GroupID, *got[1].GroupID})
	require.Same(t, first, got[0].Group)
	require.Same(t, second, got[1].Group)
}

type smartRoutingSchedulerForTest struct {
	selection *AccountSelectionResult
	err       error
	calls     int
	request   OpenAIAccountScheduleRequest
}

func (s *smartRoutingSchedulerForTest) Select(_ context.Context, request OpenAIAccountScheduleRequest) (*AccountSelectionResult, OpenAIAccountScheduleDecision, error) {
	s.calls++
	s.request = request
	if s.err != nil {
		return nil, OpenAIAccountScheduleDecision{}, s.err
	}
	return s.selection, OpenAIAccountScheduleDecision{Layer: "test"}, nil
}

func (*smartRoutingSchedulerForTest) ReportResult(int64, bool, *int) {}
func (*smartRoutingSchedulerForTest) ReportSwitch()                  {}
func (*smartRoutingSchedulerForTest) SnapshotMetrics() OpenAIAccountSchedulerMetricsSnapshot {
	return OpenAIAccountSchedulerMetricsSnapshot{}
}

func enableSmartRoutingSchedulerForTest(t *testing.T) {
	t.Helper()
	resetOpenAIAdvancedSchedulerSettingCacheForTest()
	openAIAdvancedSchedulerSettingCache.Store(&cachedOpenAIAdvancedSchedulerSetting{
		enabled:   true,
		expiresAt: time.Now().Add(time.Minute).UnixNano(),
	})
	t.Cleanup(resetOpenAIAdvancedSchedulerSettingCacheForTest)
}

func TestPrepareSmartRoutingReusesReservationAndReleasesOnce(t *testing.T) {
	enableSmartRoutingSchedulerForTest(t)
	group := &Group{ID: 201, Name: "openai", Platform: PlatformOpenAI, Status: StatusActive, Hydrated: true}
	groupID := group.ID
	released := 0
	scheduler := &smartRoutingSchedulerForTest{selection: &AccountSelectionResult{
		Account:     &Account{ID: 301, Platform: PlatformOpenAI},
		ReleaseFunc: func() { released++ },
	}}
	svc := &OpenAIGatewayService{openaiScheduler: scheduler}
	key := &APIKey{UserID: 7, GroupID: &groupID, Group: group}

	ctx, ok, err := svc.PrepareSmartRouting(WithSmartRoutingSessionHash(context.Background(), "stable-smart-routing-session"), key, "gpt-4o", "", OpenAIEndpointCapabilityChatCompletions, false)
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, 1, scheduler.calls)
	require.Equal(t, "gpt-4o", scheduler.request.RequestedModel)
	require.Equal(t, OpenAIUpstreamTransportAny, scheduler.request.RequiredTransport)
	require.Equal(t, "stable-smart-routing-session", scheduler.request.SessionHash)

	selected, decision, err := svc.SelectAccountWithSchedulerForCapability(ctx, &groupID, "", "", "gpt-4o", nil, OpenAIUpstreamTransportAny, OpenAIEndpointCapabilityChatCompletions, false, false, true, PlatformOpenAI)
	require.NoError(t, err)
	require.Same(t, scheduler.selection, selected)
	require.Equal(t, "smart_routing", decision.Layer)
	require.Equal(t, 1, scheduler.calls, "handler must reuse the middleware reservation")

	ReleaseSmartRoutingSelection(ctx)
	ReleaseSmartRoutingSelection(ctx)
	require.Equal(t, 1, released, "middleware and handler cleanup must release the reservation once")
}

func TestPrepareSmartRoutingTreatsNoAvailableAsCleanEarlyReturn(t *testing.T) {
	enableSmartRoutingSchedulerForTest(t)
	group := &Group{ID: 202, Name: "openai", Platform: PlatformOpenAI, Status: StatusActive, Hydrated: true}
	groupID := group.ID
	scheduler := &smartRoutingSchedulerForTest{err: ErrNoAvailableAccounts}
	svc := &OpenAIGatewayService{openaiScheduler: scheduler}
	key := &APIKey{UserID: 7, GroupID: &groupID, Group: group}

	ctx, ok, err := svc.PrepareSmartRouting(context.Background(), key, "gpt-4o", "", OpenAIEndpointCapabilityChatCompletions, false)
	require.NoError(t, err)
	require.False(t, ok)
	require.Equal(t, 1, scheduler.calls)
	ReleaseSmartRoutingSelection(ctx)
}
