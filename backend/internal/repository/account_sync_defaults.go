package repository

import (
	"context"
	"encoding/json"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"maps"
	"time"
)

func (r *accountRepository) ListDueAccountSyncIDs(ctx context.Context, now time.Time, models service.ModelWhitelistAutoSyncSettings, billing service.UpstreamBillingProbeSettings) ([]int64, error) {
	rows, err := r.sql.QueryContext(ctx, `
 WITH candidates AS (
  SELECT id,
   CASE WHEN $2 AND platform <> 'ollama_cloud' AND COALESCE(extra #> '{model_whitelist_auto_sync,enabled}',to_jsonb($3::boolean)) = 'true'::jsonb THEN
     CASE WHEN extra #>> '{model_whitelist_auto_sync,interval_hours}' ~ '^[0-9]{1,3}$' THEN (extra #>> '{model_whitelist_auto_sync,interval_hours}')::int ELSE $4::int END END AS hours,
   CASE WHEN $5 AND extra @> '{"upstream_billing_probe_enabled":true}' THEN
    CASE WHEN extra->>'upstream_billing_probe_balance_interval_minutes' ~ '^[0-9]{1,4}$' THEN (extra->>'upstream_billing_probe_balance_interval_minutes')::int ELSE $6::int END END AS minutes,
   CASE WHEN extra #>> '{model_whitelist_auto_sync_state,attempt_unix}' ~ '^[0-9]{1,12}$' THEN (extra #>> '{model_whitelist_auto_sync_state,attempt_unix}')::bigint ELSE 0 END AS last_model,
   CASE WHEN extra #>> '{upstream_balance_snapshot,attempt_unix}' ~ '^[0-9]{1,12}$' THEN (extra #>> '{upstream_balance_snapshot,attempt_unix}')::bigint ELSE 0 END AS last_balance
  FROM accounts WHERE deleted_at IS NULL AND type='apikey' AND status='active' AND parent_account_id IS NULL AND (extra->'synthetic_ui_test') IS DISTINCT FROM 'true'::jsonb
   AND (($2 AND ($3 OR extra @> '{"model_whitelist_auto_sync":{"enabled":true}}')) OR ($5 AND ($6::int>0 OR extra ? 'upstream_billing_probe_balance_interval_minutes')))
 ), due AS (
 SELECT id, LEAST(CASE WHEN hours BETWEEN 1 AND 720 THEN last_model+hours*3600 END, CASE WHEN minutes BETWEEN 5 AND 1440 THEN last_balance+minutes*60 END) AS next_at FROM candidates
 ) SELECT id FROM due WHERE next_at <= $1 ORDER BY next_at,id LIMIT 20`, now.Unix(), models.Enabled, models.DefaultEnabled, models.DefaultIntervalHours, billing.Enabled, billing.BalanceIntervalMinutes)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// Compare the network identity and relevant opt-ins in the same transaction
// that merges state. UpdateCredentials also maintains encrypted storage/outbox.
func (r *accountRepository) StoreAccountSync(ctx context.Context, a *service.Account, updates, mapping map[string]any) error {
	expected, err := credentialsCASParam(a.Credentials)
	if err != nil {
		return err
	}
	before := map[string]any{}
	for _, key := range []string{service.ModelWhitelistAutoSyncExtraKey, service.ModelWhitelistAutoSyncStateExtraKey, service.UpstreamBillingProbeEnabledExtraKey, service.UpstreamBillingProbeBalanceIntervalMinutesExtraKey, service.AccountBalanceSnapshotKey} {
		before[key] = a.Extra[key]
	}
	previous, err := json.Marshal(before)
	if err != nil {
		return err
	}
	data, err := json.Marshal(updates)
	if err != nil {
		return err
	}
	tx, err := r.client.Tx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	client := tx.Client()
	txCtx := dbent.NewTxContext(ctx, tx)
	ok, err := lockAndMatchProbeProxyIdentity(txCtx, client, a)
	if err != nil {
		return err
	}
	if !ok {
		return service.ErrUpstreamBillingProbeIdentityChanged
	}
	result, err := client.ExecContext(txCtx, `UPDATE accounts SET extra=COALESCE(extra,'{}'::jsonb)||$1::jsonb,updated_at=NOW()
 WHERE id=$2 AND platform=$3 AND credentials=`+credentialsCASMatchSQL("credentials", "$4")+` AND proxy_id IS NOT DISTINCT FROM $5
 AND type='apikey' AND deleted_at IS NULL AND status='active' AND parent_account_id IS NULL
 AND NOT EXISTS (SELECT 1 FROM jsonb_each($6::jsonb) old WHERE COALESCE(accounts.extra->old.key,'null'::jsonb) IS DISTINCT FROM old.value)`, string(data), a.ID, a.Platform, expected, a.ProxyID, string(previous))
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return service.ErrUpstreamBillingProbeIdentityChanged
	}
	if mapping != nil {
		credentials := maps.Clone(a.Credentials)
		credentials["model_mapping"] = mapping
		if err := r.UpdateCredentials(txCtx, a.ID, credentials); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if mapping != nil {
		r.syncSchedulerAccountSnapshot(ctx, a.ID)
	}
	return nil
}
func (r *accountRepository) ResetAccountSyncOverrides(ctx context.Context, models bool) (int64, error) {
	query := `UPDATE accounts SET extra=extra-'upstream_billing_probe_interval_minutes'-'upstream_billing_probe_balance_interval_minutes',updated_at=NOW() WHERE type='apikey' AND deleted_at IS NULL AND parent_account_id IS NULL AND (extra ? 'upstream_billing_probe_interval_minutes' OR extra ? 'upstream_billing_probe_balance_interval_minutes')`
	if models {
		query = `UPDATE accounts SET extra=extra-'model_whitelist_auto_sync',updated_at=NOW() WHERE type='apikey' AND deleted_at IS NULL AND parent_account_id IS NULL AND extra ? 'model_whitelist_auto_sync'`
	}
	result, err := r.client.ExecContext(ctx, query)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}
func accountSyncResetSQL(expr string, updates map[string]any) string {
	for _, key := range []string{service.ModelWhitelistAutoSyncExtraKey, service.UpstreamBillingProbeIntervalMinutesExtraKey, service.UpstreamBillingProbeBalanceIntervalMinutesExtraKey} {
		if v, ok := updates[key]; ok && v == nil {
			expr = "(" + expr + ") - '" + key + "'"
		}
	}
	return expr
}
