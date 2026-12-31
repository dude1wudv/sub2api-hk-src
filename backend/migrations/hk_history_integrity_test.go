package migrations

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// This manifest was taken from Git objects at the pre-merge HK HEAD, not from
// the merge worktree. Both bytes and the runner's TrimSpace checksum are frozen.
func TestHKMigrationHistoryRemainsImmutable(t *testing.T) {
	data, err := os.ReadFile("testdata/hk_head_6e78ddd9_sha256.json")
	require.NoError(t, err)
	var history struct {
		Head       string `json:"head"`
		Migrations map[string]struct {
			SHA256   string `json:"sha256"`
			Checksum string `json:"checksum"`
		} `json:"migrations"`
	}
	require.NoError(t, json.Unmarshal(data, &history))
	require.Equal(t, "6e78ddd9c4254ba6b4cc7ab00ace4b66020c4a1f", history.Head)
	require.Len(t, history.Migrations, 350)
	for name, expected := range history.Migrations {
		t.Run(name, func(t *testing.T) {
			content, err := FS.ReadFile(name)
			require.NoError(t, err)
			require.Equal(t, expected.SHA256, fmt.Sprintf("%x", sha256.Sum256(content)), "historical SQL bytes changed")
			require.Equal(t, expected.Checksum, fmt.Sprintf("%x", sha256.Sum256([]byte(strings.TrimSpace(string(content))))), "runner checksum changed")
		})
	}
}

func TestMigrationCatalogPreservesHKHistoryAndAppendsTeams(t *testing.T) {
	names, err := fs.Glob(FS, "*.sql")
	require.NoError(t, err)
	sort.Strings(names)
	require.Len(t, names, 399)
	require.Contains(t, names, "254_allow_8k_image_usage.sql")
	require.Contains(t, names, "253_group_image_price_8k.sql")
	require.Contains(t, names, "252_channel_pricing_ultrafast_multiplier.sql")
	require.Equal(t, []string{
		"355_api_key_downstream_portal.sql",
		"356_add_ops_error_logs_api_key_time_index_notx.sql",
		"357_charity_group_responses_only.sql",
		"358_charity_github_accounts.sql",
		"359_user_bark_notify.sql",
		"360_user_personal_api_keys.sql",
		"361_user_group_watch_subscriptions.sql",
		"362_billing_balance_settlements.sql",
		"363_billing_settlements_user_unsettled_index_notx.sql",
		"364_live_balance_adjustment_outbox.sql",
		"365_teams_core_tables.sql",
		"366_api_keys_team_id.sql",
		"367_api_keys_team_id_index_notx.sql",
		"368_usage_logs_team_id.sql",
		"369_usage_logs_team_created_index_notx.sql",
		"370_billing_settlements_team_id.sql",
		"371_billing_settlements_team_unsettled_index_notx.sql",
		"372_batch_image_jobs_team_id.sql",
		"373_batch_image_jobs_team_id_index_notx.sql",
		"374_team_live_balance_outbox.sql",
		"375_usage_dashboard_dimension_rollups.sql",
		"376_cmv2_hist_rollup_global_bucket_index_notx.sql",
		"377_drop_usage_logs_request_id_trgm_indexes_notx.sql",
		"378_security_penalties.sql",
		"379_add_atrest_cipher_columns.sql",
		"380_" + "credential_hashes" + ".sql",
		"381_redeem_code_hash_storage.sql",
		"382_api_key_secrets.sql",
		"383_api_key_secret_auth_factor.sql",
		"384_user_security_preferences.sql",
		"385_support_tickets.sql",
		"386_external_quality_gpt_groups.sql",
		"387_external_quality_gpt63_astra.sql",
		"388_usage_zero_output_evidence.sql",
		"389_usage_upstream_timing.sql",
		"390_ollama_cloud_channel_monitor_provider.sql",
		"391_scheduled_probe_options.sql",
		"392_external_quality_signals.sql",
	}, names[len(names)-38:])
	require.Contains(t, names, "251_group_force_openai_ultrafast.sql")
	require.Contains(t, names, "251_group_usage_rollup_nonblocking_build.sql")
}

func TestMigration349UnifiesRetentionAndNonblockingInvalidation(t *testing.T) {
	content, err := FS.ReadFile("349_group_usage_rollup_retention_nonblocking.sql")
	require.NoError(t, err)
	sql := string(content)
	require.Contains(t, sql, "SET LOCAL lock_timeout")
	require.Contains(t, sql, "SET expired_before = GREATEST(expired_before,")
	require.Contains(t, sql, "(retained_from AT TIME ZONE timezone_name)::date::timestamp AT TIME ZONE timezone_name")
	for _, name := range []string{
		"apply_group_usage_rollup_invalidation",
		"invalidate_group_usage_rollups_at",
		"invalidate_group_usage_rollup_state",
		"invalidate_group_usage_rollup_state_after_insert",
	} {
		require.Contains(t, sql, "CREATE OR REPLACE FUNCTION "+name+"(")
	}
	require.Contains(t, sql, "building_until > affected_date")
	require.Contains(t, sql, "LEAST(build_dirty_from, affected_date)")
	require.Contains(t, sql, "OLD.created_at >= state_expired_before")
	require.Contains(t, sql, "NEW.created_at >= state_expired_before")
	require.Contains(t, sql, "(OLD.created_at AT TIME ZONE configured_timezone)::date >= state_retained_date")
	require.Contains(t, sql, "(NEW.created_at AT TIME ZONE configured_timezone)::date >= state_retained_date")
	require.Contains(t, sql, "(created_at AT TIME ZONE configured_timezone)::date >= state_retained_date")
	require.Contains(t, sql, "FOR KEY SHARE;")
	require.NotContains(t, sql, "FOR UPDATE;")
}
