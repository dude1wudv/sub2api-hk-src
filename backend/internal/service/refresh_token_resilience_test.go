package service

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

type resilientRefreshCacheStub struct {
	mu         sync.Mutex
	tokens     map[string]*RefreshTokenData
	families   map[string]map[string]struct{}
	failNext   bool
	consumeErr error
}

func newResilientRefreshCacheStub() *resilientRefreshCacheStub {
	return &resilientRefreshCacheStub{
		tokens:   make(map[string]*RefreshTokenData),
		families: make(map[string]map[string]struct{}),
	}
}

func (s *resilientRefreshCacheStub) StoreRefreshToken(_ context.Context, tokenHash string, data *RefreshTokenData, _ time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failNext {
		s.failNext = false
		return ErrServiceUnavailable
	}
	cp := *data
	s.tokens[tokenHash] = &cp
	return nil
}

func (s *resilientRefreshCacheStub) GetRefreshToken(_ context.Context, tokenHash string) (*RefreshTokenData, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.tokens[tokenHash]
	if !ok {
		return nil, ErrRefreshTokenNotFound
	}
	cp := *d
	return &cp, nil
}

func (s *resilientRefreshCacheStub) DeleteRefreshToken(_ context.Context, tokenHash string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.tokens, tokenHash)
	return nil
}

func (s *resilientRefreshCacheStub) ConsumeRefreshToken(_ context.Context, tokenHash string) (*RefreshTokenData, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.tokens[tokenHash]
	if !ok {
		return nil, ErrRefreshTokenNotFound
	}
	cp := *d
	delete(s.tokens, tokenHash)
	return &cp, nil
}

func (s *resilientRefreshCacheStub) ConsumeRefreshTokenToTombstone(_ context.Context, tokenHash string, tombstone *RefreshTokenData, _ time.Duration) (RefreshConsumeOutcome, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.consumeErr != nil {
		return RefreshConsumeMissing, s.consumeErr
	}
	d, ok := s.tokens[tokenHash]
	if !ok {
		return RefreshConsumeMissing, nil
	}
	if d.Consumed {
		return RefreshConsumeAlready, nil
	}
	cp := *tombstone
	s.tokens[tokenHash] = &cp
	return RefreshConsumeWon, nil
}

func (s *resilientRefreshCacheStub) ReserveLeewayReissue(_ context.Context, tokenHash string, maxReissues int) (RefreshLeewayOutcome, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.tokens[tokenHash]
	if !ok {
		return RefreshLeewayMissing, 0, nil
	}
	if !d.Consumed {
		return RefreshLeewayNotConsumed, 0, nil
	}
	if d.LeewayReissues >= maxReissues {
		return RefreshLeewayCapped, maxReissues, nil
	}
	d.LeewayReissues++
	return RefreshLeewayReserved, d.LeewayReissues, nil
}

func (s *resilientRefreshCacheStub) DeleteUserRefreshTokens(_ context.Context, _ int64) error {
	return nil
}

func (s *resilientRefreshCacheStub) DeleteTokenFamily(_ context.Context, familyID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for h := range s.families[familyID] {
		delete(s.tokens, h)
	}
	delete(s.families, familyID)
	return nil
}

func (s *resilientRefreshCacheStub) AddToUserTokenSet(_ context.Context, _ int64, _ string, _ time.Duration) error {
	return nil
}

func (s *resilientRefreshCacheStub) AddToFamilyTokenSet(_ context.Context, familyID, tokenHash string, _ time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.families[familyID] == nil {
		s.families[familyID] = make(map[string]struct{})
	}
	s.families[familyID][tokenHash] = struct{}{}
	return nil
}

func (s *resilientRefreshCacheStub) GetUserTokenHashes(_ context.Context, _ int64) ([]string, error) {
	return nil, nil
}

func (s *resilientRefreshCacheStub) GetFamilyTokenHashes(_ context.Context, familyID string) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, 0, len(s.families[familyID]))
	for h := range s.families[familyID] {
		out = append(out, h)
	}
	return out, nil
}

func (s *resilientRefreshCacheStub) IsTokenInFamily(_ context.Context, familyID, tokenHash string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.families[familyID][tokenHash]
	return ok, nil
}

type resilientAuthUserRepoStub struct {
	UserRepository
	user *User
}

func (s *resilientAuthUserRepoStub) GetByID(_ context.Context, _ int64) (*User, error) {
	return s.user, nil
}

func newTestResilientAuthService(cache RefreshTokenCache) (*AuthService, *User) {
	user := &User{ID: 7, Email: "u@example.com", Role: RoleUser, Status: StatusActive, TokenVersion: 1}
	cfg := &config.Config{
		JWT: config.JWTConfig{
			Secret:                 "0123456789abcdef0123456789abcdef",
			ExpireHour:             24,
			RefreshTokenExpireDays: 30,
			SessionMaxLifetimeDays: 90,
			RefreshLeewaySeconds:   30,
			SessionBindingMode:     SessionBindingModeLoose,
		},
	}
	svc := NewAuthService(nil, &resilientAuthUserRepoStub{user: user}, nil, cache, cfg, nil, nil, nil, nil, nil, nil, nil, nil)
	return svc, user
}

func TestRefreshTokenIssueBeforeConsumeAndLeewayRetry(t *testing.T) {
	cache := newResilientRefreshCacheStub()
	svc, user := newTestResilientAuthService(cache)

	ctx := WithSessionBinding(context.Background(), &SessionBinding{
		IP:        "203.0.113.10",
		UserAgent: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) Chrome/130.0.0.0 Safari/537.36",
	})

	pair1, err := svc.GenerateTokenPair(ctx, user, "")
	require.NoError(t, err)

	// Failure while issuing new token leaves old token intact (issue-before-consume).
	cache.failNext = true
	_, err = svc.RefreshTokenPair(ctx, pair1.RefreshToken)
	require.Error(t, err)

	// Retry with same old token succeeds.
	pair2, err := svc.RefreshTokenPair(ctx, pair1.RefreshToken)
	require.NoError(t, err)
	require.NotEqual(t, pair1.RefreshToken, pair2.RefreshToken)

	// Simulated lost response: same client retries old token within 30s leeway -> succeeds without revoking family!
	ctxUpgradedUA := WithSessionBinding(context.Background(), &SessionBinding{
		IP:        "203.0.113.42", // same /24 subnet
		UserAgent: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) Chrome/131.0.0.0 Safari/537.36",
	})
	pair3, err := svc.RefreshTokenPair(ctxUpgradedUA, pair1.RefreshToken)
	require.NoError(t, err)
	require.NotEmpty(t, pair3.RefreshToken)

	// Different client (e.g. Firefox on Windows) replaying the consumed token revokes the entire family.
	attackerCtx := WithSessionBinding(context.Background(), &SessionBinding{
		IP:        "198.51.100.99",
		UserAgent: "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:130.0) Gecko/20100101 Firefox/130.0",
	})
	_, err = svc.RefreshTokenPair(attackerCtx, pair1.RefreshToken)
	require.ErrorIs(t, err, ErrRefreshTokenReused)

	// After family revocation, even pair2 is rejected.
	_, err = svc.RefreshTokenPair(ctx, pair2.RefreshToken)
	require.Error(t, err)
}

func TestRefreshTokenAbsoluteSessionLifetimeEnforced(t *testing.T) {
	cache := newResilientRefreshCacheStub()
	svc, user := newTestResilientAuthService(cache)
	ctx := context.Background()

	pair, err := svc.GenerateTokenPair(ctx, user, "")
	require.NoError(t, err)

	// Backdate SessionStartedAt beyond 90 days.
	h := hashToken(pair.RefreshToken)
	cache.mu.Lock()
	cache.tokens[h].SessionStartedAt = time.Now().Add(-91 * 24 * time.Hour)
	cache.mu.Unlock()

	_, err = svc.RefreshTokenPair(ctx, pair.RefreshToken)
	require.ErrorIs(t, err, ErrRefreshTokenExpired)
}

func TestRefreshTokenRotationRequiresConfirmedConsumption(t *testing.T) {
	cache := newResilientRefreshCacheStub()
	svc, user := newTestResilientAuthService(cache)
	ctx := context.Background()

	initial, err := svc.GenerateTokenPair(ctx, user, "")
	require.NoError(t, err)

	cache.consumeErr = ErrServiceUnavailable
	replacement, err := svc.RefreshTokenPair(ctx, initial.RefreshToken)
	require.ErrorIs(t, err, ErrServiceUnavailable)
	require.Nil(t, replacement)
	require.Len(t, cache.tokens, 1)

	cache.consumeErr = nil
	replacement, err = svc.RefreshTokenPair(ctx, initial.RefreshToken)
	require.NoError(t, err)
	require.NotEmpty(t, replacement.RefreshToken)
}

func TestCoarseSessionBindingMatchesNetworkAndVersionDrift(t *testing.T) {
	b1 := &SessionBinding{
		IP:        "203.0.113.10",
		UserAgent: "Mozilla/5.0 (iPhone; CPU iPhone OS 17_5 like Mac OS X) AppleWebKit/605.1.15 Mobile/15E148 Safari/604.1",
	}
	// WiFi (IPv4) -> Cellular (IPv6) + iOS minor upgrade stays valid under loose mode.
	b2 := &SessionBinding{
		IP:        "2001:db8:abcd::12",
		UserAgent: "Mozilla/5.0 (iPhone; CPU iPhone OS 17_6 like Mac OS X) AppleWebKit/605.1.15 Mobile/15E148 Safari/604.1",
	}
	require.Equal(t, BindingMatchedAcrossIPFamily, b2.Match(SessionBindingModeLoose, b1.Hash(), b1.CoarseFingerprint()))
	require.Equal(t, BindingMismatch, b2.Match(SessionBindingModeStrict, b1.Hash(), b1.CoarseFingerprint()))
	require.True(t, b2.ClientFamilyMatches(b1.CoarseFingerprint()))
	require.False(t, b2.ClientFamilyMatches(""))

	// Different client family is still rejected even in loose mode.
	b3 := &SessionBinding{
		IP:        "203.0.113.10",
		UserAgent: "curl/8.5.0",
	}
	require.Equal(t, BindingMismatch, b3.Match(SessionBindingModeLoose, b1.Hash(), b1.CoarseFingerprint()))
}
