package repository

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestAccountCacheStatsBatch(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}
	end := time.Now()
	start := end.Add(-time.Hour)
	rows := sqlmock.NewRows(strings.Fields("id zero type stream ws media evidence reason requests hits est input creation read")).
		AddRow(7, false, 0, false, false, false, "", "", 10, 2, 1, 1, 3, 8).
		AddRow(7, true, 3, false, true, false, "", "upstream_eof", 2, 1, 2, 4, 1, 4).
		AddRow(7, true, 1, false, false, false, "", "upstream_eof", 1, 0, 0, 2, 0, 0).
		AddRow(7, true, 4, false, false, false, "", "", 3, 0, 0, 0, 0, 0).
		AddRow(7, true, 1, false, false, false, "grok_safety_refusal", "", 1, 0, 0, 0, 0, 0).
		AddRow(7, true, 1, false, false, true, "client_disconnect", "", 1, 0, 0, 0, 0, 0)
	mock.ExpectQuery(`account_id = ANY\(\$1\) AND created_at >= \$2 AND created_at < \$3 AND group_id = \$4 GROUP BY`).
		WithArgs("{7,8}", start, end, 9).WillReturnRows(rows)
	stats, err := repo.GetAccountCacheStatsBatch(context.Background(), []int64{7, 8}, 9, start, end)
	require.NoError(t, err)
	require.Equal(t, &service.AccountCacheStats{
		Requests: 18, CacheHitRequests: 3, EstimatedRequests: 3, InputTokens: 7, CacheCreationTokens: 4, CacheReadTokens: 12,
		ZeroOutputTotal: 8, ZeroOutputByReason: map[string]int64{"upstream_truncated": 2, "unknown": 1, "refusal": 4, "media": 1},
	}, stats[7])
	require.Zero(t, stats[8].Requests)
	require.NoError(t, mock.ExpectationsWereMet())
}
