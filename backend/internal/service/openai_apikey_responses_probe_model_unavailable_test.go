package service

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

// A 400/404 that only says the probe model does not exist says nothing about
// the /v1/responses endpoint: the verdict must stay inconclusive and the
// account capability must not be overwritten with "unsupported".
func TestResponsesProbeModelUnavailableIsInconclusive(t *testing.T) {
	for _, body := range []string{
		`{"error":{"type":"model_not_found","message":"Model codex-auto-review is not supported by any configured account in this group"}}`,
		`{"error":{"code":"model_not_available"}}`,
		`{"error":{"message":"The model missing does not exist"}}`,
		`{"error":{"code":"file_not_found"}}`,
		`{"error":{"param":"previous_response_id","message":"Not Found"}}`,
	} {
		require.False(t, responsesProbeVerdictIsConclusive(404, []byte(body)))
		require.True(t, decideResponsesProbeSupport(404, []byte(body)))
		updates := make(chan map[string]any, 1)
		account := Account{ID: 96, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{"api_key": "test", "base_url": "https://upstream.example"}}
		repo := &snapshotUpdateAccountRepo{stubOpenAIAccountRepo: stubOpenAIAccountRepo{accounts: []Account{account}}, updateExtraCalls: updates}
		svc := &AccountTestService{accountRepo: repo, cfg: &config.Config{}, httpUpstream: &httpUpstreamRecorder{resp: &http.Response{
			StatusCode: 404, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)),
		}}}
		svc.ProbeOpenAIAPIKeyResponsesSupport(context.Background(), account.ID)
		select {
		case <-updates:
			t.Fatal("a model or resource failure must not overwrite the account endpoint capability")
		default:
		}
	}
	// A plain 404/405 still means the endpoint does not exist.
	require.True(t, responsesProbeVerdictIsConclusive(404, []byte("404 page not found")))
	require.False(t, decideResponsesProbeSupport(404, []byte("404 page not found")))
	require.False(t, decideResponsesProbeSupport(405, nil))
}

func TestSelectResponsesProbeModelPrefersGeneralTextModel(t *testing.T) {
	account := &Account{Credentials: map[string]any{"model_mapping": map[string]any{
		"codex-auto-review": "codex-auto-review", "gpt-image-2": "gpt-image-2", "gpt-5.5": "gpt-5.5",
	}}}
	require.Equal(t, "gpt-5.5", selectResponsesProbeModel(account))
}

func TestResponsesProbeRouteAndResource404(t *testing.T) {
	for _, tc := range []struct {
		name, body   string
		route, model bool
	}{
		{"input resource", `{"error":{"param":"input","message":"not found"}}`, false, false},
		{"page code", `{"error":{"code":"page_not_found"}}`, true, false},
		{"bare", "404 page not found", true, false},
		{"missing route", "Cannot POST /v1/responses", true, false},
		{"explicit route code", `{"error":{"code":"route_not_found","message":"model not found"}}`, true, false},
		{"echoed model", `{"error":{"message":"Not found"},"request":{"model":"gpt-6.3-astra"}}`, true, false},
		{"model type", `{"error":{"type":"model_not_found_error"}}`, false, true},
		{"relay", `{"error":{"message":"Model x is not supported by any configured account in this group"}}`, false, true},
		{"deployment", `{"error":{"code":"DeploymentNotFound"}}`, false, true},
		{"group", "当前分组 default 下对于模型 x 无可用渠道", false, true},
		{"channel", `{"code":"no_available_channel"}`, false, false},
		{"account", `{"error":{"message":"No available account"}}`, false, false},
		{"previous response", `{"response":{"error":{"code":"previous_response_not_found"}}}`, false, false},
		{"file parameter", `{"error":{"param":"input[0].file_id","message":"Not found"}}`, false, false},
		{"file type", `{"error":{"type":"file_not_found","message":"File for model x not found"}}`, false, false},
		{"conversation", `{"detail":{"code":"conversation_not_found"}}`, false, false},
		{"response text", "Response resp_123 not found", false, false},
		{"item", "The item abc does not exist", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := []byte(tc.body)
			require.Equal(t, tc.route, isResponsesEndpointUnsupportedHTTPResponse(404, "", body))
			require.Equal(t, tc.route, responsesProbeVerdictIsConclusive(404, body))
			require.Equal(t, !tc.route, decideResponsesProbeSupport(404, body))
			require.Equal(t, tc.model, isUpstreamModelNotFoundError(404, body))
		})
	}
	require.False(t, isResponsesEndpointUnsupportedHTTPResponse(404, "Previous response with id 'resp_123' not found", nil))
	require.True(t, isResponsesEndpointUnsupportedHTTPResponse(405, "", nil))
	require.False(t, isResponsesEndpointUnsupportedHTTPResponse(400, "route not found", nil))
}
