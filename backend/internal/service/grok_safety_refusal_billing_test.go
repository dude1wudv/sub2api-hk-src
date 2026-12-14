package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGrokSafetyRefusalMatchesOnlyExplicitFailures(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
		want   bool
	}{
		{"xAI HTTP safety refusal", 403, `{"code":"permission-denied","error":"I'm sorry, I can't help with that request. Failed check: SAFETY_CHECK_TYPE"}`, true},
		{"content policy error", 403, `{"error":{"code":"content_policy_violation"}}`, true},
		{"safety event", 200, `{"type":"response.failed","response":{"error":{"code":"cyber_policy"}}}`, true},
		{"plain upstream refusal", 403, `Request blocked by content moderation`, true},
		{"generic forbidden", 403, `{"code":"permission-denied","error":"Forbidden"}`, false},
		{"ambiguous policy denial", 403, `{"error":{"message":"Request blocked by policy"}}`, false},
		{"account subscription", 403, `{"error":{"code":"subscription_required","message":"Subscription required for content moderation"}}`, false},
		{"feature unavailable", 403, `{"error":{"message":"The moderation feature is not available"}}`, false},
		{"global IP restriction", 403, `{"error":{"code":"permission-denied","message":"IP is globally blacklisted"}}`, false},
		{"provider error", 502, `{"error":{"code":"content_policy_violation"}}`, false},
		{"successful text quoting the error", 200, `{"choices":[{"message":{"content":"Failed check: SAFETY_CHECK_TYPE"}}]}`, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			require.Equal(t, tt.want, observeGrokSafetyRefusal(c, &Account{Platform: PlatformGrok}, tt.status, []byte(tt.body)))
			require.Equal(t, tt.want, GrokSafetyRefusalUsage(c, "grok-model", false) != nil)
			ClearGrokSafetyRefusal(c)
			require.Nil(t, GrokSafetyRefusalUsage(c, "grok-model", false))
		})
	}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	require.False(t, observeGrokSafetyRefusal(c, &Account{Platform: PlatformOpenAI}, http.StatusForbidden, []byte(`{"error":{"code":"content_filter"}}`)))
}

func TestGrokSafetyRefusalChargesConfiguredBalanceFee(t *testing.T) {
	zero, custom := 0.0, 0.25
	for _, tt := range []struct {
		name  string
		price *float64
		want  float64
	}{
		{"default", nil, 0.10},
		{"override", &custom, 0.25},
		{"disabled", &zero, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			logs := &openAIRecordUsageLogRepoStub{inserted: true}
			bills := &openAIRecordUsageBillingRepoStub{}
			svc := newOpenAIRecordUsageServiceForTest(logs, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
			svc.usageBillingRepo = bills
			group := &Group{ID: 8, SubscriptionType: SubscriptionTypeSubscription, RateMultiplier: 5, GrokModerationRefusalPrice: tt.price}
			user := &User{ID: 2}
			key := &APIKey{ID: 3, User: user, Group: group, GroupID: &group.ID}
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			account := &Account{ID: 4, Platform: PlatformGrok}
			require.True(t, observeGrokSafetyRefusal(c, account, http.StatusForbidden, []byte(`{"error":{"code":"content_filter"}}`)))
			require.NoError(t, svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
				Result: GrokSafetyRefusalUsage(c, "grok-test-unpriced-model", false),
				APIKey: key, User: user, Account: account, Subscription: &UserSubscription{ID: 11},
			}))
			if tt.want == 0 {
				require.Zero(t, bills.calls)
				require.Zero(t, logs.calls)
				return
			}
			require.Equal(t, 1, bills.calls)
			require.InDelta(t, tt.want, bills.lastCmd.BalanceCost, 1e-9)
			require.Zero(t, bills.lastCmd.SubscriptionCost)
			require.Equal(t, 1, logs.calls)
			require.InDelta(t, tt.want, logs.lastLog.ActualCost, 1e-9)
			require.Zero(t, logs.lastLog.TotalTokens())
			require.Equal(t, "refusal", logs.lastLog.ZeroOutputReason())
			require.Equal(t, string(BillingModePerRequest), *logs.lastLog.BillingMode)
		})
	}
}
