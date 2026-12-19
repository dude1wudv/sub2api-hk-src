package routes

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/handler/admin"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestBranchSiteRoutes(t *testing.T) {
	for _, flag := range []string{"", "false", "true"} {
		t.Run("flag="+flag, func(t *testing.T) {
			t.Setenv("BRANCH_SITE", flag)
			r := gin.New()
			v1 := r.Group("/api/v1")
			h := &handler.Handlers{
				Admin:        &handler.AdminHandlers{Charity: admin.NewCharityHandler(nil)},
				Charity:      handler.NewCharityHandler(nil, nil),
				VendorStatus: handler.NewVendorStatusHandler(nil),
			}
			next := func(c *gin.Context) { c.Next() }
			RegisterCharityRoutes(v1, h, nil)
			RegisterUserRoutes(v1, h, next, next, nil, nil)
			RegisterAdminRoutes(v1, h, next, next, next, nil, nil)
			registered := map[string]bool{}
			for _, route := range r.Routes() {
				registered[route.Method+" "+route.Path] = true
			}
			branch := flag == "true"
			require.Equal(t, branch, registered["GET /api/v1/branch-history"])
			for _, route := range []string{
				"GET /api/v1/charity/overview",
				"GET /api/v1/charity/auth/github/start",
				"POST /api/v1/charity/keys/claim",
				"GET /api/v1/admin/charity/overview",
				"PUT /api/v1/admin/charity/settings",
				"POST /api/v1/admin/charity/groups",
				"POST /api/v1/admin/charity/accounts/:id/revoke-keys",
				"GET /api/v1/vendor-status",
				"GET /api/v1/channel-monitor-v2/external-quality",
				"GET /api/v1/channel-monitor-v2/external-quality/:id/artwork",
				"GET /api/v1/admin/channel-monitor-v2/external-quality",
				"GET /api/v1/admin/channel-monitor-v2/external-quality/:id/artwork",
				"POST /api/v1/admin/channel-monitor-v2/external-quality/import",
				"POST /api/v1/admin/proxies/:id/quality-check",
				"POST /api/v1/admin/proxies/:id/test",
			} {
				require.Equal(t, !branch, registered[route], route)
			}
			for _, route := range []string{
				"GET /api/v1/announcements", "GET /api/v1/channels/available",
				"GET /api/v1/channel-monitors/:id/status", "GET /api/v1/channel-monitor-v2/matrix",
				"GET /api/v1/admin/channel-monitor-v2/config", "GET /api/v1/admin/channel-monitor-v2/snapshot",
				"POST /api/v1/admin/proxies/data",
			} {
				require.True(t, registered[route], route)
			}
		})
	}
}

type branchHistoryUsers struct {
	service.UserRepository
}

func (branchHistoryUsers) GetByID(_ context.Context, id int64) (*service.User, error) {
	now := time.Now()
	return &service.User{ID: id, Status: service.StatusActive, Role: service.RoleUser, LastActiveAt: &now}, nil
}

func (branchHistoryUsers) GetUserAvatar(context.Context, int64) (*service.UserAvatar, error) {
	return nil, nil
}

func (branchHistoryUsers) ListBranchHistory(_ context.Context, id int64, kind string, page, size int) ([]service.BranchHistoryItem, int64, error) {
	zero := int64(0)
	return []service.BranchHistoryItem{{
		SourceID: fmt.Sprintf("%d-%d-%d", id, page, size), Kind: kind, Label: "sample", Status: "done",
		OccurredAt: time.Unix(0, 0).UTC(), Amount: "-0.000000000000000001", Tokens: &zero, Currency: "USD",
	}}, 3, nil
}

func TestBranchHistoryAuthenticationAndIsolation(t *testing.T) {
	t.Setenv("BRANCH_SITE", "true")
	repo := branchHistoryUsers{}
	users := service.NewUserService(repo, nil, nil, nil)
	cfg := &config.Config{JWT: config.JWTConfig{Secret: "branch-history-local-test-only", ExpireHour: 1}}
	auth := service.NewAuthService(nil, repo, nil, nil, cfg, nil, nil, nil, nil, nil, nil, nil, nil)
	r := gin.New()
	h := &handler.Handlers{User: handler.NewUserHandler(users, nil, nil, nil, nil, nil)}
	RegisterUserRoutes(r.Group("/api/v1"), h, middleware.NewJWTAuthMiddleware(auth, users, nil, nil), func(c *gin.Context) { c.Next() }, nil, nil)
	get := func(token, query string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/branch-history?"+query, nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}
	require.Equal(t, 401, get("", "kind=usage").Code)
	require.Equal(t, 401, get("invalid", "kind=usage").Code)
	for _, id := range []int64{11, 22} {
		user, err := repo.GetByID(t.Context(), id)
		require.NoError(t, err)
		token, err := auth.GenerateToken(t.Context(), user)
		require.NoError(t, err)
		require.Equal(t, 400, get(token, "").Code)
		require.Equal(t, 400, get(token, "kind=other").Code)
		require.Contains(t, get(token, "kind=usage").Body.String(), fmt.Sprintf(`"source_id":"%d-1-20"`, id))
		for _, kind := range []string{"usage", "billing", "redemption", "order"} {
			rec := get(token, "kind="+kind+"&user_id=999&page=2&page_size=2")
			require.Equal(t, 200, rec.Code, rec.Body.String())
			require.Equal(t, "private, no-store", rec.Header().Get("Cache-Control"))
			require.JSONEq(t, fmt.Sprintf(`{"code":0,"message":"success","data":{
				"items":[{"source_id":"%d-2-2","occurred_at":"1970-01-01T00:00:00Z","amount":"-0.000000000000000001",
					"kind":"%s","label":"sample","status":"done","tokens":0,"currency":"USD"}],
				"total":3,"page":2,"page_size":2,"pages":2}}`, id, kind), rec.Body.String())
		}
	}
}
