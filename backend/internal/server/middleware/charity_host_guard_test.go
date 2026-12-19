package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestCharityHostGuardBranch(t *testing.T) {
	t.Setenv("BRANCH_SITE", "true")
	r := gin.New()
	r.Use(CharityHostGuard(nil, func(*gin.Context) { t.Fatal("served charity SPA") }))
	r.NoRoute(func(c *gin.Context) { c.String(http.StatusOK, "console") })
	for url, want := range map[string]int{
		"https://free.xjtu.shop/":               404,
		"https://free.xjtu.shop/v1/models":      404,
		"https://branch.example/admin/charity":  404,
		"https://branch.example/admin/Charity/": 404,
		"https://branch.example/admin/groups":   200,
		"https://branch.example/redeem":         200,
	} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, url, nil))
		require.Equal(t, want, rec.Code, url)
	}
}

func TestCharityHostGuard_IsolatesMainSiteAndServesCharitySPA(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()

	charityServed := false
	r.Use(CharityHostGuard(nil, func(c *gin.Context) {
		charityServed = true
		c.String(http.StatusOK, "charity-spa")
	}))

	r.GET("/api/v1/charity/overview", func(c *gin.Context) {
		require.True(t, IsCharityHostRequest(c))
		c.String(http.StatusOK, "charity-overview")
	})
	r.POST("/v1/messages", func(c *gin.Context) {
		require.True(t, IsCharityHostRequest(c))
		c.String(http.StatusOK, "gateway-ok")
	})
	r.POST("/chat/completions", func(c *gin.Context) {
		require.True(t, IsCharityHostRequest(c))
		c.String(http.StatusOK, "gateway-ok")
	})
	r.GET("/v1/images/batches", func(c *gin.Context) {
		c.String(http.StatusOK, "batch history")
	})
	r.GET("/api/v1/admin/charity/overview", func(c *gin.Context) {
		c.String(http.StatusOK, "admin-ok")
	})
	r.GET("/login", func(c *gin.Context) {
		c.String(http.StatusOK, "main-login")
	})

	// 1. 公益域名根路径返回独立 charity SPA
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Host = "free.xjtu.shop"
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "charity-spa", w.Body.String())
	require.True(t, charityServed)

	// 2. 公益域名允许 /api/v1/charity/overview 与 /v1/messages
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/charity/overview", nil)
	req.Host = "free.xjtu.shop"
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "charity-overview", w.Body.String())

	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	req.Host = "free.xjtu.shop"
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "gateway-ok", w.Body.String())

	// 3. 公益域名严禁访问主站管理与登录接口
	for _, blocked := range []string{"/api/v1/admin/charity/overview", "/api/v1/auth/login", "/login", "/admin/charity", "/v1/images/batches", "/v1/responses"} {
		w = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodGet, blocked, nil)
		req.Host = "free.xjtu.shop"
		r.ServeHTTP(w, req)
		require.Equal(t, http.StatusNotFound, w.Code, "path %s should be blocked on charity host", blocked)
	}

	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/chat/completions", nil)
	req.Host = "FREE.XJTU.SHOP:443"
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "gateway-ok", w.Body.String())

	// 4. 非公益主站域名不受影响
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/charity/overview", nil)
	req.Host = "sub.microedulab.com"
	req.Header.Set("X-Sub2API-Surface", "charity")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "admin-ok", w.Body.String())
}

func TestCharityKeyRequiresCharityHostBeforeAdmission(t *testing.T) {
	key, binding := charityTestKey(123, 2, "sk-free-test")
	repo := &charityResponsesTestRepo{
		groups:   []service.CharityGroup{{ID: 1, GroupID: 2, Enabled: true, GroupStatus: service.StatusActive}},
		bindings: map[int64]*service.CharityAccountKeyBinding{key.ID: binding},
	}
	svc := service.NewCharityService(repo, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	previous := getCharityAdmissionService()
	SetCharityAdmissionService(svc)
	t.Cleanup(func() { SetCharityAdmissionService(previous) })

	r := gin.New()
	r.Use(CharityHostGuard(svc, nil))
	r.GET("/v1/models", func(c *gin.Context) {
		res, aborted := checkCharityAPIKeyAdmission(c, key, nil, false, false)
		if !aborted {
			require.True(t, res.IsCharity)
			defer res.Release()
			c.Status(http.StatusOK)
		}
	})

	outside := httptest.NewRecorder()
	r.ServeHTTP(outside, httptest.NewRequest(http.MethodGet, "https://main.example/v1/models", nil))
	require.Equal(t, http.StatusForbidden, outside.Code)
	require.Contains(t, outside.Body.String(), "CHARITY_HOST_REQUIRED")
	require.Contains(t, outside.Body.String(), "陕西省西安市或咸阳市")

	dedicated := httptest.NewRecorder()
	r.ServeHTTP(dedicated, httptest.NewRequest(http.MethodGet, "https://free.xjtu.shop/v1/models", nil))
	require.Equal(t, http.StatusOK, dedicated.Code)
	require.Zero(t, repo.quotaReads)
}

func TestCharityHostAllowsOnlyAccountRoutes(t *testing.T) {
	router := gin.New()
	router.Use(CharityHostGuard(nil, nil))
	router.NoRoute(func(c *gin.Context) { c.Status(http.StatusNoContent) })
	for _, tc := range []struct {
		method, path string
		expected     int
	}{
		{http.MethodGet, "/api/v1/charity/auth/github/start", 204},
		{http.MethodGet, "/api/v1/charity/auth/callback", 204},
		{http.MethodPost, "/api/v1/charity/auth/logout", 204},
		{http.MethodPost, "/api/v1/charity/keys/claim", 204},
		{http.MethodPost, "/api/v1/charity/keys/123/reset", 204},
		{http.MethodGet, "/api/v1/charity/keys/claim", 404},
		{http.MethodPost, "/api/v1/charity/keys/123/group/reset", 404},
		{http.MethodGet, "/api/v1/auth/oauth/github/callback", 404},
		{http.MethodGet, "/api/v1/admin/charity/accounts", 404},
	} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(tc.method, "https://free.xjtu.shop"+tc.path, nil))
		require.Equal(t, tc.expected, w.Code, "%s %s", tc.method, tc.path)
	}
}

func TestCharityGatewayAuthRejectsOldAndCachedRevokedKeys(t *testing.T) {
	cfg := &config.Config{RunMode: config.RunModeStandard}
	key, binding := charityTestKey(123, 2, "sk-free-test")
	key.User = &service.User{ID: charityTestOwnerID, Status: service.StatusActive}
	key.Group = &service.Group{ID: 2, Status: service.StatusActive}
	repo := &charityResponsesTestRepo{
		groups:   []service.CharityGroup{{ID: 1, GroupID: 2, Enabled: true, GroupStatus: service.StatusActive}},
		bindings: map[int64]*service.CharityAccountKeyBinding{key.ID: binding},
	}
	charity := service.NewCharityService(repo, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	previous := getCharityAdmissionService()
	SetCharityAdmissionService(charity)
	t.Cleanup(func() { SetCharityAdmissionService(previous) })
	keys := service.NewAPIKeyService(fakeAPIKeyRepo{getByKey: func(context.Context, string) (*service.APIKey, error) {
		return key, nil
	}}, nil, nil, nil, nil, nil, cfg)
	for _, tt := range []struct {
		name string
		auth gin.HandlerFunc
	}{
		{"standard", gin.HandlerFunc(NewAPIKeyAuthMiddleware(keys, nil, cfg))},
		{"google", APIKeyAuthWithSubscriptionGoogle(keys, nil, cfg)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			router := gin.New()
			router.Use(CharityHostGuard(charity, nil))
			router.GET("/v1/models", tt.auth, func(c *gin.Context) { c.Status(http.StatusOK) })
			for _, status := range []string{service.StatusAPIKeyExpired, service.StatusAPIKeyActive} {
				key.Status = status
				delete(repo.bindings, key.ID)
				req := httptest.NewRequest(http.MethodGet, "https://free.xjtu.shop/v1/models", nil)
				req.Header.Set("Authorization", "Bearer "+key.Key)
				w := httptest.NewRecorder()
				router.ServeHTTP(w, req)
				require.Equal(t, http.StatusUnauthorized, w.Code, w.Body.String())
				require.Contains(t, w.Body.String(), "CHARITY_KEY_REVOKED")
				require.NotContains(t, w.Body.String(), key.Key)
			}
		})
	}
}
