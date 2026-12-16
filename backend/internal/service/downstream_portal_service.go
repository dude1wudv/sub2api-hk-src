package service

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"math"
	"math/big"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Wei-Shaw/sub2api/internal/config"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

const (
	downstreamTokenIssuer   = "sub2api-downstream"
	downstreamTokenAudience = "sub2api-downstream"
	downstreamTokenType     = "downstream_portal"
	downstreamTokenTTL      = 12 * time.Hour
	downstreamTokenMaxBytes = 4096
	downstreamSlugLength    = 20
	downstreamSlugAlphabet  = "abcdefghjkmnpqrstuvwxyz23456789"
	downstreamRateMin       = 0.0001
	downstreamRateMax       = 1000.0
)

var (
	ErrDownstreamPortalUnavailable = infraerrors.Forbidden("DOWNSTREAM_PORTAL_UNAVAILABLE", "dedicated downstream portal is unavailable or key is disabled/expired")
	ErrDownstreamInvalidCreds      = infraerrors.Unauthorized("DOWNSTREAM_INVALID_CREDENTIALS", "invalid username or password")
	ErrDownstreamTokenInvalid      = infraerrors.Unauthorized("DOWNSTREAM_TOKEN_INVALID", "invalid or expired downstream session")
)

func downstreamValidationErr(msg string) error {
	return infraerrors.BadRequest("DOWNSTREAM_INVALID_CONFIG", msg)
}

// Precomputed dummy bcrypt hash (cost 10) for constant-time rejection when slug is missing or inactive.
var downstreamDummyBcryptHash = func() []byte {
	h, err := bcrypt.GenerateFromPassword([]byte("sub2api-downstream-dummy-secret-check"), bcrypt.DefaultCost)
	if err != nil {
		return []byte("$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy")
	}
	return h
}()

type DownstreamJWTClaims struct {
	jwt.RegisteredClaims
	TokenType string `json:"token_type"`
	APIKeyID  int64  `json:"api_key_id"`
	Slug      string `json:"slug"`
	CredVer   int    `json:"cred_ver"`
}

type UpdateDownstreamConfigRequest struct {
	Enabled              bool
	Title                string
	Username             string
	Password             string // empty keeps existing password when already configured
	RateMultiplier       float64
	SinceMode            string // "now" | "all_history" | "keep" | "custom"
	Since                *time.Time
	RegenerateSlug       bool
	ResetQuotaAndWindows bool
}

type DownstreamPortalMeta struct {
	Available bool   `json:"available"`
	Title     string `json:"title"`
}

type DownstreamLoginResult struct {
	Token     string `json:"token"`
	ExpiresIn int64  `json:"expires_in"`
	Title     string `json:"title"`
}

type DownstreamQuotaInfo struct {
	Unlimited bool    `json:"unlimited"`
	Limit     float64 `json:"limit"`
	Used      float64 `json:"used"`
	Remaining float64 `json:"remaining"`
	Unit      string  `json:"unit"`
}

type DownstreamRateLimitWindow struct {
	Window    string     `json:"window"`
	Limit     float64    `json:"limit"`
	Used      float64    `json:"used"`
	Remaining float64    `json:"remaining"`
	ResetAt   *time.Time `json:"reset_at,omitempty"`
}

type DownstreamSummaryResponse struct {
	Title              string                      `json:"title"`
	KeyHint            string                      `json:"key_hint"`
	Status             string                      `json:"status"`
	ExpiresAt          *time.Time                  `json:"expires_at,omitempty"`
	DownstreamSince    *time.Time                  `json:"downstream_since,omitempty"`
	ConcurrencyLimit   int                         `json:"concurrency_limit"`
	CurrentConcurrency int                         `json:"current_concurrency"`
	Quota              DownstreamQuotaInfo         `json:"quota"`
	RateLimits         []DownstreamRateLimitWindow `json:"rate_limits"`
	Today              DownstreamPeriodSummary     `json:"today"`
	Total              DownstreamPeriodSummary     `json:"total"`
	Rpm                int64                       `json:"rpm"`
	Tpm                int64                       `json:"tpm"`
	AverageDurationMs  float64                     `json:"average_duration_ms"`
}

type DownstreamAnalyticsResponse struct {
	DownstreamSince *time.Time               `json:"downstream_since,omitempty"`
	RangeSummary    DownstreamRangeSummary   `json:"range_summary"`
	Trend           []DownstreamTrendPoint   `json:"trend"`
	Models          []DownstreamModelStat    `json:"models"`
	Endpoints       []DownstreamEndpointStat `json:"endpoints"`
}

// DownstreamUsageLog is a strictly whitelisted DTO for downstream request rows & detail inspection.
// It physically omits total_cost, actual_cost, rate_multiplier, account_*, group*, channel_id,
// subscription_id, billing_type, and upstream_model/endpoint fields.
type DownstreamUsageLog struct {
	ID                       int64          `json:"id"`
	RequestID                string         `json:"request_id"`
	CreatedAt                time.Time      `json:"created_at"`
	Model                    string         `json:"model"`
	InboundEndpoint          *string        `json:"inbound_endpoint,omitempty"`
	RequestType              string         `json:"request_type"`
	Stream                   bool           `json:"stream"`
	OpenAIWSMode             bool           `json:"openai_ws_mode"`
	NativeCompactionV2       bool           `json:"native_compaction_v2"`
	ReasoningEffort          *string        `json:"reasoning_effort,omitempty"`
	ServiceTier              *string        `json:"service_tier,omitempty"`
	BillingMode              *string        `json:"billing_mode,omitempty"`
	InputTokens              int            `json:"input_tokens"`
	OutputTokens             int            `json:"output_tokens"`
	CacheCreationTokens      int            `json:"cache_creation_tokens"`
	CacheReadTokens          int            `json:"cache_read_tokens"`
	CacheCreation5mTokens    int            `json:"cache_creation_5m_tokens"`
	CacheCreation1hTokens    int            `json:"cache_creation_1h_tokens"`
	ImageInputTokens         int            `json:"image_input_tokens"`
	ImageOutputTokens        int            `json:"image_output_tokens"`
	InputTokensEstimated     bool           `json:"input_tokens_estimated"`
	OutputTokensEstimated    bool           `json:"output_tokens_estimated"`
	CacheReadTokensEstimated bool           `json:"cache_read_tokens_estimated"`
	UsageEstimationReason    string         `json:"usage_estimation_reason,omitempty"`
	CacheTTLOverridden       bool           `json:"cache_ttl_overridden"`
	ImageCount               int            `json:"image_count"`
	ImageSize                *string        `json:"image_size,omitempty"`
	ImageInputSize           *string        `json:"image_input_size,omitempty"`
	ImageOutputSize          *string        `json:"image_output_size,omitempty"`
	ImageSizeSource          *string        `json:"image_size_source,omitempty"`
	ImageSizeBreakdown       map[string]int `json:"image_size_breakdown,omitempty"`
	VideoCount               int            `json:"video_count"`
	VideoResolution          *string        `json:"video_resolution,omitempty"`
	VideoDurationSeconds     *int           `json:"video_duration_seconds,omitempty"`
	LongContextApplied       bool           `json:"long_context_billing_applied"`
	Cost                     float64        `json:"cost"`
	InputCost                float64        `json:"input_cost"`
	OutputCost               float64        `json:"output_cost"`
	CacheCreationCost        float64        `json:"cache_creation_cost"`
	CacheReadCost            float64        `json:"cache_read_cost"`
	ImageInputCost           float64        `json:"image_input_cost"`
	ImageOutputCost          float64        `json:"image_output_cost"`
	DurationMs               *int           `json:"duration_ms,omitempty"`
	FirstTokenMs             *int           `json:"first_token_ms,omitempty"`
	UpstreamFirstByteMs      *int           `json:"upstream_first_byte_ms,omitempty"`
	DownstreamWriteMs        *int           `json:"downstream_write_ms,omitempty"`
	IPAddress                *string        `json:"ip_address,omitempty"`
	UserAgent                *string        `json:"user_agent,omitempty"`
}

type DownstreamUsageLogPage struct {
	Items    []DownstreamUsageLog `json:"items"`
	Total    int64                `json:"total"`
	Page     int                  `json:"page"`
	PageSize int                  `json:"page_size"`
	Pages    int                  `json:"pages"`
}

type DownstreamPortalService struct {
	apiKeyRepo         APIKeyRepository
	apiKeyService      *APIKeyService
	downstreamRepo     DownstreamPortalRepository
	usageLogRepo       UsageLogRepository
	opsService         *OpsService
	concurrencyService *ConcurrencyService
	cfg                *config.Config
}

func NewDownstreamPortalService(
	apiKeyRepo APIKeyRepository,
	apiKeyService *APIKeyService,
	downstreamRepo DownstreamPortalRepository,
	usageLogRepo UsageLogRepository,
	opsService *OpsService,
	concurrencyService *ConcurrencyService,
	cfg *config.Config,
) *DownstreamPortalService {
	return &DownstreamPortalService{
		apiKeyRepo:         apiKeyRepo,
		apiKeyService:      apiKeyService,
		downstreamRepo:     downstreamRepo,
		usageLogRepo:       usageLogRepo,
		opsService:         opsService,
		concurrencyService: concurrencyService,
		cfg:                cfg,
	}
}

func (s *DownstreamPortalService) signingSecret() ([]byte, error) {
	if s == nil || s.cfg == nil || strings.TrimSpace(s.cfg.JWT.Secret) == "" {
		return nil, errors.New("jwt secret not configured")
	}
	mac := hmac.New(sha256.New, []byte(s.cfg.JWT.Secret))
	_, _ = mac.Write([]byte("downstream-portal-v1"))
	return mac.Sum(nil), nil
}

func generateDownstreamSlug() (string, error) {
	b := make([]byte, downstreamSlugLength)
	maxIdx := big.NewInt(int64(len(downstreamSlugAlphabet)))
	for i := range b {
		n, err := rand.Int(rand.Reader, maxIdx)
		if err != nil {
			return "", err
		}
		b[i] = downstreamSlugAlphabet[n.Int64()]
	}
	return string(b), nil
}

func maskAPIKeyHint(rawKey string) string {
	trimmed := strings.TrimSpace(rawKey)
	if len(trimmed) <= 8 {
		return "sk-••••"
	}
	return "sk-••••" + trimmed[len(trimmed)-4:]
}

func maskAPIKeyHintForKey(key *APIKey) string {
	if key == nil {
		return "sk-••••"
	}
	if strings.TrimSpace(key.Key) != "" {
		return maskAPIKeyHint(key.Key)
	}
	if prefix := strings.TrimSpace(key.DisplayPrefix()); prefix != "" {
		return prefix + "••••"
	}
	return "sk-••••"
}

func effectiveDownstreamTitle(key *APIKey) string {
	if key != nil && strings.TrimSpace(key.DownstreamTitle) != "" {
		return strings.TrimSpace(key.DownstreamTitle)
	}
	return "API Usage Console"
}

func isDownstreamKeyEligible(key *APIKey) bool {
	return key != nil && key.User != nil && key.User.IsActive() &&
		(key.Status == StatusActive || key.Status == StatusAPIKeyQuotaExhausted) && key.CanAccessDownstreamPortal()
}

func (s *DownstreamPortalService) UpdateDownstreamConfig(ctx context.Context, userID, keyID int64, req UpdateDownstreamConfigRequest) (*APIKey, error) {
	if s == nil || s.apiKeyRepo == nil || s.downstreamRepo == nil {
		return nil, infraerrors.ServiceUnavailable("DOWNSTREAM_CONFIG_UNAVAILABLE", "Downstream portal configuration is unavailable")
	}

	req.Title = strings.TrimSpace(req.Title)
	if utf8.RuneCountInString(req.Title) > 100 || strings.ContainsRune(req.Title, 0) {
		return nil, downstreamValidationErr("downstream_title must be at most 100 characters")
	}

	req.Username = strings.TrimSpace(req.Username)
	usernameLength := utf8.RuneCountInString(req.Username)
	if (req.Enabled || req.Username != "") && (usernameLength < 3 || usernameLength > 64 || strings.ContainsRune(req.Username, 0)) {
		return nil, downstreamValidationErr("downstream_username must be between 3 and 64 characters")
	}

	if req.RateMultiplier != 0 {
		if math.IsNaN(req.RateMultiplier) || math.IsInf(req.RateMultiplier, 0) || req.RateMultiplier < downstreamRateMin || req.RateMultiplier > downstreamRateMax {
			return nil, downstreamValidationErr("downstream_rate_multiplier must be between 0.0001 and 1000")
		}
	}

	var passwordHash string
	if req.Password != "" {
		if len(req.Password) < 8 || len(req.Password) > 72 {
			return nil, downstreamValidationErr("downstream_password must be between 8 and 72 bytes")
		}
		// Verify ownership before spending CPU on bcrypt and hash before taking the row lock.
		key, err := s.apiKeyRepo.GetByID(ctx, keyID)
		if err != nil {
			return nil, err
		}
		if key.UserID != userID {
			return nil, ErrInsufficientPerms
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
		if err != nil {
			return nil, fmt.Errorf("hash downstream password: %w", err)
		}
		passwordHash = string(hash)
	}

	var key *APIKey
	err := s.downstreamRepo.WithDownstreamKeyLock(ctx, keyID, func(txCtx context.Context, current *APIKey) error {
		if current.UserID != userID {
			return ErrInsufficientPerms
		}
		if current.TeamID != nil {
			return ErrTeamDownstreamNotSupported
		}
		key = current
		return s.applyDownstreamConfig(txCtx, key, req, passwordHash)
	})
	if err != nil {
		return nil, err
	}

	if s.apiKeyService != nil {
		cacheCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		s.apiKeyService.InvalidateAuthCacheForAPIKey(cacheCtx, key)
		if req.ResetQuotaAndWindows && s.apiKeyService.rateLimitCacheInvalid != nil {
			_ = s.apiKeyService.rateLimitCacheInvalid.InvalidateAPIKeyRateLimit(cacheCtx, key.ID)
		}
	}
	return s.apiKeyRepo.GetByID(ctx, key.ID)
}

func (s *DownstreamPortalService) applyDownstreamConfig(ctx context.Context, key *APIKey, req UpdateDownstreamConfigRequest, passwordHash string) error {
	if req.Enabled && passwordHash == "" && key.DownstreamPasswordHash == "" {
		return downstreamValidationErr("downstream_password is required when enabling downstream portal")
	}
	var fields APIKeyUpdateFields
	credVersionChanged := false
	wasEnabled := key.DownstreamEnabled
	originalStatus := key.Status

	if key.DownstreamEnabled != req.Enabled {
		key.DownstreamEnabled = req.Enabled
		fields.DownstreamEnabled = true
		credVersionChanged = true
	}

	if key.DownstreamTitle != req.Title {
		key.DownstreamTitle = req.Title
		fields.DownstreamTitle = true
	}

	if req.RateMultiplier > 0 {
		if key.DownstreamRateMultiplier != req.RateMultiplier {
			key.DownstreamRateMultiplier = req.RateMultiplier
			fields.DownstreamRateMultiplier = true
		}
	} else if key.DownstreamRateMultiplier <= 0 {
		key.DownstreamRateMultiplier = 1.0
		fields.DownstreamRateMultiplier = true
	}

	if req.Username != "" && key.DownstreamUsername != req.Username {
		key.DownstreamUsername = req.Username
		fields.DownstreamUsername = true
		credVersionChanged = true
	}

	if passwordHash != "" {
		key.DownstreamPasswordHash = passwordHash
		fields.DownstreamPasswordHash = true
		credVersionChanged = true
	}

	needSlug := (req.Enabled && (key.DownstreamSlug == nil || strings.TrimSpace(*key.DownstreamSlug) == "")) || req.RegenerateSlug
	if needSlug {
		var newSlug string
		for attempt := 0; attempt < 5; attempt++ {
			candidate, slugErr := generateDownstreamSlug()
			if slugErr != nil {
				return fmt.Errorf("generate downstream slug: %w", slugErr)
			}
			_, lookupErr := s.downstreamRepo.GetKeyByDownstreamSlug(ctx, candidate)
			if lookupErr == nil {
				continue
			}
			if !errors.Is(lookupErr, ErrAPIKeyNotFound) {
				return fmt.Errorf("check downstream slug: %w", lookupErr)
			}
			newSlug = candidate
			break
		}
		if newSlug == "" {
			return errors.New("failed to allocate unique downstream slug")
		}
		key.DownstreamSlug = &newSlug
		fields.DownstreamSlug = true
		if req.RegenerateSlug {
			credVersionChanged = true
		}
	}

	sinceMode := strings.ToLower(strings.TrimSpace(req.SinceMode))
	if sinceMode == "" {
		if !wasEnabled && req.Enabled {
			sinceMode = "now"
		} else {
			sinceMode = "keep"
		}
	}
	now := time.Now().UTC()
	switch sinceMode {
	case "now":
		key.DownstreamSince = &now
		fields.DownstreamSince = true
	case "all_history":
		key.DownstreamSince = nil
		fields.DownstreamSince = true
	case "custom":
		if req.Since == nil {
			return downstreamValidationErr("downstream_since is required when since_mode is custom")
		}
		t := req.Since.UTC()
		key.DownstreamSince = &t
		fields.DownstreamSince = true
	case "keep":
		// Keep existing DownstreamSince as-is
	default:
		return downstreamValidationErr("invalid since_mode")
	}

	if credVersionChanged {
		if key.DownstreamCredentialVersion < 1 {
			key.DownstreamCredentialVersion = 1
		}
		key.DownstreamCredentialVersion++
		fields.DownstreamCredentialVersion = true
	}

	if req.ResetQuotaAndWindows {
		key.QuotaUsed = 0
		fields.QuotaUsed = true
		if key.Status == StatusAPIKeyQuotaExhausted && !key.IsExpired() {
			key.Status = StatusActive
		}
		key.Usage5h = 0
		key.Usage1d = 0
		key.Usage7d = 0
		key.Window5hStart = nil
		key.Window1dStart = nil
		key.Window7dStart = nil
		fields.RateLimitUsage = true
	}

	if key.Status != originalStatus {
		fields.Status = true
	}

	if err := s.apiKeyRepo.Update(ctx, key, fields); err != nil {
		return fmt.Errorf("update downstream config: %w", err)
	}
	return nil
}

func (s *DownstreamPortalService) GetPublicMeta(ctx context.Context, slug string) DownstreamPortalMeta {
	if s == nil || s.downstreamRepo == nil {
		return DownstreamPortalMeta{Available: false}
	}
	key, err := s.downstreamRepo.GetKeyByDownstreamSlug(ctx, slug)
	if err != nil || !isDownstreamKeyEligible(key) {
		return DownstreamPortalMeta{Available: false}
	}
	return DownstreamPortalMeta{
		Available: true,
		Title:     effectiveDownstreamTitle(key),
	}
}

func (s *DownstreamPortalService) Login(ctx context.Context, slug, username, password string) (*DownstreamLoginResult, error) {
	normalizedUser := strings.TrimSpace(username)
	usernameLength := utf8.RuneCountInString(normalizedUser)
	if usernameLength < 3 || usernameLength > 64 || len(password) < 8 || len(password) > 72 {
		return nil, ErrDownstreamInvalidCreds
	}
	if s == nil || s.downstreamRepo == nil {
		return nil, infraerrors.ServiceUnavailable("DOWNSTREAM_AUTH_UNAVAILABLE", "Downstream portal temporarily unavailable")
	}
	key, err := s.downstreamRepo.GetKeyByDownstreamSlug(ctx, slug)
	if err != nil && !errors.Is(err, ErrAPIKeyNotFound) {
		return nil, fmt.Errorf("look up downstream login: %w", err)
	}
	if !isDownstreamKeyEligible(key) {
		_ = bcrypt.CompareHashAndPassword(downstreamDummyBcryptHash, []byte(password))
		return nil, ErrDownstreamPortalUnavailable
	}

	userMatch := subtle.ConstantTimeCompare([]byte(normalizedUser), []byte(key.DownstreamUsername)) == 1
	passErr := bcrypt.CompareHashAndPassword([]byte(key.DownstreamPasswordHash), []byte(password))
	if !userMatch || passErr != nil {
		return nil, ErrDownstreamInvalidCreds
	}

	token, err := s.issueToken(key)
	if err != nil {
		return nil, fmt.Errorf("issue downstream token: %w", err)
	}
	return &DownstreamLoginResult{
		Token:     token,
		ExpiresIn: int64(downstreamTokenTTL.Seconds()),
		Title:     effectiveDownstreamTitle(key),
	}, nil
}

func (s *DownstreamPortalService) issueToken(key *APIKey) (string, error) {
	secret, err := s.signingSecret()
	if err != nil {
		return "", err
	}
	if key == nil || key.DownstreamSlug == nil {
		return "", errors.New("missing downstream slug")
	}
	now := time.Now().UTC()
	claims := DownstreamJWTClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    downstreamTokenIssuer,
			Audience:  jwt.ClaimStrings{downstreamTokenAudience},
			Subject:   fmt.Sprintf("downstream:%d", key.ID),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(downstreamTokenTTL)),
		},
		TokenType: downstreamTokenType,
		APIKeyID:  key.ID,
		Slug:      *key.DownstreamSlug,
		CredVer:   key.DownstreamCredentialVersion,
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(secret)
}

func (s *DownstreamPortalService) ValidateToken(rawToken string) (*DownstreamJWTClaims, error) {
	if len(rawToken) > downstreamTokenMaxBytes {
		return nil, ErrDownstreamTokenInvalid
	}
	secret, err := s.signingSecret()
	if err != nil {
		return nil, ErrDownstreamTokenInvalid
	}
	token, err := jwt.ParseWithClaims(
		rawToken,
		&DownstreamJWTClaims{},
		func(t *jwt.Token) (any, error) {
			if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
			}
			return secret, nil
		},
		jwt.WithIssuer(downstreamTokenIssuer),
		jwt.WithAudience(downstreamTokenAudience),
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(),
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
	)
	if err != nil || !token.Valid {
		return nil, ErrDownstreamTokenInvalid
	}
	claims, ok := token.Claims.(*DownstreamJWTClaims)
	if !ok || claims.TokenType != downstreamTokenType || claims.APIKeyID <= 0 || claims.Slug == "" ||
		claims.IssuedAt == nil || claims.Subject != fmt.Sprintf("downstream:%d", claims.APIKeyID) {
		return nil, ErrDownstreamTokenInvalid
	}
	return claims, nil
}

func (s *DownstreamPortalService) AuthenticateSession(ctx context.Context, slug, rawToken string) (*APIKey, error) {
	claims, err := s.ValidateToken(rawToken)
	if err != nil {
		return nil, err
	}
	if subtle.ConstantTimeCompare([]byte(strings.TrimSpace(slug)), []byte(claims.Slug)) != 1 {
		return nil, ErrDownstreamTokenInvalid
	}
	if s.downstreamRepo == nil {
		return nil, ErrDownstreamPortalUnavailable
	}
	key, err := s.downstreamRepo.GetKeyByDownstreamSlug(ctx, claims.Slug)
	if err != nil && !errors.Is(err, ErrAPIKeyNotFound) {
		return nil, fmt.Errorf("look up downstream session: %w", err)
	}
	if key == nil || key.ID != claims.APIKeyID {
		return nil, ErrDownstreamTokenInvalid
	}
	if !isDownstreamKeyEligible(key) {
		return nil, ErrDownstreamPortalUnavailable
	}
	if key.DownstreamCredentialVersion != claims.CredVer {
		return nil, ErrDownstreamTokenInvalid
	}
	return key, nil
}

func (s *DownstreamPortalService) GetSummary(ctx context.Context, key *APIKey) (*DownstreamSummaryResponse, error) {
	if key == nil || s.downstreamRepo == nil {
		return nil, ErrDownstreamPortalUnavailable
	}
	stats, err := s.downstreamRepo.GetDownstreamKeySummaryStats(ctx, key.ID, key.DownstreamSince, key.EffectiveDownstreamRateMultiplier())
	if err != nil {
		return nil, err
	}

	quotaUsed := key.QuotaUsed
	usage5h := key.EffectiveUsage5h()
	usage1d := key.EffectiveUsage1d()
	usage7d := key.EffectiveUsage7d()
	win5hStart := key.Window5hStart
	win1dStart := key.Window1dStart
	win7dStart := key.Window7dStart

	if s.apiKeyService != nil {
		if rl, rlErr := s.apiKeyService.GetRateLimitData(ctx, key.ID); rlErr == nil && rl != nil {
			quotaUsed = rl.QuotaUsed
			usage5h = rl.EffectiveUsage5h()
			usage1d = rl.EffectiveUsage1d()
			usage7d = rl.EffectiveUsage7d()
			win5hStart = rl.Window5hStart
			win1dStart = rl.Window1dStart
			win7dStart = rl.Window7dStart
		}
	}

	var currentConcurrency int
	if s.concurrencyService != nil {
		counts, _, _ := s.concurrencyService.GetAPIKeyConcurrencySnapshot(ctx, []int64{key.ID})
		currentConcurrency = counts[key.ID]
	}

	quotaInfo := DownstreamQuotaInfo{
		Unlimited: key.Quota <= 0,
		Limit:     key.Quota,
		Used:      quotaUsed,
		Unit:      "USD",
	}
	if key.Quota > 0 {
		quotaInfo.Remaining = math.Max(0, key.Quota-quotaUsed)
	}

	rateLimits := make([]DownstreamRateLimitWindow, 0, 3)
	appendWindow := func(name string, limit, used float64, start *time.Time, duration time.Duration) {
		if limit <= 0 {
			return
		}
		entry := DownstreamRateLimitWindow{
			Window:    name,
			Limit:     limit,
			Used:      used,
			Remaining: math.Max(0, limit-used),
		}
		if start != nil && !IsWindowExpired(start, duration) {
			resetAt := start.Add(duration)
			entry.ResetAt = &resetAt
		}
		rateLimits = append(rateLimits, entry)
	}
	appendWindow("5h", key.RateLimit5h, usage5h, win5hStart, RateLimitWindow5h)
	appendWindow("1d", key.RateLimit1d, usage1d, win1dStart, RateLimitWindow1d)
	appendWindow("7d", key.RateLimit7d, usage7d, win7dStart, RateLimitWindow7d)

	status := key.Status
	if key.Quota > 0 && quotaUsed >= key.Quota {
		status = StatusAPIKeyQuotaExhausted
	}

	return &DownstreamSummaryResponse{
		Title:              effectiveDownstreamTitle(key),
		KeyHint:            maskAPIKeyHintForKey(key),
		Status:             status,
		ExpiresAt:          key.ExpiresAt,
		DownstreamSince:    key.DownstreamSince,
		ConcurrencyLimit:   key.ConcurrencyLimit,
		CurrentConcurrency: currentConcurrency,
		Quota:              quotaInfo,
		RateLimits:         rateLimits,
		Today:              stats.Today,
		Total:              stats.Total,
		Rpm:                stats.Rpm,
		Tpm:                stats.Tpm,
		AverageDurationMs:  stats.AverageDurationMs,
	}, nil
}

func clampDownstreamRange(since *time.Time, startTime, endTime time.Time) (time.Time, time.Time, bool) {
	if since != nil && startTime.Before(*since) {
		startTime = *since
	}
	if !endTime.After(startTime) {
		return startTime, endTime, false
	}
	return startTime, endTime, true
}

func (s *DownstreamPortalService) GetAnalytics(ctx context.Context, key *APIKey, startTime, endTime time.Time, granularity string) (*DownstreamAnalyticsResponse, error) {
	if key == nil || s.downstreamRepo == nil {
		return nil, ErrDownstreamPortalUnavailable
	}
	effectiveStart, effectiveEnd, valid := clampDownstreamRange(key.DownstreamSince, startTime, endTime)
	if !valid {
		return &DownstreamAnalyticsResponse{
			DownstreamSince: key.DownstreamSince,
			Trend:           []DownstreamTrendPoint{},
			Models:          []DownstreamModelStat{},
			Endpoints:       []DownstreamEndpointStat{},
		}, nil
	}
	mult := key.EffectiveDownstreamRateMultiplier()
	rangeSummary, endpoints, err := s.downstreamRepo.GetDownstreamKeyRangeStats(ctx, key.ID, effectiveStart, effectiveEnd, mult)
	if err != nil {
		return nil, err
	}
	trend, err := s.downstreamRepo.GetDownstreamKeyTrend(ctx, key.ID, effectiveStart, effectiveEnd, granularity, mult)
	if err != nil {
		return nil, err
	}
	models, err := s.downstreamRepo.GetDownstreamKeyModels(ctx, key.ID, effectiveStart, effectiveEnd, mult)
	if err != nil {
		return nil, err
	}
	return &DownstreamAnalyticsResponse{
		DownstreamSince: key.DownstreamSince,
		RangeSummary:    *rangeSummary,
		Trend:           trend,
		Models:          models,
		Endpoints:       endpoints,
	}, nil
}

func (s *DownstreamPortalService) ListLogs(ctx context.Context, key *APIKey, params pagination.PaginationParams, filters usagestats.UsageLogFilters) (*DownstreamUsageLogPage, error) {
	if key == nil || s.usageLogRepo == nil {
		return nil, ErrDownstreamPortalUnavailable
	}
	var effectiveStart *time.Time
	if filters.StartTime != nil {
		t := *filters.StartTime
		effectiveStart = &t
	}
	if key.DownstreamSince != nil && (effectiveStart == nil || effectiveStart.Before(*key.DownstreamSince)) {
		t := *key.DownstreamSince
		effectiveStart = &t
	}
	if effectiveStart != nil && filters.EndTime != nil && !filters.EndTime.After(*effectiveStart) {
		return &DownstreamUsageLogPage{
			Items:    []DownstreamUsageLog{},
			Total:    0,
			Page:     params.Page,
			PageSize: params.Limit(),
			Pages:    0,
		}, nil
	}

	scopedFilters := usagestats.UsageLogFilters{
		UserID:             key.UserID,
		APIKeyID:           key.ID,
		RequestID:          strings.TrimSpace(filters.RequestID),
		Model:              strings.TrimSpace(filters.Model),
		ModelFilterSource:  usagestats.ModelSourceRequestedOnly,
		RequestType:        filters.RequestType,
		Stream:             filters.Stream,
		NativeCompactionV2: filters.NativeCompactionV2,
		BillingMode:        strings.TrimSpace(filters.BillingMode),
		StartTime:          effectiveStart,
		EndTime:            filters.EndTime,
		ExactTotal:         true,
	}
	logs, pageRes, err := s.usageLogRepo.ListWithFilters(ctx, params, scopedFilters)
	if err != nil {
		return nil, err
	}
	fallbackMult := key.EffectiveDownstreamRateMultiplier()
	items := make([]DownstreamUsageLog, 0, len(logs))
	for i := range logs {
		items = append(items, toDownstreamUsageLog(&logs[i], fallbackMult))
	}
	var total int64
	var pages int
	if pageRes != nil {
		total = pageRes.Total
		pages = pageRes.Pages
	}
	return &DownstreamUsageLogPage{
		Items:    items,
		Total:    total,
		Page:     params.Page,
		PageSize: params.Limit(),
		Pages:    pages,
	}, nil
}

func (s *DownstreamPortalService) GetLogDetail(ctx context.Context, key *APIKey, logID int64) (*DownstreamUsageLog, error) {
	if key == nil || s.usageLogRepo == nil || logID <= 0 {
		return nil, ErrUsageLogNotFound
	}
	record, err := s.usageLogRepo.GetByID(ctx, logID)
	if err != nil {
		return nil, err
	}
	if record == nil || record.APIKeyID != key.ID || record.UserID != key.UserID {
		return nil, ErrUsageLogNotFound
	}
	if key.DownstreamSince != nil && record.CreatedAt.Before(*key.DownstreamSince) {
		return nil, ErrUsageLogNotFound
	}
	item := toDownstreamUsageLog(record, key.EffectiveDownstreamRateMultiplier())
	return &item, nil
}

func (s *DownstreamPortalService) ListErrors(ctx context.Context, key *APIKey, filter *OpsErrorLogFilter) (*DownstreamErrorRequestList, error) {
	if key == nil || s.opsService == nil {
		return &DownstreamErrorRequestList{Items: []*DownstreamErrorRequest{}, Page: 1, PageSize: 20}, nil
	}
	return s.opsService.ListDownstreamErrorRequests(ctx, key.ID, key.DownstreamSince, filter)
}

func (s *DownstreamPortalService) GetErrorDetail(ctx context.Context, key *APIKey, errorID int64) (*DownstreamErrorRequestDetail, error) {
	if key == nil || s.opsService == nil {
		return nil, infraerrors.NotFound("OPS_ERROR_NOT_FOUND", "ops error log not found")
	}
	return s.opsService.GetDownstreamErrorRequestDetail(ctx, key.ID, key.DownstreamSince, errorID)
}

func toDownstreamUsageLog(u *UsageLog, fallbackMultiplier float64) DownstreamUsageLog {
	displayModel := strings.TrimSpace(u.RequestedModel)
	if displayModel == "" {
		displayModel = "unknown"
	}
	cost, mult := u.EffectiveDownstreamCost(fallbackMultiplier)
	// Scale component costs proportionally to match downstream_cost.
	// When TotalCost == 0 or special fixed fees apply, scale by mult directly.
	scale := mult
	if u.TotalCost > 0 && u.DownstreamCost != nil {
		scale = *u.DownstreamCost / u.TotalCost
	}
	return DownstreamUsageLog{
		ID:                       u.ID,
		RequestID:                u.RequestID,
		CreatedAt:                u.CreatedAt,
		Model:                    displayModel,
		InboundEndpoint:          u.InboundEndpoint,
		RequestType:              u.EffectiveRequestType().String(),
		Stream:                   u.Stream,
		OpenAIWSMode:             u.OpenAIWSMode,
		NativeCompactionV2:       u.NativeCompactionV2,
		ReasoningEffort:          u.ReasoningEffort,
		ServiceTier:              u.ServiceTier,
		BillingMode:              u.BillingMode,
		InputTokens:              u.InputTokens,
		OutputTokens:             u.OutputTokens,
		CacheCreationTokens:      u.CacheCreationTokens,
		CacheReadTokens:          u.CacheReadTokens,
		CacheCreation5mTokens:    u.CacheCreation5mTokens,
		CacheCreation1hTokens:    u.CacheCreation1hTokens,
		ImageInputTokens:         u.ImageInputTokens,
		ImageOutputTokens:        u.ImageOutputTokens,
		InputTokensEstimated:     u.InputTokensEstimated,
		OutputTokensEstimated:    u.OutputTokensEstimated,
		CacheReadTokensEstimated: u.CacheReadTokensEstimated,
		UsageEstimationReason:    u.UsageEstimationReason,
		CacheTTLOverridden:       u.CacheTTLOverridden,
		ImageCount:               u.ImageCount,
		ImageSize:                u.ImageSize,
		ImageInputSize:           u.ImageInputSize,
		ImageOutputSize:          u.ImageOutputSize,
		ImageSizeSource:          u.ImageSizeSource,
		ImageSizeBreakdown:       u.ImageSizeBreakdown,
		VideoCount:               u.VideoCount,
		VideoResolution:          u.VideoResolution,
		VideoDurationSeconds:     u.VideoDurationSeconds,
		LongContextApplied:       u.LongContextBillingApplied,
		Cost:                     cost,
		InputCost:                u.InputCost * scale,
		OutputCost:               u.OutputCost * scale,
		CacheCreationCost:        u.CacheCreationCost * scale,
		CacheReadCost:            u.CacheReadCost * scale,
		ImageInputCost:           u.ImageInputCost * scale,
		ImageOutputCost:          u.ImageOutputCost * scale,
		DurationMs:               u.DurationMs,
		FirstTokenMs:             u.FirstTokenMs,
		UpstreamFirstByteMs:      u.UpstreamFirstByteMs,
		DownstreamWriteMs:        u.DownstreamWriteMs,
		IPAddress:                u.IPAddress,
		UserAgent:                u.UserAgent,
	}
}
