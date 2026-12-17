package handler

import (
	"context"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	coderws "github.com/coder/websocket"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type wsSmartUsers struct{ service.UserRepository }

func (wsSmartUsers) GetByID(_ context.Context, id int64) (*service.User, error) {
	return &service.User{ID: id, Status: service.StatusActive, Concurrency: 1}, nil
}

type wsSmartSubscriptions struct {
	service.UserSubscriptionRepository
	id atomic.Int64
}

func (r *wsSmartSubscriptions) GetActiveByUserIDAndGroupID(_ context.Context, userID, groupID int64) (*service.UserSubscription, error) {
	return &service.UserSubscription{
		ID: r.id.Load(), UserID: userID, GroupID: groupID,
		Status: service.SubscriptionStatusActive, ExpiresAt: time.Now().Add(time.Hour),
	}, nil
}

type wsSmartGroups struct {
	service.GroupRepository
	mu     sync.Mutex
	groups map[int64]service.Group
}

func (r *wsSmartGroups) GetByID(_ context.Context, id int64) (*service.Group, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	group, ok := r.groups[id]
	if !ok {
		return nil, service.ErrGroupNotFound
	}
	return &group, nil
}

func wsSmartTestCase(mode string) (openAIResponsesWSUsageLogCase, *wsSmartGroups, *wsGroupPricingAPIKeyRepoStub) {
	repo := newWSGroupPricingAPIKeyRepoStub(8)
	repo.group.ModelAllowlist = wsAllowlistGroup(true, "other-model").ModelAllowlist
	target := repo.group
	target.ID++
	target.RateMultiplier = 2
	target.ModelAllowlist = wsAllowlistGroup(true, "gpt-5.6-sol").ModelAllowlist
	repo.apiKey.RoutingGroupIDs = []int64{repo.group.ID, target.ID}
	groups := &wsSmartGroups{groups: map[int64]service.Group{repo.group.ID: repo.group, target.ID: target}}
	return openAIResponsesWSUsageLogCase{
		apiKeyService:       service.NewAPIKeyService(repo, wsSmartUsers{}, groups, nil, nil, nil, &config.Config{}),
		apiKeyCredential:    wsGroupPricingKey,
		ingressMode:         mode,
		accountModelMapping: map[string]any{"gpt-5.6-sol": "gpt-5.6-sol"},
		firstPayload:        wsGroupPricingFirst,
		secondPayload:       `{"type":"response.create","model":"gpt-5.6-sol","previous_response_id":"resp_usage_e2e_1"}`,
	}, groups, repo
}

func TestOpenAIResponsesWebSocket_SmartRouteContinuationAndBilling(t *testing.T) {
	for _, mode := range []string{service.OpenAIWSIngressModePassthrough, service.OpenAIWSIngressModeCtxPool} {
		t.Run(mode, func(t *testing.T) {
			tc, groups, _ := wsSmartTestCase(mode)
			target := wsGroupPricingGroupID + 1
			tc.afterFirstUpstreamRequest = func(*service.ChannelService) error {
				groups.mu.Lock()
				defer groups.mu.Unlock()
				group := groups.groups[target]
				group.RateMultiplier = 0.5
				groups.groups[target] = group
				return nil
			}
			got := runOpenAIResponsesWebSocketUsageLogCase(t, tc)
			require.Len(t, got.logs, 2)
			for _, log := range got.logs {
				require.Equal(t, &target, log.GroupID)
			}
			require.Equal(t, 2.0, got.logs[0].RateMultiplier)
			require.Equal(t, 0.5, got.logs[1].RateMultiplier)
			require.Equal(t, "resp_usage_e2e_1", gjson.GetBytes(got.upstreamPayloads[1], "previous_response_id").String())
		})
	}
}

func TestOpenAIResponsesWebSocket_SmartRouteRevocation(t *testing.T) {
	for _, revoke := range []string{"key", "group", "model"} {
		t.Run(revoke, func(t *testing.T) {
			tc, groups, repo := wsSmartTestCase(service.OpenAIWSIngressModePassthrough)
			tc.secondTurnCloseExpected = true
			tc.closeReason = errOpenAIWSGroupUnauthorized.Error()
			tc.afterFirstUpstreamRequest = func(*service.ChannelService) error {
				if revoke == "key" {
					return repo.adminUpdate(tc.apiKeyService, func(key *service.APIKey, _ *service.Group) {
						key.RoutingGroupIDs = []int64{wsGroupPricingGroupID}
					})
				}
				groups.mu.Lock()
				defer groups.mu.Unlock()
				target := wsGroupPricingGroupID + 1
				group := groups.groups[target]
				if revoke == "group" {
					delete(groups.groups, target)
				} else {
					group.ModelAllowlist = wsAllowlistGroup(true, "different").ModelAllowlist
					groups.groups[target] = group
				}
				return nil
			}
			runOpenAIResponsesWebSocketUsageLogCase(t, tc)
		})
	}
}

func TestOpenAIResponsesWebSocket_SmartRouteSubscriptionRefresh(t *testing.T) {
	tc, groups, repo := wsSmartTestCase(service.OpenAIWSIngressModePassthrough)
	target := wsGroupPricingGroupID + 1
	group := groups.groups[target]
	group.SubscriptionType = service.SubscriptionTypeSubscription
	groups.groups[target] = group
	subs := &wsSmartSubscriptions{}
	subs.id.Store(601)
	tc.apiKeyService = service.NewAPIKeyService(repo, wsSmartUsers{}, groups, subs, nil, nil, &config.Config{})
	tc.afterFirstUpstreamRequest = func(*service.ChannelService) error {
		subs.id.Store(602)
		return nil
	}
	got := runOpenAIResponsesWebSocketUsageLogCase(t, tc)
	require.Len(t, got.logs, 2)
	for i, log := range got.logs {
		require.Equal(t, &target, log.GroupID)
		require.NotNil(t, log.SubscriptionID)
		require.EqualValues(t, 601+i, *log.SubscriptionID)
	}
}

func TestOpenAIResponsesWebSocket_SmartRouteRejectsUnknownOwner(t *testing.T) {
	for _, first := range []bool{true, false} {
		tc, _, _ := wsSmartTestCase(service.OpenAIWSIngressModePassthrough)
		tc.closeReason = errWSPreviousResponseOwner.Error()
		tc.secondPayload = `{"type":"response.create","model":"gpt-5.6-sol","previous_response_id":"resp_unknown"}`
		if first {
			tc.firstPayload, tc.secondPayload = tc.secondPayload, ""
			tc.firstFrameCloseExpected = true
		} else {
			tc.secondTurnCloseExpected = true
		}
		runOpenAIResponsesWebSocketUsageLogCase(t, tc)
	}
}

func TestOpenAIResponsesWebSocket_SmartRouteOwnerAndSlotRelease(t *testing.T) {
	useShortWSUserSlotWait(t)
	tc, groups, _ := wsSmartTestCase(service.OpenAIWSIngressModePassthrough)
	key, err := tc.apiKeyService.GetByKey(t.Context(), wsGroupPricingKey)
	require.NoError(t, err)
	primary, target := key.RoutingGroupIDs[0], key.RoutingGroupIDs[1]
	group := groups.groups[primary]
	group.ModelAllowlist = groups.groups[target].ModelAllowlist
	group.RateMultiplier = 0.1
	groups.groups[primary] = group

	var attempts atomic.Int32
	cache := &concurrencyCacheMock{
		acquireAccountSlotFn: func(ctx context.Context, _ int64, _ int, _ string) (bool, error) {
			return true, nil
		},
		acquireUserSlotFn: func(ctx context.Context, _ int64, _ int, _ string) (bool, error) {
			group, ok := ctx.Value(ctxkey.Group).(*service.Group)
			if !ok || group == nil {
				t.Error("missing billing group at slot acquisition")
				return false, nil
			}
			if group.ID != target {
				t.Errorf("user slot checked for group %d, want response owner group %d", group.ID, target)
			}
			attempts.Add(1)
			return false, nil
		},
	}
	cfg := &config.Config{RunMode: config.RunModeSimple}
	cfg.Gateway.OpenAIWS.Enabled = true
	cfg.Gateway.OpenAIWS.APIKeyEnabled = true
	cfg.Gateway.OpenAIWS.ResponsesWebsocketsV2 = true
	cfg.Gateway.OpenAIWS.ModeRouterV2Enabled = true
	accountRepo := &openAIWSUsageHandlerAccountRepoStub{account: service.Account{
		ID: 9901, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey,
		Status: service.StatusActive, Schedulable: true, Concurrency: 1,
		Credentials: map[string]any{"model_mapping": tc.accountModelMapping},
		Extra: map[string]any{
			"openai_apikey_responses_websockets_v2_enabled": true,
			"openai_apikey_responses_websockets_v2_mode":    tc.ingressMode,
		},
	}}
	billing := service.NewBillingCacheService(nil, nil, nil, nil, nil, nil, cfg, nil)
	t.Cleanup(billing.Stop)
	slots := service.NewConcurrencyService(cache)
	gateway := service.NewOpenAIGatewayService(accountRepo, nil, nil, nil, nil, nil, nil, cfg, nil,
		slots, service.NewBillingService(cfg, nil), nil, billing, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	require.NoError(t, gateway.BindOpenAIHTTPResponseOwner(t.Context(), primary, "resp_usage_e2e_1", key.UserID+1, key.ID+1))
	require.NoError(t, gateway.BindOpenAIHTTPResponseOwner(t.Context(), target, "resp_usage_e2e_1", key.UserID, key.ID))
	h := &OpenAIGatewayHandler{
		cfg: cfg, gatewayService: gateway, billingCacheService: billing, apiKeyService: tc.apiKeyService,
		concurrencyHelper: NewConcurrencyHelper(slots, SSEPingFormatNone, time.Second),
	}
	done := make(chan struct{})
	router := gin.New()
	router.GET("/backend-api/codex/responses", func(c *gin.Context) {
		defer close(done)
		c.Set(string(middleware.ContextKeyAPIKey), key)
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: key.UserID, Concurrency: 1})
		h.ResponsesWebSocket(c)
	})
	server := httptest.NewServer(router)
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	conn, _, err := coderws.Dial(ctx, "ws"+strings.TrimPrefix(server.URL, "http")+"/backend-api/codex/responses", nil)
	require.NoError(t, err)
	defer func() { _ = conn.CloseNow() }()
	require.NoError(t, conn.Write(ctx, coderws.MessageText, []byte(tc.secondPayload)))
	_, _, err = conn.Read(ctx)
	require.Equal(t, coderws.StatusTryAgainLater, coderws.CloseStatus(err))
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	require.Greater(t, attempts.Load(), int32(1), "the full user slot must be retried before timeout")
	require.EqualValues(t, 1, atomic.LoadInt32(&cache.releaseAccountCalled))
	require.Zero(t, atomic.LoadInt32(&cache.releaseUserCalled))
}
