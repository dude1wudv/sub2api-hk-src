package migrations

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGroupGrokModerationRefusalPriceMigration(t *testing.T) {
	const trigger = "CREATE OR REPLACE FUNCTION enqueue_group_auth_cache_invalidation()"
	const previousCondition = "AND OLD.daily_reset_mode IS NOT DISTINCT FROM NEW.daily_reset_mode"
	const feeCondition = "AND OLD.grok_moderation_refusal_price IS NOT DISTINCT FROM NEW.grok_moderation_refusal_price"
	previous, err := FS.ReadFile("353_group_daily_reset_mode.sql")
	require.NoError(t, err)
	current, err := FS.ReadFile("354_group_grok_moderation_refusal_price.sql")
	require.NoError(t, err)
	currentSQL := string(current)
	require.Contains(t, currentSQL, "ADD COLUMN IF NOT EXISTS grok_moderation_refusal_price NUMERIC(20,8)\n")
	require.Contains(t, currentSQL, "CHECK (grok_moderation_refusal_price >= 0 AND grok_moderation_refusal_price <= 9999999999)")
	_, previousTrigger, found := strings.Cut(string(previous), trigger)
	require.True(t, found)
	_, currentTrigger, found := strings.Cut(currentSQL, trigger)
	require.True(t, found)
	require.Contains(t, previousTrigger, previousCondition)
	require.Equal(t, strings.Replace(previousTrigger, previousCondition, previousCondition+"\n       "+feeCondition, 1), currentTrigger)
}
