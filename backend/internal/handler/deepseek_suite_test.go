//go:build unit

package handler

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

type suiteTestAccounts struct {
	service.AccountRepository
	accounts []service.Account
}

func (r suiteTestAccounts) GetByID(_ context.Context, id int64) (*service.Account, error) {
	for _, account := range r.accounts {
		if account.ID == id {
			return &account, nil
		}
	}
	return nil, service.ErrNoAvailableAccounts
}

func (r suiteTestAccounts) ListSchedulableByGroupIDAndPlatform(context.Context, int64, string) ([]service.Account, error) {
	return r.accounts, nil
}

type suiteTestUsage struct {
	deepSeekToolsSpineUsageRepo
	service.DeepSeekSuiteRepository
	operations map[string]service.DeepSeekSuiteOperation
}

func (r *suiteTestUsage) CreateDeepSeekOperation(_ context.Context, op *service.DeepSeekSuiteOperation) error {
	r.operations[op.ID] = *op
	return nil
}

func (r *suiteTestUsage) SaveDeepSeekOperation(ctx context.Context, op *service.DeepSeekSuiteOperation) error {
	return r.CreateDeepSeekOperation(ctx, op)
}

func (r *suiteTestUsage) ListDeepSeekPending(context.Context) ([]*service.DeepSeekSuiteOperation, error) {
	return nil, nil
}

func TestDeepSeekSuiteHandlerUsesOneAccountPerOperation(t *testing.T) {
	for _, tc := range []struct {
		name       string
		status     int
		body       string
		wantStatus string
		wantBills  int
		path       string
		request    string
		kind       string
		wantBody   string
	}{
		{name: "success", status: http.StatusOK, body: `{"results":[{"title":"test","url":"https://example.com","snippet":"test"}]}`, wantStatus: "settled", wantBills: 1},
		{name: "unsupported", status: http.StatusNotFound, body: `{"error":"upstream unavailable"}`, wantStatus: "failed"},
		{name: "not implemented", status: http.StatusNotImplemented, body: `{"error":"upstream unavailable"}`, wantStatus: "failed"},
		{name: "ambiguous failure", status: http.StatusBadGateway, body: `{"error":"upstream unavailable"}`, wantStatus: "awaiting_meter"},
		{name: "smart chat search", status: http.StatusOK, body: `{"results":[{"title":"test","url":"https://example.org","snippet":"test"}]}`, wantStatus: "settled", wantBills: 1,
			path: "/v1/chat/completions", request: `{"model":"deepseek-search","messages":[{"role":"user","content":"test"}],"stream":false,"count":1}`,
			kind: "search", wantBody: `{"query":"test","count":1}`},
		{name: "smart responses fetch", status: http.StatusOK, body: `{"title":"test","content":"example"}`, wantStatus: "settled", wantBills: 1,
			path: "/v1/responses", request: `{"model":"deepseek-fetch","input":"Read https://example.org"}`,
			kind: "fetch", wantBody: `{"url":"https://example.org"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gin.SetMode(gin.TestMode)
			smart := tc.path != ""
			if !smart {
				tc.path, tc.kind = "/v1/tools/search", "search"
				tc.request, tc.wantBody = `{"query":"test"}`, `{"query":"test"}`
			}
			var upstreamCalls atomic.Int32
			type sentRequest struct{ path, body string }
			sent := make(chan sentRequest, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if upstreamCalls.Add(1) == 1 {
					raw, _ := io.ReadAll(r.Body)
					sent <- sentRequest{r.URL.Path, string(raw)}
				}
				if r.Header.Get("Authorization") != "Bearer synthetic-kedaya" {
					w.WriteHeader(http.StatusInternalServerError)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			}))
			defer server.Close()
			groupID := int64(223)
			user := &service.User{ID: 100, Status: service.StatusActive, Balance: 10}
			group := &service.Group{ID: groupID, Platform: service.PlatformOpenAI, Status: service.StatusActive,
				SubscriptionType: service.SubscriptionTypeStandard, RateMultiplier: .4}
			key := &service.APIKey{ID: 501, Status: service.StatusActive, User: user, UserID: user.ID, GroupID: &groupID, Group: group}
			account := service.Account{ID: 1112, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey,
				Status: service.StatusActive, Schedulable: true, Priority: 1, Concurrency: 2,
				GroupIDs: []int64{groupID}, Groups: []*service.Group{group},
				Credentials: map[string]any{"base_url": "https://kedaya.ai", "api_key": "synthetic-kedaya"},
				Extra: map[string]any{"deepseek_tools_group_ids": []any{float64(groupID)},
					"deepseek_suite_fallback_account_id": float64(1182)}}
			target := account
			target.ID, target.Priority = 1182, 2
			target.Credentials = map[string]any{"base_url": "https://vip.mdkj.lol", "api_key": "synthetic-mdkj"}
			target.Extra = map[string]any{"deepseek_tools_group_ids": []any{float64(groupID)}}
			usage := &suiteTestUsage{operations: map[string]service.DeepSeekSuiteOperation{}}
			bills := &deepSeekToolsSpineBillingRepo{}
			cfg := &config.Config{RunMode: config.RunModeStandard}
			users := deepSeekToolsSpineUserRepo{user: user}
			admission := service.NewBillingCacheService(nil, users, nil, nil, nil, nil, &config.Config{RunMode: config.RunModeSimple}, nil)
			t.Cleanup(admission.Stop)
			rdb := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
			t.Cleanup(func() { _ = rdb.Close() })
			concurrency := service.NewConcurrencyService(repository.NewConcurrencyCache(rdb, 5, 30))
			gateway := service.NewOpenAIGatewayService(suiteTestAccounts{accounts: []service.Account{account, target}},
				usage, bills, users, nil, nil, nil, cfg, nil, nil, service.NewBillingService(cfg, nil), nil,
				admission, &deepSeekToolsSpineUpstream{server: server}, &service.DeferredService{}, nil, nil, nil, nil, nil, nil, nil)
			t.Cleanup(gateway.CloseOpenAIWSPool)
			h := NewOpenAIGatewayHandler(gateway, concurrency, admission,
				service.NewAPIKeyService(nil, nil, nil, nil, nil, nil, cfg), nil, nil, nil, nil, cfg)
			recorder := httptest.NewRecorder()
			router := gin.New()
			router.POST(tc.path, func(c *gin.Context) {
				c.Set(string(middleware2.ContextKeyAPIKey), key)
				c.Set(string(middleware2.ContextKeyUser), middleware2.AuthSubject{UserID: user.ID, Concurrency: 2})
				if !smart {
					h.DeepSeekSuiteTool(c)
					return
				}
				key.RoutingGroupIDs = []int64{81, groupID}
				group.ModelAllowlist = service.GroupModelAllowlist{Enabled: true, Models: []string{"deepseek-flash"}}
				protocol := "chat"
				if tc.path == "/v1/responses" {
					protocol = "responses"
				}
				require.True(t, h.TryDeepSeekSuiteConversation(c, protocol))
			})
			req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.request))
			req.Header.Set("Content-Type", "application/json")
			router.ServeHTTP(recorder, req)
			require.Equal(t, tc.status, recorder.Code, recorder.Body.String())
			require.JSONEq(t, tc.body, recorder.Body.String())
			require.Equal(t, int32(1), upstreamCalls.Load())
			got := <-sent
			require.Equal(t, "/v1/tools/"+tc.kind, got.path)
			require.JSONEq(t, tc.wantBody, got.body)
			require.Len(t, bills.snapshot(), tc.wantBills)
			require.Len(t, usage.operations, 1)
			operationID := recorder.Header().Get("X-DeepSeek-Operation-ID")
			require.Contains(t, usage.operations, operationID)
			op := usage.operations[operationID]
			require.Equal(t, tc.kind, op.Kind)
			require.Equal(t, groupID, op.GroupID)
			require.Equal(t, account.ID, op.AccountID)
			require.Equal(t, tc.wantStatus, op.Status)
		})
	}
}
