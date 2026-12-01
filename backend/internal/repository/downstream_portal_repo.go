package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/apikey"
	"github.com/Wei-Shaw/sub2api/ent/user"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

type downstreamPortalRepository struct {
	client *dbent.Client
	sql    sqlExecutor
}

// NewDownstreamPortalRepository constructs the repository backing the downstream API key portal.
func NewDownstreamPortalRepository(client *dbent.Client, sqlDB *sql.DB) service.DownstreamPortalRepository {
	return &downstreamPortalRepository{client: client, sql: sqlDB}
}

func hasKeyScopeFilter(keyScope string) bool {
	s := strings.ToLower(strings.TrimSpace(keyScope))
	return s == "downstream" || s == "self"
}

func appendUsageLogKeyScopeWhereCondition(conditions []string, keyScope string) []string {
	switch strings.ToLower(strings.TrimSpace(keyScope)) {
	case "downstream":
		return append(conditions, "EXISTS (SELECT 1 FROM api_keys ak WHERE ak.id = usage_logs.api_key_id AND ak.downstream_enabled = TRUE)")
	case "self":
		return append(conditions, "EXISTS (SELECT 1 FROM api_keys ak WHERE ak.id = usage_logs.api_key_id AND ak.downstream_enabled = FALSE)")
	default:
		return conditions
	}
}

func appendUsageLogKeyScopeQueryFilter(query, keyScope string) string {
	switch strings.ToLower(strings.TrimSpace(keyScope)) {
	case "downstream":
		return query + " AND EXISTS (SELECT 1 FROM api_keys ak WHERE ak.id = usage_logs.api_key_id AND ak.downstream_enabled = TRUE)"
	case "self":
		return query + " AND EXISTS (SELECT 1 FROM api_keys ak WHERE ak.id = usage_logs.api_key_id AND ak.downstream_enabled = FALSE)"
	default:
		return query
	}
}

func normalizeDownstreamFallbackMultiplier(m float64) float64 {
	if m <= 0 {
		return 1.0
	}
	return m
}

func (r *downstreamPortalRepository) GetKeyByDownstreamSlug(ctx context.Context, slug string) (*service.APIKey, error) {
	trimmed := strings.TrimSpace(slug)
	if trimmed == "" {
		return nil, service.ErrAPIKeyNotFound
	}
	m, err := clientFromContext(ctx, r.client).APIKey.Query().
		Where(
			apikey.DeletedAtIsNil(),
			apikey.DownstreamSlugEQ(trimmed),
		).
		WithUser(func(q *dbent.UserQuery) { q.Select(user.FieldID, user.FieldStatus) }).
		Only(ctx)
	if err != nil {
		if dbent.IsNotFound(err) {
			return nil, service.ErrAPIKeyNotFound
		}
		return nil, err
	}
	return apiKeyEntityToService(m), nil
}

func (r *downstreamPortalRepository) WithDownstreamKeyLock(ctx context.Context, keyID int64, update func(context.Context, *service.APIKey) error) error {
	tx, err := r.client.Tx(ctx)
	if err != nil {
		return fmt.Errorf("begin downstream key update: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	txCtx := dbent.NewTxContext(ctx, tx)
	row, err := tx.Client().APIKey.Query().
		Where(apikey.IDEQ(keyID), apikey.DeletedAtIsNil()).
		ForUpdate().
		Only(txCtx)
	if err != nil {
		return translatePersistenceError(err, service.ErrAPIKeyNotFound, nil)
	}
	if err := update(txCtx, apiKeyEntityToService(row)); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *downstreamPortalRepository) GetDownstreamKeySummaryStats(ctx context.Context, apiKeyID int64, since *time.Time, fallbackMultiplier float64) (*service.DownstreamSummaryStats, error) {
	mult := normalizeDownstreamFallbackMultiplier(fallbackMultiplier)
	stats := &service.DownstreamSummaryStats{}

	totalWhere := "WHERE api_key_id = $1"
	totalArgs := []any{apiKeyID, mult}
	if since != nil {
		totalWhere += " AND created_at >= $3"
		totalArgs = append(totalArgs, *since)
	}

	totalQuery := fmt.Sprintf(`
		SELECT
			COUNT(*) AS requests,
			COALESCE(SUM(input_tokens), 0) AS input_tokens,
			COALESCE(SUM(output_tokens), 0) AS output_tokens,
			COALESCE(SUM(cache_creation_tokens), 0) AS cache_creation_tokens,
			COALESCE(SUM(cache_read_tokens), 0) AS cache_read_tokens,
			COALESCE(SUM(COALESCE(downstream_cost, total_cost * $2)), 0) AS cost,
			COALESCE(AVG(duration_ms), 0) AS avg_duration_ms
		FROM usage_logs
		%s
	`, totalWhere)
	if err := scanSingleRow(
		ctx,
		r.sql,
		totalQuery,
		totalArgs,
		&stats.Total.Requests,
		&stats.Total.InputTokens,
		&stats.Total.OutputTokens,
		&stats.Total.CacheCreationTokens,
		&stats.Total.CacheReadTokens,
		&stats.Total.Cost,
		&stats.AverageDurationMs,
	); err != nil {
		return nil, err
	}
	stats.Total.TotalTokens = stats.Total.InputTokens + stats.Total.OutputTokens + stats.Total.CacheCreationTokens + stats.Total.CacheReadTokens

	todayStart := timezone.Today()
	if since != nil && since.After(todayStart) {
		todayStart = *since
	}
	todayQuery := `
		SELECT
			COUNT(*) AS requests,
			COALESCE(SUM(input_tokens), 0) AS input_tokens,
			COALESCE(SUM(output_tokens), 0) AS output_tokens,
			COALESCE(SUM(cache_creation_tokens), 0) AS cache_creation_tokens,
			COALESCE(SUM(cache_read_tokens), 0) AS cache_read_tokens,
			COALESCE(SUM(COALESCE(downstream_cost, total_cost * $2)), 0) AS cost
		FROM usage_logs
		WHERE api_key_id = $1 AND created_at >= $3
	`
	if err := scanSingleRow(
		ctx,
		r.sql,
		todayQuery,
		[]any{apiKeyID, mult, todayStart},
		&stats.Today.Requests,
		&stats.Today.InputTokens,
		&stats.Today.OutputTokens,
		&stats.Today.CacheCreationTokens,
		&stats.Today.CacheReadTokens,
		&stats.Today.Cost,
	); err != nil {
		return nil, err
	}
	stats.Today.TotalTokens = stats.Today.InputTokens + stats.Today.OutputTokens + stats.Today.CacheCreationTokens + stats.Today.CacheReadTokens

	perfStart := time.Now().Add(-5 * time.Minute)
	if since != nil && since.After(perfStart) {
		perfStart = *since
	}
	perfQuery := `
		SELECT
			COUNT(*) AS request_count,
			COALESCE(SUM(input_tokens + output_tokens + cache_creation_tokens + cache_read_tokens), 0) AS token_count
		FROM usage_logs
		WHERE api_key_id = $1 AND created_at >= $2
	`
	var requestCount, tokenCount int64
	if err := scanSingleRow(ctx, r.sql, perfQuery, []any{apiKeyID, perfStart}, &requestCount, &tokenCount); err != nil {
		return nil, err
	}
	stats.Rpm = requestCount / 5
	stats.Tpm = tokenCount / 5

	return stats, nil
}

func (r *downstreamPortalRepository) GetDownstreamKeyRangeStats(ctx context.Context, apiKeyID int64, startTime, endTime time.Time, fallbackMultiplier float64) (*service.DownstreamRangeSummary, []service.DownstreamEndpointStat, error) {
	mult := normalizeDownstreamFallbackMultiplier(fallbackMultiplier)
	summary := &service.DownstreamRangeSummary{}

	summaryQuery := `
		SELECT
			COUNT(*) AS requests,
			COALESCE(SUM(input_tokens), 0) AS input_tokens,
			COALESCE(SUM(output_tokens), 0) AS output_tokens,
			COALESCE(SUM(cache_creation_tokens), 0) AS cache_creation_tokens,
			COALESCE(SUM(cache_read_tokens), 0) AS cache_read_tokens,
			COALESCE(SUM(COALESCE(downstream_cost, total_cost * $4)), 0) AS cost,
			COALESCE(AVG(duration_ms), 0) AS avg_duration_ms
		FROM usage_logs
		WHERE api_key_id = $1 AND created_at >= $2 AND created_at < $3
	`
	if err := scanSingleRow(
		ctx,
		r.sql,
		summaryQuery,
		[]any{apiKeyID, startTime, endTime, mult},
		&summary.Requests,
		&summary.InputTokens,
		&summary.OutputTokens,
		&summary.CacheCreationTokens,
		&summary.CacheReadTokens,
		&summary.Cost,
		&summary.AverageDurationMs,
	); err != nil {
		return nil, nil, err
	}
	summary.TotalTokens = summary.InputTokens + summary.OutputTokens + summary.CacheCreationTokens + summary.CacheReadTokens

	endpointQuery := `
		SELECT
			COALESCE(NULLIF(TRIM(inbound_endpoint), ''), 'unknown') AS endpoint,
			COUNT(*) AS requests,
			COALESCE(SUM(input_tokens + output_tokens + cache_creation_tokens + cache_read_tokens), 0) AS total_tokens,
			COALESCE(SUM(COALESCE(downstream_cost, total_cost * $4)), 0) AS cost
		FROM usage_logs
		WHERE api_key_id = $1 AND created_at >= $2 AND created_at < $3
		GROUP BY endpoint
		ORDER BY requests DESC, endpoint ASC
	`
	rows, err := r.sql.QueryContext(ctx, endpointQuery, apiKeyID, startTime, endTime, mult)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = rows.Close() }()

	endpoints := make([]service.DownstreamEndpointStat, 0)
	for rows.Next() {
		var row service.DownstreamEndpointStat
		if err := rows.Scan(&row.Endpoint, &row.Requests, &row.TotalTokens, &row.Cost); err != nil {
			return nil, nil, err
		}
		endpoints = append(endpoints, row)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	return summary, endpoints, nil
}

func (r *downstreamPortalRepository) GetDownstreamKeyTrend(ctx context.Context, apiKeyID int64, startTime, endTime time.Time, granularity string, fallbackMultiplier float64) ([]service.DownstreamTrendPoint, error) {
	mult := normalizeDownstreamFallbackMultiplier(fallbackMultiplier)
	dateFormat := safeDateFormat(granularity)

	query := fmt.Sprintf(`
		SELECT
			TO_CHAR(created_at, '%s') AS date,
			COUNT(*) AS requests,
			COALESCE(SUM(input_tokens), 0) AS input_tokens,
			COALESCE(SUM(output_tokens), 0) AS output_tokens,
			COALESCE(SUM(cache_creation_tokens), 0) AS cache_creation_tokens,
			COALESCE(SUM(cache_read_tokens), 0) AS cache_read_tokens,
			COALESCE(SUM(input_tokens + output_tokens + cache_creation_tokens + cache_read_tokens), 0) AS total_tokens,
			COALESCE(SUM(COALESCE(downstream_cost, total_cost * $4)), 0) AS cost
		FROM usage_logs
		WHERE api_key_id = $1 AND created_at >= $2 AND created_at < $3
		GROUP BY date
		ORDER BY date ASC
	`, dateFormat)

	rows, err := r.sql.QueryContext(ctx, query, apiKeyID, startTime, endTime, mult)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	results := make([]service.DownstreamTrendPoint, 0)
	for rows.Next() {
		var row service.DownstreamTrendPoint
		if err := rows.Scan(
			&row.Date,
			&row.Requests,
			&row.InputTokens,
			&row.OutputTokens,
			&row.CacheCreationTokens,
			&row.CacheReadTokens,
			&row.TotalTokens,
			&row.Cost,
		); err != nil {
			return nil, err
		}
		results = append(results, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return results, nil
}

func (r *downstreamPortalRepository) GetDownstreamKeyModels(ctx context.Context, apiKeyID int64, startTime, endTime time.Time, fallbackMultiplier float64) ([]service.DownstreamModelStat, error) {
	mult := normalizeDownstreamFallbackMultiplier(fallbackMultiplier)

	query := `
		SELECT
			COALESCE(NULLIF(TRIM(requested_model), ''), 'unknown') AS requested_model_label,
			COUNT(*) AS requests,
			COALESCE(SUM(input_tokens), 0) AS input_tokens,
			COALESCE(SUM(output_tokens), 0) AS output_tokens,
			COALESCE(SUM(cache_creation_tokens), 0) AS cache_creation_tokens,
			COALESCE(SUM(cache_read_tokens), 0) AS cache_read_tokens,
			COALESCE(SUM(input_tokens + output_tokens + cache_creation_tokens + cache_read_tokens), 0) AS total_tokens,
			COALESCE(SUM(COALESCE(downstream_cost, total_cost * $4)), 0) AS cost
		FROM usage_logs
		WHERE api_key_id = $1 AND created_at >= $2 AND created_at < $3
		GROUP BY requested_model_label
		ORDER BY cost DESC, total_tokens DESC
	`

	rows, err := r.sql.QueryContext(ctx, query, apiKeyID, startTime, endTime, mult)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	results := make([]service.DownstreamModelStat, 0)
	for rows.Next() {
		var row service.DownstreamModelStat
		if err := rows.Scan(
			&row.Model,
			&row.Requests,
			&row.InputTokens,
			&row.OutputTokens,
			&row.CacheCreationTokens,
			&row.CacheReadTokens,
			&row.TotalTokens,
			&row.Cost,
		); err != nil {
			return nil, err
		}
		results = append(results, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return results, nil
}

func (r *downstreamPortalRepository) GetOwnerDownstreamTotalCost(ctx context.Context, filters usagestats.UsageLogFilters) (float64, error) {
	conditions := []string{
		"ak.downstream_enabled = TRUE",
		"(ak.downstream_since IS NULL OR ul.created_at >= ak.downstream_since)",
	}
	args := make([]any, 0, 10)

	if filters.UserID > 0 {
		conditions = append(conditions, fmt.Sprintf("ul.user_id = $%d", len(args)+1))
		args = append(args, filters.UserID)
	}
	if filters.APIKeyID > 0 {
		conditions = append(conditions, fmt.Sprintf("ul.api_key_id = $%d", len(args)+1))
		args = append(args, filters.APIKeyID)
	}
	if filters.AccountID > 0 {
		conditions = append(conditions, fmt.Sprintf("ul.account_id = $%d", len(args)+1))
		args = append(args, filters.AccountID)
	}
	if filters.GroupID > 0 {
		conditions = append(conditions, fmt.Sprintf("ul.group_id = $%d", len(args)+1))
		args = append(args, filters.GroupID)
	}
	if strings.TrimSpace(filters.Model) != "" {
		if strings.TrimSpace(filters.ModelFilterSource) == "" {
			conditions = append(conditions, fmt.Sprintf("ul.model = $%d", len(args)+1))
		} else {
			conditions = append(conditions, fmt.Sprintf("%s = $%d", resolveModelDimensionExpressionWithAlias(filters.ModelFilterSource, "ul"), len(args)+1))
		}
		args = append(args, filters.Model)
	}
	if filters.RequestType != nil {
		cond, condArgs := buildRequestTypeFilterConditionWithAlias(len(args)+1, *filters.RequestType, "ul")
		conditions = append(conditions, cond)
		args = append(args, condArgs...)
	} else if filters.Stream != nil {
		conditions = append(conditions, fmt.Sprintf("ul.stream = $%d", len(args)+1))
		args = append(args, *filters.Stream)
	}
	conditions, args = appendNativeCompactionV2WhereCondition(conditions, args, filters.NativeCompactionV2, "ul")
	if filters.BillingType != nil {
		conditions = append(conditions, fmt.Sprintf("ul.billing_type = $%d", len(args)+1))
		args = append(args, int16(*filters.BillingType))
	}
	conditions, args = appendUsageLogBillingModeWhereConditionWithAlias(conditions, args, filters.BillingMode, "ul")
	if filters.UpstreamModelMismatch != nil {
		conditions = append(conditions, upstreamModelMismatchCondition("ul.upstream_model_mismatch", *filters.UpstreamModelMismatch))
	}
	if filters.StartTime != nil {
		conditions = append(conditions, fmt.Sprintf("ul.created_at >= $%d", len(args)+1))
		args = append(args, *filters.StartTime)
	}
	if filters.EndTime != nil {
		conditions = append(conditions, fmt.Sprintf("ul.created_at < $%d", len(args)+1))
		args = append(args, *filters.EndTime)
	}

	query := fmt.Sprintf(`
		SELECT COALESCE(SUM(COALESCE(ul.downstream_cost, ul.total_cost * CASE WHEN ak.downstream_rate_multiplier > 0 THEN ak.downstream_rate_multiplier ELSE 1 END)), 0)
		FROM usage_logs ul
		INNER JOIN api_keys ak ON ak.id = ul.api_key_id
		%s
	`, buildWhere(conditions))

	var total float64
	if err := scanSingleRow(ctx, r.sql, query, args, &total); err != nil {
		return 0, err
	}
	return total, nil
}
