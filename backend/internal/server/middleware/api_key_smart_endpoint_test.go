//go:build unit

package middleware

import (
	"bytes"
	"context"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type smartEndpointAccounts struct {
	service.AccountRepository
	accounts map[int64]service.Account
	err      error
}

func (r *smartEndpointAccounts) ListSchedulableByGroupIDAndPlatform(_ context.Context, id int64, platform string) ([]service.Account, error) {
	account, ok := r.accounts[id]
	if !ok || account.Platform != platform {
		return nil, r.err
	}
	return []service.Account{account}, r.err
}

func smartEndpointGateway(repo *smartEndpointAccounts) smartRoutingGateways {
	return smartRoutingGateways{openai: service.NewOpenAIGatewayService(
		repo, nil, nil, nil, nil, nil, nil, &config.Config{}, nil, nil, nil, nil,
		nil, nil, nil, nil, nil, nil, nil, nil, nil, nil,
	)}
}

func TestSmartRoutingEndpointCapabilities(t *testing.T) {
	var form bytes.Buffer
	writer := multipart.NewWriter(&form)
	require.NoError(t, writer.WriteField("model", "gemini-3-pro-image-preview"))
	image, err := writer.CreateFormFile("image", "sample.png")
	require.NoError(t, err)
	_, err = image.Write([]byte{0, 10, 255})
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	for _, tc := range []struct {
		path, body, platform string
	}{
		{"/v1/embeddings", `{"model":"text-embedding-3-small","input":"sample"}`, service.PlatformOpenAI},
		{"/backend-api/codex/alpha/search", `{"model":"gpt-5","query":"sample"}`, service.PlatformOpenAI},
		{"/v1/images/generations", `{"prompt":"sample"}`, service.PlatformOpenAI},
		{"/v1/images/generations/async", `{"model":"gpt-image-2","prompt":"sample"}`, service.PlatformOpenAI},
		{"/images/edits/async", form.String(), service.PlatformOpenAI},
		{"/v1/images/edits", form.String(), service.PlatformOpenAI},
		{"/v1/responses", `{"model":"gpt-5","tools":[{"type":"image_generation"}]}`, service.PlatformOpenAI},
		{"/v1/web_search", `{"query":"sample"}`, service.PlatformGrok},
		{"/v1/tools/search", `{"query":"sample"}`, service.PlatformDeepseek},
		{"/v1/tools/fetch", `{"url":"https://example.org"}`, service.PlatformDeepseek},
		{"/v1/chat/completions", `{"model":"deepseek-search","messages":[{"role":"user","content":"query"}]}`, service.PlatformDeepseek},
		{"/v1/responses", `{"model":"deepseek-fetch","input":"https://example.org"}`, service.PlatformOpenAI},
		{"/v1/tools/ocr", `{}`, service.PlatformDeepseek},
		{"/v1/tools/asr", `{}`, service.PlatformDeepseek},
		{"/v1/tools/tts", `{}`, service.PlatformOpenAI},
	} {
		t.Run(tc.path, func(t *testing.T) {
			first := &service.Group{ID: 41, Platform: service.PlatformOpenAI, Status: service.StatusActive}
			second := &service.Group{ID: 42, Platform: tc.platform, Status: service.StatusActive, AllowImageGeneration: true}
			unavailable := service.Account{ID: 81, Platform: first.Platform, Type: service.AccountTypeOAuth, Status: service.StatusActive, Schedulable: true}
			switch tc.path {
			case "/backend-api/codex/alpha/search":
				unavailable.Type = service.AccountTypeSetupToken
			case "/images/edits/async", "/v1/images/edits":
				first.AllowImageGeneration = true
			}
			if _, alias := service.DeepSeekToolKindFromLegacyRequest([]byte(tc.body)); alias || tc.path == "/v1/tools/search" || tc.path == "/v1/tools/fetch" {
				// The first group can serve text, only the second has a tool grant.
				unavailable.Type = service.AccountTypeAPIKey
				second.ModelAllowlist = service.GroupModelAllowlist{Enabled: true, Models: []string{"deepseek-flash"}}
			}
			account := service.Account{ID: 82, Platform: tc.platform, Type: service.AccountTypeAPIKey, Status: service.StatusActive, Schedulable: true,
				Extra: map[string]any{"deepseek_tools_group_ids": []int64{42}, service.DeepSeekSuiteCapabilitiesKey: []string{"asr", "tts", "ocr"}}}
			gateway := smartEndpointGateway(&smartEndpointAccounts{accounts: map[int64]service.Account{41: unavailable, 42: account}})
			key := &service.APIKey{ID: 9, UserID: 7, Group: first, GroupID: &first.ID, RoutingGroupIDs: []int64{41, 42}}
			recorder := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(recorder)
			ctx.Request = httptest.NewRequest(http.MethodPost, tc.path, bytes.NewBufferString(tc.body))
			if tc.body == form.String() {
				ctx.Request.Header.Set("Content-Type", writer.FormDataContentType())
			}
			selected, ok := resolveSmartRoutingKey(ctx, newSmartRoutingMiddlewareKeyService(first, second), gateway, key, false)
			require.True(t, ok, recorder.Body.String())
			require.Equal(t, second.ID, *selected.GroupID)
			require.Equal(t, first.ID, *key.GroupID)
			require.Equal(t, tc.body, string(mustReadMiddlewareRequestBody(t, ctx.Request)))
			service.ReleaseRequestRouteProbe(ctx.Request.Context())
		})
	}
}

func TestSmartRoutingEndpointFailures(t *testing.T) {
	for _, tc := range []struct {
		platform, code string
		status         int
		lookupErr      error
		deny           bool
	}{
		{service.PlatformAnthropic, "SMART_ROUTING_PROTOCOL_MISMATCH", 400, nil, false},
		{service.PlatformOpenAI, "SMART_ROUTING_MODEL_NOT_ALLOWED", 403, nil, true},
		{service.PlatformOpenAI, "SMART_ROUTING_NO_AVAILABLE_GROUP", 503, nil, false},
		{service.PlatformOpenAI, "SMART_ROUTING_UNAVAILABLE", 503, errors.New("private lookup error"), false},
	} {
		t.Run(tc.code, func(t *testing.T) {
			group := &service.Group{ID: 44, Platform: tc.platform, Status: service.StatusActive,
				ModelAllowlist: service.GroupModelAllowlist{Enabled: tc.deny, Models: []string{"another-model"}}}
			key := &service.APIKey{ID: 9, UserID: 7, Group: group, GroupID: &group.ID, RoutingGroupIDs: []int64{44, 45}}
			recorder := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(recorder)
			ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/embeddings", bytes.NewBufferString(`{"model":"text-embedding-3-small"}`))
			_, ok := resolveSmartRoutingKey(ctx, newSmartRoutingMiddlewareKeyService(group), smartEndpointGateway(&smartEndpointAccounts{err: tc.lookupErr}), key, false)
			require.False(t, ok)
			require.Equal(t, tc.status, recorder.Code)
			require.Contains(t, recorder.Body.String(), tc.code)
			require.NotContains(t, recorder.Body.String(), "private lookup error")
			_, code := service.OpsLocalErrorType(ctx)
			require.Equal(t, tc.code, code)
		})
	}
}

func TestSmartRoutingModelLookupUsesOwningGroup(t *testing.T) {
	first := &service.Group{ID: 11, Platform: service.PlatformOpenAI, Status: service.StatusActive,
		ModelAllowlist: service.GroupModelAllowlist{Enabled: true, Models: []string{"first"}}}
	second := &service.Group{ID: 12, Platform: service.PlatformOpenAI, Status: service.StatusActive,
		ModelAllowlist: service.GroupModelAllowlist{Enabled: true, Models: []string{"second"}}}
	accounts := &smartEndpointAccounts{accounts: make(map[int64]service.Account)}
	for _, group := range []*service.Group{first, second} {
		accounts.accounts[group.ID] = service.Account{
			ID: group.ID, Platform: service.PlatformOpenAI, Status: service.StatusActive, Schedulable: true, Type: service.AccountTypeAPIKey,
			Credentials: map[string]any{"model_mapping": map[string]any{"first": "gpt-5", "second": "gpt-5", "private": "gpt-5"}},
		}
	}
	key := &service.APIKey{ID: 9, UserID: 7, Group: first, GroupID: &first.ID, RoutingGroupIDs: []int64{11, 12}}
	for _, model := range []string{"second", "private"} {
		w := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(w)
		ctx.Params = gin.Params{{Key: "model", Value: model}}
		ctx.Request = httptest.NewRequest(http.MethodGet, "/v1/models/"+model, nil)
		selected, ok := resolveSmartRoutingKey(ctx, newSmartRoutingMiddlewareKeyService(first, second), smartEndpointGateway(accounts), key, false)
		if model == "private" {
			require.False(t, ok)
			require.Equal(t, http.StatusNotFound, w.Code)
			continue
		}
		require.True(t, ok, w.Body.String())
		require.Equal(t, second.ID, *selected.GroupID)
		models, ok := service.SmartRoutingModelsFromContext(ctx.Request.Context())
		require.True(t, ok)
		require.Equal(t, []string{model}, models)
	}
}

func TestSmartRoutingWSHandshakeChecksKeyBeforeGroupBilling(t *testing.T) {
	cfg := &config.Config{RunMode: config.RunModeStandard}
	user := &service.User{ID: 7, Status: service.StatusActive, Balance: 0, AllowedGroups: []int64{11, 12}}
	group := &service.Group{ID: 11, Status: service.StatusActive, Platform: service.PlatformOpenAI}
	other := &service.Group{ID: 12, Status: service.StatusActive, Platform: service.PlatformOpenAI}
	for _, tc := range []struct {
		name   string
		routes []int64
		status string
		want   int
	}{
		{"defer balance", []int64{11, 12}, service.StatusActive, http.StatusNoContent},
		{"fixed group", []int64{11}, service.StatusActive, http.StatusForbidden},
		{"expired", []int64{11, 12}, service.StatusAPIKeyExpired, http.StatusForbidden},
		{"quota", []int64{11, 12}, service.StatusAPIKeyQuotaExhausted, http.StatusTooManyRequests},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &stubApiKeyRepo{getByKey: func(_ context.Context, key string) (*service.APIKey, error) {
				return &service.APIKey{ID: 8, Key: key, UserID: user.ID, User: user, Status: tc.status, GroupID: &group.ID, Group: group, RoutingGroupIDs: tc.routes}, nil
			}}
			keys := service.NewAPIKeyService(repo, &smartRoutingMiddlewareUserRepo{user: user},
				&smartRoutingMiddlewareGroupRepo{groups: map[int64]*service.Group{11: group, 12: other}}, nil, nil, nil, cfg)
			router := gin.New()
			router.GET("/v1/responses", apiKeyAuthWithSubscription(keys, nil, cfg, smartEndpointGateway(&smartEndpointAccounts{})), GroupModelAllowlist(), func(c *gin.Context) {
				key, ok := GetAPIKeyFromContext(c)
				require.True(t, ok)
				require.Equal(t, tc.routes, key.RoutingGroupIDs)
				c.Status(http.StatusNoContent)
			})
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/v1/responses", nil)
			req.Header.Set("x-api-key", "test-smart-handshake")
			router.ServeHTTP(w, req)
			require.Equal(t, tc.want, w.Code, w.Body.String())
		})
	}
}
