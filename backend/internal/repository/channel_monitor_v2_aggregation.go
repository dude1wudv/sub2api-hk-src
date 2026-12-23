package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

// Platform is derived from group/account (usage_logs has no provider column on upstream schema).
const channelMonitorV2PlatformSQL = `lower(` + usageLogEffectivePlatformExpr + `)`
const channelMonitorV2ModelSQL = `COALESCE(NULLIF(TRIM(ul.requested_model), ''), NULLIF(TRIM(ul.model), ''), 'unknown')`

// Tiered retention balances UI windows against storage:
//
//	1m facts  → short (late writes + rebuild rollups)
//	5m/1h/12h/1d rollups → longer, aligned to 90m / 24h / 7d / 30d(+audit)
//
// Backfill may still write short-lived 1m rows for old windows so rollups can be
// built; prune at end of each recompute drops them past their TTL while rollups remain.
const (
	channelMonitorV2RetentionUser1m      = 3 * 24 * time.Hour
	channelMonitorV2RetentionMetrics1m   = 7 * 24 * time.Hour
	channelMonitorV2RetentionError1m     = 7 * 24 * time.Hour
	channelMonitorV2RetentionHistogram1m = 7 * 24 * time.Hour
	channelMonitorV2RetentionRollup5m    = 7 * 24 * time.Hour  // bucket_seconds=300
	channelMonitorV2RetentionRollup1h    = 30 * 24 * time.Hour // 3600
	channelMonitorV2RetentionRollup12h   = 45 * 24 * time.Hour // 43200
	channelMonitorV2RetentionRollup1d    = 90 * 24 * time.Hour // 86400
	channelMonitorV2RetentionMax         = channelMonitorV2RetentionRollup1d
)

// channelMonitorV2MaxRetention is the longest stored window (1d rollup). Used to
// clamp recompute/backfill so we never scan older than product history needs.
func channelMonitorV2MaxRetention() time.Duration {
	return channelMonitorV2RetentionMax
}

func channelMonitorV2RetentionCutoff(now time.Time, retention time.Duration) time.Time {
	return now.UTC().Truncate(time.Minute).Add(-retention)
}

type channelMonitorV2RetentionRule struct {
	table         string
	retention     time.Duration
	bucketSeconds int // 0 = fact table (no bucket_seconds column)
}

// channelMonitorV2RetentionRules is ordered coarse→fine for predictable prune plans.
var channelMonitorV2RetentionRules = []channelMonitorV2RetentionRule{
	{table: "channel_monitor_v2_user_metrics_1m", retention: channelMonitorV2RetentionUser1m},
	{table: "channel_monitor_v2_metrics_1m", retention: channelMonitorV2RetentionMetrics1m},
	{table: "channel_monitor_v2_error_metrics_1m", retention: channelMonitorV2RetentionError1m},
	{table: "channel_monitor_v2_latency_histograms_1m", retention: channelMonitorV2RetentionHistogram1m},
	{table: "channel_monitor_v2_metrics_rollup", retention: channelMonitorV2RetentionRollup5m, bucketSeconds: 300},
	{table: "channel_monitor_v2_user_metrics_rollup", retention: channelMonitorV2RetentionRollup5m, bucketSeconds: 300},
	{table: "channel_monitor_v2_error_metrics_rollup", retention: channelMonitorV2RetentionRollup5m, bucketSeconds: 300},
	{table: "channel_monitor_v2_latency_histograms_rollup", retention: channelMonitorV2RetentionRollup5m, bucketSeconds: 300},
	{table: "channel_monitor_v2_metrics_rollup", retention: channelMonitorV2RetentionRollup1h, bucketSeconds: 3600},
	{table: "channel_monitor_v2_user_metrics_rollup", retention: channelMonitorV2RetentionRollup1h, bucketSeconds: 3600},
	{table: "channel_monitor_v2_error_metrics_rollup", retention: channelMonitorV2RetentionRollup1h, bucketSeconds: 3600},
	{table: "channel_monitor_v2_latency_histograms_rollup", retention: channelMonitorV2RetentionRollup1h, bucketSeconds: 3600},
	{table: "channel_monitor_v2_metrics_rollup", retention: channelMonitorV2RetentionRollup12h, bucketSeconds: 43200},
	{table: "channel_monitor_v2_user_metrics_rollup", retention: channelMonitorV2RetentionRollup12h, bucketSeconds: 43200},
	{table: "channel_monitor_v2_error_metrics_rollup", retention: channelMonitorV2RetentionRollup12h, bucketSeconds: 43200},
	{table: "channel_monitor_v2_latency_histograms_rollup", retention: channelMonitorV2RetentionRollup12h, bucketSeconds: 43200},
	{table: "channel_monitor_v2_metrics_rollup", retention: channelMonitorV2RetentionRollup1d, bucketSeconds: 86400},
	{table: "channel_monitor_v2_user_metrics_rollup", retention: channelMonitorV2RetentionRollup1d, bucketSeconds: 86400},
	{table: "channel_monitor_v2_error_metrics_rollup", retention: channelMonitorV2RetentionRollup1d, bucketSeconds: 86400},
	{table: "channel_monitor_v2_latency_histograms_rollup", retention: channelMonitorV2RetentionRollup1d, bucketSeconds: 86400},
}

func (r *channelMonitorV2Repository) pruneChannelMonitorV2Retention(ctx context.Context, tx *sql.Tx, now time.Time) error {
	// During historical bootstrap, retain all 1m facts until the cursor reaches
	// the oldest rollup boundary. Otherwise adjacent chunks would rebuild the
	// same daily bucket from source rows already pruned by the prior chunk.
	var backfillCursor time.Time
	if err := tx.QueryRowContext(ctx, `SELECT backfill_cursor FROM channel_monitor_v2_watermarks WHERE id = 1`).Scan(&backfillCursor); err == nil && backfillCursor.After(channelMonitorV2RetentionCutoff(now, channelMonitorV2RetentionMax)) {
		return nil
	}
	for _, rule := range channelMonitorV2RetentionRules {
		cutoff := channelMonitorV2RetentionCutoff(now, rule.retention)
		var err error
		if rule.bucketSeconds == 0 {
			_, err = tx.ExecContext(ctx, fmt.Sprintf(`DELETE FROM %s WHERE bucket_start < $1`, rule.table), cutoff)
		} else {
			_, err = tx.ExecContext(ctx,
				fmt.Sprintf(`DELETE FROM %s WHERE bucket_seconds = $1 AND bucket_start < $2`, rule.table),
				rule.bucketSeconds, cutoff,
			)
		}
		if err != nil {
			return fmt.Errorf("prune %s (bucket_seconds=%d): %w", rule.table, rule.bucketSeconds, err)
		}
	}
	return nil
}

type channelMonitorV2PruneLimits struct {
	batchSize        int
	maxBatches       int
	maxDuration      time.Duration
	statementTimeout time.Duration
	pause            time.Duration
}

var channelMonitorV2DefaultPruneLimits = channelMonitorV2PruneLimits{
	batchSize:        20000,
	maxBatches:       100,
	maxDuration:      60 * time.Second,
	statementTimeout: 20 * time.Second,
	pause:            150 * time.Millisecond,
}

// PruneRetention drops rows past their per-tier TTL in bounded ctid batches.
func (r *channelMonitorV2Repository) PruneRetention(ctx context.Context, now time.Time) (service.ChannelMonitorV2PruneResult, error) {
	return r.pruneRetentionBatched(ctx, now, channelMonitorV2DefaultPruneLimits)
}

func (r *channelMonitorV2Repository) pruneRetentionBatched(ctx context.Context, now time.Time, limits channelMonitorV2PruneLimits) (service.ChannelMonitorV2PruneResult, error) {
	var res service.ChannelMonitorV2PruneResult
	finished, err := r.channelMonitorV2HistoryWalkFinished(ctx, now, limits.statementTimeout)
	if err != nil || !finished {
		return res, err
	}

	runCtx, cancel := context.WithTimeout(ctx, limits.maxDuration)
	defer cancel()
	var errs []error
	active := append([]channelMonitorV2RetentionRule(nil), channelMonitorV2RetentionRules...)
	for len(active) > 0 {
		next := active[:0]
		for _, rule := range active {
			if res.Batches >= limits.maxBatches || runCtx.Err() != nil {
				res.Backlog = true
				return res, errors.Join(errs...)
			}
			deleted, execErr := r.deleteExpiredBatch(runCtx, rule, now, limits)
			if execErr != nil {
				if runCtx.Err() != nil {
					res.Backlog = true
					return res, errors.Join(errs...)
				}
				errs = append(errs, execErr)
				continue
			}
			res.Batches++
			res.Deleted += deleted
			if deleted >= int64(limits.batchSize) {
				next = append(next, rule)
				sleepContext(runCtx, limits.pause)
			}
		}
		active = next
	}
	return res, errors.Join(errs...)
}

func (r *channelMonitorV2Repository) channelMonitorV2HistoryWalkFinished(ctx context.Context, now time.Time, timeout time.Duration) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var cursor sql.NullTime
	err := r.db.QueryRowContext(ctx, `SELECT backfill_cursor FROM channel_monitor_v2_watermarks WHERE id = 1`).Scan(&cursor)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read channel monitor v2 backfill cursor: %w", err)
	}
	return cursor.Valid && !cursor.Time.After(channelMonitorV2RetentionCutoff(now, channelMonitorV2MaxRetention())), nil
}

func channelMonitorV2PruneBatchSQL(rule channelMonitorV2RetentionRule) string {
	if rule.bucketSeconds == 0 {
		return fmt.Sprintf(`DELETE FROM %[1]s WHERE ctid = ANY(ARRAY(SELECT ctid FROM %[1]s WHERE bucket_start < $1 ORDER BY bucket_start LIMIT $2))`, rule.table)
	}
	return fmt.Sprintf(`DELETE FROM %[1]s WHERE ctid = ANY(ARRAY(SELECT ctid FROM %[1]s WHERE bucket_seconds = $1 AND bucket_start < $2 ORDER BY bucket_start LIMIT $3))`, rule.table)
}

func channelMonitorV2PruneBatchArgs(rule channelMonitorV2RetentionRule, now time.Time, batchSize int) []any {
	cutoff := channelMonitorV2RetentionCutoff(now, rule.retention)
	if rule.bucketSeconds == 0 {
		return []any{cutoff, batchSize}
	}
	return []any{rule.bucketSeconds, cutoff, batchSize}
}

func (r *channelMonitorV2Repository) deleteExpiredBatch(ctx context.Context, rule channelMonitorV2RetentionRule, now time.Time, limits channelMonitorV2PruneLimits) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, limits.statementTimeout)
	defer cancel()
	result, err := r.db.ExecContext(ctx, channelMonitorV2PruneBatchSQL(rule), channelMonitorV2PruneBatchArgs(rule, now, limits.batchSize)...)
	if err != nil {
		return 0, fmt.Errorf("prune %s (bucket_seconds=%d): %w", rule.table, rule.bucketSeconds, err)
	}
	return result.RowsAffected()
}

func sleepContext(ctx context.Context, d time.Duration) {
	if d <= 0 {
		return
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}

const (
	channelMonitorV2ErrorLookbackBackfill = 90 * time.Minute
	channelMonitorV2ErrorLookbackLive     = 5 * time.Minute
)

type channelMonitorV2RecomputeOpts struct {
	errorLookback          time.Duration
	prune                  bool
	rebuildBoundaryAligned bool
}

func (r *channelMonitorV2Repository) RecomputeRange(ctx context.Context, start, end time.Time) error {
	return r.recomputeRange(ctx, start, end, channelMonitorV2RecomputeOpts{
		errorLookback:          channelMonitorV2ErrorLookbackBackfill,
		prune:                  true,
		rebuildBoundaryAligned: true,
	})
}

func (r *channelMonitorV2Repository) RecomputeLiveRange(ctx context.Context, start, end time.Time) error {
	return r.recomputeRange(ctx, start, end, channelMonitorV2RecomputeOpts{
		errorLookback:          channelMonitorV2ErrorLookbackLive,
		prune:                  false,
		rebuildBoundaryAligned: false,
	})
}

func (r *channelMonitorV2Repository) recomputeRange(ctx context.Context, start, end time.Time, opts channelMonitorV2RecomputeOpts) (err error) {
	start = start.UTC().Truncate(time.Minute)
	end = end.UTC().Truncate(time.Minute)
	now := time.Now().UTC().Truncate(time.Minute)
	// Clamp to longest rollup TTL so backfill does not scan beyond product history.
	maxCutoff := channelMonitorV2RetentionCutoff(now, channelMonitorV2MaxRetention())
	if start.Before(maxCutoff) {
		start = maxCutoff
	}
	if !start.Before(end) {
		return nil
	}
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	// Backfills scan 90 minutes of ops_error_logs and incremental syncs
	// hash-join window keys; force hash joins for this transaction and raise
	// local statement_timeout so production bursts don't freeze the watermark.
	if _, err = tx.ExecContext(ctx, `SET LOCAL statement_timeout = '180s'`); err != nil {
		return err
	}
	for _, setting := range []string{"enable_nestloop", "enable_mergejoin"} {
		if _, err = tx.ExecContext(ctx, `SET LOCAL `+setting+` = off`); err != nil {
			return err
		}
	}

	// Idempotent incremental window sync: only insert new keys, update changed
	// rows (IS DISTINCT FROM), and delete vanished keys without rewriting
	// unchanged tuples.
	if _, err = tx.ExecContext(ctx, channelMonitorV2FactSyncSQL, start, end, int64(opts.errorLookback/time.Second)); err != nil {
		return fmt.Errorf("sync channel monitor v2 usage and error facts: %w", err)
	}
	if _, err = tx.ExecContext(ctx, channelMonitorV2HistogramSyncSQL, start, end); err != nil {
		return fmt.Errorf("sync channel monitor v2 histograms: %w", err)
	}
	if err = r.recomputeFixedRollups(ctx, tx, start, end, now, opts.rebuildBoundaryAligned); err != nil {
		return err
	}
	// Drop rows past per-tier TTL (1m short, coarse rollups long). Safe after rollup
	// so a backfill chunk can build 1d rollups from temporary 1m rows then discard 1m.
	if opts.prune {
		if err = r.pruneChannelMonitorV2Retention(ctx, tx, now); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, channelMonitorV2WatermarkSQL, start, end); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	return nil
}

const channelMonitorV2UsageMetricsSQL = `
SELECT date_trunc('minute', ul.created_at) AS bucket_start, %s AS platform, COALESCE(ul.group_id, 0) AS group_id, %s AS model,
       COUNT(DISTINCT COALESCE(NULLIF(ul.request_id, ''), 'usage:' || ul.id::text))
         FILTER (WHERE COALESCE(ul.request_type, 0) NOT IN (4, 6) AND ` + usageLogSuccessFilterUL + `) AS success_requests,
       COALESCE(SUM(ul.input_tokens) FILTER (WHERE ` + usageLogSuccessFilterUL + `), 0) AS input_tokens,
       COALESCE(SUM(ul.output_tokens) FILTER (WHERE ` + usageLogSuccessFilterUL + `), 0) AS output_tokens,
       COALESCE(SUM(ul.cache_creation_tokens) FILTER (WHERE ` + usageLogSuccessFilterUL + `), 0) AS cache_creation_tokens,
       COALESCE(SUM(ul.cache_read_tokens) FILTER (WHERE ` + usageLogSuccessFilterUL + `), 0) AS cache_read_tokens,
       COALESCE(SUM(` + usageFirstTokenSQL + `) FILTER (WHERE ` + usageLogSuccessFilterUL + `), 0) AS ttft_sum_ms,
       COUNT(` + usageFirstTokenSQL + `) FILTER (WHERE ` + usageLogSuccessFilterUL + `) AS ttft_count,
       COALESCE(SUM(ul.duration_ms) FILTER (WHERE ul.duration_ms IS NOT NULL AND ` + usageLogSuccessFilterUL + `), 0) AS duration_sum_ms,
       COUNT(ul.duration_ms) FILTER (WHERE ` + usageLogSuccessFilterUL + `) AS duration_count
FROM usage_logs ul
LEFT JOIN groups g ON g.id = ul.group_id
LEFT JOIN accounts a ON a.id = ul.account_id
WHERE ul.created_at >= $1 AND ul.created_at < $2
GROUP BY 1, 2, 3, 4`

const channelMonitorV2UserMetricsSQL = `
SELECT date_trunc('minute', ul.created_at) AS bucket_start, %s AS platform, COALESCE(ul.group_id, 0) AS group_id, %s AS model, ul.user_id AS user_id,
       COUNT(DISTINCT COALESCE(NULLIF(ul.request_id, ''), 'usage:' || ul.id::text))
         FILTER (WHERE COALESCE(ul.request_type, 0) NOT IN (4, 6) AND ` + usageLogSuccessFilterUL + `) AS success_requests,
       COALESCE(SUM(ul.input_tokens) FILTER (WHERE ` + usageLogSuccessFilterUL + `), 0) AS input_tokens,
       COALESCE(SUM(ul.output_tokens) FILTER (WHERE ` + usageLogSuccessFilterUL + `), 0) AS output_tokens,
       COALESCE(SUM(ul.cache_creation_tokens) FILTER (WHERE ` + usageLogSuccessFilterUL + `), 0) AS cache_creation_tokens,
       COALESCE(SUM(ul.cache_read_tokens) FILTER (WHERE ` + usageLogSuccessFilterUL + `), 0) AS cache_read_tokens,
       COALESCE(SUM(` + usageFirstTokenSQL + `) FILTER (WHERE ` + usageLogSuccessFilterUL + `), 0) AS ttft_sum_ms,
       COUNT(` + usageFirstTokenSQL + `) FILTER (WHERE ` + usageLogSuccessFilterUL + `) AS ttft_count,
       COALESCE(SUM(ul.duration_ms) FILTER (WHERE ul.duration_ms IS NOT NULL AND ` + usageLogSuccessFilterUL + `), 0) AS duration_sum_ms,
       COUNT(ul.duration_ms) FILTER (WHERE ` + usageLogSuccessFilterUL + `) AS duration_count
FROM usage_logs ul
LEFT JOIN groups g ON g.id = ul.group_id
LEFT JOIN accounts a ON a.id = ul.account_id
WHERE ul.created_at >= $1 AND ul.created_at < $2 AND ul.user_id IS NOT NULL
GROUP BY 1, 2, 3, 4, 5`

const channelMonitorV2HistogramSQL = `
SELECT date_trunc('minute', ul.created_at) AS bucket_start, %s AS platform, COALESCE(ul.group_id, 0) AS group_id, %s AS model,
       audience.user_id AS user_id, latency.metric AS metric, %s AS upper_bound_ms, COUNT(*) AS sample_count
FROM usage_logs ul
LEFT JOIN groups g ON g.id = ul.group_id
LEFT JOIN accounts a ON a.id = ul.account_id
CROSS JOIN LATERAL (VALUES (0::bigint), (ul.user_id)) audience(user_id)
CROSS JOIN LATERAL (VALUES ('ttft'::text, ` + usageFirstTokenSQL + `), ('duration'::text, ul.duration_ms)) latency(metric, value_ms)
WHERE ul.created_at >= $1 AND ul.created_at < $2
  AND audience.user_id IS NOT NULL AND latency.value_ms IS NOT NULL AND latency.value_ms >= 0
  AND ` + usageLogSuccessFilterUL + `
GROUP BY 1, 2, 3, 4, 5, 6, 7`

func channelMonitorV2HistogramBoundSQL(column string) string {
	return `CASE
WHEN ` + column + ` <= 50 THEN 50 WHEN ` + column + ` <= 100 THEN 100
WHEN ` + column + ` <= 250 THEN 250 WHEN ` + column + ` <= 500 THEN 500
WHEN ` + column + ` <= 1000 THEN 1000 WHEN ` + column + ` <= 2000 THEN 2000
WHEN ` + column + ` <= 3000 THEN 3000 WHEN ` + column + ` <= 5000 THEN 5000
WHEN ` + column + ` <= 8000 THEN 8000 WHEN ` + column + ` <= 10000 THEN 10000
WHEN ` + column + ` <= 15000 THEN 15000 WHEN ` + column + ` <= 30000 THEN 30000
WHEN ` + column + ` <= 60000 THEN 60000 WHEN ` + column + ` <= 120000 THEN 120000
WHEN ` + column + ` <= 300000 THEN 300000 WHEN ` + column + ` <= 600000 THEN 600000
ELSE 2147483647 END`
}

// $3 bounds error deduplication in seconds before the start of the chunk.
// Live refreshes use a shorter window than historical backfills.
const channelMonitorV2ErrorClassifiedCTEs = `
dedup AS (
  WITH candidate_ids AS MATERIALIZED (
    SELECT DISTINCT request_id
    FROM ops_error_logs
    WHERE created_at >= $1 AND created_at < $2 AND NULLIF(request_id, '') IS NOT NULL
  )
  SELECT DISTINCT ON (COALESCE(NULLIF(current_error.request_id, ''), 'error:' || current_error.id::text))
    date_trunc('minute', current_error.created_at) AS bucket_start,
    -- Composite groups are a routing layer: resolve the concrete account
    -- platform (mirrors usageLogEffectivePlatformExpr on the usage side) so
    -- error facts share the usage facts' platform key. Without this, composite
    -- group errors aggregate under platform 'composite', which is never an
    -- enabled config platform, and are filtered out of every monitor v2 query.
    lower(CASE
      WHEN g.platform = 'composite' THEN COALESCE(NULLIF(TRIM(a.platform), ''), NULLIF(NULLIF(lower(TRIM(current_error.platform)), ''), 'composite'), 'unknown')
      ELSE COALESCE(NULLIF(TRIM(current_error.platform), ''), 'unknown')
    END) AS platform,
    COALESCE(current_error.group_id, 0) AS group_id,
    COALESCE(NULLIF(TRIM(current_error.requested_model), ''), NULLIF(TRIM(current_error.model), ''), 'unknown') AS model,
    current_error.user_id, current_error.error_type, current_error.error_owner, COALESCE(current_error.status_code, 0) AS status_code,
    COALESCE(current_error.upstream_status_code, 0) AS upstream_status_code,
    lower(CONCAT_WS(' ', current_error.error_type, current_error.error_source, current_error.error_message, current_error.upstream_error_message, current_error.upstream_error_detail, current_error.error_body)) AS text,
    (CASE WHEN jsonb_typeof(current_error.upstream_errors) = 'array' THEN jsonb_array_length(current_error.upstream_errors) > 0 ELSE FALSE END
      OR current_error.error_owner = 'provider' OR current_error.upstream_status_code IS NOT NULL) AS upstream_affected,
    CASE WHEN jsonb_typeof(current_error.upstream_errors) = 'array' THEN jsonb_array_length(current_error.upstream_errors) ELSE 0 END AS upstream_attempts
  FROM ops_error_logs current_error
  LEFT JOIN groups g ON g.id = current_error.group_id
  LEFT JOIN accounts a ON a.id = current_error.account_id
  WHERE (
      (NULLIF(current_error.request_id, '') IS NULL AND current_error.created_at >= $1 AND current_error.created_at < $2)
      OR (
        current_error.request_id IN (SELECT request_id FROM candidate_ids)
        AND current_error.created_at >= $1 - ($3::bigint * INTERVAL '1 second')
        AND current_error.created_at < $2
      )
    )
    AND NOT current_error.is_count_tokens
    AND (COALESCE(current_error.status_code, 0) >= 400 OR current_error.error_type = 'cyber_policy')
  ORDER BY COALESCE(NULLIF(current_error.request_id, ''), 'error:' || current_error.id::text), current_error.created_at DESC, current_error.id DESC
), classified AS MATERIALIZED (
  SELECT *, CASE
    -- Keep in lockstep with service.ClassifyChannelMonitorV2Error needles.
    WHEN error_type = 'cyber_policy' OR text LIKE ANY(ARRAY['%content policy%','%content_policy%','%safety policy%','%moderation%','%blocked keyword%']) THEN 'content_policy'
    WHEN status_code = 401 OR upstream_status_code = 401 OR text LIKE ANY(ARRAY['%unauthorized%','%invalid api key%','%invalid_api_key%','%authentication%','%api_key_disabled%']) THEN 'authentication'
    WHEN text LIKE ANY(ARRAY['%context window%','%context length%','%maximum prompt length%','%too many tokens%','%max_tokens%']) THEN 'context_limit'
    WHEN text LIKE ANY(ARRAY['%failed to deserialize%','%missing required parameter%','%invalid request%','%invalid_request%','%tool_choice%']) THEN 'invalid_request'
    WHEN text LIKE ANY(ARRAY['%does not support the requested model%','%not supported by any configured account%','%model not supported%','%unsupported model%']) THEN 'model_unsupported'
    WHEN text LIKE ANY(ARRAY['%group not allowed%','%group_not_allowed%','%group access%']) THEN 'group_access'
    WHEN text LIKE ANY(ARRAY['%run out of credits%','%insufficient balance%','%insufficient account balance%','%insufficient quota%','%subscription%','%quota exceeded%','%billing hard limit%']) THEN 'quota_or_balance'
    WHEN text LIKE ANY(ARRAY['%no available accounts%','%no healthy account%','%no healthy upstream account%','%failover budget exhausted%','%account pool%']) THEN 'account_pool_unavailable'
    WHEN status_code = 429 OR upstream_status_code = 429 OR text LIKE ANY(ARRAY['%rate limit%','%rate_limit%','%high demand%','%overloaded%','%concurrency limit%','%capacity%']) THEN 'rate_or_capacity'
    WHEN status_code IN (408,504) OR text LIKE ANY(ARRAY['%timeout%','%deadline exceeded%','%error code: 524%','%gateway time-out%','%gateway timeout%']) THEN 'timeout'
    WHEN text LIKE ANY(ARRAY['%transport%','%stream_read_error%','%connection reset%','%connection refused%','%tls%','%http2%','%missing terminal event%','%unexpected eof%']) THEN 'transport_or_stream'
    WHEN status_code = 403 OR upstream_status_code = 403 THEN 'upstream_forbidden'
    WHEN status_code = 404 OR upstream_status_code = 404 THEN 'not_found'
    WHEN status_code = 499 OR text LIKE ANY(ARRAY['%client cancelled%','%client canceled%','%context canceled%']) THEN 'client_cancelled'
    WHEN upstream_status_code >= 500 OR (error_owner = 'provider' AND status_code >= 500) THEN 'upstream_5xx'
    WHEN status_code >= 500 OR error_type = 'internal' OR error_owner = 'system' THEN 'internal'
    ELSE 'other' END AS category
  FROM dedup
  WHERE bucket_start >= $1 AND bucket_start < $2
)`

// Floor matches channelMonitorV2RetentionMax (90d). Keep the INTERVAL literal in
// sync when changing channelMonitorV2RetentionRollup1d.
const channelMonitorV2WatermarkSQL = `
INSERT INTO channel_monitor_v2_watermarks (id, usage_coverage_start, error_coverage_start, data_through, last_successful_at, backfill_cursor, updated_at)
VALUES (
  1,
  $1,
  $1,
  $2, NOW(), $1, NOW()
)
ON CONFLICT (id) DO UPDATE SET
  usage_coverage_start = GREATEST(
    date_trunc('minute', NOW()) - INTERVAL '90 days',
    LEAST(COALESCE(channel_monitor_v2_watermarks.usage_coverage_start, EXCLUDED.usage_coverage_start), EXCLUDED.usage_coverage_start)
  ),
  error_coverage_start = GREATEST(
    date_trunc('minute', NOW()) - INTERVAL '90 days',
    LEAST(COALESCE(channel_monitor_v2_watermarks.error_coverage_start, EXCLUDED.error_coverage_start), EXCLUDED.error_coverage_start)
  ),
  data_through = GREATEST(COALESCE(channel_monitor_v2_watermarks.data_through, EXCLUDED.data_through), EXCLUDED.data_through),
  last_successful_at = NOW(),
  backfill_cursor = LEAST(COALESCE(channel_monitor_v2_watermarks.backfill_cursor, EXCLUDED.backfill_cursor), EXCLUDED.backfill_cursor),
  updated_at = NOW()`

var channelMonitorV2FixedRollupSeconds = []int{300, 3600, 43200, 86400}

func (r *channelMonitorV2Repository) recomputeFixedRollups(ctx context.Context, tx *sql.Tx, start, end, now time.Time, rebuildBoundaryAligned bool) error {
	for _, seconds := range channelMonitorV2FixedRollupSeconds {
		// Coarse buckets are immutable between boundaries during the normal
		// trailing refresh. Historical backfills and boundary-crossing windows
		// still rebuild them; this avoids repeatedly regrouping the full current
		// day/user table every few minutes.
		if seconds >= 43200 && shouldSkipFixedRollup(start, end, now, seconds, rebuildBoundaryAligned) {
			continue
		}
		interval := fmt.Sprintf("%d seconds", seconds)
		for _, rollup := range channelMonitorV2RollupSyncs {
			if _, err := tx.ExecContext(ctx, rollup.sql, interval, seconds, start, end); err != nil {
				return fmt.Errorf("roll up %s %ds: %w", rollup.table, seconds, err)
			}
		}
	}
	return nil
}

// shouldSkipFixedRollup decides whether a coarse rollup tier stays unbuilt for
// [start, end). Live ticks keep the existing same-bucket skip so in-progress
// boundary-starting windows drop rather than freeze a partial 12h/1d bucket;
// RecomputeRange rebuilds boundary-aligned windows once the coarse bucket has
// closed (bucketEnd <= now), avoiding partial freezes during cold-start
// bootstrap or same-day backfill chunks.
func shouldSkipFixedRollup(start, end, now time.Time, seconds int, rebuildBoundaryAligned bool) bool {
	if !sameFixedRollupBucket(start, end, seconds) {
		return false
	}
	if !rebuildBoundaryAligned {
		return true
	}
	if canSkipFixedRollup(start, end, seconds) {
		return true
	}
	interval := time.Duration(seconds) * time.Second
	bucketEnd := start.Truncate(interval).Add(interval)
	return !now.IsZero() && bucketEnd.After(now)
}

// canSkipFixedRollup reports whether a coarse rollup can be left as is. The
// window must stay inside one bucket and must not start on its boundary: a
// window starting on a 12h/1d boundary (for example a day-aligned historical
// backfill chunk) must rebuild that bucket instead of skipping or dropping it.
func canSkipFixedRollup(start, end time.Time, seconds int) bool {
	interval := time.Duration(seconds) * time.Second
	return sameFixedRollupBucket(start, end, seconds) && !start.Equal(start.Truncate(interval))
}

func sameFixedRollupBucket(start, end time.Time, seconds int) bool {
	if !end.After(start) {
		return true
	}
	interval := time.Duration(seconds) * time.Second
	return start.Truncate(interval).Equal(end.Add(-time.Nanosecond).Truncate(interval))
}

// PostgreSQL interprets a TIMESTAMPTZ literal without an explicit offset in
// the current session timezone. Keep date_bin's origin fixed in UTC so bucket
// boundaries do not shift when the database session runs in Asia/Shanghai (or
// any other non-UTC timezone).
const channelMonitorV2DateBinOrigin = "TIMESTAMPTZ '1970-01-01 00:00:00+00'"

func channelMonitorV2DateBinExpr(column string) string {
	return "date_bin($1::interval," + column + "," + channelMonitorV2DateBinOrigin + ")"
}

const channelMonitorV2FixedRollupBoundsCTE = `bounds AS (
  SELECT
    date_bin($1::interval, $3::timestamptz, ` + channelMonitorV2DateBinOrigin + `) AS start_at,
    date_bin($1::interval, $4::timestamptz - INTERVAL '1 microsecond', ` + channelMonitorV2DateBinOrigin + `) + $1::interval AS end_at
)`

const channelMonitorV2FixedRollupBoundsSQL = `
WITH ` + channelMonitorV2FixedRollupBoundsCTE

// channelMonitorV2MetricsRollupSQL precomputes outlier-filtered cache token
// totals from 1m user facts: in any (bucket, platform, group_id > 0) with at
// least 4 active users and a healthy upper quartile (Q3 >= 50%), users whose
// cache rate sits far below both Q3 (-35pp) and the group median (-15pp) —
// capped at 40% of active users — are excluded from cache_filtered_{read,total}
// so 1-2 abnormal low-cache users do not skew a healthy channel's cache rate,
// while genuine channel-wide cache drops remain visible and raw token columns
// stay exact for TPM/TokenCount accounting.
const channelMonitorV2MetricsRollupSQL = `
WITH raw_m AS (
  SELECT date_bin($1::interval, m.bucket_start, ` + channelMonitorV2DateBinOrigin + `) AS bucket_start,
         $2::integer AS bucket_seconds,
         m.platform, m.group_id, m.model,
         SUM(m.success_requests)::bigint AS success_requests,
         SUM(m.error_requests)::bigint AS error_requests,
         SUM(m.upstream_affected_requests)::bigint AS upstream_affected_requests,
         SUM(m.upstream_attempt_count)::bigint AS upstream_attempt_count,
         SUM(m.input_tokens)::bigint AS input_tokens,
         SUM(m.output_tokens)::bigint AS output_tokens,
         SUM(m.cache_creation_tokens)::bigint AS cache_creation_tokens,
         SUM(m.cache_read_tokens)::bigint AS cache_read_tokens,
         SUM(m.ttft_sum_ms)::bigint AS ttft_sum_ms,
         SUM(m.ttft_count)::bigint AS ttft_count,
         SUM(m.duration_sum_ms)::bigint AS duration_sum_ms,
         SUM(m.duration_count)::bigint AS duration_count
  FROM channel_monitor_v2_metrics_1m m, bounds
  WHERE m.bucket_start >= bounds.start_at AND m.bucket_start < bounds.end_at
  GROUP BY 1, 2, 3, 4, 5
), u_model AS MATERIALIZED (
  SELECT date_bin($1::interval, u.bucket_start, ` + channelMonitorV2DateBinOrigin + `) AS bucket_start,
         u.platform, u.group_id, u.model, u.user_id,
         SUM(u.cache_read_tokens)::bigint AS cr,
         SUM(u.input_tokens + u.cache_creation_tokens + u.cache_read_tokens)::bigint AS denom
  FROM channel_monitor_v2_user_metrics_1m u, bounds
  WHERE u.bucket_start >= bounds.start_at AND u.bucket_start < bounds.end_at
    AND u.group_id > 0
  GROUP BY 1, 2, 3, 4, 5
  HAVING SUM(u.input_tokens + u.cache_creation_tokens + u.cache_read_tokens) > 0
), u_group AS (
  SELECT bucket_start, platform, group_id, user_id,
         SUM(denom)::double precision AS denom,
         SUM(cr)::double precision / NULLIF(SUM(denom)::double precision, 0) AS rate
  FROM u_model
  GROUP BY 1, 2, 3, 4
), g_stats AS (
  SELECT bucket_start, platform, group_id,
         COUNT(*) AS n_u,
         PERCENTILE_CONT(0.50) WITHIN GROUP (ORDER BY rate) AS med,
         PERCENTILE_CONT(0.75) WITHIN GROUP (ORDER BY rate) AS q3
  FROM u_group
  GROUP BY 1, 2, 3
  HAVING COUNT(*) >= 4
     AND PERCENTILE_CONT(0.75) WITHIN GROUP (ORDER BY rate) >= 0.50
), u_ranked AS (
  SELECT ug.bucket_start, ug.platform, ug.group_id, ug.user_id, ug.rate,
         gs.n_u, gs.med, gs.q3,
         ROW_NUMBER() OVER (
           PARTITION BY ug.bucket_start, ug.platform, ug.group_id
           ORDER BY ug.rate ASC, ug.denom DESC, ug.user_id ASC
         ) AS rn
  FROM u_group ug
  JOIN g_stats gs USING (bucket_start, platform, group_id)
), u_outliers AS (
  SELECT bucket_start, platform, group_id, user_id
  FROM u_ranked
  WHERE rate < q3 - 0.35
    AND rate < med - 0.15
    AND rn <= GREATEST(1, FLOOR(n_u * 0.40))
), outliers_m AS (
  SELECT um.bucket_start, um.platform, um.group_id, um.model,
         SUM(um.cr)::bigint AS outlier_read_tokens,
         SUM(um.denom)::bigint AS outlier_total_tokens
  FROM u_model um
  JOIN u_outliers uo USING (bucket_start, platform, group_id, user_id)
  GROUP BY 1, 2, 3, 4
)
SELECT rm.bucket_start, rm.bucket_seconds, rm.platform, rm.group_id, rm.model,
       rm.success_requests, rm.error_requests,
       rm.upstream_affected_requests, rm.upstream_attempt_count,
       rm.input_tokens, rm.output_tokens,
       rm.cache_creation_tokens, rm.cache_read_tokens,
       rm.ttft_sum_ms, rm.ttft_count,
       rm.duration_sum_ms, rm.duration_count,
       LEAST(
         GREATEST(0::bigint, rm.cache_read_tokens - COALESCE(om.outlier_read_tokens, 0::bigint)),
         GREATEST(0::bigint, (rm.input_tokens + rm.cache_creation_tokens + rm.cache_read_tokens) - COALESCE(om.outlier_total_tokens, 0::bigint))
       )::bigint AS cache_filtered_read_tokens,
       GREATEST(0::bigint, (rm.input_tokens + rm.cache_creation_tokens + rm.cache_read_tokens) - COALESCE(om.outlier_total_tokens, 0::bigint))::bigint AS cache_filtered_total_tokens
FROM raw_m rm
LEFT JOIN outliers_m om
  ON om.bucket_start = rm.bucket_start
 AND om.platform = rm.platform
 AND om.group_id = rm.group_id
 AND om.model = rm.model`

const channelMonitorV2UserMetricsRollupSQL = `
SELECT date_bin($1::interval, m.bucket_start, ` + channelMonitorV2DateBinOrigin + `) AS bucket_start, $2::integer AS bucket_seconds,
       platform, group_id, model, user_id,
       SUM(success_requests)::bigint AS success_requests, SUM(error_requests)::bigint AS error_requests,
       SUM(input_tokens)::bigint AS input_tokens, SUM(output_tokens)::bigint AS output_tokens,
       SUM(cache_creation_tokens)::bigint AS cache_creation_tokens, SUM(cache_read_tokens)::bigint AS cache_read_tokens,
       SUM(ttft_sum_ms)::bigint AS ttft_sum_ms, SUM(ttft_count)::bigint AS ttft_count,
       SUM(duration_sum_ms)::bigint AS duration_sum_ms, SUM(duration_count)::bigint AS duration_count
FROM channel_monitor_v2_user_metrics_1m m, bounds
WHERE m.bucket_start >= bounds.start_at AND m.bucket_start < bounds.end_at
GROUP BY 1, 2, 3, 4, 5, 6`

const channelMonitorV2HistogramRollupSQL = `
SELECT date_bin($1::interval, h.bucket_start, ` + channelMonitorV2DateBinOrigin + `) AS bucket_start, $2::integer AS bucket_seconds,
       platform, group_id, model, user_id, metric, upper_bound_ms, SUM(sample_count)::bigint AS sample_count
FROM channel_monitor_v2_latency_histograms_1m h, bounds
WHERE h.bucket_start >= bounds.start_at AND h.bucket_start < bounds.end_at
GROUP BY 1, 2, 3, 4, 5, 6, 7, 8`

const channelMonitorV2ErrorRollupSQL = `
SELECT date_bin($1::interval, e.bucket_start, ` + channelMonitorV2DateBinOrigin + `) AS bucket_start, $2::integer AS bucket_seconds,
       platform, group_id, model, error_category, taxonomy_version, SUM(error_requests)::bigint AS error_requests
FROM channel_monitor_v2_error_metrics_1m e, bounds
WHERE e.bucket_start >= bounds.start_at AND e.bucket_start < bounds.end_at
GROUP BY 1, 2, 3, 4, 5, 6, 7`
