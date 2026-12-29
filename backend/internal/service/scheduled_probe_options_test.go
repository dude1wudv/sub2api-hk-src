package service

import (
	"github.com/stretchr/testify/require"
	"testing"
)

func TestScheduledProbeOptions(t *testing.T) {
	for _, tc := range []struct{ protocol, limit, effort string }{{APIProtocolChatCompletions, "max_completion_tokens", "reasoning_effort"}, {APIProtocolResponses, "max_output_tokens", "reasoning"}, {APIProtocolAnthropic, "max_tokens", "output_config"}} {
		payload := map[string]any{tc.limit: 128}
		require.Equal(t, map[string]any{tc.limit: 128}, scheduledProbeOptions{}.apply(payload, tc.protocol))
		got := scheduledProbeOptions{effort: "high", tokens: 42}.apply(payload, tc.protocol)
		require.Equal(t, 42, got[tc.limit])
		require.Len(t, got, 2)
		if tc.protocol == APIProtocolChatCompletions {
			require.Equal(t, "high", got[tc.effort])
		} else {
			require.Equal(t, map[string]any{"effort": "high"}, got[tc.effort])
		}
	}
	for _, n := range []int{-1, 4097} {
		require.Error(t, (&ScheduledTestPlan{MaxOutputTokens: n}).validateProbeOptions())
	}
	require.Error(t, (&ScheduledTestPlan{ReasoningEffort: "invalid"}).validateProbeOptions())
	p := ScheduledTestPlan{ReasoningEffort: " HIGH ", MaxOutputTokens: 4096}
	require.NoError(t, p.validateProbeOptions())
	require.Equal(t, "high", p.ReasoningEffort)
}
