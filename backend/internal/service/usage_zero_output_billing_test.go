//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestZeroOutputBillingWaiverAndAudit(t *testing.T) {
	for _, sub := range []bool{false, true} {
		u := &UsageLog{RequestID: "empty", Model: "llm", InputTokens: 100, CacheReadTokens: 30, InputCost: .4, CacheReadCost: .1, TotalCost: .5, ActualCost: 1}
		cost := &CostBreakdown{InputCost: .4, CacheReadCost: .1, TotalCost: .5, ActualCost: 1, BillingMode: string(BillingModeToken)}
		if sub {
			custom := .7
			u.AccountStatsCost = &custom
		}
		applyZeroOutputBilling(u, cost, false)
		require.Equal(t, "upstream_zero_output", u.ZeroOutputReason())
		require.Zero(t, u.InputCost)
		require.Zero(t, u.CacheReadCost)
		require.Zero(t, u.TotalCost)
		require.Zero(t, u.ActualCost)
		require.Equal(t, 100, u.InputTokens)
		require.Equal(t, 30, u.CacheReadTokens)
		require.Equal(t, CostBreakdown{BillingMode: string(BillingModeToken)}, *cost)
		if sub {
			require.Equal(t, .7, *u.AccountStatsCost)
		} else {
			require.Equal(t, .5, *u.AccountStatsCost)
		}
		key := &APIKey{ID: 4, DownstreamEnabled: true, Quota: 10}
		applyDownstreamUsageLogSnapshot(u, key, cost.TotalCost)
		require.Zero(t, *u.DownstreamCost)
		post := &postUsageBillingParams{User: &User{ID: 1}, Account: &Account{ID: 2}, APIKey: key, Cost: cost, IsSubscriptionBill: sub, Subscription: &UserSubscription{ID: 3}}
		cmd := buildUsageBillingCommand(u.RequestID, u, post)
		require.Zero(t, cmd.SubscriptionCost)
		require.Zero(t, cmd.BalanceCost)
		require.Zero(t, cmd.APIKeyQuotaCost)
		require.Zero(t, cmd.APIKeyRateLimitCost)
		require.NotEmpty(t, cmd.RequestFingerprint)
		require.Equal(t, cmd.RequestFingerprint, buildUsageBillingCommand(u.RequestID, u, post).RequestFingerprint)
	}
}

func TestZeroOutputBillingPreservesCharges(t *testing.T) {
	endpoint := "/v1/embeddings"
	mode := "per_request"
	first := 5
	for name, u := range map[string]UsageLog{
		"delivered": {FirstTokenMs: &first}, "output": {OutputTokens: 1}, "cache": {CacheCreationTokens: 1}, "cache split": {CacheCreation12hTokens: 2},
		"refusal": {ZeroOutputEvidence: "grok_safety_refusal"}, "blocked": {RequestType: RequestTypeCyberBlocked}, "cancel": {ZeroOutputEvidence: "client_disconnect"},
		"estimate": {InputTokensEstimated: true}, "eof": {UsageEstimationReason: "upstream_eof"}, "mode": {BillingMode: &mode}, "explicit": {RequestID: "gcache:create:1"},
		"endpoint": {UpstreamEndpoint: &endpoint}, "model": {RequestedModel: "rerank-v1"}, "image": {ImageCount: 1}, "video": {VideoCount: 1}, "live": {RequestType: RequestTypeLive},
		"ws": {OpenAIWSMode: true}, "tool": {RequestID: "web_search:1"}, "non-token": {},
	} {
		t.Run(name, func(t *testing.T) {
			u.TotalCost = 1
			u.ActualCost = 2
			orig := u
			c := CostBreakdown{TotalCost: 1, ActualCost: 2}
			want := c
			applyZeroOutputBilling(&u, &c, name == "non-token")
			require.Equal(t, want, c)
			require.Equal(t, orig, u)
		})
	}
}

func TestZeroOutputBothRecordUsageEntrypoints(t *testing.T) {
	for _, gateway := range []string{"openai", "gateway"} {
		for _, disconnect := range []bool{false, true} {
			t.Run(gateway+map[bool]string{true: "-disconnect", false: "-empty"}[disconnect], func(t *testing.T) {
				logs := &openAIRecordUsageLogRepoStub{inserted: true}
				repo := &openAIRecordUsageBillingRepoStub{}
				users := &openAIRecordUsageUserRepoStub{}
				subs := &openAIRecordUsageSubRepoStub{}
				key := &APIKey{ID: 7, Quota: 100, RateLimit5h: 10, DownstreamEnabled: true, DownstreamRateMultiplier: 2}
				user := &User{ID: 42}
				account := &Account{ID: 5}
				keyService := &apiKeyQuotaUpdaterStub{}
				if gateway == "openai" {
					svc := newOpenAIRecordUsageServiceForTest(logs, users, subs, nil)
					svc.usageBillingRepo = repo
					require.NoError(t, svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{APIKey: key, APIKeyService: keyService, User: user, Account: account, Result: &OpenAIForwardResult{RequestID: "zero", Model: "gpt-5", Usage: OpenAIUsage{InputTokens: 1000, confirmedEmptyOutput: true}, ClientDisconnect: disconnect}}))
				} else {
					svc := newGatewayRecordUsageServiceWithBillingRepoForTest(logs, repo, users, subs)
					require.NoError(t, svc.RecordUsage(context.Background(), &RecordUsageInput{APIKey: key, APIKeyService: keyService, User: user, Account: account, Result: &ForwardResult{RequestID: "zero", Model: "claude-sonnet-4", Usage: ClaudeUsage{InputTokens: 1000, confirmedEmptyOutput: true}, ClientDisconnect: disconnect}}))
				}
				require.NotNil(t, logs.lastLog)
				require.NotNil(t, repo.lastCmd)
				require.Equal(t, 1000, repo.lastCmd.InputTokens)
				if disconnect {
					require.Equal(t, "client_disconnect", logs.lastLog.ZeroOutputEvidence)
					require.Positive(t, repo.lastCmd.BalanceCost)
					require.Positive(t, *logs.lastLog.DownstreamCost)
				} else {
					require.Equal(t, "upstream_zero_output", logs.lastLog.ZeroOutputEvidence)
					require.Positive(t, *logs.lastLog.AccountStatsCost)
					require.Zero(t, *logs.lastLog.DownstreamCost)
					require.Zero(t, repo.lastCmd.BalanceCost)
					require.Zero(t, repo.lastCmd.APIKeyQuotaCost)
					require.Zero(t, repo.lastCmd.APIKeyRateLimitCost)
				}
			})
		}
	}
}

func TestConfirmedEmptyOutputNeedsExplicitEvidence(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want bool
	}{
		{`{"status":"completed","output":[],"usage":{"input_tokens":9,"output_tokens":0}}`, true},
		{`{"status":"completed","output":[],"usage":{"input_tokens":9}}`, false},
		{`{"status":"incomplete","output":[],"usage":{"output_tokens":0}}`, false},
		{`{"status":"completed","output":[{"type":"function_call"}],"usage":{"output_tokens":0}}`, false},
		{`{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":""}}],"usage":{"completion_tokens":0}}`, true},
		{`{"choices":[{"finish_reason":"stop","message":{"content":"yes"}}],"usage":{"completion_tokens":0}}`, false},
		{`{"choices":[{"finish_reason":"stop","message":{"content":null,"refusal":"declined"}}],"usage":{"completion_tokens":0}}`, false},
		{`{"choices":[],"usage":{"completion_tokens":0}}`, false},
	} {
		usage, ok := extractOpenAIUsageFromPayload([]byte(tc.raw), gjson.Get(tc.raw, "choices").Exists())
		require.True(t, ok)
		require.Equal(t, tc.want, usage.confirmedEmptyOutput, tc.raw)
	}
	require.True(t, confirmedEmptyClaudeOutput(gjson.Parse(`{"content":[],"stop_reason":"end_turn","usage":{"output_tokens":0}}`)))
	require.False(t, confirmedEmptyClaudeOutput(gjson.Parse(`{"content":[],"stop_reason":"end_turn","usage":{}}`)))
}
