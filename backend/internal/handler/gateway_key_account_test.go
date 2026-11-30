package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type keyAccountUserRepoStub struct {
	service.UserRepository
	user *service.User
	err  error
}

func (s *keyAccountUserRepoStub) GetByID(_ context.Context, _ int64) (*service.User, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.user, nil
}

type keyAccountSubRepoStub struct {
	service.UserSubscriptionRepository
	subs []service.UserSubscription
	err  error
}

func (s *keyAccountSubRepoStub) ListActiveByUserID(_ context.Context, _ int64) ([]service.UserSubscription, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.subs, nil
}

type keyAccountUsageRepoStub struct {
	service.UsageLogRepository
	dashStats *usagestats.UserDashboardStats
	aggStats  *usagestats.UsageStats
	err       error
}

func (s *keyAccountUsageRepoStub) GetUserDashboardStats(_ context.Context, _ int64) (*usagestats.UserDashboardStats, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.dashStats, nil
}

func (s *keyAccountUsageRepoStub) GetUserStatsAggregated(_ context.Context, _ int64, _, _ time.Time) (*usagestats.UsageStats, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.aggStats, nil
}

func newKeyAccountTestContext(apiKey *service.APIKey, target string) (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, target, nil)
	if apiKey != nil {
		c.Set(string(middleware2.ContextKeyAPIKey), apiKey)
	}
	return c, w
}

func TestGatewayHandlerKeyAccountReturnsSanitizedSummary(t *testing.T) {
	dailyLimit := 20.0
	now := time.Now()
	sub := service.UserSubscription{
		GroupID:       7,
		Status:        service.SubscriptionStatusActive,
		ExpiresAt:     now.Add(24 * time.Hour),
		DailyUsageUSD: 5.5,
		Group: &service.Group{
			ID:            7,
			Name:          "Pro",
			DailyLimitUSD: &dailyLimit,
		},
	}

	userRepo := &keyAccountUserRepoStub{
		user: &service.User{
			ID:            42,
			Email:         "secret-owner@example.com",
			Balance:       123.45,
			FrozenBalance: 6.5,
		},
	}
	subRepo := &keyAccountSubRepoStub{subs: []service.UserSubscription{sub}}
	usageRepo := &keyAccountUsageRepoStub{
		dashStats: &usagestats.UserDashboardStats{
			TodayRequests:   12,
			TodayTokens:     5000,
			TodayCost:       1.8,
			TodayActualCost: 0.9,
		},
		aggStats: &usagestats.UsageStats{
			TotalRequests:   12,
			TotalTokens:     5000,
			TotalCost:       1.8,
			TotalActualCost: 0.9,
		},
	}

	apiKeySvc := service.NewAPIKeyService(nil, userRepo, nil, subRepo, nil, nil, &config.Config{})
	usageSvc := service.NewUsageService(usageRepo, userRepo, nil, nil)
	h := &GatewayHandler{
		apiKeyService: apiKeySvc,
		usageService:  usageSvc,
		cfg:           &config.Config{RunMode: config.RunModeStandard},
	}

	c, w := newKeyAccountTestContext(&service.APIKey{
		ID:     9,
		UserID: 42,
		Status: service.StatusActive,
	}, "/v1/sub2api/account?timezone=Asia/Shanghai")

	h.KeyAccount(c)

	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
	require.NotContains(t, w.Body.String(), "secret-owner@example.com")

	var resp keyAccountResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	require.Equal(t, "sub2api.account", resp.Object)
	require.Equal(t, "Asia/Shanghai", resp.Timezone)
	require.NotNil(t, resp.Balance)
	require.InDelta(t, 123.45, resp.Balance.Wallet, 1e-6)
	require.InDelta(t, 6.5, resp.Balance.Frozen, 1e-6)
	require.NotNil(t, resp.Subscriptions)
	require.Len(t, *resp.Subscriptions, 1)
	require.NotNil(t, (*resp.Subscriptions)[0].Remaining)
	require.InDelta(t, 14.5, *(*resp.Subscriptions)[0].Remaining, 1e-6)
	require.NotNil(t, resp.Today)
	require.Equal(t, int64(12), resp.Today.Requests)
	require.Empty(t, resp.Partial)
}

func TestGatewayHandlerKeyAccountPartialDegradationAndQuotaRefusal(t *testing.T) {
	userRepo := &keyAccountUserRepoStub{err: errors.New("db busy")}
	subRepo := &keyAccountSubRepoStub{subs: nil}
	usageRepo := &keyAccountUsageRepoStub{err: errors.New("timeout")}

	apiKeySvc := service.NewAPIKeyService(nil, userRepo, nil, subRepo, nil, nil, &config.Config{})
	usageSvc := service.NewUsageService(usageRepo, userRepo, nil, nil)
	h := &GatewayHandler{
		apiKeyService: apiKeySvc,
		usageService:  usageSvc,
		cfg:           &config.Config{RunMode: config.RunModeStandard},
	}

	// Partial failure omits failed blocks and names them in "partial" instead of reporting 0.
	c, w := newKeyAccountTestContext(&service.APIKey{UserID: 42, Status: service.StatusActive}, "/v1/sub2api/account")
	h.KeyAccount(c)
	require.Equal(t, http.StatusOK, w.Code)
	var resp keyAccountResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	require.Nil(t, resp.Balance)
	require.Nil(t, resp.Today)
	require.NotNil(t, resp.Subscriptions)
	require.Equal(t, []string{"balance", "today"}, resp.Partial)

	// Exhausted key is refused with 429.
	c2, w2 := newKeyAccountTestContext(&service.APIKey{UserID: 42, Status: service.StatusAPIKeyQuotaExhausted}, "/v1/sub2api/account")
	h.KeyAccount(c2)
	require.Equal(t, http.StatusTooManyRequests, w2.Code)
}
