//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCalculateTokenCostForRequest_ChannelIntervalSurcharge(t *testing.T) {
	for _, tc := range []struct {
		name       string
		enabled    bool
		cache      int
		rate, high float64
		applied    bool
	}{
		{"cache tips over threshold", true, 90001, 0.11, 2, true},
		{"exact threshold", true, 90000, 1, 2, false},
		{"disabled", false, 90001, 1, 2, false},
		{"free", true, 90001, 0, 2, false},
		{"same price", true, 90001, 1, 1, false},
		{"discount", true, 90001, 1, 0.5, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const model = "gpt-6.2-astra"
			bs, resolver := newTokenCostTestEnv(t, PlatformOpenAI, []ChannelModelPricing{{
				Platform: PlatformOpenAI, Models: []string{model}, BillingMode: BillingModeToken,
				InputPrice: testPtrFloat64(8e-6), OutputPrice: testPtrFloat64(40e-6), CacheReadPrice: testPtrFloat64(0.4e-6),
				Intervals: []PricingInterval{{MinTokens: 272000, InputMultiplier: testPtrFloat64(tc.high)}},
			}}, nil)
			group := &Group{ID: 100, Platform: PlatformOpenAI, LongContextPricingEnabled: tc.enabled}
			ctx := context.Background()
			resolved := resolver.Resolve(ctx, PricingInput{Model: model, GroupID: &group.ID, Group: group})
			got, err := bs.CalculateTokenCostForRequest(TokenCostRequest{
				Ctx: ctx, Model: model, Group: group, RateMultiplier: tc.rate, ServiceTier: "fast",
				Tokens:   UsageTokens{InputTokens: 182000, CacheReadTokens: tc.cache, OutputTokens: 100},
				Resolver: resolver, Resolved: resolved,
			})
			require.NoError(t, err)
			mult := 1.0
			if tc.enabled && tc.cache > 90000 {
				mult = tc.high
			}
			want := (182000*8e-6*mult + float64(tc.cache)*0.4e-6 + 100*40e-6) * 2.5 * tc.rate
			require.InDelta(t, want, got.ActualCost, 1e-9)
			require.Equal(t, tc.applied, got.LongContextBillingApplied)
		})
	}
}
