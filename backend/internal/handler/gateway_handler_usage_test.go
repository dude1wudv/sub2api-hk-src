package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type magpieUsageUserRepo struct {
	service.UserRepository
}

func (magpieUsageUserRepo) GetByID(_ context.Context, id int64) (*service.User, error) {
	return &service.User{ID: id, Balance: 12.5}, nil
}

func (magpieUsageUserRepo) GetUserAvatar(context.Context, int64) (*service.UserAvatar, error) {
	return nil, nil
}

type magpieUsageKeyRepo struct {
	service.APIKeyRepository
	data *service.APIKeyRateLimitData
}

func (repo magpieUsageKeyRepo) GetRateLimitData(context.Context, int64) (*service.APIKeyRateLimitData, error) {
	return repo.data, nil
}

func TestGatewayUsageJSONCompatibility(t *testing.T) {
	gin.SetMode(gin.TestMode)
	now := timezone.Now().UTC().Truncate(time.Second)
	start := now.Add(-time.Hour)
	expiredStart := now.Add(-48 * time.Hour)
	expiry := now.Add(40 * 24 * time.Hour)
	limit := 20.0
	group := &service.Group{
		Name: "Synthetic plan", SubscriptionType: service.SubscriptionTypeSubscription,
		DailyResetMode: service.DailyResetModeAnchored24h, DailyLimitUSD: &limit, WeeklyLimitUSD: &limit,
	}
	sub := &service.UserSubscription{
		Status: service.SubscriptionStatusActive, StartsAt: start, ExpiresAt: expiry,
		DailyWindowStart: &start, WeeklyWindowStart: &start, MonthlyWindowStart: &start,
		DailyUsageUSD: 5, WeeklyUsageUSD: 6, MonthlyUsageUSD: 7,
	}
	handler := &GatewayHandler{
		userService: service.NewUserService(magpieUsageUserRepo{}, nil, nil, nil),
		apiKeyService: service.NewAPIKeyService(magpieUsageKeyRepo{data: &service.APIKeyRateLimitData{
			Usage5h: 2, Window5hStart: &start, Usage1d: 3, Window1dStart: &expiredStart,
		}}, nil, nil, nil, nil, nil, nil),
	}
	run := func(t *testing.T, key service.APIKey, sub *service.UserSubscription) map[string]any {
		t.Helper()
		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		ctx.Request = httptest.NewRequest(http.MethodGet, "/v1/usage", nil)
		ctx.Set(string(middleware.ContextKeyAPIKey), &key)
		ctx.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 1})
		if sub != nil {
			ctx.Set(string(middleware.ContextKeySubscription), sub)
		}
		handler.Usage(ctx)
		require.Equal(t, http.StatusOK, recorder.Code)
		var body map[string]any
		require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body))
		return body
	}
	t.Run("wallet", func(t *testing.T) {
		body := run(t, service.APIKey{Status: service.StatusAPIKeyActive}, nil)
		require.Equal(t, map[string]any{
			"mode": "unrestricted", "isValid": true, "planName": "钱包余额",
			"balance": 12.5, "remaining": 12.5, "unit": "USD",
		}, body)
	})
	t.Run("subscription", func(t *testing.T) {
		body := run(t, service.APIKey{Status: service.StatusAPIKeyActive, Group: group}, sub)
		require.Equal(t, "unrestricted", body["mode"])
		require.Equal(t, "Synthetic plan", body["planName"])
		require.Equal(t, 14.0, body["remaining"])
		require.NotContains(t, body, "balance")
		require.Equal(t, map[string]any{
			"daily_usage_usd": 5.0, "weekly_usage_usd": 6.0, "monthly_usage_usd": 7.0,
			"daily_limit_usd": 20.0, "weekly_limit_usd": 20.0, "monthly_limit_usd": nil,
			"daily_window_start": start.Format(time.RFC3339), "weekly_window_start": start.Format(time.RFC3339),
			"monthly_window_start": start.Format(time.RFC3339), "daily_reset_mode": "anchored_24h",
			"expires_at": expiry.Format(time.RFC3339), "plan_name": "Synthetic plan", "remaining": 14.0,
			"daily_reset_at": start.Add(24 * time.Hour).Format(time.RFC3339), "weekly_reset_at": sub.WeeklyResetTime().Format(time.RFC3339),
			"monthly_reset_at": sub.MonthlyResetTime().Format(time.RFC3339),
		}, body["subscription"])
	})
	key := service.APIKey{Status: service.StatusAPIKeyActive, Quota: 10, QuotaUsed: 4, RateLimit5h: 5, RateLimit1d: 9}
	t.Run("key quota and rolling windows", func(t *testing.T) {
		body := run(t, key, nil)
		require.Equal(t, map[string]any{
			"mode": "quota_limited", "isValid": true, "status": "active", "remaining": 6.0, "unit": "USD",
			"quota": map[string]any{"limit": 10.0, "used": 4.0, "remaining": 6.0, "unit": "USD"},
			"rate_limits": []any{
				map[string]any{"window": "5h", "limit": 5.0, "used": 2.0, "remaining": 3.0,
					"window_start": start.Format(time.RFC3339), "reset_at": start.Add(5 * time.Hour).Format(time.RFC3339)},
				map[string]any{"window": "1d", "limit": 9.0, "used": 0.0, "remaining": 9.0, "window_start": expiredStart.Format(time.RFC3339)},
			},
		}, body)
	})
	t.Run("mixed", func(t *testing.T) {
		mixed := key
		mixed.Group = group
		body := run(t, mixed, sub)
		subscription := run(t, service.APIKey{Status: service.StatusAPIKeyActive, Group: group}, sub)
		require.Equal(t, subscription["subscription"], body["subscription"])
		delete(body, "subscription")
		require.Equal(t, run(t, key, nil), body)

		missing := run(t, mixed, nil)
		require.Contains(t, missing, "subscription")
		require.Nil(t, missing["subscription"])
	})
	t.Run("exhausted", func(t *testing.T) {
		exhausted := key
		exhausted.Group = group
		exhausted.Status = service.StatusAPIKeyQuotaExhausted
		exhausted.QuotaUsed = exhausted.Quota
		body := run(t, exhausted, sub)
		require.Equal(t, false, body["isValid"])
		require.Equal(t, 0.0, body["remaining"])
		subscriptionUsage, ok := body["subscription"].(map[string]any)
		require.True(t, ok)
		require.Equal(t, 14.0, subscriptionUsage["remaining"])

		mixed := key
		mixed.Group = group
		fullSubscription := *sub
		fullSubscription.DailyUsageUSD = limit
		body = run(t, mixed, &fullSubscription)
		require.Equal(t, true, body["isValid"])
		require.Equal(t, 6.0, body["remaining"])
		subscriptionUsage, ok = body["subscription"].(map[string]any)
		require.True(t, ok)
		require.Equal(t, 0.0, subscriptionUsage["remaining"])
	})
}

func TestGatewayUsageSubscriptionResetBoundaries(t *testing.T) {
	now := timezone.StartOfDay(timezone.Now()).Add(14 * time.Hour)
	start := timezone.StartOfDay(now.AddDate(0, 0, -32)).Add(9 * time.Hour)
	legacyStart := timezone.StartOfDay(start)
	limit := 20.0
	group := &service.Group{DailyLimitUSD: &limit, WeeklyLimitUSD: &limit, MonthlyLimitUSD: &limit}
	sub := &service.UserSubscription{
		Status: service.SubscriptionStatusActive, StartsAt: start, ExpiresAt: start.Add(61 * 24 * time.Hour),
		DailyWindowStart: &legacyStart, WeeklyWindowStart: &legacyStart, MonthlyWindowStart: &legacyStart,
		DailyUsageUSD: 20, WeeklyUsageUSD: 20, MonthlyUsageUSD: 20,
	}
	handler := &GatewayHandler{}
	fields, remaining := handler.subscriptionUsage(group, sub, now)
	require.Equal(t, 20.0, remaining)
	require.Equal(t, &legacyStart, fields["weekly_window_start"])
	dailyReset := timezone.StartOfDay(now).AddDate(0, 0, 1)
	weeklyReset := start.Add(35 * 24 * time.Hour)
	monthlyReset := start.Add(60 * 24 * time.Hour)
	require.Equal(t, &dailyReset, fields["daily_reset_at"])
	require.Equal(t, &weeklyReset, fields["weekly_reset_at"])
	require.Equal(t, &monthlyReset, fields["monthly_reset_at"])
	require.Equal(t, 20.0, sub.MonthlyUsageUSD)
	require.Equal(t, &legacyStart, sub.MonthlyWindowStart)

	sub.ExpiresAt = start.Add(35 * 24 * time.Hour)
	final, _ := handler.subscriptionUsage(group, sub, now)
	require.Nil(t, final["weekly_reset_at"])
	require.Nil(t, final["monthly_reset_at"])

	sub.StartsAt = now.Add(-time.Hour)
	sub.DailyWindowStart = &sub.StartsAt
	sub.ExpiresAt = sub.StartsAt.Add(24 * time.Hour)
	oneTime, remaining := handler.subscriptionUsage(group, sub, now)
	require.Equal(t, 0.0, remaining)
	require.Nil(t, oneTime["daily_reset_at"])
}

func TestUsageUnrestrictedIncludesWeeklyWindowStart(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/v1/usage", nil)

	weeklyWindowStart := time.Date(2026, time.July, 13, 0, 30, 0, 0, time.FixedZone("UTC+8", 8*60*60))
	c.Set(string(middleware.ContextKeySubscription), &service.UserSubscription{
		WeeklyWindowStart: &weeklyWindowStart,
	})

	handler := &GatewayHandler{}
	handler.usageUnrestricted(
		c,
		context.Background(),
		&service.APIKey{Group: &service.Group{
			Name:             "Weekly plan",
			SubscriptionType: service.SubscriptionTypeSubscription,
		}},
		middleware.AuthSubject{},
		nil,
		nil,
		nil,
	)

	require.Equal(t, http.StatusOK, recorder.Code)
	var response struct {
		Subscription struct {
			WeeklyWindowStart *time.Time `json:"weekly_window_start"`
		} `json:"subscription"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))
	require.NotNil(t, response.Subscription.WeeklyWindowStart)
	require.True(t, weeklyWindowStart.Equal(*response.Subscription.WeeklyWindowStart))
}
