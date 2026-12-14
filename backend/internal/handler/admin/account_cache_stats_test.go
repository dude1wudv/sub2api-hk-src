package admin

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type cacheStatsRepoStub struct {
	service.UsageLogRepository
	t *testing.T
}

func (r cacheStatsRepoStub) GetAccountCacheStatsBatch(_ context.Context, ids []int64, groupID int64, start, end time.Time) (map[int64]*service.AccountCacheStats, error) {
	require.Equal(r.t, []int64{7, 8}, ids)
	require.EqualValues(r.t, 12, groupID)
	require.Equal(r.t, 15*time.Minute, end.Sub(start))
	return map[int64]*service.AccountCacheStats{
		7: {Requests: 4, CacheHitRequests: 2, InputTokens: 1, CacheCreationTokens: 2, CacheReadTokens: 9, EstimatedRequests: 1},
		8: {},
	}, nil
}

func TestBatchCacheStats(t *testing.T) {
	h := &AccountHandler{accountUsageService: service.NewAccountUsageService(nil, cacheStatsRepoStub{t: t}, nil, nil, nil, nil, nil, nil, nil, nil, nil)}
	request := func(body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("POST", "/api/v1/admin/accounts/cache-stats/batch", strings.NewReader(body))
		h.GetBatchCacheStats(c)
		return w
	}
	for _, invalid := range []string{
		`{"account_ids":[0]}`, `{"account_ids":[]}`, `{"account_ids":[1],"group_id":-2}`,
		`{"account_ids":[1],"window_minutes":61}`, `{"account_ids":[` + strings.Repeat("1,", 200) + `1]}`,
	} {
		require.Equal(t, 400, request(invalid).Code)
	}
	w := request(`{"account_ids":[7,7,8],"group_id":12,"window_minutes":15}`)
	require.Equal(t, 200, w.Code)
	var result struct {
		Data struct {
			Stats map[int64]service.AccountCacheStats `json:"stats"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &result))
	require.Equal(t, 0.5, *result.Data.Stats[7].RequestHitRate)
	require.Equal(t, 0.75, *result.Data.Stats[7].CacheRate)
	require.EqualValues(t, 1, result.Data.Stats[7].EstimatedRequests)
	require.Nil(t, result.Data.Stats[8].CacheRate)
	require.Nil(t, result.Data.Stats[8].RequestHitRate)
}

func TestAdminUsageZeroOutputReason(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/api/v1/admin/usage", nil)
	data, err := json.Marshal(adminUsageLogResponses(c, []service.UsageLog{
		{ID: 7, ZeroOutputEvidence: "client_disconnect"},
		{ID: 8, OutputTokens: 1},
		{ID: 9, Stream: true, UsageEstimationReason: "missing_usage"},
	}))
	require.NoError(t, err)
	var rows []map[string]any
	require.NoError(t, json.Unmarshal(data, &rows))
	require.EqualValues(t, 7, rows[0]["id"])
	require.Equal(t, "client_cancelled", rows[0]["zero_output_reason"])
	require.NotContains(t, string(data), "client_disconnect")
	require.NotContains(t, rows[1], "zero_output_reason")
	require.Equal(t, "unknown", rows[2]["zero_output_reason"])
}
