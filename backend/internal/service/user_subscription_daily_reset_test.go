package service

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/stretchr/testify/require"
)

func TestAssignSubscriptionRenewsAnchoredDailyWindow(t *testing.T) {
	now := time.Date(2026, 8, 6, 14, 30, 0, 0, timezone.Location())
	groupRepo := &subscriptionGroupRepoStub{
		group: &Group{ID: 1, SubscriptionType: SubscriptionTypeSubscription, DailyResetMode: DailyResetModeAnchored24h},
	}
	subRepo := newSubscriptionUserSubRepoStub()
	subRepo.seed(&UserSubscription{
		ID: 100, UserID: 200, GroupID: 1, Status: SubscriptionStatusExpired,
		StartsAt: now.AddDate(0, 0, -5), ExpiresAt: now.AddDate(0, 0, -2),
		DailyUsageUSD: 10,
	})
	svc := NewSubscriptionService(groupRepo, subRepo, nil, nil, nil)
	svc.now = func() time.Time { return now }

	renewed, reused, err := svc.AssignOrExtendSubscription(context.Background(), &AssignSubscriptionInput{
		UserID: 200, GroupID: 1, ValidityDays: 3,
	})
	require.NoError(t, err)
	require.True(t, reused)
	require.Equal(t, now, renewed.StartsAt)
	require.NotNil(t, renewed.DailyWindowStart)
	require.Equal(t, now, *renewed.DailyWindowStart)
	require.Zero(t, renewed.DailyUsageUSD)
}

type dailyResetModeSubscriptionRepo struct {
	userSubRepoNoop
	sub UserSubscription
}

func (r *dailyResetModeSubscriptionRepo) GetByID(context.Context, int64) (*UserSubscription, error) {
	sub := r.sub
	return &sub, nil
}

func (r *dailyResetModeSubscriptionRepo) ResetDailyUsage(_ context.Context, _ int64, _ *time.Time, start time.Time) error {
	r.sub.DailyWindowStart = &start
	r.sub.DailyUsageUSD = 0
	return nil
}

func TestSubscriptionWindowMaintenanceUsesPersistedDailyResetMode(t *testing.T) {
	loc := timezone.Location()
	start := time.Date(2026, 8, 6, 14, 30, 0, 0, loc)
	now := time.Date(2026, 8, 7, 1, 0, 0, 0, loc)
	limit := 10.0
	calendar := &Group{ID: 1, DailyResetMode: DailyResetModeCalendar, DailyLimitUSD: &limit}
	anchored := &Group{ID: 1, DailyResetMode: DailyResetModeAnchored24h, DailyLimitUSD: &limit}
	for _, tt := range []struct {
		name      string
		cached    *Group
		auth      *Group
		persisted *Group
		wantReset bool
	}{
		{"new anchored mode keeps usage", calendar, anchored, anchored, false},
		{"new calendar mode resets usage", anchored, calendar, calendar, true},
		{"stale auth mode keeps anchored usage", anchored, calendar, anchored, false},
		{"both caches stale keep anchored usage", calendar, calendar, anchored, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo := &dailyResetModeSubscriptionRepo{sub: UserSubscription{
				ID: 100, UserID: 200, GroupID: 1, Status: SubscriptionStatusActive,
				StartsAt: start, ExpiresAt: start.Add(72 * time.Hour),
				DailyWindowStart: &start, DailyUsageUSD: limit + 1,
				Group: tt.persisted,
			}}
			cached := repo.sub
			cached.Group = tt.cached
			svc := NewSubscriptionService(nil, repo, nil, nil, nil)
			svc.now = func() time.Time { return now }

			needsMaintenance, _ := svc.ValidateAndCheckLimits(&cached, tt.auth)
			require.True(t, needsMaintenance)
			refreshed, err := svc.EnsureWindowMaintenance(context.Background(), &cached)
			require.NoError(t, err)

			_, err = svc.ValidateAndCheckLimits(refreshed, tt.auth)
			if tt.wantReset {
				require.NoError(t, err)
				require.Equal(t, timezone.StartOfDay(now), *repo.sub.DailyWindowStart)
				require.Zero(t, repo.sub.DailyUsageUSD)
			} else {
				require.ErrorIs(t, err, ErrDailyLimitExceeded)
				require.Equal(t, start, *repo.sub.DailyWindowStart)
				require.Equal(t, limit+1, repo.sub.DailyUsageUSD)
			}
		})
	}
}

func TestUserSubscriptionDailyResetMode_Anchored24hVsCalendar(t *testing.T) {
	startsAt := time.Date(2026, 8, 6, 14, 30, 0, 0, time.UTC)
	expiresAt := startsAt.Add(3 * 24 * time.Hour)

	anchoredGroup := &Group{
		ID:               10,
		SubscriptionType: SubscriptionTypeSubscription,
		DailyResetMode:   DailyResetModeAnchored24h,
	}
	sub := &UserSubscription{
		ID:               1,
		StartsAt:         startsAt,
		ExpiresAt:        expiresAt,
		Status:           SubscriptionStatusActive,
		DailyWindowStart: &startsAt,
		Group:            anchoredGroup,
	}

	// Still inside first 24h window even after calendar midnight (Aug 7 01:00 UTC).
	afterMidnight := time.Date(2026, 8, 7, 1, 0, 0, 0, time.UTC)
	require.False(t, sub.NeedsDailyResetAt(afterMidnight))
	next := sub.NextDailyResetAtAt(afterMidnight)
	require.NotNil(t, next)
	require.Equal(t, startsAt.Add(24*time.Hour), *next)

	// Crossing starts_at + 24h triggers reset anchored to starts_at + 24h (never drifting to now).
	after25h := startsAt.Add(25 * time.Hour)
	winStart, ok := sub.automaticDailyWindowStartAt(after25h)
	require.True(t, ok)
	require.Equal(t, startsAt.Add(24*time.Hour), winStart)

	// Final 24h window before expires_at has no next reset (expires at end of window).
	lastWindow := startsAt.Add(48 * time.Hour)
	sub.DailyWindowStart = &lastWindow
	require.Nil(t, sub.NextDailyResetAtAt(startsAt.Add(50*time.Hour)))

	// Calendar mode resets on next calendar day midnight regardless of starts_at time.
	calGroup := &Group{
		ID:               11,
		SubscriptionType: SubscriptionTypeSubscription,
		DailyResetMode:   DailyResetModeCalendar,
	}
	calStart := time.Date(2026, 8, 6, 0, 0, 0, 0, time.UTC)
	calSub := &UserSubscription{
		ID:               2,
		StartsAt:         startsAt,
		ExpiresAt:        expiresAt,
		Status:           SubscriptionStatusActive,
		DailyWindowStart: &calStart,
		Group:            calGroup,
	}
	require.True(t, calSub.NeedsDailyResetAt(afterMidnight))
	calNext := calSub.NextDailyResetAtAt(startsAt)
	require.NotNil(t, calNext)
	require.Equal(t, time.Date(2026, 8, 7, 0, 0, 0, 0, time.UTC), *calNext)
}

func TestValidateAndNormalizeDailyResetMode(t *testing.T) {
	require.NoError(t, ValidateDailyResetMode(""))
	require.NoError(t, ValidateDailyResetMode(DailyResetModeCalendar))
	require.NoError(t, ValidateDailyResetMode(DailyResetModeAnchored24h))
	require.Error(t, ValidateDailyResetMode("weekly"))

	require.Equal(t, DailyResetModeCalendar, NormalizeDailyResetMode(""))
	require.Equal(t, DailyResetModeCalendar, NormalizeDailyResetMode("unknown"))
	require.Equal(t, DailyResetModeAnchored24h, NormalizeDailyResetMode("anchored_24h"))
}
