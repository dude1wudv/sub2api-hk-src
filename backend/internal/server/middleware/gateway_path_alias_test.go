package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func buildTestGatewayAliasEngine(withCharityGuard bool) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	if withCharityGuard {
		r.Use(CharityHostGuard(nil, func(c *gin.Context) {
			c.String(http.StatusOK, "charity-frontend")
		}))
	}
	echoPath := func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"path": c.Request.URL.Path})
	}
	r.POST("/v1/messages", echoPath)
	r.POST("/v1/messages/count_tokens", echoPath)
	r.POST("/v1/chat/completions", echoPath)
	r.POST("/v1/responses", echoPath)
	r.GET("/v1/models", echoPath)
	r.GET("/v1/models/:model", echoPath)
	r.GET("/v1/usage", echoPath)
	r.GET("/v1/sub2api/billing", echoPath)
	r.GET("/v1/sub2api/account", echoPath)
	r.POST("/anthropic/v1/messages", echoPath)
	r.POST("/antigravity/v1/messages", echoPath)
	r.GET("/antigravity/v1beta/models", echoPath)
	r.POST("/backend-api/codex/responses", echoPath)
	r.GET("/api/v1/admin/usage", echoPath)
	r.GET("/usage", func(c *gin.Context) { c.String(http.StatusOK, "spa-usage") })
	r.GET("/health", func(c *gin.Context) { c.String(http.StatusOK, "ok") })
	return r
}

func TestGatewayPathAliasNormalization(t *testing.T) {
	h := GatewayPathAlias(buildTestGatewayAliasEngine(false))

	cases := []struct {
		name       string
		method     string
		reqPath    string
		wantStatus int
		wantPath   string
	}{
		{"canonical unchanged", http.MethodPost, "/v1/messages", http.StatusOK, "/v1/messages"},
		{"duplicate v1 folded", http.MethodPost, "/v1/v1/messages", http.StatusOK, "/v1/messages"},
		{"six v1 folded", http.MethodPost, "/v1/v1/v1/v1/v1/v1/messages", http.StatusOK, "/v1/messages"},
		{"missing v1 added", http.MethodPost, "/messages", http.StatusOK, "/v1/messages"},
		{"missing v1 chat", http.MethodPost, "/chat/completions", http.StatusOK, "/v1/chat/completions"},
		{"missing v1 models", http.MethodGet, "/models", http.StatusOK, "/v1/models"},
		{"missing v1 model param", http.MethodGet, "/models/gpt-5", http.StatusOK, "/v1/models/gpt-5"},
		{"anthropic duplicate v1 folded", http.MethodPost, "/anthropic/v1/v1/messages", http.StatusOK, "/anthropic/v1/messages"},
		{"antigravity duplicate v1 folded", http.MethodPost, "/antigravity/v1/v1/messages", http.StatusOK, "/antigravity/v1/messages"},
		{"antigravity duplicate v1beta folded", http.MethodGet, "/antigravity/v1beta/v1beta/models", http.StatusOK, "/antigravity/v1beta/models"},
		{"codex versionless strip v1", http.MethodPost, "/backend-api/codex/v1/responses", http.StatusOK, "/backend-api/codex/responses"},
		{"codex versionless strip multi v1", http.MethodPost, "/backend-api/codex/v1/v1/responses", http.StatusOK, "/backend-api/codex/responses"},
		{"cleaned slashes", http.MethodPost, "/v1//chat/completions/", http.StatusOK, "/v1/chat/completions"},
		{"duplicate v1 usage works", http.MethodGet, "/v1/v1/usage", http.StatusOK, "/v1/usage"},
		{"duplicate v1 sub2api account works", http.MethodGet, "/v1/v1/sub2api/account", http.StatusOK, "/v1/sub2api/account"},
		{"admin api untouched", http.MethodGet, "/api/v1/admin/usage", http.StatusOK, "/api/v1/admin/usage"},
		{"mixed version families not folded", http.MethodGet, "/v1/v1beta/models", http.StatusNotFound, ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.reqPath, nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			require.Equal(t, tc.wantStatus, rec.Code)
			if tc.wantPath != "" {
				var body map[string]string
				require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
				require.Equal(t, tc.wantPath, body["path"])
			}
		})
	}
}

func TestGatewayPathAliasExclusionsAndDiagnostic404(t *testing.T) {
	h := GatewayPathAlias(buildTestGatewayAliasEngine(false))

	// SPA /usage must stay SPA, never rewritten to /v1/usage.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/usage", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "spa-usage", rec.Body.String())

	// Unmatched duplicated /v1 path returns structured JSON diagnostic 404.
	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/v1/messages/typo", nil)
	req.Host = "api.example.com"
	h.ServeHTTP(rec, req)
	require.Equal(t, http.StatusNotFound, rec.Code)
	var diag map[string]map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &diag))
	require.Equal(t, "gateway_path_not_found", diag["error"]["code"])
	require.Equal(t, "/v1/v1/messages/typo", diag["error"]["original_path"])
	require.Equal(t, "/v1/messages/typo", diag["error"]["normalized_path"])
}

func TestGatewayPathAliasPreservesCharityHostIsolation(t *testing.T) {
	h := GatewayPathAlias(buildTestGatewayAliasEngine(true))

	// Allowed charity gateway endpoint with duplicated /v1 works on charity host.
	req := httptest.NewRequest(http.MethodPost, "/v1/v1/messages", nil)
	req.Host = "free.xjtu.shop"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	// Disallowed /v1/sub2api/account remains blocked by CharityHostGuard even after folding.
	req = httptest.NewRequest(http.MethodGet, "/v1/v1/sub2api/account", nil)
	req.Host = "free.xjtu.shop"
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	require.Equal(t, http.StatusNotFound, rec.Code)

	// Charity frontend root remains served by charity frontend.
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.Host = "free.xjtu.shop"
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "charity-frontend", rec.Body.String())
}
