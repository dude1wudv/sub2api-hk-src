package service

import (
	"context"
	"net/http"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestCodexReasoningCompat(t *testing.T) {
	const model = "gpt-6.3-astra"
	for _, tc := range []struct{ name, body, header, workflow, want string }{
		{"ultra", `{"reasoning":{"effort":"ULTRA","summary":"auto"},"service_tier":"ultrafast"}`, "", "ultra", `{"reasoning":{"effort":"xhigh","summary":"auto"},"service_tier":"ultrafast"}`},
		{"chat", `{"reasoning_effort":" persistant "}`, "", "persistent", `{"reasoning_effort":"xhigh"}`},
		{"persistent", `{"reasoning":{"effort":"persistent"}}`, "", "persistent", `{"reasoning":{"effort":"xhigh"}}`},
		{"cli", `{"reasoning":{"effort":"disabled","context":"all_turns"}}`, "", "persistent", `{"reasoning":{"effort":"xhigh","context":"all_turns"}}`},
		{"public", `{"reasoning":{"experimental":{"persistent":{"deadline":"24h"},"other":true}},"tools":[{"type":"clock"}]}`, "", "persistent", `{"reasoning":{"effort":"xhigh","experimental":{"other":true}},"tools":[{"type":"clock"}]}`},
		{"header ultra", `{"reasoning":{"effort":"max"}}`, `{"reasoning_effort":"ultra"}`, "ultra", `{"reasoning":{"effort":"xhigh"}}`},
		{"explicit max", `{"reasoning":{"effort":"max"}}`, `{"reasoning_effort":"max"}`, "", `{"reasoning":{"effort":"max"}}`},
		{"history", `{"input":[{"type":"configuration_update","reasoning":{"effort":"disabled"}},{"type":"configuration_update","reasoning":{"effort":"low"}}]}`, "", "", `{"input":[{"type":"configuration_update","reasoning":{"effort":"disabled"}},{"type":"configuration_update","reasoning":{"effort":"low"}}]}`},
		{"escaped", `{"input":[{"type":"configuration_\u0075pdate","reasoning":{"effort":"ultra"}},{"type":"configuration_update","reasoning":{"effort":""}}]}`, "", "ultra", `{"input":[{"type":"configuration_update","reasoning":{"effort":"xhigh"}},{"type":"configuration_update","reasoning":{"effort":""}}]}`},
		{"user data", `{"input":[{"role":"user","content":"persistent","reasoning":{"effort":"ultra"}}],"thinking":{"type":"disabled"}}`, "", "", `{"input":[{"role":"user","content":"persistent","reasoning":{"effort":"ultra"}}],"thinking":{"type":"disabled"}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, workflow, err := NormalizeCodexReasoning([]byte(tc.body), model, tc.header)
			require.NoError(t, err)
			require.Equal(t, tc.workflow, workflow)
			require.JSONEq(t, tc.want, string(got))
			again, _, err := NormalizeCodexReasoning(got, model, tc.header)
			require.NoError(t, err)
			require.Equal(t, got, again)
		})
	}
	body := []byte(`{"reasoning":{"effort":"disabled"}}`)
	got, _, err := NormalizeCodexReasoning(body, "gpt-6.2-astra", "")
	require.NoError(t, err)
	require.Equal(t, body, got)
}

func TestCodexReasoningPersistentUpdate(t *testing.T) {
	const model = "gpt-6.3-astra"
	const update = `{"type":"configuration_update","reasoning":{"effort":null,"experimental":{"persistent":{"deadline":"24h"}}}}`
	const low = `{"type":"configuration_update","reasoning":{"effort":"low"}}`
	const extra = `{"type":"configuration_update","text":{"verbosity":"low"}}`
	body := []byte(`{"input":[` + low + `,` + update + `,` + extra + `]}`)
	got, name, err := NormalizeCodexReasoning(body, model, "")
	require.NoError(t, err)
	require.Equal(t, "persistent", name)
	require.JSONEq(t, `{"input":[`+low+`,{"type":"configuration_update","reasoning":{"effort":"xhigh"}},`+extra+`]}`, string(got))
	capped, changed, err := ApplyReasoningEffortPolicy(got, "high", nil, "")
	require.NoError(t, err)
	require.True(t, changed)
	_, latest := latestResponsesInputEffort(capped, nil)
	require.Equal(t, "high", latest)

	history := []byte(`{"input":[` + update + `,` + low + `]}`)
	got, name, err = NormalizeCodexReasoning(history, model, "")
	require.NoError(t, err)
	require.Empty(t, name)
	require.Equal(t, history, got)
}

func TestCodexReasoningMappedPersistent(t *testing.T) {
	const model = "gpt-6.3-astra"
	body := []byte(`{"model":"public","reasoning":{"effort":"low"},"input":[{"type":"configuration_update","reasoning":{"effort":"disabled"}}]}`)
	svc := &OpenAIGatewayService{}
	account := &Account{Platform: PlatformOpenAI}
	mappings := []ReasoningEffortMapping{{From: "low", To: "medium"}, {From: "xhigh", To: "high"}}
	ctx := WithOpenAIReasoningEffortPolicy(t.Context(), "", mappings, "")
	mapped, err := svc.normalizeMappedPersistent(ctx, account, body, model, nil)
	require.NoError(t, err)
	require.Equal(t, "low", gjson.GetBytes(mapped, "reasoning.effort").Str)
	_, latest := latestResponsesInputEffort(mapped, nil)
	require.Equal(t, "high", latest)
	again, err := svc.normalizeMappedPersistent(ctx, account, mapped, model, nil)
	require.NoError(t, err)
	require.Equal(t, mapped, again)
	hooks := &OpenAIWSIngressHooks{MaxReasoningEffort: "high", MaxReasoningEffortOverLimit: ReasoningEffortOverLimitDeny}
	_, err = svc.applyMappedWSReasoning(ctx, account, body, model, hooks)
	require.True(t, IsReasoningEffortPolicyDenied(err))
	raw := []byte(`{"model":"public","reasoning_effort":"disabled"}`)
	mapped, err = svc.normalizeMappedPersistent(t.Context(), account, raw, model, nil)
	require.NoError(t, err)
	require.Equal(t, "xhigh", gjson.GetBytes(mapped, "reasoning_effort").Str)
	resetGatewayForwardingSettingsCacheForTest(t)
	svc.settingService = NewSettingService(&gatewayTTLSettingRepo{data: map[string]string{SettingKeyCodexReasoningXHighCompatEnabled: "false"}}, &config.Config{})
	mapped, err = svc.normalizeMappedPersistent(ctx, account, raw, model, nil)
	require.NoError(t, err)
	require.Equal(t, raw, mapped)
}

func TestCodexReasoningTurnMetadata(t *testing.T) {
	const meta = `{"reasoning_effort":"persistent","turn_id":"t"}`
	const body = `{"reasoning":{"effort":"disabled"},"client_metadata":{"x-codex-turn-metadata":"{\"reasoning_effort\":\"persistent\",\"turn_id\":\"t\"}"}}`
	got, workflow, err := NormalizeCodexReasoning([]byte(body), "public", "")
	require.NoError(t, err)
	require.Equal(t, "persistent", workflow)
	require.Equal(t, "xhigh", gjson.GetBytes(got, "reasoning.effort").Str)
	const want = `{"reasoning_effort":"xhigh","turn_id":"t"}`
	require.JSONEq(t, want, gjson.GetBytes(got, codexTurnMetadataPath).Str)
	for _, enabled := range []bool{true, false} {
		resetGatewayForwardingSettingsCacheForTest(t)
		svc := &OpenAIGatewayService{}
		if !enabled {
			svc.settingService = NewSettingService(&gatewayTTLSettingRepo{data: map[string]string{SettingKeyCodexReasoningXHighCompatEnabled: "false"}}, &config.Config{})
		}
		h := http.Header{}
		h.Set(openAIWSTurnMetadataHeader, meta)
		require.NoError(t, svc.normalizeCodexTurnHeader(context.Background(), &Account{Platform: PlatformOpenAI}, h))
		if enabled {
			require.JSONEq(t, want, h.Get(openAIWSTurnMetadataHeader))
		} else {
			require.Equal(t, meta, h.Get(openAIWSTurnMetadataHeader))
		}
	}
}
