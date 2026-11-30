package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestIsUpstreamFinancialError(t *testing.T) {
	require.True(t, IsUpstreamFinancialError(http.StatusPaymentRequired, []byte(`{"error":{"message":"any"}}`)))
	require.True(t, IsUpstreamFinancialError(http.StatusBadRequest, []byte(`{"error":{"code":"insufficient_quota","message":"You exceeded your current quota"}}`)))
	require.True(t, IsUpstreamFinancialError(http.StatusForbidden, []byte(`{"error":{"message":"Your credit balance is too low to access the Anthropic API"}}`)))
	require.True(t, IsUpstreamFinancialError(http.StatusBadRequest, []byte(`{"error":{"message":"账号余额不足，剩余额度: $0.00"}}`)))

	// Parameter validation errors must not be misclassified as financial errors.
	require.False(t, IsUpstreamFinancialError(http.StatusBadRequest, []byte(`{"error":{"message":"Invalid value for parameter max_tokens"}}`)))
	require.False(t, IsUpstreamFinancialError(http.StatusBadRequest, []byte(`{"error":{"message":"\"thinking.type.enabled\" is not supported for this model"}}`)))
}

func TestClientUpstreamErrorPrivacyPreservesOfficialURLsAndSanitizesRelay(t *testing.T) {
	SetUpstreamErrorPrivacyEnabled(true)
	t.Cleanup(func() { SetUpstreamErrorPrivacyEnabled(true) })

	// Official vendor URL and Anthropic parameter paths stay intact.
	official := `See https://console.anthropic.com/appeal and "thinking.type.enabled" docs`
	require.Equal(t, official, ClientUpstreamErrorMessage(official))

	// Private relay URL is redacted.
	leaked := `upstream failed at https://secret-relay.example.internal/v1/messages (ip 10.2.3.4)`
	got := ClientUpstreamErrorMessage(leaked)
	require.NotContains(t, got, "secret-relay.example.internal")
	require.NotContains(t, got, "10.2.3.4")

	// Egress financial error writer returns neutral 502 without leaking upstream credit details.
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	handled := WriteUpstreamFinancialError(c, http.StatusForbidden, []byte(`{"error":{"message":"credit balance is too low ($0.12)"}}`))
	require.True(t, handled)
	require.Equal(t, http.StatusBadGateway, w.Code)
	require.Contains(t, w.Body.String(), UpstreamUnavailableMessage)
	require.NotContains(t, w.Body.String(), "0.12")
}

func TestAccountCircuitBreakerDefaultsDisabledAndTripsWhenEnabled(t *testing.T) {
	// Default settings must have Enabled=false per rollout policy.
	def := DefaultAccountCircuitBreakerSettings()
	require.False(t, def.Enabled)

	var tripped []AccountCircuitTrip
	settings := DefaultAccountCircuitBreakerSettings()
	settings.Enabled = true
	settings.MinRequests = 5
	settings.FastTripMinRequests = 5
	settings.ValveMinAccounts = 2

	cb := NewAccountCircuitBreaker(settings, func(_ context.Context, trip AccountCircuitTrip) error {
		tripped = append(tripped, trip)
		return nil
	})
	cb.RunPersistSynchronouslyForTest()

	// Seed a healthy peer account on the same platform so the safety valve allows tripping account 1.
	ctx2 := context.WithValue(context.WithValue(context.Background(), ctxkey.Platform, PlatformOpenAI), ctxkey.AccountID, int64(2))
	for i := 0; i < 6; i++ {
		cb.ObserveUpstreamAttempt(ctx2, 2, http.StatusOK, nil)
	}
	ctx1 := context.WithValue(context.WithValue(context.Background(), ctxkey.Platform, PlatformOpenAI), ctxkey.AccountID, int64(1))
	for i := 0; i < 6; i++ {
		cb.ObserveUpstreamAttempt(ctx1, 1, http.StatusBadGateway, nil)
	}

	require.True(t, cb.IsOpen(1))
	require.False(t, cb.IsOpen(2))
	require.Len(t, tripped, 1)
	require.Equal(t, int64(1), tripped[0].AccountID)
	require.True(t, IsAccountCircuitBreakerReason(tripped[0].Reason))

	// Manual reset closes the breaker immediately.
	cb.Reset(1)
	require.False(t, cb.IsOpen(1))
}
