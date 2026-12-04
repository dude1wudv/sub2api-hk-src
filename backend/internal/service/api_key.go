package service

import (
	"math"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ip"
)

// API Key status constants
const (
	StatusAPIKeyActive         = "active"
	StatusAPIKeyDisabled       = "disabled"
	StatusAPIKeyQuotaExhausted = "quota_exhausted"
	StatusAPIKeyExpired        = "expired"
)

// Rate limit window durations
const (
	RateLimitWindow5h = 5 * time.Hour
	RateLimitWindow1d = 24 * time.Hour
	RateLimitWindow7d = 7 * 24 * time.Hour
)

// IsWindowExpired returns true if the window starting at windowStart has exceeded the given duration.
// A nil windowStart is treated as expired — no initialized window means any accumulated usage is stale.
func IsWindowExpired(windowStart *time.Time, duration time.Duration) bool {
	return windowStart == nil || time.Since(*windowStart) >= duration
}

type APIKey struct {
	TeamID                *int64
	Team                  *APIKeyTeamContext
	TeamMember            *APIKeyTeamMemberContext
	ID                    int64
	UserID                int64
	Key                   string
	KeyHash               string `json:"-"`
	KeyPrefix             string
	KeyCipher             string `json:"-"`
	PreserveManagedSecret bool   `json:"-"`
	HasSealedSecret       bool
	Name                  string
	RoutingGroupIDs       []int64
	GroupID               *int64
	Status                string
	IPWhitelist           []string
	IPBlacklist           []string
	// 预编译的 IP 规则，用于认证热路径避免重复 ParseIP/ParseCIDR。
	CompiledIPWhitelist         *ip.CompiledIPRules `json:"-"`
	CompiledIPBlacklist         *ip.CompiledIPRules `json:"-"`
	LastUsedAt                  *time.Time
	LastUsedIP                  *string
	CreatedAt                   time.Time
	UpdatedAt                   time.Time
	User                        *User
	Group                       *Group
	AnthropicCacheTTLMode       string
	ConcurrencyLimit            int
	CurrentWaiting              int
	CurrentConcurrency          int
	CurrentConcurrencyStatus    string
	CurrentConcurrencyUpdatedAt *time.Time

	// Quota fields
	Quota     float64    // Quota limit in USD (0 = unlimited)
	QuotaUsed float64    // Used quota amount
	ExpiresAt *time.Time // Expiration time (nil = never expires)

	// Rate limit fields
	RateLimit5h   float64    // Rate limit in USD per 5h (0 = unlimited)
	RateLimit1d   float64    // Rate limit in USD per 1d (0 = unlimited)
	RateLimit7d   float64    // Rate limit in USD per 7d (0 = unlimited)
	Usage5h       float64    // Used amount in current 5h window
	Usage1d       float64    // Used amount in current 1d window
	Usage7d       float64    // Used amount in current 7d window
	Window5hStart *time.Time // Start of current 5h window
	Window1dStart *time.Time // Start of current 1d window
	Window7dStart *time.Time // Start of current 7d window

	// Downstream portal fields
	DownstreamEnabled           bool
	DownstreamSlug              *string
	DownstreamTitle             string
	DownstreamUsername          string
	DownstreamPasswordHash      string `json:"-"`
	DownstreamCredentialVersion int
	DownstreamRateMultiplier    float64
	DownstreamSince             *time.Time
}

// EnsureKeyHash derives KeyHash and KeyPrefix from plaintext Key when missing.
func (k *APIKey) EnsureKeyHash() {
	if k == nil || k.Key == "" {
		return
	}
	if k.KeyHash == "" {
		k.KeyHash = HashAPIKey(k.Key)
	}
	if k.KeyPrefix == "" {
		k.KeyPrefix = APIKeyPrefixFromPlaintext(k.Key)
	}
}

// DisplayPrefix returns the persisted prefix or derives it from plaintext Key.
func (k *APIKey) DisplayPrefix() string {
	if k == nil {
		return ""
	}
	if k.KeyPrefix != "" {
		return k.KeyPrefix
	}
	return APIKeyPrefixFromPlaintext(k.Key)
}

// MaskedKey returns a non-secret masked key label for list/detail display.
func (k *APIKey) MaskedKey() string {
	if k == nil {
		return ""
	}
	return MaskAPIKeyPrefix(k.DisplayPrefix())
}

// AuthCacheIdentifier returns KeyHash when available, falling back to plaintext Key for legacy rows.
func (k *APIKey) AuthCacheIdentifier() string {
	if k == nil {
		return ""
	}
	if k.KeyHash != "" {
		return k.KeyHash
	}
	return k.Key
}

func (k *APIKey) IsActive() bool {
	return k.Status == StatusActive
}

// HasRateLimits returns true if any rate limit window is configured
func (k *APIKey) HasRateLimits() bool {
	return k.RateLimit5h > 0 || k.RateLimit1d > 0 || k.RateLimit7d > 0
}

// IsExpired checks if the API key has expired
func (k *APIKey) IsExpired() bool {
	if k.ExpiresAt == nil {
		return false
	}
	return time.Now().After(*k.ExpiresAt)
}

// IsQuotaExhausted checks if the API key quota is exhausted
func (k *APIKey) IsQuotaExhausted() bool {
	if k.Quota <= 0 {
		return false // unlimited
	}
	return k.QuotaUsed >= k.Quota
}

// GetQuotaRemaining returns remaining quota (-1 for unlimited)
func (k *APIKey) GetQuotaRemaining() float64 {
	if k.Quota <= 0 {
		return -1 // unlimited
	}
	remaining := k.Quota - k.QuotaUsed
	if remaining < 0 {
		return 0
	}
	return remaining
}

// GetDaysUntilExpiry returns days until expiry (-1 for never expires)
func (k *APIKey) GetDaysUntilExpiry() int {
	if k.ExpiresAt == nil {
		return -1 // never expires
	}
	duration := time.Until(*k.ExpiresAt)
	if duration < 0 {
		return 0
	}
	return int(duration.Hours() / 24)
}

// EffectiveUsage5h returns the 5h window usage, or 0 if the window has expired.
func (k *APIKey) EffectiveUsage5h() float64 {
	if IsWindowExpired(k.Window5hStart, RateLimitWindow5h) {
		return 0
	}
	return k.Usage5h
}

// EffectiveUsage1d returns the 1d window usage, or 0 if the window has expired.
func (k *APIKey) EffectiveUsage1d() float64 {
	if IsWindowExpired(k.Window1dStart, RateLimitWindow1d) {
		return 0
	}
	return k.Usage1d
}

// EffectiveUsage7d returns the 7d window usage, or 0 if the window has expired.
func (k *APIKey) EffectiveUsage7d() float64 {
	if IsWindowExpired(k.Window7dStart, RateLimitWindow7d) {
		return 0
	}
	return k.Usage7d
}

// EffectiveDownstreamRateMultiplier returns the downstream billing multiplier (> 0), defaulting to 1.0.
func (k *APIKey) EffectiveDownstreamRateMultiplier() float64 {
	if k == nil || k.DownstreamRateMultiplier <= 0 || math.IsNaN(k.DownstreamRateMultiplier) || math.IsInf(k.DownstreamRateMultiplier, 0) {
		return 1.0
	}
	return k.DownstreamRateMultiplier
}

// BlocksDirectUsageLookup protects credentials already handed out to downstream users.
func (k *APIKey) BlocksDirectUsageLookup() bool {
	return k != nil && (k.DownstreamEnabled || k.DownstreamSlug != nil)
}

// CanAccessDownstreamPortal reports whether the key is eligible to sign in and view the downstream portal.
// Disabled and expired keys are blocked; quota_exhausted keys remain allowed so downstream users can view bills.
func (k *APIKey) CanAccessDownstreamPortal() bool {
	if k == nil || !k.DownstreamEnabled {
		return false
	}
	if k.DownstreamSlug == nil || strings.TrimSpace(*k.DownstreamSlug) == "" {
		return false
	}
	if strings.TrimSpace(k.DownstreamUsername) == "" || k.DownstreamPasswordHash == "" {
		return false
	}
	if k.Status == StatusAPIKeyDisabled || k.Status == StatusAPIKeyExpired || k.IsExpired() {
		return false
	}
	return true
}

// CandidateGroupIDs returns the ordered bound group IDs for this key (smart routing list or single group).
func (k *APIKey) CandidateGroupIDs() []int64 {
	if k == nil {
		return nil
	}
	if len(k.RoutingGroupIDs) > 0 {
		out := make([]int64, 0, len(k.RoutingGroupIDs))
		seen := make(map[int64]struct{}, len(k.RoutingGroupIDs))
		for _, id := range k.RoutingGroupIDs {
			if id <= 0 {
				continue
			}
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}
			out = append(out, id)
		}
		if len(out) > 0 {
			return out
		}
	}
	if k.GroupID != nil && *k.GroupID > 0 {
		return []int64{*k.GroupID}
	}
	return nil
}

// RouteMode reports "none", "single", or "smart".
func (k *APIKey) RouteMode() string {
	ids := k.CandidateGroupIDs()
	switch len(ids) {
	case 0:
		return "none"
	case 1:
		if len(k.RoutingGroupIDs) > 1 {
			return "smart"
		}
		return "single"
	default:
		return "smart"
	}
}

// APIKeyListFilters holds optional filtering parameters for listing API keys.
type APIKeyListFilters struct {
	Search   string
	Status   string
	GroupID  *int64 // nil=不筛选, 0=无分组, >0=指定分组
	KeyScope string // ""|"all"|"downstream"|"self"
}

// APIKeyTeamContext carries cached team metadata on a team-scoped API key.
type APIKeyTeamContext struct {
	ID                 int64
	Name               string
	Status             string
	OwnerUserID        int64
	Balance            float64
	DailyLimitUSD      *float64
	DailyUsageUSD      float64
	DailyWindowStart   *time.Time
	MonthlyLimitUSD    *float64
	MonthlyUsageUSD    float64
	MonthlyWindowStart *time.Time
}

// IsActive reports whether the team exists and is active.
func (t *APIKeyTeamContext) IsActive() bool {
	return t != nil && t.ID > 0 && t.Status == TeamStatusActive
}

// EffectiveDailyUsage returns the current 24h team usage, or 0 if expired.
func (t *APIKeyTeamContext) EffectiveDailyUsage() float64 {
	if t == nil || IsWindowExpired(t.DailyWindowStart, RateLimitWindow1d) {
		return 0
	}
	return t.DailyUsageUSD
}

// EffectiveMonthlyUsage returns the current 30d team usage, or 0 if expired.
func (t *APIKeyTeamContext) EffectiveMonthlyUsage() float64 {
	if t == nil || IsWindowExpired(t.MonthlyWindowStart, 30*24*time.Hour) {
		return 0
	}
	return t.MonthlyUsageUSD
}

// IsBudgetExhausted reports whether the team has reached its daily or monthly spend limit.
func (t *APIKeyTeamContext) IsBudgetExhausted() bool {
	if t == nil {
		return false
	}
	if t.DailyLimitUSD != nil && *t.DailyLimitUSD > 0 && t.EffectiveDailyUsage() >= *t.DailyLimitUSD {
		return true
	}
	if t.MonthlyLimitUSD != nil && *t.MonthlyLimitUSD > 0 && t.EffectiveMonthlyUsage() >= *t.MonthlyLimitUSD {
		return true
	}
	return false
}

// APIKeyTeamMemberContext carries cached membership metadata for the creator of a team key.
type APIKeyTeamMemberContext struct {
	ID         int64
	Role       string
	Status     string
	QuotaLimit float64
	QuotaUsed  float64
}

// IsActive reports whether the team membership exists and is active.
func (m *APIKeyTeamMemberContext) IsActive() bool {
	return m != nil && m.ID > 0 && m.Status == TeamMemberStatusActive
}

// IsQuotaExhausted reports whether the member's quota limit (when > 0) is exhausted.
func (m *APIKeyTeamMemberContext) IsQuotaExhausted() bool {
	if m == nil || m.QuotaLimit <= 0 {
		return false
	}
	return m.QuotaUsed >= m.QuotaLimit
}
