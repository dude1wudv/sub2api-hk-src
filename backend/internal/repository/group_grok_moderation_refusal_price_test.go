package repository

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestGroupGrokModerationRefusalPricePersistenceAndAuthProjection(t *testing.T) {
	ctx := context.Background()
	apiKeys, client := newAPIKeyRepoSQLite(t)
	groups := newGroupRepositoryWithSQL(client, nil)
	user := mustCreateAPIKeyRepoUser(t, ctx, client, "grok-refusal-price@example.test")
	custom, zero := 0.125, 0.0
	group := &service.Group{
		Name: "grok-refusal-price", Platform: service.PlatformGrok, Status: service.StatusActive,
		RateMultiplier: 1, SubscriptionType: service.SubscriptionTypeStandard, GrokModerationRefusalPrice: &custom,
	}
	require.NoError(t, groups.Create(ctx, group))
	key := &service.APIKey{UserID: user.ID, GroupID: &group.ID, Key: "sk-refusal-price", Name: "grok", Status: service.StatusActive}
	require.NoError(t, apiKeys.Create(ctx, key))
	checkPrice := func(want *float64) {
		t.Helper()
		loaded, err := groups.GetByIDLite(ctx, group.ID)
		require.NoError(t, err)
		require.Equal(t, want, loaded.GrokModerationRefusalPrice)
		forAuth, err := apiKeys.GetByKeyForAuth(ctx, key.Key)
		require.NoError(t, err)
		require.NotNil(t, forAuth.Group)
		require.Equal(t, want, forAuth.Group.GrokModerationRefusalPrice)
	}
	checkPrice(&custom)

	stale, err := groups.GetByIDLite(ctx, group.ID)
	require.NoError(t, err)
	group.GrokModerationRefusalPrice = &zero
	group.GrokModerationRefusalPriceChanged = true
	require.NoError(t, groups.Update(ctx, group))
	checkPrice(&zero)

	stale.Description = "edited without a price"
	require.NoError(t, groups.Update(ctx, stale))
	require.Equal(t, &zero, stale.GrokModerationRefusalPrice)
	checkPrice(&zero)

	group.GrokModerationRefusalPrice = nil
	group.GrokModerationRefusalPriceChanged = true
	require.NoError(t, groups.Update(ctx, group))
	checkPrice(nil)
}
