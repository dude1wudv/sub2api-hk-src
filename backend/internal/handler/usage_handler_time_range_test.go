package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

const rollingUsageQuery = "?start_date=2026-12-25T21:24:37&end_date=2026-12-26T21:24:37&timezone=Asia/Shanghai&granularity=hour"

func requireRollingUsageBounds(t *testing.T, start, end *time.Time) {
	t.Helper()
	require.NotNil(t, start)
	require.NotNil(t, end)
	require.Equal(t, "2026-12-25T21:24:37+08:00", start.Format(time.RFC3339))
	require.Equal(t, "2026-12-26T21:24:38+08:00", end.Format(time.RFC3339))
	// The last selected second is included in the half-open database interval.
	require.Equal(t, 24*time.Hour+time.Second, end.Sub(*start))
}

func TestUserUsageRollingWindow(t *testing.T) {
	for _, path := range []string{"/usage", "/usage/stats", "/usage/dashboard/trend", "/usage/dashboard/models", "/usage/dashboard/snapshot-v2"} {
		t.Run(path, func(t *testing.T) {
			repo := &userUsageRepoCapture{}
			router := newUserUsageRequestTypeTestRouter(repo)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path+rollingUsageQuery+"&include_group_stats=true", nil))
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			check := func(f usagestats.UsageLogFilters) {
				t.Helper()
				require.Equal(t, int64(42), f.UserID)
				requireRollingUsageBounds(t, f.StartTime, f.EndTime)
			}
			switch path {
			case "/usage":
				check(repo.listFilters)
				return
			case "/usage/stats":
				check(repo.statsFilters)
				return
			case "/usage/dashboard/trend":
				check(repo.trendFilters)
			case "/usage/dashboard/models":
				check(repo.modelFilters)
			case "/usage/dashboard/snapshot-v2":
				check(repo.trendFilters)
				check(repo.modelFilters)
				check(repo.groupFilters)
			}
			var body struct {
				Data map[string]any `json:"data"`
			}
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
			require.Equal(t, "2026-12-25", body.Data["start_date"])
			require.Equal(t, "2026-12-26", body.Data["end_date"])
			if path != "/usage/dashboard/models" {
				require.Equal(t, "hour", body.Data["granularity"])
			}
		})
	}
}

func TestUserUsageCalendarBoundaries(t *testing.T) {
	for _, tc := range []struct {
		day   string
		hours int
	}{
		{"2026-03-08", 23}, {"2026-11-01", 25}, {"2026-12-26", 24},
	} {
		t.Run(tc.day, func(t *testing.T) {
			repo := &userUsageRepoCapture{}
			router := newUserUsageRequestTypeTestRouter(repo)
			rec := httptest.NewRecorder()
			url := "/usage/dashboard/trend?timezone=America/New_York&start_date=" + tc.day + "&end_date=" + tc.day
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, url, nil))
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			f := repo.trendFilters
			require.NotNil(t, f.StartTime)
			require.NotNil(t, f.EndTime)
			require.Equal(t, time.Duration(tc.hours)*time.Hour, f.EndTime.Sub(*f.StartTime))
			require.Equal(t, "00:00:00", f.StartTime.Format(time.TimeOnly))
			require.Equal(t, "00:00:00", f.EndTime.Format(time.TimeOnly))
			require.Contains(t, rec.Body.String(), `"end_date":"`+tc.day+`"`)
		})
	}
}

func TestUserUsageOptionalAndInvalidBounds(t *testing.T) {
	repo := &userUsageRepoCapture{}
	router := newUserUsageRequestTypeTestRouter(repo)
	get := func(path string) int {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec.Code
	}
	require.Equal(t, http.StatusOK, get("/usage?start_date=2026-12-25T21:24&timezone=UTC"))
	require.NotNil(t, repo.listFilters.StartTime)
	require.Equal(t, "2026-12-25T21:24:00Z", repo.listFilters.StartTime.Format(time.RFC3339))
	require.Nil(t, repo.listFilters.EndTime)
	require.Equal(t, http.StatusOK, get("/usage?end_date=2026-12-26T23:59:59%2B08:00"))
	require.Nil(t, repo.listFilters.StartTime)
	require.NotNil(t, repo.listFilters.EndTime)
	require.Equal(t, "2026-12-26T16:00:00Z", repo.listFilters.EndTime.UTC().Format(time.RFC3339))
	for _, query := range []string{
		"start_date=2026-02-30", "end_date=2026-12-26T24:00:00", "end_date=2026-12-26T21:24:00.123Z",
		"start_date=2026-12-26T21:24:01&end_date=2026-12-26T21:24:00",
		"start_date=2026-12-27&end_date=2026-12-26",
	} {
		require.Equal(t, http.StatusBadRequest, get("/usage?"+query), query)
	}
}

type rollingUsageErrorRepo struct {
	service.OpsRepository
	filter *service.OpsErrorLogFilter
}

func (r *rollingUsageErrorRepo) ListErrorLogs(_ context.Context, f *service.OpsErrorLogFilter) (*service.OpsErrorLogList, error) {
	r.filter = f
	return &service.OpsErrorLogList{Page: 1, PageSize: 20}, nil
}

func TestUserUsageErrorsRollingWindow(t *testing.T) {
	repo := &rollingUsageErrorRepo{}
	ops := service.NewOpsService(repo, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	settings := service.NewSettingService(&staticHandlerSettingRepo{values: map[string]string{service.SettingKeyAllowUserViewErrorRequests: "true"}}, nil)
	h := NewUsageHandler(nil, nil, ops, settings, nil)
	router := newUserUsageRequestTypeTestRouter(&userUsageRepoCapture{})
	router.GET("/usage/errors", h.ListErrors)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/usage/errors"+rollingUsageQuery, nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.NotNil(t, repo.filter)
	require.NotNil(t, repo.filter.UserID)
	require.Equal(t, int64(42), *repo.filter.UserID)
	requireRollingUsageBounds(t, repo.filter.StartTime, repo.filter.EndTime)

	repo.filter = nil
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/usage/errors?start_date=2026-12-27&end_date=2026-12-26", nil))
	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.Nil(t, repo.filter)
}
