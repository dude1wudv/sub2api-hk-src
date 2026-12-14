package routes

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	servermiddleware "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/internal/web"
	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

type keyBillingRouteAPIKeyRepo struct {
	service.APIKeyRepository
	apiKey *service.APIKey
}

func (r *keyBillingRouteAPIKeyRepo) GetByKeyForAuth(_ context.Context, key string) (*service.APIKey, error) {
	if r.apiKey == nil || key != r.apiKey.Key {
		return nil, service.ErrAPIKeyNotFound
	}
	clone := *r.apiKey
	return &clone, nil
}

type keyBillingRouteRateRepo struct {
	service.UserGroupRateRepository
	lookupCalls int
	batchCalls  int
}

func (r *keyBillingRouteRateRepo) GetByUserID(context.Context, int64) (map[int64]float64, error) {
	r.batchCalls++
	return map[int64]float64{42: 0.5, 8: 0}, nil
}

type keyBillingRouteUserRepo struct {
	service.UserRepository
	user *service.User
}

func (r *keyBillingRouteUserRepo) GetByID(context.Context, int64) (*service.User, error) {
	return r.user, nil
}

type keyBillingRouteGroupRepo struct {
	service.GroupRepository
	group *service.Group
}

func (r *keyBillingRouteGroupRepo) GetByIDLite(_ context.Context, id int64) (*service.Group, error) {
	if r.group == nil || id != r.group.ID {
		return nil, service.ErrGroupNotFound
	}
	return r.group, nil
}

func (r *keyBillingRouteRateRepo) GetByUserAndGroup(context.Context, int64, int64) (*float64, error) {
	r.lookupCalls++
	return nil, nil
}

func (r *keyBillingRouteRateRepo) GetRPMOverrideByUserAndGroup(context.Context, int64, int64) (*int, error) {
	return nil, nil
}

func newKeyBillingRouteTestRouter(runMode string, groups service.GroupRepository, configure ...func(*service.APIKey)) (*gin.Engine, *keyBillingRouteRateRepo, string) {
	gin.SetMode(gin.TestMode)
	group := &service.Group{
		ID:               42,
		Name:             "标准分组",
		Description:      "共享账号",
		I18n:             service.GroupI18n{"en": {Name: "Standard"}},
		Status:           service.StatusActive,
		Hydrated:         true,
		Platform:         service.PlatformOpenAI,
		SubscriptionType: service.SubscriptionTypeStandard,
		RateMultiplier:   0.75,
	}
	user := &service.User{ID: 7, Role: service.RoleUser, Status: service.StatusActive, Balance: 10}
	var groupID *int64
	var apiKeyGroup *service.Group
	if runMode != config.RunModeSimple {
		groupID = &group.ID
		apiKeyGroup = group
	}
	apiKey := &service.APIKey{
		ID:      100,
		UserID:  user.ID,
		Key:     "billing-route-test-key",
		Status:  service.StatusActive,
		User:    user,
		GroupID: groupID,
		Group:   apiKeyGroup,
	}
	for _, apply := range configure {
		apply(apiKey)
	}
	cfg := &config.Config{RunMode: runMode}
	rateRepo := &keyBillingRouteRateRepo{}
	if groups == nil {
		groups = &keyBillingRouteGroupRepo{group: group}
	}
	apiKeyService := service.NewAPIKeyService(
		&keyBillingRouteAPIKeyRepo{apiKey: apiKey}, &keyBillingRouteUserRepo{user: user}, groups, nil, rateRepo, nil, cfg,
	)
	gatewayService := service.NewGatewayService(
		nil, nil, nil, nil, nil, nil, rateRepo, nil, cfg, nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil,
	)
	openAIGatewayService := service.NewOpenAIGatewayService(
		nil, nil, nil, nil, nil, rateRepo, nil, cfg, nil, nil, nil,
		nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil,
	)
	gatewayHandler := handler.NewGatewayHandler(
		gatewayService, openAIGatewayService, nil, nil, nil, nil, nil, nil,
		apiKeyService, nil, nil, nil, nil, cfg, nil,
	)

	router := gin.New()
	if web.HasEmbeddedFrontend() {
		router.Use(web.ServeEmbeddedFrontend())
	}
	RegisterGatewayRoutes(
		router,
		&handler.Handlers{Gateway: gatewayHandler, OpenAIGateway: &handler.OpenAIGatewayHandler{}},
		servermiddleware.NewSmartRoutingAPIKeyAuthMiddleware(apiKeyService, nil, cfg, openAIGatewayService, gatewayService),
		apiKeyService,
		nil,
		nil,
		nil,
		nil,
		cfg,
	)
	return router, rateRepo, apiKey.Key
}

func TestGatewayRoutesKeyBillingInfoPathIsRegistered(t *testing.T) {
	router := newGatewayRoutesTestRouter()

	for _, route := range router.Routes() {
		if route.Method == http.MethodGet && route.Path == "/v1/sub2api/billing" {
			return
		}
	}

	t.Fatal("GET /v1/sub2api/billing should be registered")
}

type keyBillingRouteGroups struct {
	service.GroupRepository
	groups map[int64]*service.Group
}

func (r *keyBillingRouteGroups) GetRoutingGroups(_ context.Context, ids []int64) (map[int64]*service.Group, error) {
	found := make(map[int64]*service.Group)
	for _, id := range ids {
		if g := r.groups[id]; g != nil {
			found[id] = g
		}
	}
	return found, nil
}

func TestGatewayAccountAliasRoutingBilling(t *testing.T) {
	groups := &keyBillingRouteGroups{groups: map[int64]*service.Group{
		8: {ID: 8, Platform: service.PlatformGemini, Status: service.StatusActive, RateMultiplier: 3},
		9: {ID: 9, Platform: service.PlatformOpenAI, Status: service.StatusActive, IsExclusive: true},
	}}
	router, rates, key := newKeyBillingRouteTestRouter(config.RunModeStandard, groups, func(k *service.APIKey) {
		k.RoutingGroupIDs = []int64{42, 9, 8}
		groups.groups[42] = k.Group
	})
	for _, path := range []string{"/v1/account/billing", "/v1/sub2api/billing"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("x-api-key", key)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, http.StatusOK, w.Code, "%s: %s", path, w.Body.String())
		var got struct {
			Rate   float64 `json:"effective_rate_multiplier"`
			Groups []struct {
				ID   int64    `json:"id"`
				Rate *float64 `json:"effective_rate_multiplier"`
			} `json:"groups"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
		require.Len(t, got.Groups, 2)
		require.Equal(t, int64(42), got.Groups[0].ID)
		require.Equal(t, int64(8), got.Groups[1].ID)
		require.Equal(t, 0.5, got.Rate)
		require.NotNil(t, got.Groups[0].Rate)
		require.NotNil(t, got.Groups[1].Rate)
		require.Equal(t, got.Rate, *got.Groups[0].Rate)
		require.Zero(t, *got.Groups[1].Rate)
	}
	require.Equal(t, 2, rates.batchCalls)
	require.Zero(t, rates.lookupCalls)
}

func TestGatewayAccountAliasesUseKeyPermissions(t *testing.T) {
	paths := []string{"/v1/account", "/v1/account/summary", "/v1/account/key", "/v1/account/groups", "/v1/account/usage", "/v1/account/billing"}
	for _, tc := range []struct {
		name      string
		configure func(*service.APIKey)
		want      int
	}{
		{"missing", func(*service.APIKey) {}, http.StatusUnauthorized},
		{"downstream", func(k *service.APIKey) { k.DownstreamEnabled = true }, http.StatusForbidden},
		{"disabled", func(k *service.APIKey) { k.Status = service.StatusDisabled }, http.StatusUnauthorized},
		{"expired", func(k *service.APIKey) { k.Status = service.StatusAPIKeyExpired }, http.StatusForbidden},
		{"exhausted", func(k *service.APIKey) { k.Status = service.StatusAPIKeyQuotaExhausted }, http.StatusTooManyRequests},
	} {
		t.Run(tc.name, func(t *testing.T) {
			router, _, key := newKeyBillingRouteTestRouter(config.RunModeStandard, nil, tc.configure)
			for i, path := range paths {
				if tc.name == "exhausted" && i >= 2 {
					continue
				}
				req := httptest.NewRequest(http.MethodGet, path, nil)
				if tc.name != "missing" {
					req.Header.Set("x-api-key", key)
				}
				w := httptest.NewRecorder()
				router.ServeHTTP(w, req)
				want := tc.want
				if tc.name == "expired" && i < 2 {
					want = http.StatusUnauthorized
				}
				require.Equal(t, want, w.Code, path)
			}
		})
	}
}

func TestGatewayAccountAliasSharedCounters(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	router := gin.New()
	key := &service.APIKey{ID: 99, Status: service.StatusAPIKeyQuotaExhausted}
	gateway := router.Group("/v1", func(c *gin.Context) {
		c.Set(string(servermiddleware.ContextKeyAPIKey), key)
	})
	registerKeySelfServiceRoutes(gateway, &handler.Handlers{Gateway: &handler.GatewayHandler{}}, client)
	request := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v1/"+path, nil))
		return w
	}
	for i := 0; i < servermiddleware.KeyInfoRateLimitPerMinute; i++ {
		w := request("sub2api/account")
		require.Empty(t, w.Header().Get("Retry-After"))
	}
	for _, path := range []string{"account", "account/summary"} {
		w := request(path)
		require.Equal(t, http.StatusTooManyRequests, w.Code)
		require.NotEmpty(t, w.Header().Get("Retry-After"))
		require.Contains(t, w.Body.String(), "key_info_rate_limited")
	}
	key.ID++
	require.Empty(t, request("account").Header().Get("Retry-After"))
	for i := 0; i < servermiddleware.KeyInfoRateLimitPerMinute; i++ {
		require.Empty(t, request("sub2api/billing").Header().Get("Retry-After"))
	}
	require.NotEmpty(t, request("account/billing").Header().Get("Retry-After"))
}

func TestGatewayRoutesKeyBillingInfoEndToEnd(t *testing.T) {
	t.Run("missing credentials", func(t *testing.T) {
		router, rateRepo, _ := newKeyBillingRouteTestRouter(config.RunModeStandard, nil)
		w := httptest.NewRecorder()

		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v1/sub2api/billing", nil))

		require.Equal(t, http.StatusUnauthorized, w.Code)
		require.Contains(t, w.Header().Get("Content-Type"), "application/json")
		require.NotContains(t, strings.ToLower(w.Body.String()), "<!doctype html>")
		require.Zero(t, rateRepo.lookupCalls)
	})

	t.Run("standard mode", func(t *testing.T) {
		router, rateRepo, key := newKeyBillingRouteTestRouter(config.RunModeStandard, nil)
		req := httptest.NewRequest(http.MethodGet, "/v1/sub2api/billing", nil)
		req.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()

		router.ServeHTTP(w, req)

		require.Equal(t, http.StatusOK, w.Code)
		require.Contains(t, w.Header().Get("Content-Type"), "application/json")
		require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
		require.NotContains(t, strings.ToLower(w.Body.String()), "<!doctype html>")
		var body map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		require.Equal(t, "sub2api.key_billing", body["object"])
		require.NotContains(t, body, "group_name")
		require.NotContains(t, body, "group_description")
		require.Equal(t, 0.75, body["effective_rate_multiplier"])
		require.Equal(t, 1, rateRepo.lookupCalls)
	})

	t.Run("requested group belongs to the calling key", func(t *testing.T) {
		router, _, key := newKeyBillingRouteTestRouter(config.RunModeStandard, nil)
		req := httptest.NewRequest(http.MethodGet, "/v1/sub2api/billing?include=group&group_id=99", nil)
		req.Header.Set("x-api-key", key)
		req.Header.Set("Accept-Language", "en")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		require.Equal(t, http.StatusOK, w.Code)
		var body map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		require.Equal(t, "Standard", body["group_name"])
		require.Equal(t, "共享账号", body["group_description"])
		require.Equal(t, 0.75, body["group_rate_multiplier"])
		require.NotContains(t, body, "group_id")
		require.NotContains(t, w.Body.String(), key)
	})

	t.Run("include accepts a list of sections", func(t *testing.T) {
		for query, wantGroup := range map[string]bool{
			"include=group,model_pricing":         true,
			"include=model_pricing,%20group":      true,
			"include=model_pricing&include=group": true,
			"include=group&include=model_pricing": true,
			"include=model_pricing":               false,
			"include=groups":                      false,
			"include=":                            false,
		} {
			router, _, key := newKeyBillingRouteTestRouter(config.RunModeStandard, nil)
			req := httptest.NewRequest(http.MethodGet, "/v1/sub2api/billing?"+query, nil)
			req.Header.Set("x-api-key", key)
			req.Header.Set("Accept-Language", "en")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)

			require.Equal(t, http.StatusOK, w.Code, query)
			var body map[string]any
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body), query)
			require.Equal(t, 0.75, body["effective_rate_multiplier"], query)
			if wantGroup {
				require.Equal(t, "Standard", body["group_name"], query)
			} else {
				require.NotContains(t, body, "group_name", query)
			}
		}
	})

	t.Run("optional group lookup failure preserves billing rates", func(t *testing.T) {
		router, _, key := newKeyBillingRouteTestRouter(config.RunModeStandard, &keyBillingRouteGroupRepo{})
		req := httptest.NewRequest(http.MethodGet, "/v1/sub2api/billing?include=group", nil)
		req.Header.Set("x-api-key", key)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, http.StatusOK, w.Code)
		var body map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		require.Equal(t, 0.75, body["effective_rate_multiplier"])
		require.NotContains(t, body, "group_name")
	})

	t.Run("simple mode", func(t *testing.T) {
		router, rateRepo, key := newKeyBillingRouteTestRouter(config.RunModeSimple, nil)
		req := httptest.NewRequest(http.MethodGet, "/v1/sub2api/billing", nil)
		req.Header.Set("x-api-key", key)
		w := httptest.NewRecorder()

		router.ServeHTTP(w, req)

		require.Equal(t, http.StatusNotFound, w.Code)
		require.Contains(t, w.Header().Get("Content-Type"), "application/json")
		require.NotContains(t, strings.ToLower(w.Body.String()), "<!doctype html>")
		require.JSONEq(t, `{
			"type": "error",
			"error": {
				"type": "not_found_error",
				"message": "Billing information is not supported in simple mode"
			}
		}`, w.Body.String())
		require.Zero(t, rateRepo.lookupCalls)
	})
}
