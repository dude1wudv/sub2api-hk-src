package service

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
)

type testDownstreamAPIKeyRepo struct {
	APIKeyRepository
	keys         map[int64]*APIKey
	updatedCalls int
	lastFields   APIKeyUpdateFields
}

func (r *testDownstreamAPIKeyRepo) GetByID(_ context.Context, id int64) (*APIKey, error) {
	k, ok := r.keys[id]
	if !ok {
		return nil, ErrAPIKeyNotFound
	}
	copyKey := *k
	if k.DownstreamSlug != nil {
		s := *k.DownstreamSlug
		copyKey.DownstreamSlug = &s
	}
	if k.DownstreamSince != nil {
		t := *k.DownstreamSince
		copyKey.DownstreamSince = &t
	}
	if k.ExpiresAt != nil {
		t := *k.ExpiresAt
		copyKey.ExpiresAt = &t
	}
	if k.User != nil {
		u := *k.User
		copyKey.User = &u
	}
	return &copyKey, nil
}

func (r *testDownstreamAPIKeyRepo) Update(_ context.Context, key *APIKey, fields APIKeyUpdateFields) error {
	r.updatedCalls++
	r.lastFields = fields
	copyKey := *key
	if key.DownstreamSlug != nil {
		s := *key.DownstreamSlug
		copyKey.DownstreamSlug = &s
	}
	if key.DownstreamSince != nil {
		t := *key.DownstreamSince
		copyKey.DownstreamSince = &t
	}
	r.keys[key.ID] = &copyKey
	return nil
}

type testDownstreamPortalRepo struct {
	apiKeyRepo   APIKeyRepository
	bySlug       map[string]*APIKey
	summaryStats *DownstreamSummaryStats
	rangeSummary *DownstreamRangeSummary
	endpoints    []DownstreamEndpointStat
	trend        []DownstreamTrendPoint
	models       []DownstreamModelStat
	gotSince     *time.Time
}

func (r *testDownstreamPortalRepo) WithDownstreamKeyLock(ctx context.Context, keyID int64, update func(context.Context, *APIKey) error) error {
	key, err := r.apiKeyRepo.GetByID(ctx, keyID)
	if err != nil {
		return err
	}
	return update(ctx, key)
}

func (r *testDownstreamPortalRepo) GetKeyByDownstreamSlug(_ context.Context, slug string) (*APIKey, error) {
	k, ok := r.bySlug[slug]
	if !ok {
		return nil, ErrAPIKeyNotFound
	}
	copyKey := *k
	if k.DownstreamSlug != nil {
		s := *k.DownstreamSlug
		copyKey.DownstreamSlug = &s
	}
	if k.DownstreamSince != nil {
		t := *k.DownstreamSince
		copyKey.DownstreamSince = &t
	}
	if k.ExpiresAt != nil {
		t := *k.ExpiresAt
		copyKey.ExpiresAt = &t
	}
	if k.User != nil {
		u := *k.User
		copyKey.User = &u
	}
	return &copyKey, nil
}

func (r *testDownstreamPortalRepo) GetDownstreamKeySummaryStats(_ context.Context, _ int64, since *time.Time, _ float64) (*DownstreamSummaryStats, error) {
	r.gotSince = since
	if r.summaryStats != nil {
		return r.summaryStats, nil
	}
	return &DownstreamSummaryStats{}, nil
}

func (r *testDownstreamPortalRepo) GetDownstreamKeyRangeStats(_ context.Context, _ int64, _, _ time.Time, _ float64) (*DownstreamRangeSummary, []DownstreamEndpointStat, error) {
	rs := r.rangeSummary
	if rs == nil {
		rs = &DownstreamRangeSummary{}
	}
	return rs, r.endpoints, nil
}

func (r *testDownstreamPortalRepo) GetDownstreamKeyTrend(_ context.Context, _ int64, _, _ time.Time, _ string, _ float64) ([]DownstreamTrendPoint, error) {
	return r.trend, nil
}

func (r *testDownstreamPortalRepo) GetDownstreamKeyModels(_ context.Context, _ int64, _, _ time.Time, _ float64) ([]DownstreamModelStat, error) {
	return r.models, nil
}

func (r *testDownstreamPortalRepo) GetOwnerDownstreamTotalCost(_ context.Context, _ usagestats.UsageLogFilters) (float64, error) {
	return 0, nil
}

type testDownstreamUsageLogRepo struct {
	UsageLogRepository
	logs        map[int64]*UsageLog
	listLogs    []UsageLog
	lastFilters usagestats.UsageLogFilters
}

func (r *testDownstreamUsageLogRepo) GetByID(_ context.Context, id int64) (*UsageLog, error) {
	u, ok := r.logs[id]
	if !ok {
		return nil, ErrUsageLogNotFound
	}
	cp := *u
	return &cp, nil
}

func (r *testDownstreamUsageLogRepo) ListWithFilters(_ context.Context, params pagination.PaginationParams, filters usagestats.UsageLogFilters) ([]UsageLog, *pagination.PaginationResult, error) {
	r.lastFilters = filters
	return r.listLogs, &pagination.PaginationResult{
		Total:    int64(len(r.listLogs)),
		Page:     params.Page,
		PageSize: params.Limit(),
		Pages:    1,
	}, nil
}

type testDownstreamOpsRepo struct {
	OpsRepository
	listRes *OpsErrorLogList
	detail  *OpsErrorLogDetail
}

func (r *testDownstreamOpsRepo) ListErrorLogs(_ context.Context, _ *OpsErrorLogFilter) (*OpsErrorLogList, error) {
	if r.listRes != nil {
		return r.listRes, nil
	}
	return &OpsErrorLogList{Errors: []*OpsErrorLog{}, Total: 0, Page: 1, PageSize: 20}, nil
}

func (r *testDownstreamOpsRepo) GetErrorLogByID(_ context.Context, _ int64) (*OpsErrorLogDetail, error) {
	if r.detail == nil {
		return nil, ErrAPIKeyNotFound
	}
	return r.detail, nil
}

func TestAPIKeyCanAccessDownstreamPortal(t *testing.T) {
	slug := "abcdefghijklmnopqrst"
	past := time.Now().Add(-time.Hour)
	future := time.Now().Add(time.Hour)

	base := func() *APIKey {
		return &APIKey{
			ID:                     1,
			DownstreamEnabled:      true,
			DownstreamSlug:         &slug,
			DownstreamUsername:     "client1",
			DownstreamPasswordHash: "$2a$10$hash",
			Status:                 StatusActive,
			ExpiresAt:              &future,
		}
	}

	require.True(t, base().CanAccessDownstreamPortal())

	exhausted := base()
	exhausted.Status = StatusAPIKeyQuotaExhausted
	require.True(t, exhausted.CanAccessDownstreamPortal(), "quota_exhausted key must remain accessible")

	disabled := base()
	disabled.Status = StatusAPIKeyDisabled
	require.False(t, disabled.CanAccessDownstreamPortal())

	expiredStatus := base()
	expiredStatus.Status = StatusAPIKeyExpired
	require.False(t, expiredStatus.CanAccessDownstreamPortal())

	expiredTime := base()
	expiredTime.ExpiresAt = &past
	require.False(t, expiredTime.CanAccessDownstreamPortal())

	notEnabled := base()
	notEnabled.DownstreamEnabled = false
	require.False(t, notEnabled.CanAccessDownstreamPortal())
}

func TestDownstreamPortalService_UpdateConfigAndAuthLifecycle(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	past := time.Now().Add(-24 * time.Hour)
	apiRepo := &testDownstreamAPIKeyRepo{
		keys: map[int64]*APIKey{
			10: {
				ID:                          10,
				UserID:                      7,
				Key:                         "sk-owner-secret-1234",
				Status:                      StatusAPIKeyQuotaExhausted,
				Quota:                       20,
				QuotaUsed:                   20,
				Usage5h:                     5,
				Window5hStart:               &past,
				DownstreamRateMultiplier:    1.0,
				DownstreamCredentialVersion: 1,
				User:                        &User{ID: 7, Status: StatusActive},
			},
		},
	}
	portalRepo := &testDownstreamPortalRepo{apiKeyRepo: apiRepo, bySlug: map[string]*APIKey{}}
	cfg := &config.Config{JWT: config.JWTConfig{Secret: "main-panel-jwt-secret-123456"}}
	svc := NewDownstreamPortalService(apiRepo, nil, portalRepo, nil, nil, nil, cfg)

	// Non-owner cannot update
	_, err := svc.UpdateDownstreamConfig(ctx, 999, 10, UpdateDownstreamConfigRequest{
		Enabled: true, Username: "alice", Password: "password123", RateMultiplier: 1.5,
	})
	require.ErrorIs(t, err, ErrInsufficientPerms)

	// Invalid rate multiplier rejected
	_, err = svc.UpdateDownstreamConfig(ctx, 7, 10, UpdateDownstreamConfigRequest{
		Enabled: true, Username: "alice", Password: "password123", RateMultiplier: 1001,
	})
	require.Error(t, err)

	// Enable from quota_exhausted with reset_quota_and_windows=true & since_mode=now
	updated, err := svc.UpdateDownstreamConfig(ctx, 7, 10, UpdateDownstreamConfigRequest{
		Enabled:              true,
		Title:                "Acme Console",
		Username:             "acme-client",
		Password:             "secretpass1",
		RateMultiplier:       2.0,
		SinceMode:            "now",
		ResetQuotaAndWindows: true,
	})
	require.NoError(t, err)
	require.True(t, updated.DownstreamEnabled)
	require.NotNil(t, updated.DownstreamSlug)
	require.Len(t, *updated.DownstreamSlug, downstreamSlugLength)
	require.Equal(t, "acme-client", updated.DownstreamUsername)
	require.Equal(t, 2.0, updated.DownstreamRateMultiplier)
	require.NotNil(t, updated.DownstreamSince)
	require.Equal(t, StatusActive, updated.Status)
	require.Zero(t, updated.QuotaUsed)
	require.Zero(t, updated.Usage5h)
	require.Nil(t, updated.Window5hStart)
	require.Greater(t, updated.DownstreamCredentialVersion, 1)

	slug := *updated.DownstreamSlug
	updated.User = &User{ID: 7, Status: StatusActive}
	portalRepo.bySlug[slug] = updated

	// Wrong password fails
	_, err = svc.Login(ctx, slug, "acme-client", "wrongpass")
	require.ErrorIs(t, err, ErrDownstreamInvalidCreds)

	// Correct login succeeds even if quota later becomes exhausted
	updated.Status = StatusAPIKeyQuotaExhausted
	loginRes, err := svc.Login(ctx, slug, "acme-client", "secretpass1")
	require.NoError(t, err)
	require.NotEmpty(t, loginRes.Token)
	require.Equal(t, "Acme Console", loginRes.Title)

	authedKey, err := svc.AuthenticateSession(ctx, slug, loginRes.Token)
	require.NoError(t, err)
	require.Equal(t, int64(10), authedKey.ID)

	owner := updated.User
	updated.User = nil
	_, err = svc.AuthenticateSession(ctx, slug, loginRes.Token)
	require.ErrorIs(t, err, ErrDownstreamPortalUnavailable)
	updated.User = owner

	// Main user JWT signed with cfg.JWT.Secret directly must NOT authenticate downstream portal
	mainSecretToken, signErr := jwt.NewWithClaims(jwt.SigningMethodHS256, DownstreamJWTClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    downstreamTokenIssuer,
			Audience:  jwt.ClaimStrings{downstreamTokenAudience},
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
		TokenType: downstreamTokenType,
		APIKeyID:  10,
		Slug:      slug,
		CredVer:   updated.DownstreamCredentialVersion,
	}).SignedString([]byte(cfg.JWT.Secret))
	require.NoError(t, signErr)
	_, err = svc.AuthenticateSession(ctx, slug, mainSecretToken)
	require.ErrorIs(t, err, ErrDownstreamTokenInvalid)

	// Password rotation bumps cred_ver and revokes old session immediately
	updated2, err := svc.UpdateDownstreamConfig(ctx, 7, 10, UpdateDownstreamConfigRequest{
		Enabled:        true,
		Title:          "Acme Console",
		Username:       "acme-client",
		Password:       "newpass1234",
		RateMultiplier: 2.0,
		SinceMode:      "keep",
	})
	require.NoError(t, err)
	updated2.User = &User{ID: 7, Status: StatusActive}
	portalRepo.bySlug[slug] = updated2

	_, err = svc.AuthenticateSession(ctx, slug, loginRes.Token)
	require.ErrorIs(t, err, ErrDownstreamTokenInvalid)

	// Inactive owner blocks portal login
	updated2.User.Status = StatusDisabled
	_, err = svc.Login(ctx, slug, "acme-client", "newpass1234")
	require.ErrorIs(t, err, ErrDownstreamPortalUnavailable)
}

func TestDownstreamDualTrackBillingAndSnapshot(t *testing.T) {
	t.Parallel()
	apiKey := &APIKey{
		ID:                       5,
		Quota:                    10.0,
		RateLimit5h:              5.0,
		DownstreamEnabled:        true,
		DownstreamRateMultiplier: 2.5,
	}

	// Owner actual_cost can be 0 (0x group rate), while downstream key still deducts TotalCost * 2.5
	require.InDelta(t, 3.0, apiKeyBillingCost(apiKey, &CostBreakdown{TotalCost: 1.20}), 1e-9)

	// Standard non-downstream key continues using ActualCost
	normalKey := &APIKey{ID: 6, Quota: 10.0, DownstreamEnabled: false}
	require.InDelta(t, 0.24, apiKeyBillingCost(normalKey, &CostBreakdown{TotalCost: 1.20, ActualCost: 0.24}), 1e-9)

	// Charged and uncharged downstream requests both retain their recorded price.
	u := &UsageLog{}
	applyDownstreamUsageLogSnapshot(u, apiKey, 1.20)
	require.NotNil(t, u.DownstreamRateMultiplier)
	require.NotNil(t, u.DownstreamCost)
	require.InDelta(t, 2.5, *u.DownstreamRateMultiplier, 1e-9)
	require.InDelta(t, 3.0, *u.DownstreamCost, 1e-9)

	charityLog := &UsageLog{}
	applyDownstreamUsageLogSnapshot(charityLog, apiKey, 0)
	require.NotNil(t, charityLog.DownstreamCost)
	require.Zero(t, *charityLog.DownstreamCost)
}

func TestDownstreamService_SinceIsolationAndWhitelistMapping(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	since := time.Now().UTC().Add(-2 * time.Hour)
	beforeSince := since.Add(-30 * time.Minute)
	afterSince := since.Add(30 * time.Minute)
	dc := 0.45
	firstByte, write := 45, 0

	usageRepo := &testDownstreamUsageLogRepo{
		logs: map[int64]*UsageLog{
			1: {ID: 1, UserID: 7, APIKeyID: 10, CreatedAt: beforeSince, Model: "upstream-secret-model", RequestedModel: "claude-sonnet-4-5"},
			2: {ID: 2, APIKeyID: 99, CreatedAt: afterSince, Model: "claude-sonnet-4-5"},
			3: {
				ID: 3, UserID: 7, APIKeyID: 10, CreatedAt: afterSince, Model: "upstream-secret-model",
				RequestedModel: "claude-sonnet-4-5", TotalCost: 0.30, ActualCost: 0.05,
				InputCost: 0.20, OutputCost: 0.10, DownstreamCost: &dc,
				UpstreamFirstByteMs: &firstByte, DownstreamWriteMs: &write,
			},
		},
		listLogs: []UsageLog{
			{
				ID: 3, UserID: 7, APIKeyID: 10, CreatedAt: afterSince, Model: "upstream-secret-model",
				RequestedModel: "claude-sonnet-4-5", TotalCost: 0.30, ActualCost: 0.05,
				InputCost: 0.20, OutputCost: 0.10, DownstreamCost: &dc,
				UpstreamFirstByteMs: &firstByte, DownstreamWriteMs: &write,
			},
		},
	}

	key10 := int64(10)
	opsRepo := &testDownstreamOpsRepo{
		detail: &OpsErrorLogDetail{
			OpsErrorLog: OpsErrorLog{
				ID: 77, CreatedAt: beforeSince, APIKeyID: &key10, Model: "upstream-model", RequestedModel: "claude-sonnet-4-5",
			},
			ErrorBody: "rate limited",
		},
	}
	opsSvc := &OpsService{opsRepo: opsRepo}
	svc := NewDownstreamPortalService(nil, nil, &testDownstreamPortalRepo{}, usageRepo, opsSvc, nil, &config.Config{})
	key := &APIKey{ID: 10, UserID: 7, DownstreamSince: &since, DownstreamRateMultiplier: 1.5}

	// Logs before DownstreamSince or belonging to another key are rejected
	_, err := svc.GetLogDetail(ctx, key, 1)
	require.ErrorIs(t, err, ErrUsageLogNotFound)
	_, err = svc.GetLogDetail(ctx, key, 2)
	require.ErrorIs(t, err, ErrUsageLogNotFound)

	item, err := svc.GetLogDetail(ctx, key, 3)
	require.NoError(t, err)
	require.Equal(t, "claude-sonnet-4-5", item.Model)
	require.Equal(t, &firstByte, item.UpstreamFirstByteMs)
	require.Equal(t, &write, item.DownstreamWriteMs)
	require.InDelta(t, 0.45, item.Cost, 1e-9)
	require.InDelta(t, 0.30, item.InputCost, 1e-9)
	require.InDelta(t, 0.15, item.OutputCost, 1e-9)

	// ListLogs clamps StartTime to DownstreamSince
	page, err := svc.ListLogs(ctx, key, pagination.PaginationParams{Page: 1, PageSize: 20}, usagestats.UsageLogFilters{})
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	require.Equal(t, &firstByte, page.Items[0].UpstreamFirstByteMs)
	require.Equal(t, &write, page.Items[0].DownstreamWriteMs)
	require.NotNil(t, usageRepo.lastFilters.StartTime)
	require.True(t, !usageRepo.lastFilters.StartTime.Before(since))

	// Error detail before DownstreamSince is rejected
	_, err = svc.GetErrorDetail(ctx, key, 77)
	require.Error(t, err)
}
