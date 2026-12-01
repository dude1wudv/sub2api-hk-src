package service

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEstimateCharityResponsesInputTokensCountsVisibleContext(t *testing.T) {
	const textTokens = 2_000
	text := strings.Repeat(" x", textTokens)
	cases := map[string]string{
		"instructions":       fmt.Sprintf(`"instructions":%q`, text),
		"tool schema":        fmt.Sprintf(`"tools":[{"type":"function","name":"lookup","parameters":{"description":%q}}]`, text),
		"function arguments": fmt.Sprintf(`"input":[{"type":"function_call","arguments":%q}]`, text),
		"tool output":        fmt.Sprintf(`"input":[{"type":"function_call_output","output":%q}]`, text),
		"typed tool output":  fmt.Sprintf(`"input":[{"type":"function_call_output","output":[{"type":"input_text","text":%q}]}]`, text),
		"reasoning summary":  fmt.Sprintf(`"input":[{"type":"reasoning","summary":[{"type":"summary_text","text":%q}]}]`, text),
		"compacted history":  fmt.Sprintf(`"input":[{"type":"compaction_summary","content":%q}]`, text),
		"repeated input key": fmt.Sprintf(`"input":"short","input":%q`, text),
	}
	for name, fields := range cases {
		t.Run(name, func(t *testing.T) {
			tokens, err := EstimateCharityResponsesInputTokens([]byte(`{"model":"gpt-test",` + fields + `}`))
			require.NoError(t, err)
			require.GreaterOrEqual(t, tokens, textTokens)
		})
	}
}

func TestEstimateCharityResponsesInputTokensHandlesOpaqueHistoryAndMedia(t *testing.T) {
	ciphertext := strings.Repeat("aZ2+", 62_500)
	body := fmt.Sprintf(`{
		"model":"gpt-test",
		"input":[
			{"type":"reasoning","encrypted_content":%q},
			{"type":"compaction","encrypted_content":%q},
			{"role":"user","content":[{"type":"input_image","image_url":%q}]},
			{"type":"compaction_trigger"}
		]}`, ciphertext, ciphertext, "data:image/png;base64,"+ciphertext)
	tokens, err := EstimateCharityResponsesInputTokens([]byte(body))
	require.NoError(t, err)
	require.Greater(t, tokens, 30_000)
	require.Less(t, tokens, 40_000)
}
