package service

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDeepSeekToolCompatibilityRecognizesOnlyExactAliases(t *testing.T) {
	for _, test := range []struct {
		model string
		kind  DeepSeekToolKind
		ok    bool
	}{
		{model: "deepseek-search", kind: DeepSeekToolSearch, ok: true},
		{model: " deepseek-fetch ", kind: DeepSeekToolFetch, ok: true},
		{model: "deepseek-search-v2", ok: false},
		{model: "deepseek-chat", ok: false},
		{model: "DeepSeek-search", ok: false},
	} {
		got, ok := DeepSeekToolKindFromModel(test.model)
		require.Equal(t, test.kind, got, test.model)
		require.Equal(t, test.ok, ok, test.model)
	}
	require.True(t, IsDeepSeekToolCompatibilityPath("/v1/chat/completions"))
	require.True(t, IsDeepSeekToolCompatibilityPath("/v1/responses"))
	require.False(t, IsDeepSeekToolCompatibilityPath("/v1/responses/compact"))
}

func TestNormalizeLegacyDeepSeekToolRequestUsesExplicitFieldsFirst(t *testing.T) {
	kind, body, err := NormalizeLegacyDeepSeekToolRequest("chat", []byte(`{
		"model":"deepseek-search",
		"query":"explicit query",
		"messages":[{"role":"user","content":"ignored fallback"}],
		"count":3
	}`))
	require.NoError(t, err)
	require.Equal(t, DeepSeekToolSearch, kind)
	require.JSONEq(t, `{"query":"explicit query","count":3}`, string(body))

	kind, body, err = NormalizeLegacyDeepSeekToolRequest("chat", []byte(`{
		"model":"deepseek-search",
		"messages":[
			{"role":"user","content":"first"},
			{"role":"assistant","content":"answer"},
			{"role":"user","content":[{"type":"text","text":"last search question"}]}
		]
	}`))
	require.NoError(t, err)
	require.Equal(t, DeepSeekToolSearch, kind)
	require.JSONEq(t, `{"query":"last search question"}`, string(body))
}

func TestNormalizeLegacyDeepSeekToolRequestExtractsResponsesFetchURLDeterministically(t *testing.T) {
	kind, body, err := NormalizeLegacyDeepSeekToolRequest("responses", []byte(`{
		"model":"deepseek-fetch",
		"input":[
			{"type":"message","role":"assistant","content":"https://ignored.example"},
			{"type":"message","role":"user","content":[{"type":"input_text","text":"请阅读 https://example.com/article。"}]}
		]
	}`))
	require.NoError(t, err)
	require.Equal(t, DeepSeekToolFetch, kind)
	require.JSONEq(t, `{"url":"https://example.com/article"}`, string(body))

	_, _, err = NormalizeLegacyDeepSeekToolRequest("responses", []byte(`{
		"model":"deepseek-fetch",
		"input":"没有链接"
	}`))
	require.EqualError(t, err, "last user input must contain exactly one HTTP/HTTPS URL")

	_, _, err = NormalizeLegacyDeepSeekToolRequest("responses", []byte(`{
		"model":"deepseek-fetch",
		"input":"https://one.example https://two.example"
	}`))
	require.EqualError(t, err, "last user input must contain exactly one HTTP/HTTPS URL")
}

func TestNormalizeDeepSeekToolBodyRemovesCompatibilityModel(t *testing.T) {
	request := httptest.NewRequest("POST", "/v1/tools/search", strings.NewReader(`{"model":"deepseek-fetch","query":"q","extra":true}`))
	request.Header.Set("Content-Type", "application/json")
	input, err := ParseDeepSeekSuiteInput(request, "search", false)
	require.NoError(t, err)
	require.JSONEq(t, `{"query":"q","extra":true}`, string(input.Body))
}

func TestDeepSeekToolCompatibilityRejectsAmbiguousInputs(t *testing.T) {
	for _, raw := range []string{
		`{"model":"deepseek-fetch","input":"https://a.example，https://b.example"}`,
		`{"model":"deepseek-fetch","input":"https://a.example,https://b.example"}`,
		`{"model":"deepseek-fetch","url":"https://a.example","url":"https://b.example"}`,
		`{"model":"deepseek-search","query":"one","query":"two"}`,
	} {
		_, _, err := NormalizeLegacyDeepSeekToolRequest("responses", []byte(raw))
		require.Error(t, err)
	}
	_, body, err := NormalizeLegacyDeepSeekToolRequest("responses", []byte(`{"model":"deepseek-fetch","input":"请读（https://example.com），再总结。"}`))
	require.NoError(t, err)
	require.JSONEq(t, `{"url":"https://example.com"}`, string(body))
}
