package repository

import (
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestBuildOpsErrorLogsWhere_QueryUsesQualifiedColumns(t *testing.T) {
	filter := &service.OpsErrorLogFilter{
		Query: "ACCESS_DENIED",
	}

	where, args := buildOpsErrorLogsWhere(filter)
	if where == "" {
		t.Fatalf("where should not be empty")
	}
	if len(args) != 1 {
		t.Fatalf("args len = %d, want 1", len(args))
	}
	if !strings.Contains(where, "e.request_id ILIKE $") {
		t.Fatalf("where should include qualified request_id condition: %s", where)
	}
	if !strings.Contains(where, "e.client_request_id ILIKE $") {
		t.Fatalf("where should include qualified client_request_id condition: %s", where)
	}
	if !strings.Contains(where, "e.error_message ILIKE $") {
		t.Fatalf("where should include qualified error_message condition: %s", where)
	}
}

func TestBuildOpsErrorLogsWhere_UserQueryUsesExistsSubquery(t *testing.T) {
	filter := &service.OpsErrorLogFilter{
		UserQuery: "admin@",
	}

	where, args := buildOpsErrorLogsWhere(filter)
	if where == "" {
		t.Fatalf("where should not be empty")
	}
	if len(args) != 1 {
		t.Fatalf("args len = %d, want 1", len(args))
	}
	if !strings.Contains(where, "EXISTS (SELECT 1 FROM users u WHERE u.id = e.user_id AND u.email ILIKE $") {
		t.Fatalf("where should include EXISTS user email condition: %s", where)
	}
}

func TestDownstreamErrorLogFiltersMatchPublicFields(t *testing.T) {
	filter := &service.OpsErrorLogFilter{
		DownstreamView: true,
		Model:          "model-name",
		ModelFuzzy:     true,
		RequestID:      "client-request",
		StatusCodes:    []int{502},
		SortBy:         "model",
	}
	where, args := buildOpsErrorLogsWhere(filter)
	require.Len(t, args, 3)
	require.Contains(t, where, "COALESCE(e.status_code, 0) = ANY")
	require.Contains(t, where, "COALESCE(NULLIF(e.client_request_id, ''), e.request_id, '') =")
	require.Contains(t, where, "COALESCE(TRIM(e.requested_model), '') ILIKE")
	require.NotContains(t, where, "e.upstream_status_code")
	require.NotContains(t, where, "e.model")
	require.Contains(t, opsErrorLogsOrderBy(filter), "COALESCE(TRIM(e.requested_model), '')")

	filter.SortBy = "status_code"
	require.Contains(t, opsErrorLogsOrderBy(filter), "COALESCE(e.status_code, 0)")
}
