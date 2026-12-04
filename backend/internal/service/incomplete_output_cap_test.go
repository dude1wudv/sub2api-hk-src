//go:build unit

package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestExtractRequestedMaxOutputTokens(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		body string
		want int
	}{
		{"anthropic max_tokens", `{"model":"claude-sonnet-4-6","max_tokens":4096}`, 4096},
		{"anthropic thinking budget higher than max_tokens", `{"max_tokens":4096,"thinking":{"budget_tokens":8192}}`, 8192},
		{"openai max_output_tokens", `{"model":"gpt-5","max_output_tokens":2048}`, 2048},
		{"openai max_completion_tokens", `{"model":"gpt-5","max_completion_tokens":3000}`, 3000},
		{"gemini generationConfig", `{"generationConfig":{"maxOutputTokens":6144,"thinkingConfig":{"thinkingBudget":10000}}}`, 10000},
		{"antigravity wrapped request", `{"request":{"generationConfig":{"maxOutputTokens":1024}}}`, 1024},
		{"hard cap 1M", `{"max_tokens":5000000}`, maxIncompleteOutputTokensHardCap},
		{"missing", `{"model":"claude-sonnet-4-6"}`, 0},
		{"invalid zero", `{"max_tokens":0}`, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, extractRequestedMaxOutputTokens([]byte(tc.body)))
		})
	}
}

func TestResolveIncompleteOutputTokenCap(t *testing.T) {
	t.Parallel()
	require.Equal(t, 4096, resolveIncompleteOutputTokenCap(4096, 64000))
	require.Equal(t, 16384, resolveIncompleteOutputTokenCap(64000, 16384))
	require.Equal(t, 64000, resolveIncompleteOutputTokenCap(0, 64000))
	require.Equal(t, 8192, resolveIncompleteOutputTokenCap(8192, 0))
	require.Equal(t, defaultIncompleteOutputTokensCap, resolveIncompleteOutputTokenCap(0, 0))
	require.Equal(t, maxIncompleteOutputTokensHardCap, resolveIncompleteOutputTokenCap(2_000_000, 2_000_000))
}

func TestIncompleteOutputUsage_ApplyWithCapAndBPEApprox(t *testing.T) {
	t.Parallel()
	var u incompleteOutputUsage
	u.AddText(strings.Repeat("a", 8000)) // 2000 ASCII tokens
	require.Equal(t, 2000, u.BPEApproxTokens())

	out, est := u.ApplyWithCap(0, 500)
	require.True(t, est)
	require.Equal(t, 500, out)

	// Authoritative final usage is never lowered by cap.
	u.ReportFinal(1800, false)
	out, est = u.ApplyWithCap(0, 500)
	require.False(t, est)
	require.Equal(t, 1800, out)

	// Mixed ASCII + CJK stays smooth without a 4x cliff.
	var mixed incompleteOutputUsage
	mixed.AddText(strings.Repeat("a", 800) + strings.Repeat("中", 200))
	require.Equal(t, 200+200, mixed.BPEApproxTokens())
}

func TestResolveRunawayStreamOutputLimit(t *testing.T) {
	t.Parallel()
	require.Equal(t, 4096*runawayStreamOutputMultiplier, resolveRunawayStreamOutputLimit(1000))
	require.Equal(t, 64000*runawayStreamOutputMultiplier, resolveRunawayStreamOutputLimit(64000))
	require.Equal(t, defaultIncompleteOutputTokensCap*runawayStreamOutputMultiplier, resolveRunawayStreamOutputLimit(0))
}

func TestAnthropicPassthrough_AbortsRunawaySSEAndWaivesBilling(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ps := &PricingService{
		pricingData: map[string]*LiteLLMModelPricing{
			"test-small-model": {MaxOutputTokens: 4096},
		},
	}
	prev := defaultOutputCapPricingService.Swap(ps)
	defer defaultOutputCapPricingService.Store(prev)

	// 5 * 4096 = 20480 BPE approx tokens -> > 20480 * 4 = 81920 ASCII chars triggers abort.
	chunk := strings.Repeat("x", 16384)
	var sb strings.Builder
	sb.WriteString("event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_1\",\"model\":\"test-small-model\",\"usage\":{\"input_tokens\":100,\"output_tokens\":0}}}\n\n")
	for range 8 {
		sb.WriteString("event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"" + chunk + "\"}}\n\n")
	}

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)

	resp := &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
		Body:       io.NopCloser(strings.NewReader(sb.String())),
	}
	svc := &GatewayService{billingService: &BillingService{pricingService: ps}}
	res, err := svc.handleStreamingResponseAnthropicAPIKeyPassthrough(
		context.Background(),
		resp,
		c,
		&Account{ID: 42},
		time.Now(),
		"test-small-model",
	)
	require.Error(t, err)
	var runawayErr *anthropicRunawayStreamError
	require.ErrorAs(t, err, &runawayErr)
	require.NotNil(t, res)
	require.True(t, res.nonBillableUpstreamError)
	require.Nil(t, partialStreamUsageResult(c, resp, res, "test-small-model", "test-small-model", time.Now(), err))
	require.Contains(t, rec.Body.String(), anthropicRunawayStreamErrorPayload)
}
