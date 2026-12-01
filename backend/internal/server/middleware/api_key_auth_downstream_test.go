//go:build unit

package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestAPIKeyAuthBlocksUsageAndBillingForDownstreamKeys(t *testing.T) {
	gin.SetMode(gin.TestMode)

	for _, runMode := range []string{config.RunModeSimple, config.RunModeStandard} {
		t.Run(runMode, func(t *testing.T) {
			cfg := &config.Config{RunMode: runMode}
			repo := &stubApiKeyRepo{
				getByKey: func(_ context.Context, key string) (*service.APIKey, error) {
					apiKey := &service.APIKey{
						ID:                1,
						Key:               key,
						Status:            service.StatusActive,
						UserID:            2,
						DownstreamEnabled: key == "sk-downstream-key",
						User: &service.User{
							ID:      2,
							Status:  service.StatusActive,
							Balance: 100,
						},
					}
					if key == "sk-closed-downstream-key" {
						slug := "previously-shared-portal"
						apiKey.DownstreamSlug = &slug
					}
					return apiKey, nil
				},
			}
			svc := service.NewAPIKeyService(repo, nil, nil, nil, nil, nil, cfg)
			auth := gin.HandlerFunc(NewAPIKeyAuthMiddleware(svc, nil, cfg))

			for _, path := range []string{"/v1/usage", "/v1/sub2api/billing", "/antigravity/v1/usage"} {
				r := gin.New()
				r.GET(path, auth, func(c *gin.Context) { c.Status(http.StatusOK) })

				for _, key := range []string{"sk-downstream-key", "sk-closed-downstream-key"} {
					reqBlocked := httptest.NewRequest(http.MethodGet, path, nil)
					reqBlocked.Header.Set("Authorization", "Bearer "+key)
					wBlocked := httptest.NewRecorder()
					r.ServeHTTP(wBlocked, reqBlocked)
					require.Equal(t, http.StatusForbidden, wBlocked.Code, "mode=%s path=%s body=%s", runMode, path, wBlocked.Body.String())
					require.Contains(t, wBlocked.Body.String(), "permission_error")
				}

				// Normal key still passes middleware
				reqAllowed := httptest.NewRequest(http.MethodGet, path, nil)
				reqAllowed.Header.Set("Authorization", "Bearer sk-normal-key")
				wAllowed := httptest.NewRecorder()
				r.ServeHTTP(wAllowed, reqAllowed)
				require.Equal(t, http.StatusOK, wAllowed.Code)
			}
		})
	}
}

type mwTestDownstreamPortalRepo struct {
	service.DownstreamPortalRepository
	key     *service.APIKey
	apiRepo *mwTestAPIKeyRepo
}

func (r *mwTestDownstreamPortalRepo) WithDownstreamKeyLock(ctx context.Context, keyID int64, update func(context.Context, *service.APIKey) error) error {
	key, err := r.apiRepo.GetByID(ctx, keyID)
	if err != nil {
		return err
	}
	return update(ctx, key)
}

func (r *mwTestDownstreamPortalRepo) GetKeyByDownstreamSlug(_ context.Context, slug string) (*service.APIKey, error) {
	if r.key == nil || r.key.DownstreamSlug == nil || *r.key.DownstreamSlug != slug {
		return nil, service.ErrAPIKeyNotFound
	}
	cp := *r.key
	return &cp, nil
}

type mwTestAPIKeyRepo struct {
	stubApiKeyRepo
	key *service.APIKey
}

func (r *mwTestAPIKeyRepo) GetByID(_ context.Context, _ int64) (*service.APIKey, error) {
	cp := *r.key
	return &cp, nil
}

func (r *mwTestAPIKeyRepo) Update(_ context.Context, key *service.APIKey, _ service.APIKeyUpdateFields) error {
	cp := *key
	r.key = &cp
	return nil
}

func TestDownstreamPortalAuthMiddleware_SlugStatusAndSessionRevocation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx := context.Background()
	apiRepo := &mwTestAPIKeyRepo{
		key: &service.APIKey{
			ID:                          77,
			UserID:                      9,
			Key:                         "sk-ds-key",
			Status:                      service.StatusActive,
			DownstreamRateMultiplier:    1.0,
			DownstreamCredentialVersion: 1,
			User:                        &service.User{ID: 9, Status: service.StatusActive},
		},
	}
	portalRepo := &mwTestDownstreamPortalRepo{apiRepo: apiRepo}
	svc := service.NewDownstreamPortalService(apiRepo, nil, portalRepo, nil, nil, nil, &config.Config{JWT: config.JWTConfig{Secret: "mw-secret"}})

	updated, err := svc.UpdateDownstreamConfig(ctx, 9, 77, service.UpdateDownstreamConfigRequest{
		Enabled:        true,
		Username:       "mw-user",
		Password:       "mw-pass-1234",
		RateMultiplier: 1.0,
		SinceMode:      "now",
	})
	require.NoError(t, err)
	updated.User = &service.User{ID: 9, Status: service.StatusActive}
	portalRepo.key = updated
	slug := *updated.DownstreamSlug

	loginRes, err := svc.Login(ctx, slug, "mw-user", "mw-pass-1234")
	require.NoError(t, err)

	r := gin.New()
	r.GET("/api/v1/downstream/:slug/summary", gin.HandlerFunc(NewDownstreamPortalAuthMiddleware(svc)), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	// Missing Authorization -> 401
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/downstream/"+slug+"/summary", nil))
	require.Equal(t, http.StatusUnauthorized, w.Code)

	// Mismatched slug -> 401
	w = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/downstream/another-slug-00000/summary", nil)
	req.Header.Set("Authorization", "Bearer "+loginRes.Token)
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusUnauthorized, w.Code)

	// Valid slug + token -> 200
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/downstream/"+slug+"/summary", nil)
	req.Header.Set("Authorization", "Bearer "+loginRes.Token)
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	// quota_exhausted keeps working -> 200
	updated.Status = service.StatusAPIKeyQuotaExhausted
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/downstream/"+slug+"/summary", nil)
	req.Header.Set("Authorization", "Bearer "+loginRes.Token)
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	// Disabled key -> 403
	updated.Status = service.StatusAPIKeyDisabled
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/downstream/"+slug+"/summary", nil)
	req.Header.Set("Authorization", "Bearer "+loginRes.Token)
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusForbidden, w.Code)
}
