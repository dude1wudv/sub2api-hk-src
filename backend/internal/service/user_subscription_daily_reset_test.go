package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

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
