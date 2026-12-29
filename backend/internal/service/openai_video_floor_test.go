package service

import (
	"context"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestHKVideoEstimateOnlyWhenUnmetered(t *testing.T) {
	body := []byte("{}")
	floor := ComputeVideoBridgeMediaInputTokenFloor(4, true, 2)
	ctx := WithReplacedMediaInputTokenFloor(context.Background(), floor)
	got := EstimateBalancePreauthorizationTokensForContext(ctx, body)
	require.Equal(t, 1084, got.InputTokens)
	require.Equal(t, "video_bridge", got.InputSource)
	require.Equal(t, EstimateBalancePreauthorizationTokens(body), EstimateBalancePreauthorizationTokensForContext(WithReplacedMediaInputTokenFloor(ctx, 0), body))
	u := openAIIncompleteUsage{}
	u.Observe([]byte("{\"usage\":{\"input_tokens\":23}}"))
	var usage OpenAIUsage
	u.Apply(&usage, floor, true, "interrupted")
	require.Equal(t, 23, usage.InputTokens)
	require.False(t, usage.InputTokensEstimated)
}
