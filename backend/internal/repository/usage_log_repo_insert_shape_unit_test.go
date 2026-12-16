//go:build unit

package repository

import (
	"context"
	"database/sql"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

var usageLogStaticInsertShapeRe = regexp.MustCompile(`(?s)INSERT INTO usage_logs \((.*?)\) VALUES \((.*?)\)`)

// newSQLCapturingMock 返回把实际下发 SQL 记录到 captured 的 sqlmock；语句一律视为匹配，
// 参数仍由 WithArgs 校验。
func newSQLCapturingMock(t *testing.T, captured *[]string) (*sql.DB, sqlmock.Sqlmock) {
	t.Helper()
	matcher := sqlmock.QueryMatcherFunc(func(_, actualSQL string) error {
		*captured = append(*captured, actualSQL)
		return nil
	})
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(matcher))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	return db, mock
}

// Check column and placeholder order against the read path, excluding the generated id.
func requireStaticInsertMatchesArgTypes(t *testing.T, query string) {
	t.Helper()
	m := usageLogStaticInsertShapeRe.FindStringSubmatch(query)
	require.Len(t, m, 3, "unrecognised INSERT shape:\n%s", query)

	columns := strings.Split(usageLogSelectColumns, ", ")[1:]
	require.Len(t, columns, len(usageLogInsertArgTypes))
	require.Equal(t, strings.Join(columns, ","), strings.Join(strings.Fields(m[1]), ""))
	placeholders := strings.Split(m[2], ",")
	require.Len(t, placeholders, len(columns))
	for i, ph := range placeholders {
		require.Equal(t, "$"+strconv.Itoa(i+1), strings.TrimSpace(ph), columns[i])
	}
}

func TestUsageLogBatchInsertShapeAndTiming(t *testing.T) {
	firstByte, write := 42, 0
	measured := prepareUsageLogInsert(&service.UsageLog{RequestID: "measured", UpstreamFirstByteMs: &firstByte, DownstreamWriteMs: &write})
	missing := prepareUsageLogInsert(&service.UsageLog{RequestID: "missing"})
	for column, value := range map[string]int{"upstream_first_byte_ms": firstByte, "downstream_write_ms": write} {
		idx := usageLogInsertArgIndex(t, column)
		require.Equal(t, "integer", usageLogInsertArgTypes[idx])
		require.Equal(t, sql.NullInt64{Int64: int64(value), Valid: true}, measured.args[idx], column)
		require.Equal(t, sql.NullInt64{}, missing.args[idx], column)
	}

	columns := strings.Join(strings.Split(usageLogSelectColumns, ", ")[1:], ",")
	check := func(t *testing.T, query string, args []any, indexed bool) {
		t.Helper()
		query = strings.Join(strings.Fields(query), "")
		require.Contains(t, query, "INSERTINTOusage_logs("+columns+")SELECT"+columns+"FROMinput")
		input := columns
		if indexed {
			input = "input_idx," + columns
		}
		var rows []string
		var expected []any
		for i, row := range []usageLogInsertPrepared{measured, missing} {
			var values []string
			if indexed {
				expected = append(expected, i)
				values = append(values, "$"+strconv.Itoa(len(expected)))
			}
			for j, typ := range usageLogInsertArgTypes {
				expected = append(expected, row.args[j])
				values = append(values, "$"+strconv.Itoa(len(expected))+"::"+typ)
			}
			rows = append(rows, "("+strings.Join(values, ",")+")")
		}
		require.Equal(t, expected, args)
		require.Contains(t, query, "WITHinput("+input+")AS(VALUES"+strings.Join(rows, ",")+")")
	}
	t.Run("create", func(t *testing.T) {
		query, args := buildUsageLogBatchInsertQuery([]string{"a", "b"}, map[string]usageLogInsertPrepared{"a": measured, "b": missing})
		check(t, query, args, true)
	})
	t.Run("bestEffort", func(t *testing.T) {
		query, args := buildUsageLogBestEffortInsertQuery([]usageLogInsertPrepared{measured, missing})
		check(t, query, args, false)
	})
}

// TestUsageLogStaticInsertShape_PlaceholdersMatchArgTypes 覆盖两条不经占位符生成器、
// 直接手写 $1..$N 的 INSERT 路径，防止加列后漏补占位符只在集成测试才暴露。
func TestUsageLogStaticInsertShape_PlaceholdersMatchArgTypes(t *testing.T) {
	upstreamRequestID := "20260902080329-oneapi"
	firstByte, write := 17, 0
	log := &service.UsageLog{
		UserID:              1,
		APIKeyID:            2,
		AccountID:           3,
		RequestID:           "client:insert-shape",
		UpstreamFirstByteMs: &firstByte,
		DownstreamWriteMs:   &write,
		UpstreamRequestID:   &upstreamRequestID,
		Model:               "claude-3",
		InputTokens:         10,
		CreatedAt:           time.Date(2026, 9, 2, 12, 0, 0, 0, time.UTC),
	}
	prepared := prepareUsageLogInsert(log)
	args := anySliceToDriverValues(prepared.args)

	t.Run("createSingle", func(t *testing.T) {
		var captured []string
		db, mock := newSQLCapturingMock(t, &captured)
		repo := &usageLogRepository{sql: db}

		mock.ExpectQuery("INSERT INTO usage_logs").
			WithArgs(args...).
			WillReturnRows(sqlmock.NewRows([]string{"id", "created_at"}).AddRow(int64(1), log.CreatedAt))

		inserted, err := repo.Create(context.Background(), log)
		require.NoError(t, err)
		require.True(t, inserted)
		require.NoError(t, mock.ExpectationsWereMet())
		require.Len(t, captured, 1)
		requireStaticInsertMatchesArgTypes(t, captured[0])
	})

	t.Run("execUsageLogInsertNoResult", func(t *testing.T) {
		var captured []string
		db, mock := newSQLCapturingMock(t, &captured)

		mock.ExpectExec("INSERT INTO usage_logs").
			WithArgs(args...).
			WillReturnResult(sqlmock.NewResult(0, 1))

		require.NoError(t, execUsageLogInsertNoResult(context.Background(), db, prepared))
		require.NoError(t, mock.ExpectationsWereMet())
		require.Len(t, captured, 1)
		requireStaticInsertMatchesArgTypes(t, captured[0])
	})
}

// TestPrepareUsageLogInsert_UpstreamRequestIDArgWiring pins upstream_request_id
// before session_id; the newer provenance columns remain after it.
func TestPrepareUsageLogInsert_UpstreamRequestIDArgWiring(t *testing.T) {
	upstreamRequestID := "req_upstream_123"
	prepared := prepareUsageLogInsert(&service.UsageLog{
		UserID:            1,
		APIKeyID:          2,
		RequestID:         "client:wiring",
		Model:             "gpt-5",
		UpstreamRequestID: &upstreamRequestID,
		CreatedAt:         time.Now().UTC(),
	})
	require.Len(t, prepared.args, len(usageLogInsertArgTypes))

	idx := usageLogInsertArgIndex(t, "upstream_request_id")
	arg, ok := prepared.args[idx].(sql.NullString)
	require.True(t, ok, "upstream_request_id arg should be sql.NullString, got %T", prepared.args[idx])
	require.True(t, arg.Valid)
	require.Equal(t, upstreamRequestID, arg.String)
	require.Equal(t, "text", usageLogInsertArgTypes[idx])

	absent := prepareUsageLogInsert(&service.UsageLog{UserID: 1, APIKeyID: 2, RequestID: "client:absent", Model: "gpt-5", CreatedAt: time.Now().UTC()})
	nullArg, ok := absent.args[idx].(sql.NullString)
	require.True(t, ok)
	require.False(t, nullArg.Valid, "absent upstream request id must be NULL")

	require.Contains(t, usageLogSelectColumns, "upstream_request_id")
}
