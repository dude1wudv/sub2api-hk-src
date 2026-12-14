//go:build unit

package handler

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestGeminiSmartRoutingNative(t *testing.T) {
	gin.SetMode(gin.TestMode)
	first := &service.Group{ID: 801, Hydrated: true, Status: service.StatusActive, Platform: service.PlatformGemini,
		ModelAllowlist: service.GroupModelAllowlist{Enabled: true, Models: []string{"alpha", "both"}}}
	second := &service.Group{ID: 802, Hydrated: true, Status: service.StatusActive, Platform: service.PlatformAntigravity,
		ModelAllowlist: service.GroupModelAllowlist{Enabled: true, Models: []string{"both", "gamma", "gemini-wrong"}}}
	composite := &service.Group{ID: 803, Hydrated: true, Status: service.StatusActive, Platform: service.PlatformComposite,
		ModelAllowlist: service.GroupModelAllowlist{Enabled: true, Models: []string{"public-alias"}}}
	groups := &groupMapRepo{fakeGroupRepo: &fakeGroupRepo{}, groups: map[int64]*service.Group{801: first, 802: second, 803: composite}}
	user := &service.User{ID: 7, Status: service.StatusActive, Balance: 100}
	key := &service.APIKey{ID: 8, Key: "gemini-test", Status: service.StatusActive, UserID: user.ID, User: user,
		GroupID: &first.ID, Group: first, RoutingGroupIDs: []int64{801, 802, 803}}
	native := &service.Account{ID: 11, Platform: service.PlatformGemini, Status: service.StatusActive, Schedulable: true,
		AccountGroups: []service.AccountGroup{{GroupID: 801}}, Credentials: map[string]any{"model_mapping": map[string]any{
			"alpha": "gemini-2.5-flash", "both": "gemini-2.5-flash", "hidden": "gemini-2.5-pro"}}}
	ag := &service.Account{ID: 12, Platform: service.PlatformAntigravity, Status: service.StatusActive, Schedulable: true,
		AccountGroups: []service.AccountGroup{{GroupID: 802}, {GroupID: 803}}, Credentials: map[string]any{"model_mapping": map[string]any{
			"both": "gemini-2.5-pro", "gamma": "gemini-2.5-pro", "gemini-wrong": "claude-sonnet-4-5"}}}
	snapshot := service.NewSchedulerSnapshotService(&groupScopedSchedulerCache{fakeSchedulerCache: &fakeSchedulerCache{accounts: []*service.Account{native, ag}}}, nil, nil, nil, nil)
	cfg := &config.Config{RunMode: config.RunModeStandard}
	repo := &compositeWSRouteRepo{routes: []service.CompositeModelRoute{{
		GroupID: 803, Enabled: true, PublicModel: "public-alias", MatchType: service.CompositeRouteMatchExact,
		Endpoint: service.CompositeRouteEndpointGemini, TargetPlatform: service.PlatformAntigravity, UpstreamModel: "gamma",
	}}}
	resolver := service.NewCompositeRouteResolver(repo)
	gateway := service.NewGatewayService(nil, groups, nil, nil, nil, nil, nil, nil, cfg, snapshot, nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, resolver, nil, nil)
	h := &GatewayHandler{gatewayService: gateway}
	router := gin.New()
	var selected *service.APIKey
	var upstream string
	for _, prefix := range []string{"/v1beta", "/antigravity/v1beta"} {
		r := router.Group(prefix)
		if prefix != "/v1beta" {
			r.Use(middleware.ForcePlatform(service.PlatformAntigravity))
		}
		r.Use(func(c *gin.Context) {
			keys := service.NewAPIKeyService(&smartRoutingIntegrationKeyRepo{key: key}, &smartRoutingIntegrationUserRepo{user: user}, groups, nil, nil, nil, cfg)
			middleware.GoogleKeyAuthWithRouting(keys, nil, cfg, h.GeminiRoutingGateway())(c)
		}, middleware.GroupModelAllowlist(), func(c *gin.Context) {
			selected, _ = middleware.GetAPIKeyFromContext(c)
			upstream, _ = service.ResolvedUpstreamModelFromContext(c.Request.Context())
		})
		r.GET("/models", h.GeminiV1BetaListModels)
		r.GET("/models/:model", h.GeminiV1BetaGetModel)
		r.POST("/models/*modelAction", h.GeminiV1BetaModels)
		r.GET("/cachedContents", func(c *gin.Context) { c.Status(http.StatusNoContent) })
		r.DELETE("/cachedContents/:cacheID", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	}
	call := func(method, path, body string, status int) gjson.Result {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("x-goog-api-key", key.Key)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, status, w.Code, "%s %s", path, w.Body.String())
		return gjson.ParseBytes(w.Body.Bytes())
	}
	page := call("GET", "/v1beta/models?pageSize=2", "", 200)
	require.JSONEq(t, `["models/alpha","models/both"]`, page.Get("models.#.name").Raw)
	token := page.Get("nextPageToken").String()
	require.NotEmpty(t, token)
	page = call("GET", "/v1beta/models?pageSize=2&pageToken="+url.QueryEscape(token), "", 200)
	require.JSONEq(t, `["models/gamma","models/public-alias"]`, page.Get("models.#.name").Raw)
	require.False(t, page.Get("nextPageToken").Exists())
	// Antigravity 补充默认映射后，公开别名可能排在第三页或更后面。
	second.ModelAllowlist.Enabled = false
	all := call("GET", "/v1beta/models?pageSize=1000", "", 200).Get("models.#.name").Array()
	var names []string
	for _, id := range all {
		names = append(names, id.String())
	}
	require.Contains(t, names, "models/gemini-3-flash")
	require.Contains(t, names, "models/public-alias")
	require.NotContains(t, names, "models/gemini-wrong")
	var paged []string
	token = ""
	for {
		page = call("GET", "/v1beta/models?pageSize=2&pageToken="+url.QueryEscape(token), "", 200)
		ids := page.Get("models.#.name").Array()
		require.NotEmpty(t, ids)
		require.LessOrEqual(t, len(ids), 2)
		for _, id := range ids {
			paged = append(paged, id.String())
		}
		require.LessOrEqual(t, len(paged), len(names))
		token = page.Get("nextPageToken").String()
		if token == "" {
			break
		}
	}
	require.Equal(t, names, paged)
	second.ModelAllowlist.Enabled = true
	call("GET", "/v1beta/models?pageToken=invalid", "", 400)
	call("GET", "/v1beta/models?pageToken=100", "", 400)
	call("GET", "/v1beta/models/hidden", "", 404)
	call("GET", "/v1beta/models/gemini-wrong", "", 404)
	call("GET", "/antigravity/v1beta/models/alpha", "", 404)
	detail := call("GET", "/antigravity/v1beta/models/public-alias", "", 200)
	require.Equal(t, "models/public-alias", detail.Get("name").String())
	require.Equal(t, composite.ID, *selected.GroupID)
	require.Equal(t, "gamma", upstream)
	call("GET", "/v1beta/cachedContents", "", 400)
	call("DELETE", "/v1beta/cachedContents/abc", "", 400)
	call("POST", "/v1beta/models/alpha:generateContent", `{"cachedContent":"cachedContents/abc"}`, 400)
	call("POST", "/v1beta/models/alpha:countTokens", `{"generateContentRequest":{"cachedContent":"cachedContents/abc"}}`, 400)
	key.RoutingGroupIDs = []int64{801}
	call("GET", "/v1beta/cachedContents", "", 204)
	require.Empty(t, selected.RoutingGroupIDs)
	require.Equal(t, []int64{801}, key.RoutingGroupIDs)
	key.RoutingGroupIDs = []int64{802}
	call("GET", "/v1beta/models/gamma", "", 200)
	require.Equal(t, second.ID, *selected.GroupID)
	second.IsExclusive = true
	call("GET", "/v1beta/models/gamma", "", 403)
	key.RoutingGroupIDs = []int64{803}
	repo.err = errors.New("route storage offline")
	resolver.InvalidateGroup(803)
	call("GET", "/v1beta/models/public-alias", "", 503)
	call("GET", "/v1beta/models", "", 503)
}

func TestGeminiSmartRoutingSelectedGroupBilling(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var path string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"role":"model","parts":[{"text":"ok"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":10,"candidatesTokenCount":5,"totalTokenCount":15}}`))
	}))
	defer server.Close()
	base, err := url.Parse(server.URL)
	require.NoError(t, err)
	upstream := &smartRoutingLocalUpstream{base: base, client: server.Client()}
	first := &service.Group{ID: 901, Platform: service.PlatformGemini, Hydrated: true, Status: service.StatusActive, RateMultiplier: 9}
	selected := &service.Group{ID: 902, Platform: service.PlatformGemini, Hydrated: true, Status: service.StatusActive, RateMultiplier: 2, SubscriptionType: service.SubscriptionTypeSubscription}
	groups := &groupMapRepo{fakeGroupRepo: &fakeGroupRepo{}, groups: map[int64]*service.Group{901: first, 902: selected}}
	user := &service.User{ID: 7, Status: service.StatusActive, Concurrency: 10}
	key := &service.APIKey{ID: 8, Key: "gemini-test", UserID: user.ID, User: user, Status: service.StatusActive, GroupID: &first.ID, Group: first, RoutingGroupIDs: []int64{901, 902}}
	account := &service.Account{ID: 903, Status: service.StatusActive, Schedulable: true, Platform: service.PlatformGemini, Type: service.AccountTypeAPIKey, Concurrency: 1,
		Credentials:   map[string]any{"api_key": "unit", "model_mapping": map[string]any{"public": "gemini-2.5-flash"}},
		AccountGroups: []service.AccountGroup{{AccountID: 903, GroupID: selected.ID}}}
	snapshot := service.NewSchedulerSnapshotService(&groupScopedSchedulerCache{fakeSchedulerCache: &fakeSchedulerCache{accounts: []*service.Account{account}}}, nil, nil, nil, nil)
	concurrency := service.NewConcurrencyService(&smartRoutingIntegrationConcurrency{})
	usage := &smartRoutingIntegrationUsageRepo{}
	billing := &smartRoutingIntegrationBillingRepo{}
	rates := &smartRoutingIntegrationRates{rate: 0.25}
	now := time.Now()
	subs := &smartRoutingIntegrationSubscriptions{sub: &service.UserSubscription{ID: 904, UserID: user.ID, GroupID: selected.ID, Status: service.SubscriptionStatusActive, StartsAt: now, ExpiresAt: now.Add(time.Hour), DailyWindowStart: &now, WeeklyWindowStart: &now, MonthlyWindowStart: &now}}
	cfg := &config.Config{RunMode: config.RunModeStandard}
	cfg.Default.RateMultiplier = 1
	admission := service.NewBillingCacheService(nil, nil, nil, nil, nil, nil, &config.Config{RunMode: config.RunModeSimple}, nil)
	defer admission.Stop()
	t.Setenv("SUB2API_DISABLE_BACKGROUND_JOBS", "1")
	cfg.Pricing.FallbackFile = "../../resources/model-pricing/model_prices_and_context_window.json"
	catalog := service.NewPricingService(cfg, nil)
	defer catalog.Stop()
	require.NoError(t, catalog.Initialize())
	pricing := service.NewBillingService(cfg, catalog)
	gateway := service.NewGatewayService(nil, groups, usage, billing, nil, subs, rates, nil, cfg, snapshot, concurrency, pricing, &service.RateLimitService{}, admission, nil,
		upstream, &service.DeferredService{}, nil, nil, nil, nil, nil, nil, nil, service.NewModelPricingResolver(nil, pricing), nil, nil, nil)
	h := &GatewayHandler{gatewayService: gateway, billingCacheService: admission, concurrencyHelper: NewConcurrencyHelper(concurrency, SSEPingFormatNone, 0), cfg: cfg,
		geminiCompatService: service.NewGeminiMessagesCompatService(nil, groups, nil, snapshot, nil, nil, upstream, nil, cfg)}
	keys := service.NewAPIKeyService(&smartRoutingIntegrationKeyRepo{key: key}, &smartRoutingIntegrationUserRepo{user: user}, groups, subs, rates, nil, cfg)
	subService := service.NewSubscriptionService(groups, subs, nil, nil, cfg)
	defer subService.Stop()
	router := gin.New()
	router.Use(middleware.GoogleKeyAuthWithRouting(keys, subService, cfg, h.GeminiRoutingGateway()), middleware.GroupModelAllowlist())
	router.POST("/v1beta/models/*modelAction", h.GeminiV1BetaModels)
	req := httptest.NewRequest(http.MethodPost, "/v1beta/models/public:generateContent", strings.NewReader(`{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", key.Key)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, 200, w.Code, w.Body.String())
	require.Equal(t, "/v1beta/models/gemini-2.5-flash:generateContent", path)
	require.Len(t, usage.logs, 1)
	log := usage.logs[0]
	require.Equal(t, selected.ID, *log.GroupID)
	require.Equal(t, account.ID, log.AccountID)
	require.Equal(t, []int64{selected.ID}, rates.groups)
	require.Equal(t, 10, log.InputTokens)
	require.Equal(t, 5, log.OutputTokens)
	require.Equal(t, "public", log.RequestedModel)
	require.Equal(t, "gemini-2.5-flash", *log.UpstreamModel)
	require.Equal(t, subs.sub.ID, *log.SubscriptionID)
	require.Equal(t, 0.25, log.RateMultiplier)
	const total = (10*0.30 + 5*2.50) / 1e6
	require.InDelta(t, total, log.TotalCost, 1e-12)
	require.InDelta(t, total*0.25, log.ActualCost, 1e-12)
	require.Len(t, billing.commands, 1)
	cmd := billing.commands[0]
	require.Equal(t, key.ID, cmd.APIKeyID)
	require.Equal(t, account.ID, cmd.AccountID)
	require.Equal(t, subs.sub.ID, *cmd.SubscriptionID)
	// 入账指令按 PostgreSQL NUMERIC 的 8 位小数精度量化。
	require.Equal(t, 0.00000388, cmd.SubscriptionCost)
	require.Zero(t, cmd.BalanceCost)
}
