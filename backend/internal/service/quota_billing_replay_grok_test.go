package service

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"

	"github.com/gin-gonic/gin"
)

const replayGrokHTTPRefusal = `{"code":"permission-denied","error":"Request refused. Failed check: SAFETY_CHECK_TYPE"}`

func grokReplayCases() []quotaReplayCase {
	return []quotaReplayCase{
		{"grok-http-default", "An explicit HTTP 403 safety refusal charges $0.10 to balance.", replayGrok(grokReplayFixture{
			status: http.StatusForbidden, body: replayGrokHTTPRefusal,
			refusal: true, balanceUSD: 0.10, mode: "per_request",
		})},
		{"grok-event-no-overlap", "A failed stream event reports tokens and settles exactly one $0.10 balance charge.", replayGrok(grokReplayFixture{
			status: http.StatusOK, stream: true,
			body:    `{"type":"response.failed","response":{"error":{"code":"cyber_policy"},"usage":{"input_tokens":100000,"output_tokens":40000}}}`,
			refusal: true, upstreamTokens: 140000, balanceUSD: 0.10, mode: "per_request",
		})},
		{"grok-price-zero", "A zero override disables the refusal charge and usage log.", replayGrok(grokReplayFixture{
			status: http.StatusForbidden, body: replayGrokHTTPRefusal, price: new(0.0), refusal: true,
		})},
		{"grok-price-custom", "A $0.25 override charges $0.25 even with a 5× group rate.", replayGrok(grokReplayFixture{
			status: http.StatusForbidden, body: replayGrokHTTPRefusal, price: new(0.25),
			refusal: true, balanceUSD: 0.25, mode: "per_request",
		})},
		{"grok-generic-forbidden", "A generic HTTP 403 produces no refusal charge.", replayGrok(grokReplayFixture{
			status: http.StatusForbidden, body: `{"code":"permission-denied","error":"Forbidden"}`,
		})},
		{"grok-success-quote", "Successful output quoting a safety error still bills tokens to the subscription.", replayGrok(grokReplayFixture{
			status:  http.StatusOK,
			body:    `{"choices":[{"message":{"content":"Failed check: SAFETY_CHECK_TYPE"}}],"usage":{"input_tokens":100000,"output_tokens":40000}}`,
			success: true, upstreamTokens: 140000, loggedTokens: 140000, subscriptionUSD: 0.25, mode: "token",
		})},
	}
}

type grokReplayFixture struct {
	status                       int
	body, mode                   string
	stream, refusal, success     bool
	price                        *float64
	upstreamTokens, loggedTokens int
	balanceUSD, subscriptionUSD  float64
}

func replayGrok(f grokReplayFixture) func(context.Context, *quotaReplayResult) {
	return func(ctx context.Context, result *quotaReplayResult) {
		const model = "grok-3-mini"
		logs := &openAIRecordUsageLogRepoStub{inserted: true}
		bills := &openAIRecordUsageBillingRepoStub{}
		svc := newOpenAIRecordUsageServiceWithBillingRepoForTest(
			logs, bills, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil,
		)
		group := &Group{
			ID: 8, Platform: PlatformGrok, SubscriptionType: SubscriptionTypeSubscription,
			RateMultiplier: 5, GrokModerationRefusalPrice: f.price,
		}
		user := &User{ID: 2}
		key := &APIKey{ID: 3, User: user, Group: group, GroupID: &group.ID}
		account := &Account{ID: 4, Platform: PlatformGrok}
		c, _ := gin.CreateTestContext(httptest.NewRecorder())

		var payload struct {
			Usage    OpenAIUsage `json:"usage"`
			Response struct {
				Usage OpenAIUsage `json:"usage"`
			} `json:"response"`
		}
		err := json.Unmarshal([]byte(f.body), &payload)
		replayCheck(result, "fixture.error", "", replayErrorText(err))
		usage := payload.Usage
		if f.stream {
			usage = payload.Response.Usage
		}
		replayCheck(result, "upstream.tokens", f.upstreamTokens, usage.InputTokens+usage.OutputTokens)

		matched := observeGrokSafetyRefusal(c, account, f.status, []byte(f.body))
		refusal := GrokSafetyRefusalUsage(c, model, f.stream)
		replayCheck(result, "refusal.matched", f.refusal, matched)
		replayCheck(result, "refusal.replacement", f.refusal, refusal != nil)

		forward := refusal
		if forward == nil && f.success {
			forward = &OpenAIForwardResult{Model: model, Usage: usage}
		}
		if forward != nil {
			forward.RequestID = "quota-replay-" + result.Name
			err := svc.RecordUsage(ctx, &OpenAIRecordUsageInput{
				Result: forward, APIKey: key, User: user, Account: account, Subscription: &UserSubscription{ID: 11},
				PricingAt: replayCharityBeforeReset,
			})
			replayCheck(result, "record_usage.error", "", replayErrorText(err))
		}

		wantRows := 0
		if f.mode != "" {
			wantRows = 1
		}
		replayCheck(result, "billing.commands", wantRows, bills.calls)
		replayCheck(result, "usage.logs", wantRows, logs.calls)
		var balance, subscription float64
		var billedTokens int
		if cmd := bills.lastCmd; cmd != nil {
			balance, subscription = cmd.BalanceCost, cmd.SubscriptionCost
			billedTokens = cmd.InputTokens + cmd.OutputTokens + cmd.CacheReadTokens + cmd.CacheCreationTokens
		}
		replayCheck(result, "billing.balance_usd", f.balanceUSD, replayUSD(balance))
		replayCheck(result, "billing.subscription_usd", f.subscriptionUSD, replayUSD(subscription))
		replayCheck(result, "billing.tokens", f.loggedTokens, billedTokens)

		var mode string
		var loggedTokens int
		var actualUSD float64
		if log := logs.lastLog; log != nil {
			if log.BillingMode != nil {
				mode = *log.BillingMode
			}
			loggedTokens, actualUSD = log.TotalTokens(), log.ActualCost
		}
		replayCheck(result, "usage.billing_mode", f.mode, mode)
		replayCheck(result, "usage.tokens", f.loggedTokens, loggedTokens)
		replayCheck(result, "usage.actual_cost_usd", f.balanceUSD+f.subscriptionUSD, replayUSD(actualUSD))
	}
}

func replayUSD(amount float64) float64 {
	const scale = 100_000_000
	return math.Round(amount*scale) / scale
}
