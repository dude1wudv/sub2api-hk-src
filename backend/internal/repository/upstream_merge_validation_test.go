//go:build integration

package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/stretchr/testify/require"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
)

const (
	productionHistoryMigrationCount = 286
	candidateMigrationCount         = 399
	mcpOAuthMigration               = "249_mcp_oauth.sql"
	charityResponsesOnlyMigration   = "357_charity_group_responses_only.sql"
	charityAccountsMigration        = "358_charity_github_accounts.sql"
)

var phaseTwoMigrations = []string{
	"392_external_quality_signals.sql",
	"391_scheduled_probe_options.sql",
	"254_allow_8k_image_usage.sql",
	"253_group_image_price_8k.sql",
	"390_ollama_cloud_channel_monitor_provider.sql",
	"389_usage_upstream_timing.sql",
	"388_usage_zero_output_evidence.sql",
	"387_external_quality_gpt63_astra.sql",
	"386_external_quality_gpt_groups.sql",
	"385_support_tickets.sql",
	"384_user_security_preferences.sql",
	"383_api_key_secret_auth_factor.sql",
	"382_api_key_secrets.sql",
	"381_redeem_code_hash_storage.sql",
	"380_" + "credential_hashes" + ".sql",
	"379_add_atrest_cipher_columns.sql",
	"378_security_penalties.sql",
	"377_drop_usage_logs_request_id_trgm_indexes_notx.sql",
	"376_cmv2_hist_rollup_global_bucket_index_notx.sql",
	"375_usage_dashboard_dimension_rollups.sql",
	"374_team_live_balance_outbox.sql",
	"373_batch_image_jobs_team_id_index_notx.sql",
	"372_batch_image_jobs_team_id.sql",
	"371_billing_settlements_team_unsettled_index_notx.sql",
	"370_billing_settlements_team_id.sql",
	"369_usage_logs_team_created_index_notx.sql",
	"368_usage_logs_team_id.sql",
	"367_api_keys_team_id_index_notx.sql",
	"366_api_keys_team_id.sql",
	"365_teams_core_tables.sql",
}

var phaseOneMigrations = []string{
	"364_live_balance_adjustment_outbox.sql",
	"363_billing_settlements_user_unsettled_index_notx.sql",
	"362_billing_balance_settlements.sql",
	"361_user_group_watch_subscriptions.sql",
	"360_user_personal_api_keys.sql",
	"359_user_bark_notify.sql",
}

var currentOnlineFollowupMigrations = slices.Concat(phaseTwoMigrations, phaseOneMigrations, []string{
	charityAccountsMigration,
	charityResponsesOnlyMigration,
	"356_add_ops_error_logs_api_key_time_index_notx.sql",
	"355_api_key_downstream_portal.sql",
	"354_group_grok_moderation_refusal_price.sql",
	"353_group_daily_reset_mode.sql",
	"352_channel_monitor_v2_cache_outlier_filter.sql",
	"351_charity_pool.sql",
	"350_external_quality_gpt62_models.sql",
	"251_group_force_openai_ultrafast.sql",
	"251_group_usage_rollup_nonblocking_build.sql",
	"349_group_usage_rollup_retention_nonblocking.sql",
	"252_channel_pricing_ultrafast_multiplier.sql",
	"343_user_chat.sql",
	"344_chat_auxiliary.sql",
	"345_group_usage_rollup_retention_guard.sql",
	"346_widen_proxy_password.sql",
	"347_deepseek_suite.sql",
	"348_external_quality_enterprise_source.sql",
	"342_user_chat.sql",
	"341_add_usage_log_input_estimation.sql",
	"339_group_rate_history.sql",
	"340_api_key_anthropic_cache_ttl_mode.sql",
	"249_add_usage_logs_api_key_cost_index_notx.sql",
	"250_openai_cache_write_ttl.sql",
	"338_gemini_cached_content_charge_intent.sql",
})

var postHKBaselineMigrations = slices.Concat(phaseTwoMigrations, phaseOneMigrations, []string{
	charityAccountsMigration,
	charityResponsesOnlyMigration,
	"356_add_ops_error_logs_api_key_time_index_notx.sql",
	"355_api_key_downstream_portal.sql",
	"354_group_grok_moderation_refusal_price.sql",
	"353_group_daily_reset_mode.sql",
	"352_channel_monitor_v2_cache_outlier_filter.sql",
	"351_charity_pool.sql",
	"350_external_quality_gpt62_models.sql",
	"251_group_force_openai_ultrafast.sql",
	"251_group_usage_rollup_nonblocking_build.sql",
	"349_group_usage_rollup_retention_nonblocking.sql",
	"252_channel_pricing_ultrafast_multiplier.sql",
	"343_user_chat.sql",
	"344_chat_auxiliary.sql",
	"345_group_usage_rollup_retention_guard.sql",
	"346_widen_proxy_password.sql",
	"347_deepseek_suite.sql",
	"348_external_quality_enterprise_source.sql",
	"342_user_chat.sql",
	"341_add_usage_log_input_estimation.sql",
	"339_group_rate_history.sql",
	"340_api_key_anthropic_cache_ttl_mode.sql",
	"249_add_usage_logs_api_key_cost_index_notx.sql",
	"250_openai_cache_write_ttl.sql",
	"334_api_key_concurrency_limit.sql",
	"335_user_traffic.sql",
	"336_user_traffic_cursor_indexes_notx.sql",
	"337_external_quality_history.sql",
	"338_gemini_cached_content_charge_intent.sql",
})

// Keep the 322-migration HK release fixed while later additive migrations evolve.
// The immediately previous v0.2.16-hk1 release contains the first five entries.
var currentReleaseMigrations = []string{
	"243_gemini_cached_contents.sql",
	"244_gemini_cached_contents_channel_usage.sql",
	"245_gemini_cached_contents_mutation_lease.sql",
	"246_group_openai_ultrafast.sql",
	"247_channel_ultrafast_multiplier.sql",
	"248_usage_log_service_tier_observation.sql",
	"249_add_usage_log_output_tokens_estimated.sql",
	"250_enable_gemini_image_generation_groups.sql",
}

var candidateOnlyMigrations = slices.Concat(phaseTwoMigrations, phaseOneMigrations, []string{
	charityAccountsMigration,
	charityResponsesOnlyMigration,
	"356_add_ops_error_logs_api_key_time_index_notx.sql",
	"355_api_key_downstream_portal.sql",
	"354_group_grok_moderation_refusal_price.sql",
	"353_group_daily_reset_mode.sql",
	"352_channel_monitor_v2_cache_outlier_filter.sql",
	"351_charity_pool.sql",
	"350_external_quality_gpt62_models.sql",
	"251_group_force_openai_ultrafast.sql",
	"251_group_usage_rollup_nonblocking_build.sql",
	"349_group_usage_rollup_retention_nonblocking.sql",
	"252_channel_pricing_ultrafast_multiplier.sql",
	"343_user_chat.sql",
	"344_chat_auxiliary.sql",
	"345_group_usage_rollup_retention_guard.sql",
	"346_widen_proxy_password.sql",
	"347_deepseek_suite.sql",
	"348_external_quality_enterprise_source.sql",
	"342_user_chat.sql",
	"341_add_usage_log_input_estimation.sql",
	"339_group_rate_history.sql",
	"340_api_key_anthropic_cache_ttl_mode.sql",
	mcpOAuthMigration,
	"247_scoped_admin_api_keys.sql",
	"248_group_image_count_billing.sql",
	"242_drop_platform_check_constraints.sql",
	"242_group_i18n.sql",
	"246_hk_platform_catalog_constraints.sql",
	"222_group_usage_daily_rollups.sql",
	"223_group_usage_rollup_timezone.sql",
	"224_user_platform_quotas_add_cn_providers.sql",
	"225_backfill_codex_fingerprint_seed.sql",
	"225_channel_model_time_pricing.sql",
	"226_add_usage_log_effective_model_indexes_notx.sql",
	"226_channel_monitor_quota_mode.sql",
	"227_composite_routes_add_cn_providers.sql",
	"228_channel_pricing_multipliers.sql",
	"229_plugins.sql",
	"230_plugin_artifacts.sql",
	"231_add_usage_log_requested_reasoning_effort.sql",
	"231_user_restrict_public_groups.sql",
	"232_channel_cache_write_1h_pricing.sql",
	"232_group_force_openai_fast.sql",
	"232_group_reasoning_effort_over_limit.sql",
	"232_helios_workbench.sql",
	"233_group_free_openai_fast.sql",
	"237_add_minimax_platform.sql",
	"238_api_key_smart_routing.sql",
	"238_opencode_go_platform.sql",
	"238_purge_unlimited_user_platform_quotas.sql",
	"238b_content_moderation_engine_meta.sql",
	"239_channel_reasoning_effort_multipliers.sql",
	"240_add_stepfun_platform.sql",
	"240_affiliate_ledger_operation_id.sql",
	"241_add_payment_order_bonus_amount.sql",
	"241_mirasim_platform.sql",
	"242_account_scheduling_protection.sql",
	"243_disable_independent_scheduling.sql",
	"244_restore_account_global_priority.sql",
	"245_add_typesafe_platform.sql",
	"246_add_usage_log_reasoning_effort_source.sql",
	"243_gemini_cached_contents.sql",
	"244_gemini_cached_contents_channel_usage.sql",
	"245_gemini_cached_contents_mutation_lease.sql",
	"246_group_openai_ultrafast.sql",
	"247_channel_ultrafast_multiplier.sql",
	"248_usage_log_service_tier_observation.sql",
	"249_add_usage_log_output_tokens_estimated.sql",
	"250_enable_gemini_image_generation_groups.sql",
	"249_add_usage_logs_api_key_cost_index_notx.sql",
	"250_openai_cache_write_ttl.sql",
	"334_api_key_concurrency_limit.sql",
	"335_user_traffic.sql",
	"336_user_traffic_cursor_indexes_notx.sql",
	"337_external_quality_history.sql",
	"338_gemini_cached_content_charge_intent.sql",
})

func TestUpstreamMergeValidation_ProductionHistoryAndFreshSchemaConverge(t *testing.T) {
	ctx := context.Background()
	fullFiles := migrationFiles(t, migrations.FS)
	require.Len(t, fullFiles, candidateMigrationCount)
	for _, name := range candidateOnlyMigrations {
		require.Contains(t, fullFiles, name)
	}

	productionHistory := productionHistoryFS(t, migrations.FS)
	require.Len(t, migrationFiles(t, productionHistory), productionHistoryMigrationCount)

	freshFingerprint := schemaFingerprint(t, integrationDB, "public")
	freshChecksums := migrationChecksums(t, integrationDB, "public")
	require.Len(t, freshChecksums, candidateMigrationCount)
	requireMigrationChecksumsMatchFiles(t, migrations.FS, freshChecksums)

	legacyContainer, err := tcpostgres.Run(
		ctx,
		selectDockerImage(ctx, postgresImageTag),
		tcpostgres.WithDatabase("upstream_merge_history"),
		tcpostgres.WithUsername("postgres"),
		tcpostgres.WithPassword("postgres"),
		tcpostgres.BasicWaitStrategies(),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = legacyContainer.Terminate(ctx) })

	legacyDSN, err := legacyContainer.ConnectionString(ctx, "sslmode=disable", "TimeZone=UTC")
	require.NoError(t, err)
	legacyDB, err := openSQLWithRetry(ctx, legacyDSN, 30*time.Second)
	require.NoError(t, err)
	t.Cleanup(func() { _ = legacyDB.Close() })

	require.NoError(t, applyMigrationsFS(ctx, legacyDB, productionHistory))
	productionChecksums := migrationChecksums(t, legacyDB, "public")
	require.Len(t, productionChecksums, productionHistoryMigrationCount)
	requireMigrationChecksumsMatchFiles(t, productionHistory, productionChecksums)

	require.NoError(t, applyMigrationsFS(ctx, legacyDB, migrations.FS))
	legacyChecksums := migrationChecksums(t, legacyDB, "public")
	require.Len(t, legacyChecksums, candidateMigrationCount)
	requireMigrationChecksumsMatchFiles(t, migrations.FS, legacyChecksums)
	require.Equal(t, freshFingerprint, schemaFingerprint(t, legacyDB, "public"))

	// A second pass must only close checksums; it must not attempt DDL again.
	require.NoError(t, applyMigrationsFS(ctx, legacyDB, migrations.FS))
	require.Zero(t, invalidIndexCount(t, legacyDB, "public"))
}

// The earlier HK release applied 245 before the constraint repair. Preserve both
// older baselines and verify the production v0.2.16-hk1 baseline upgrades via 248.
func TestUpstreamMergeValidation_CurrentHKHistoryAndFreshSchemaConverge(t *testing.T) {
	for _, baseline := range []struct {
		name                            string
		count                           int
		skipRepairs                     bool
		skipMigrations                  []string
		includesScopedKeysAndImageCount bool
	}{
		{name: "before_constraint_repairs", count: 320, skipRepairs: true, skipMigrations: currentReleaseMigrations},
		{name: "v0215_hk3", count: 322, skipMigrations: currentReleaseMigrations},
		{name: "v0216_hk1", count: 327, skipMigrations: []string{"248_usage_log_service_tier_observation.sql", "249_add_usage_log_output_tokens_estimated.sql", "250_enable_gemini_image_generation_groups.sql"}},
		{name: "v0216_hk4", count: 328, skipMigrations: []string{"249_add_usage_log_output_tokens_estimated.sql", "250_enable_gemini_image_generation_groups.sql"}},
		{name: "v0219_hk1", count: 332, includesScopedKeysAndImageCount: true},
	} {
		t.Run(baseline.name, func(t *testing.T) {
			ctx := context.Background()
			history := fstest.MapFS{}
			for _, name := range migrationFiles(t, migrations.FS) {
				if name == mcpOAuthMigration || slices.Contains(postHKBaselineMigrations, name) || (!baseline.includesScopedKeysAndImageCount &&
					(name == "247_scoped_admin_api_keys.sql" || name == "248_group_image_count_billing.sql")) ||
					slices.Contains(baseline.skipMigrations, name) || (baseline.skipRepairs &&
					(name == "242_drop_platform_check_constraints.sql" || name == "246_hk_platform_catalog_constraints.sql")) {
					continue
				}
				content, err := migrations.FS.ReadFile(name)
				require.NoError(t, err)
				history[name] = &fstest.MapFile{Data: content}
			}
			require.Len(t, history, baseline.count)
			container, err := tcpostgres.Run(ctx, selectDockerImage(ctx, postgresImageTag),
				tcpostgres.WithDatabase("hk_014_history"), tcpostgres.WithUsername("postgres"),
				tcpostgres.WithPassword("postgres"), tcpostgres.BasicWaitStrategies())
			require.NoError(t, err)
			t.Cleanup(func() { _ = container.Terminate(ctx) })
			dsn, err := container.ConnectionString(ctx, "sslmode=disable", "TimeZone=UTC")
			require.NoError(t, err)
			db, err := openSQLWithRetry(ctx, dsn, 30*time.Second)
			require.NoError(t, err)
			t.Cleanup(func() { _ = db.Close() })
			require.NoError(t, applyMigrationsFS(ctx, db, history))
			before := migrationChecksums(t, db, "public")
			require.Len(t, before, baseline.count)
			require.NotContains(t, before, mcpOAuthMigration)
			requireMigrationChecksumsMatchFiles(t, history, before)
			require.NoError(t, applyMigrationsFS(ctx, db, migrations.FS))
			after := migrationChecksums(t, db, "public")
			require.Len(t, after, candidateMigrationCount)
			require.Contains(t, after, mcpOAuthMigration)
			requireMigrationChecksumsMatchFiles(t, migrations.FS, after)
			for name, checksum := range before {
				require.Equal(t, checksum, after[name], name)
			}
			require.Equal(t, schemaFingerprint(t, integrationDB, "public"), schemaFingerprint(t, db, "public"))
			require.NoError(t, applyMigrationsFS(ctx, db, migrations.FS))
		})
	}
}

func TestUpstreamMergeValidation_CurrentOnlineHistoryAndFreshSchemaConverge(t *testing.T) {
	ctx := context.Background()
	history := fstest.MapFS{}
	for _, name := range migrationFiles(t, migrations.FS) {
		if slices.Contains(currentOnlineFollowupMigrations, name) {
			continue
		}
		content, err := migrations.FS.ReadFile(name)
		require.NoError(t, err)
		history[name] = &fstest.MapFile{Data: content}
	}
	require.Len(t, history, 337)

	container, err := tcpostgres.Run(ctx, selectDockerImage(ctx, postgresImageTag),
		tcpostgres.WithDatabase("online_337_history"), tcpostgres.WithUsername("postgres"),
		tcpostgres.WithPassword("postgres"), tcpostgres.BasicWaitStrategies())
	require.NoError(t, err)
	t.Cleanup(func() { _ = container.Terminate(ctx) })
	dsn, err := container.ConnectionString(ctx, "sslmode=disable", "TimeZone=UTC")
	require.NoError(t, err)
	db, err := openSQLWithRetry(ctx, dsn, 30*time.Second)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	require.NoError(t, applyMigrationsFS(ctx, db, history))
	before := migrationChecksums(t, db, "public")
	require.Len(t, before, 337)
	requireMigrationChecksumsMatchFiles(t, history, before)

	require.NoError(t, applyMigrationsFS(ctx, db, migrations.FS))
	after := migrationChecksums(t, db, "public")
	require.Len(t, after, candidateMigrationCount)
	requireMigrationChecksumsMatchFiles(t, migrations.FS, after)
	require.Equal(t, schemaFingerprint(t, integrationDB, "public"), schemaFingerprint(t, db, "public"))
	require.NoError(t, applyMigrationsFS(ctx, db, migrations.FS))
	require.Zero(t, invalidIndexCount(t, db, "public"))
}

func TestUpstreamMergeValidation_FeatureBaselineHistoryAndFreshSchemaConverge(t *testing.T) {
	ctx := context.Background()
	history := fstest.MapFS{}
	followups := slices.Concat(phaseTwoMigrations, phaseOneMigrations, []string{
		charityAccountsMigration,
		charityResponsesOnlyMigration,
		"356_add_ops_error_logs_api_key_time_index_notx.sql",
		"355_api_key_downstream_portal.sql",
		"354_group_grok_moderation_refusal_price.sql",
		"353_group_daily_reset_mode.sql",
		"352_channel_monitor_v2_cache_outlier_filter.sql",
		"351_charity_pool.sql",
		"350_external_quality_gpt62_models.sql",
		"251_group_force_openai_ultrafast.sql",
		"251_group_usage_rollup_nonblocking_build.sql",
		"349_group_usage_rollup_retention_nonblocking.sql",
		"252_channel_pricing_ultrafast_multiplier.sql",
		"339_group_rate_history.sql", "340_api_key_anthropic_cache_ttl_mode.sql",
		"341_add_usage_log_input_estimation.sql", "342_user_chat.sql", "343_user_chat.sql",
		"344_chat_auxiliary.sql", "345_group_usage_rollup_retention_guard.sql",
		"346_widen_proxy_password.sql", "347_deepseek_suite.sql",
		"348_external_quality_enterprise_source.sql",
		"378_security_penalties.sql",
		"377_drop_usage_logs_request_id_trgm_indexes_notx.sql",
		"376_cmv2_hist_rollup_global_bucket_index_notx.sql",
		"375_usage_dashboard_dimension_rollups.sql",
	})
	for _, name := range migrationFiles(t, migrations.FS) {
		if slices.Contains(followups, name) {
			continue
		}
		content, err := migrations.FS.ReadFile(name)
		require.NoError(t, err)
		history[name] = &fstest.MapFile{Data: content}
	}
	require.Len(t, history, 340)

	container, err := tcpostgres.Run(ctx, selectDockerImage(ctx, postgresImageTag),
		tcpostgres.WithDatabase("online_340_history"), tcpostgres.WithUsername("postgres"),
		tcpostgres.WithPassword("postgres"), tcpostgres.BasicWaitStrategies())
	require.NoError(t, err)
	t.Cleanup(func() { _ = container.Terminate(ctx) })
	dsn, err := container.ConnectionString(ctx, "sslmode=disable", "TimeZone=UTC")
	require.NoError(t, err)
	db, err := openSQLWithRetry(ctx, dsn, 30*time.Second)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	require.NoError(t, applyMigrationsFS(ctx, db, history))
	before := migrationChecksums(t, db, "public")
	require.Len(t, before, 340)
	requireMigrationChecksumsMatchFiles(t, history, before)

	require.NoError(t, applyMigrationsFS(ctx, db, migrations.FS))
	after := migrationChecksums(t, db, "public")
	require.Len(t, after, candidateMigrationCount)
	requireMigrationChecksumsMatchFiles(t, migrations.FS, after)
	require.Equal(t, schemaFingerprint(t, integrationDB, "public"), schemaFingerprint(t, db, "public"))
	require.NoError(t, applyMigrationsFS(ctx, db, migrations.FS))
	require.Zero(t, invalidIndexCount(t, db, "public"))
}

func TestUpstreamMergeValidation_RequiredContractsAndLegacyExclusions(t *testing.T) {
	tx := testTx(t)

	for _, table := range []string{
		"composite_model_routes",
		"batch_image_jobs",
		"batch_image_items",
		"batch_image_events",
		"audit_logs",
		"prompt_audit_jobs",
		"prompt_audit_events",
		"payment_orders",
		"subscription_plans",
		"subscription_purchase_claims",
		"mcp_oauth_grants",
		"mcp_oauth_codes",
		"mcp_oauth_credentials",
	} {
		requireTable(t, tx, table)
	}

	requireColumn(t, tx, "groups", "allow_live", "boolean", 0, false)
	requireColumn(t, tx, "payment_orders", "bonus_amount", "numeric", 0, false)
	requireColumn(t, tx, "payment_orders", "subscription_expires_at", "timestamp with time zone", 0, true)
	requireColumn(t, tx, "usage_logs", "session_id", "character varying", 255, true)
	requireColumn(t, tx, "subscription_plans", "purchase_mode", "character varying", 20, false)
	requireColumn(t, tx, "subscription_plans", "fixed_expires_at", "timestamp with time zone", 0, true)
	requireColumn(t, tx, "subscription_plans", "one_purchase_per_user", "boolean", 0, false)
	requireColumn(t, tx, "subscription_plans", "sale_ends_at", "timestamp with time zone", 0, true)
	requireIndex(t, tx, "subscription_plans", "idx_subscription_plans_active_sale_window")
	requireIndex(t, tx, "subscription_purchase_claims", "subscription_purchase_claims_user_group_key")

	// Historical data remains readable, but deleted features have no Ent runtime entity.
	for _, table := range []string{
		"daily_balance_grants",
		"usage_sessions",
		"token_incentive_claims",
	} {
		requireTable(t, tx, table)
	}
	for _, forbidden := range []string{
		"DailyBalanceGrant",
		"TokenIncentiveClaim",
		"UsageSession",
	} {
		require.NotContains(t, handwrittenEntSchemaNames(t), forbidden)
	}
	for _, required := range []string{
		"CompositeModelRoute",
		"BatchImageJob",
		"BatchImageItem",
		"BatchImageEvent",
		"PaymentOrder",
		"SubscriptionPlan",
		"SubscriptionPurchaseClaim",
	} {
		require.Contains(t, handwrittenEntSchemaNames(t), required)
	}
}

func productionHistoryFS(t *testing.T, full fs.FS) fstest.MapFS {
	t.Helper()

	files := fstest.MapFS{}
	for _, name := range migrationFiles(t, full) {
		if slices.Contains(candidateOnlyMigrations, name) {
			continue
		}
		content, err := fs.ReadFile(full, name)
		require.NoError(t, err)
		files[name] = &fstest.MapFile{Data: content}
	}
	return files
}

func migrationFiles(t *testing.T, fsys fs.FS) []string {
	t.Helper()

	files, err := fs.Glob(fsys, "*.sql")
	require.NoError(t, err)
	return files
}

func migrationChecksums(t *testing.T, db *sql.DB, schema string) map[string]string {
	t.Helper()

	rows, err := db.QueryContext(context.Background(), fmt.Sprintf("SELECT filename, checksum FROM %s.schema_migrations ORDER BY filename", schema))
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()

	checksums := map[string]string{}
	for rows.Next() {
		var name, checksum string
		require.NoError(t, rows.Scan(&name, &checksum))
		checksums[name] = checksum
	}
	require.NoError(t, rows.Err())
	return checksums
}

func requireMigrationChecksumsMatchFiles(t *testing.T, fsys fs.FS, checksums map[string]string) {
	t.Helper()

	for _, name := range migrationFiles(t, fsys) {
		content, err := fs.ReadFile(fsys, name)
		require.NoError(t, err)
		sum := sha256.Sum256([]byte(strings.TrimSpace(string(content))))
		require.Equal(t, hex.EncodeToString(sum[:]), checksums[name], "checksum mismatch for %s", name)
	}
}

func schemaFingerprint(t *testing.T, db *sql.DB, schema string) []string {
	t.Helper()

	rows, err := db.QueryContext(context.Background(), `
SELECT fingerprint
FROM (
    SELECT 'table:' || tablename AS fingerprint
    FROM pg_tables
    WHERE schemaname = $1
      AND tablename NOT IN ('schema_migrations', 'atlas_schema_revisions')
    UNION ALL
    SELECT 'column:' || table_name || ':' || column_name || ':' || data_type || ':' ||
           COALESCE(character_maximum_length::text, '') || ':' || is_nullable || ':' ||
           COALESCE(column_default, '')
    FROM information_schema.columns
    WHERE table_schema = $1
      AND table_name NOT IN ('schema_migrations', 'atlas_schema_revisions')
    UNION ALL
    SELECT 'index:' || indexname || ':' || indexdef
    FROM pg_indexes
    WHERE schemaname = $1
      AND tablename NOT IN ('schema_migrations', 'atlas_schema_revisions')
    UNION ALL
    SELECT 'constraint:' || tbl.relname || ':' || con.conname || ':' || pg_get_constraintdef(con.oid)
    FROM pg_constraint con
    JOIN pg_class tbl ON tbl.oid = con.conrelid
    JOIN pg_namespace ns ON ns.oid = tbl.relnamespace
    WHERE ns.nspname = $1
      AND tbl.relname NOT IN ('schema_migrations', 'atlas_schema_revisions')
) fingerprints
ORDER BY fingerprint
`, schema)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()

	var fingerprint []string
	for rows.Next() {
		var item string
		require.NoError(t, rows.Scan(&item))
		fingerprint = append(fingerprint, item)
	}
	require.NoError(t, rows.Err())
	return fingerprint
}

func invalidIndexCount(t *testing.T, db *sql.DB, schema string) int {
	t.Helper()

	var count int
	err := db.QueryRowContext(context.Background(), `
SELECT COUNT(*)
FROM pg_index i
JOIN pg_class idx ON idx.oid = i.indexrelid
JOIN pg_namespace ns ON ns.oid = idx.relnamespace
WHERE ns.nspname = $1
  AND NOT i.indisvalid
`, schema).Scan(&count)
	require.NoError(t, err)
	return count
}

func requireTable(t *testing.T, tx *sql.Tx, table string) {
	t.Helper()

	var exists bool
	err := tx.QueryRowContext(context.Background(), `
SELECT EXISTS (
    SELECT 1
    FROM information_schema.tables
    WHERE table_schema = 'public' AND table_name = $1
)
`, table).Scan(&exists)
	require.NoError(t, err)
	require.True(t, exists, "expected table %s", table)
}

func handwrittenEntSchemaNames(t *testing.T) []string {
	t.Helper()

	entries, err := fs.ReadDir(os.DirFS("../../ent/schema"), ".")
	require.NoError(t, err)

	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		content, err := fs.ReadFile(os.DirFS("../../ent/schema"), name)
		require.NoError(t, err)
		for _, line := range strings.Split(string(content), "\n") {
			if strings.HasPrefix(line, "type ") && strings.HasSuffix(line, " struct {") {
				names = append(names, strings.TrimSuffix(strings.TrimPrefix(line, "type "), " struct {"))
			}
		}
	}
	return names
}
