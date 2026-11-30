package dto

import (
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestUserSubscriptionDTO_DailyResetModeAndNextDailyResetAt(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	startsAt := now.Add(-2 * time.Hour)
	expiresAt := startsAt.Add(3 * 24 * time.Hour)

	sub := &service.UserSubscription{
		ID:               10,
		UserID:           20,
		GroupID:          30,
		StartsAt:         startsAt,
		ExpiresAt:        expiresAt,
		Status:           service.SubscriptionStatusActive,
		DailyWindowStart: &startsAt,
		Group: &service.Group{
			ID:               30,
			Name:             "Anchored Plan",
			SubscriptionType: service.SubscriptionTypeSubscription,
			DailyResetMode:   service.DailyResetModeAnchored24h,
		},
	}

	userDTO := UserSubscriptionFromService(sub)
	require.NotNil(t, userDTO)
	require.NotNil(t, userDTO.Group)
	require.Equal(t, service.DailyResetModeAnchored24h, userDTO.Group.DailyResetMode)
	require.NotNil(t, userDTO.NextDailyResetAt)
	require.Equal(t, startsAt.Add(24*time.Hour), *userDTO.NextDailyResetAt)

	adminDTO := UserSubscriptionFromServiceAdmin(sub)
	require.NotNil(t, adminDTO)
	require.NotNil(t, adminDTO.Group)
	require.Equal(t, service.DailyResetModeAnchored24h, adminDTO.Group.DailyResetMode)
	require.NotNil(t, adminDTO.NextDailyResetAt)
}
