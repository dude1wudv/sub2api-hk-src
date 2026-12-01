package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type handlerTestDownstreamRepo struct {
	key     *service.APIKey
	keyRepo service.APIKeyRepository
}

func (r *handlerTestDownstreamRepo) WithDownstreamKeyLock(ctx context.Context, keyID int64, update func(context.Context, *service.APIKey) error) error {
	key, err := r.keyRepo.GetByID(ctx, keyID)
	if err != nil {
		return err
	}
	return update(ctx, key)
}

func (r *handlerTestDownstreamRepo) GetKeyByDownstreamSlug(_ context.Context, slug string) (*service.APIKey, error) {
	if r.key == nil || r.key.DownstreamSlug == nil || *r.key.DownstreamSlug != slug {
		return nil, service.ErrAPIKeyNotFound
	}
	cp := *r.key
	return &cp, nil
}

func (r *handlerTestDownstreamRepo) GetDownstreamKeySummaryStats(_ context.Context, _ int64, _ *time.Time, _ float64) (*service.DownstreamSummaryStats, error) {
	return &service.DownstreamSummaryStats{
		Today:             service.DownstreamPeriodSummary{Requests: 2, InputTokens: 100, OutputTokens: 50, TotalTokens: 150, Cost: 1.5},
		Total:             service.DownstreamPeriodSummary{Requests: 10, InputTokens: 1000, OutputTokens: 500, TotalTokens: 1500, Cost: 15.0},
		AverageDurationMs: 420,
		Rpm:               3,
		Tpm:               450,
	}, nil
}

func (r *handlerTestDownstreamRepo) GetDownstreamKeyRangeStats(_ context.Context, _ int64, _, _ time.Time, _ float64) (*service.DownstreamRangeSummary, []service.DownstreamEndpointStat, error) {
	return &service.DownstreamRangeSummary{
		Requests:          10,
		TotalTokens:       1500,
		Cost:              15.0,
		AverageDurationMs: 420,
	}, []service.DownstreamEndpointStat{{Endpoint: "/v1/messages", Requests: 10, TotalTokens: 1500, Cost: 15.0}}, nil
}

func (r *handlerTestDownstreamRepo) GetDownstreamKeyTrend(_ context.Context, _ int64, _, _ time.Time, _ string, _ float64) ([]service.DownstreamTrendPoint, error) {
	return []service.DownstreamTrendPoint{{Date: "2026-11-30", Requests: 10, TotalTokens: 1500, Cost: 15.0}}, nil
}

func (r *handlerTestDownstreamRepo) GetDownstreamKeyModels(_ context.Context, _ int64, _, _ time.Time, _ float64) ([]service.DownstreamModelStat, error) {
	return []service.DownstreamModelStat{{Model: "claude-sonnet-4-5", Requests: 10, TotalTokens: 1500, Cost: 15.0}}, nil
}

func (r *handlerTestDownstreamRepo) GetOwnerDownstreamTotalCost(_ context.Context, _ usagestats.UsageLogFilters) (float64, error) {
	return 15.0, nil
}

type handlerTestUsageLogRepo struct {
	service.UsageLogRepository
	row *service.UsageLog
}

func (r *handlerTestUsageLogRepo) ListWithFilters(_ context.Context, params pagination.PaginationParams, _ usagestats.UsageLogFilters) ([]service.UsageLog, *pagination.PaginationResult, error) {
	return []service.UsageLog{*r.row}, &pagination.PaginationResult{Total: 1, Page: params.Page, PageSize: params.Limit(), Pages: 1}, nil
}

func (r *handlerTestUsageLogRepo) GetByID(_ context.Context, _ int64) (*service.UsageLog, error) {
	cp := *r.row
	return &cp, nil
}

type handlerTestOpsRepo struct {
	service.OpsRepository
	errItem   *service.OpsErrorLog
	errDetail *service.OpsErrorLogDetail
}

func (r *handlerTestOpsRepo) ListErrorLogs(_ context.Context, _ *service.OpsErrorLogFilter) (*service.OpsErrorLogList, error) {
	return &service.OpsErrorLogList{Errors: []*service.OpsErrorLog{r.errItem}, Total: 1, Page: 1, PageSize: 20}, nil
}

func (r *handlerTestOpsRepo) GetErrorLogByID(_ context.Context, _ int64) (*service.OpsErrorLogDetail, error) {
	return r.errDetail, nil
}

func assertNoUpstreamLeaks(t *testing.T, body string) {
	t.Helper()
	forbidden := []string{
		`"actual_cost"`,
		`"total_cost"`,
		`"rate_multiplier"`,
		`"account_id"`,
		`"account_cost"`,
		`"account_stats_cost"`,
		`"group_id"`,
		`"group_name"`,
		`"group"`,
		`"platform"`,
		`"billing_type"`,
		`"upstream_model"`,
		`"upstream_status_code"`,
		`"subscription_id"`,
		`"balance"`,
		"secret-upstream-group",
		"secret-mapped-model",
		"sk-secret-raw",
		"owner@example.com",
		"private-ops-message",
		"private-ops-body",
	}
	for _, needle := range forbidden {
		require.NotContains(t, body, needle, "response leaked forbidden field or value %q: %s", needle, body)
	}
}

func TestDownstreamHandler_EndToEndWhitelistAndZeroUpstreamLeak(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx := context.Background()
	slug := "downstreamtestslug01"
	groupID := int64(42)
	keyID := int64(101)
	dur := 320
	ttft := 90
	ip := "203.0.113.10"
	ua := "ClaudeCode/1.0"
	endpoint := "/v1/messages"
	dc := 1.25
	rm := 2.5

	// UpdateDownstreamConfig will hash password cleanly via service
	apiRepo := &testHandlerAPIKeyRepo{
		key: &service.APIKey{
			ID:                          keyID,
			UserID:                      9,
			Key:                         "sk-secret-raw-abcdef9876",
			Name:                        "internal-owner-key-name",
			GroupID:                     &groupID,
			Quota:                       10.0,
			QuotaUsed:                   10.0,
			Status:                      service.StatusAPIKeyQuotaExhausted,
			DownstreamRateMultiplier:    1.0,
			DownstreamCredentialVersion: 1,
			Group:                       &service.Group{ID: groupID, Name: "secret-upstream-group", Platform: "anthropic"},
			User:                        &service.User{ID: 9, Email: "owner@example.com", Balance: 999.99, Status: service.StatusActive},
		},
	}

	dcRow := &service.UsageLog{
		ID:                       5001,
		UserID:                   9,
		APIKeyID:                 keyID,
		RequestID:                "req-downstream-1",
		Model:                    "secret-mapped-model",
		RequestedModel:           "claude-sonnet-4-5",
		InboundEndpoint:          &endpoint,
		InputTokens:              100,
		OutputTokens:             200,
		TotalCost:                0.50,
		ActualCost:               0.10,
		InputCost:                0.20,
		OutputCost:               0.30,
		DownstreamCost:           &dc,
		DownstreamRateMultiplier: &rm,
		DurationMs:               &dur,
		FirstTokenMs:             &ttft,
		IPAddress:                &ip,
		UserAgent:                &ua,
		CreatedAt:                time.Now().UTC(),
	}

	errGroupName := "secret-upstream-group"
	upstreamCode := 502
	errRow := &service.OpsErrorLog{
		ID:              8001,
		CreatedAt:       time.Now().UTC(),
		RequestID:       "req-err-1",
		Platform:        "anthropic",
		GroupID:         &groupID,
		GroupName:       errGroupName,
		APIKeyID:        &keyID,
		APIKeyName:      "internal-owner-key-name",
		Model:           "secret-mapped-model",
		RequestedModel:  "claude-sonnet-4-5",
		UpstreamModel:   "secret-mapped-model",
		InboundEndpoint: "/v1/messages",
		StatusCode:      429,
		Phase:           "upstream",
		Type:            "rate_limit_error",
		Message:         "private-ops-message",
		ClientIP:        &ip,
		UserAgent:       ua,
	}
	errDetail := &service.OpsErrorLogDetail{
		OpsErrorLog:        *errRow,
		UpstreamStatusCode: &upstreamCode,
		ErrorBody:          "private-ops-body",
	}
	errDetail.RequestedModel = ""

	downstreamRepo := &handlerTestDownstreamRepo{keyRepo: apiRepo}
	opsSvc := service.NewOpsService(&handlerTestOpsRepo{errItem: errRow, errDetail: errDetail}, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)

	svc := service.NewDownstreamPortalService(
		apiRepo,
		nil,
		downstreamRepo,
		&handlerTestUsageLogRepo{row: dcRow},
		opsSvc,
		nil,
		&config.Config{JWT: config.JWTConfig{Secret: "handler-test-secret-key"}},
	)
	updated, err := svc.UpdateDownstreamConfig(ctx, 9, keyID, service.UpdateDownstreamConfigRequest{
		Enabled:        true,
		Title:          "WhiteLabel Gateway",
		Username:       "partner-user",
		Password:       "partner-pass-123",
		RateMultiplier: 2.5,
		SinceMode:      "all_history",
	})
	require.NoError(t, err)
	updated.DownstreamSlug = &slug
	updated.Status = service.StatusAPIKeyQuotaExhausted
	updated.Quota = 10.0
	updated.QuotaUsed = 10.0
	updated.Group = apiRepo.key.Group
	updated.User = apiRepo.key.User
	downstreamRepo.key = updated

	h := NewDownstreamHandler(svc)
	r := gin.New()
	g := r.Group("/api/v1/downstream/:slug")
	g.GET("/meta", h.GetMeta)
	g.POST("/login", h.Login)
	auth := g.Group("")
	auth.Use(gin.HandlerFunc(middleware2.NewDownstreamPortalAuthMiddleware(svc)))
	auth.GET("/summary", h.GetSummary)
	auth.GET("/analytics", h.GetAnalytics)
	auth.GET("/logs", h.ListLogs)
	auth.GET("/logs/:id", h.GetLogDetail)
	auth.GET("/errors", h.ListErrors)
	auth.GET("/errors/:id", h.GetErrorDetail)

	// 1. Meta
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/downstream/"+slug+"/meta", nil))
	require.Equal(t, http.StatusOK, w.Code)
	assertNoUpstreamLeaks(t, w.Body.String())
	require.Contains(t, w.Body.String(), `"WhiteLabel Gateway"`)

	// 2. Login
	loginBody, _ := json.Marshal(map[string]string{"username": "partner-user", "password": "partner-pass-123"})
	w = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/downstream/"+slug+"/login", bytes.NewReader(loginBody))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	var loginResp struct {
		Data service.DownstreamLoginResult `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &loginResp))
	token := loginResp.Data.Token
	require.NotEmpty(t, token)

	// 3. Protected routes: summary (including quota_exhausted status), analytics, logs, log detail, errors, error detail
	for _, path := range []string{
		"/api/v1/downstream/" + slug + "/summary",
		"/api/v1/downstream/" + slug + "/analytics?period=7d",
		"/api/v1/downstream/" + slug + "/logs",
		"/api/v1/downstream/" + slug + "/logs/5001",
		"/api/v1/downstream/" + slug + "/errors",
		"/api/v1/downstream/" + slug + "/errors/8001",
	} {
		w = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		r.ServeHTTP(w, req)
		require.Equal(t, http.StatusOK, w.Code, "path=%s body=%s", path, w.Body.String())
		assertNoUpstreamLeaks(t, w.Body.String())
	}
}

func TestGatewayHandler_BlocksDownstreamKeysOnUsageAndKeyBilling(t *testing.T) {
	gin.SetMode(gin.TestMode)
	apiKey := &service.APIKey{
		ID:                11,
		UserID:            22,
		DownstreamEnabled: true,
	}

	wUsage := httptest.NewRecorder()
	cUsage, _ := gin.CreateTestContext(wUsage)
	cUsage.Request = httptest.NewRequest(http.MethodGet, "/v1/usage", nil)
	cUsage.Set(string(middleware2.ContextKeyAPIKey), apiKey)
	(&GatewayHandler{}).Usage(cUsage)
	require.Equal(t, http.StatusForbidden, wUsage.Code)
	require.Contains(t, wUsage.Body.String(), "permission_error")

	wBilling := httptest.NewRecorder()
	cBilling, _ := gin.CreateTestContext(wBilling)
	cBilling.Request = httptest.NewRequest(http.MethodGet, "/v1/sub2api/billing", nil)
	cBilling.Set(string(middleware2.ContextKeyAPIKey), apiKey)
	(&GatewayHandler{}).KeyBillingInfo(cBilling)
	require.Equal(t, http.StatusForbidden, wBilling.Code)
	require.Contains(t, wBilling.Body.String(), "permission_error")
}

type testHandlerAPIKeyRepo struct {
	service.APIKeyRepository
	key *service.APIKey
}

func (r *testHandlerAPIKeyRepo) GetByID(_ context.Context, _ int64) (*service.APIKey, error) {
	cp := *r.key
	return &cp, nil
}

func (r *testHandlerAPIKeyRepo) Update(_ context.Context, key *service.APIKey, _ service.APIKeyUpdateFields) error {
	cp := *key
	r.key = &cp
	return nil
}
