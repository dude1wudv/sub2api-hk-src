package repository

import (
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func TestBranchHistoryScopedPagination(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	repo := newUserRepositoryWithSQL(nil, db)
	scope := regexp.QuoteMeta(" FROM branch_history WHERE user_id = $1 AND kind = $2")
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*)")+scope+"$").WithArgs(11, "billing").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(4))
	order := regexp.QuoteMeta(" ORDER BY occurred_at DESC, source_id DESC LIMIT $3 OFFSET $4")
	now := time.Now().UTC()
	mock.ExpectQuery("SELECT source_id, occurred_at, amount::text, .*"+scope+order+"$").
		WithArgs(11, "billing", 2, 2).
		WillReturnRows(sqlmock.NewRows([]string{"source_id", "occurred_at", "amount", "kind", "label", "status", "tokens", "currency"}).
			AddRow("b", now, "-123456789123456789.0000100", "billing", "sample", "done", nil, "").
			AddRow("a", now, "0.00", "billing", "sample", "done", 0, "USD")).RowsWillBeClosed()
	items, total, err := repo.ListBranchHistory(t.Context(), 11, "billing", 2, 2)
	require.NoError(t, err)
	require.EqualValues(t, 4, total)
	require.Len(t, items, 2)
	require.Equal(t, "-123456789123456789.0000100", items[0].Amount)
	require.Nil(t, items[0].Tokens)
	require.Equal(t, "b", items[0].SourceID)
	require.Equal(t, now, items[0].OccurredAt)
	require.NotNil(t, items[1].Tokens)
	require.Zero(t, *items[1].Tokens)
	require.Equal(t, "USD", items[1].Currency)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestBranchHistoryEmptyPageAndErrors(t *testing.T) {
	for _, tc := range []struct {
		name      string
		count     int
		code      pq.ErrorCode
		wantTotal int64
	}{
		{"missing table", 0, "42P01", 0},
		{"removed between queries", 21, "42P01", 0},
		{"permission denied", 0, "42501", 0},
		{"wrong schema", 21, "42703", 0},
		{"past last page", 20, "", 20},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer func() { _ = db.Close() }()
			q := mock.ExpectQuery("SELECT COUNT").WithArgs(22, "order")
			if tc.count > 0 {
				q.WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(tc.count))
				if tc.count > 20 {
					q = mock.ExpectQuery("SELECT source_id").WithArgs(22, "order", 20, 20)
				}
			}
			pgErr := &pq.Error{Code: tc.code}
			if tc.code != "" {
				q.WillReturnError(pgErr)
			}
			items, total, err := newUserRepositoryWithSQL(nil, db).ListBranchHistory(t.Context(), 22, "order", 2, 20)
			if tc.code != "" && tc.code != "42P01" {
				require.ErrorIs(t, err, pgErr)
			} else {
				require.NoError(t, err)
				require.NotNil(t, items)
				require.Empty(t, items)
			}
			require.Equal(t, tc.wantTotal, total)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
