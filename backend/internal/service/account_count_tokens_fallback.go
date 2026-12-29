package service

import (
	"bytes"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/gin-gonic/gin"
)

// CountTokensRateLimitFallbackExtraKey is the accounts.extra key controlling
// per-account fallback behavior for Anthropic /v1/messages/count_tokens when
// upstream enforces strict rate limits (HTTP 429) or when local-only estimation
// is desired.
const (
	CountTokensRateLimitFallbackExtraKey      = "count_tokens_rate_limit_fallback"
	CountTokensRateLimitFallbackOff           = "off"
	CountTokensRateLimitFallbackLocalEstimate = "local_estimate"
	CountTokensRateLimitFallbackReturn404     = "return_404"
	CountTokensRateLimitFallbackLocalOnly     = "local_only"
)

// ValidateCountTokensRateLimitFallbackExtra validates and canonicalizes
// optional extra["count_tokens_rate_limit_fallback"].
func ValidateCountTokensRateLimitFallbackExtra(extra map[string]any) error {
	if extra == nil {
		return nil
	}
	raw, exists := extra[CountTokensRateLimitFallbackExtraKey]
	if !exists {
		return nil
	}
	if raw == nil {
		extra[CountTokensRateLimitFallbackExtraKey] = CountTokensRateLimitFallbackOff
		return nil
	}
	str, ok := raw.(string)
	if !ok {
		return infraerrors.BadRequest(
			"INVALID_COUNT_TOKENS_RATE_LIMIT_FALLBACK",
			"count_tokens_rate_limit_fallback must be one of: off, local_estimate, return_404, local_only",
		)
	}
	normalized := strings.TrimSpace(strings.ToLower(str))
	switch normalized {
	case "", CountTokensRateLimitFallbackOff:
		extra[CountTokensRateLimitFallbackExtraKey] = CountTokensRateLimitFallbackOff
		return nil
	case CountTokensRateLimitFallbackLocalEstimate,
		CountTokensRateLimitFallbackReturn404,
		CountTokensRateLimitFallbackLocalOnly:
		extra[CountTokensRateLimitFallbackExtraKey] = normalized
		return nil
	default:
		return infraerrors.BadRequest(
			"INVALID_COUNT_TOKENS_RATE_LIMIT_FALLBACK",
			"count_tokens_rate_limit_fallback must be one of: off, local_estimate, return_404, local_only",
		)
	}
}

// GetCountTokensRateLimitFallbackMode 返回 Anthropic API Key 账号在
// /v1/messages/count_tokens 遇到上游 429 限流（或强制本地估算）时的降级模式。
// 仅对 Anthropic API Key 账号生效；字段缺失或非法时回落 off（原样转发上游）。
func (a *Account) GetCountTokensRateLimitFallbackMode() string {
	if a == nil || a.Platform != PlatformAnthropic || a.Type != AccountTypeAPIKey || a.Extra == nil {
		return CountTokensRateLimitFallbackOff
	}
	raw, ok := a.Extra[CountTokensRateLimitFallbackExtraKey].(string)
	if !ok {
		return CountTokensRateLimitFallbackOff
	}
	switch strings.TrimSpace(strings.ToLower(raw)) {
	case CountTokensRateLimitFallbackLocalEstimate:
		return CountTokensRateLimitFallbackLocalEstimate
	case CountTokensRateLimitFallbackReturn404:
		return CountTokensRateLimitFallbackReturn404
	case CountTokensRateLimitFallbackLocalOnly:
		return CountTokensRateLimitFallbackLocalOnly
	default:
		return CountTokensRateLimitFallbackOff
	}
}

const (
	defaultCountTokensRateLimitHold    = 30 * time.Second
	minCountTokensRateLimitHold        = 15 * time.Second
	maxCountTokensRateLimitHold        = 60 * time.Second
	maxCountTokensRateLimitGuardStates = 1024
	countTokensFastScanThresholdBytes  = 256 << 10
)

var countTokensRateLimit countTokensRateLimitGuard

// countTokensRateLimitGuard tracks short per-account in-memory cooldowns
// strictly for /v1/messages/count_tokens fallback modes so high-frequency token
// counting probes do not hammer rate-limited upstreams on every request. It
// never modifies account schedulability, circuit breakers, or /v1/messages.
type countTokensRateLimitGuard struct {
	mu       sync.Mutex
	cooldown map[int64]time.Time
	count    atomic.Int32
	now      func() time.Time
}

func (g *countTokensRateLimitGuard) currentTime() time.Time {
	if g != nil && g.now != nil {
		return g.now()
	}
	return time.Now()
}

func (g *countTokensRateLimitGuard) isCoolingDown(accountID int64) bool {
	if g == nil || accountID <= 0 || g.count.Load() == 0 {
		return false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.cooldown) == 0 {
		return false
	}
	until, ok := g.cooldown[accountID]
	if !ok {
		return false
	}
	if !g.currentTime().Before(until) {
		delete(g.cooldown, accountID)
		g.count.Store(int32(len(g.cooldown)))
		return false
	}
	return true
}

func (g *countTokensRateLimitGuard) noteRateLimited(accountID int64, headers http.Header) time.Duration {
	if g == nil || accountID <= 0 {
		return 0
	}
	now := g.currentTime()
	dur := parseCountTokensRetryAfter(headers, now)
	until := now.Add(dur)

	g.mu.Lock()
	defer g.mu.Unlock()
	if g.cooldown == nil {
		g.cooldown = make(map[int64]time.Time)
	}
	if prev, exists := g.cooldown[accountID]; exists {
		if until.After(prev) {
			g.cooldown[accountID] = until
			return dur
		}
		if prev.After(now) {
			return prev.Sub(now)
		}
		g.cooldown[accountID] = until
		return dur
	}
	if len(g.cooldown) >= maxCountTokensRateLimitGuardStates {
		for id, exp := range g.cooldown {
			if !now.Before(exp) {
				delete(g.cooldown, id)
			}
		}
		if len(g.cooldown) >= maxCountTokensRateLimitGuardStates {
			var evictID int64
			var earliest time.Time
			first := true
			for id, exp := range g.cooldown {
				if first || exp.Before(earliest) {
					evictID = id
					earliest = exp
					first = false
				}
			}
			if !first {
				delete(g.cooldown, evictID)
			}
		}
	}
	g.cooldown[accountID] = until
	g.count.Store(int32(len(g.cooldown)))
	return dur
}

// parseCountTokensRetryAfter parses only HTTP Retry-After headers (never body)
// and clamps to [15s, 60s], defaulting to 30s.
func parseCountTokensRetryAfter(headers http.Header, now time.Time) time.Duration {
	if headers == nil {
		return defaultCountTokensRateLimitHold
	}
	raw := strings.TrimSpace(headers.Get("Retry-After"))
	if raw == "" {
		return defaultCountTokensRateLimitHold
	}
	var dur time.Duration
	if secs, err := strconv.Atoi(raw); err == nil {
		if secs <= 0 {
			return defaultCountTokensRateLimitHold
		}
		if secs >= int(maxCountTokensRateLimitHold/time.Second) {
			return maxCountTokensRateLimitHold
		}
		dur = time.Duration(secs) * time.Second
	} else if errors.Is(err, strconv.ErrRange) {
		if strings.HasPrefix(raw, "-") {
			return defaultCountTokensRateLimitHold
		}
		return maxCountTokensRateLimitHold
	} else if retryAt, err := http.ParseTime(raw); err == nil {
		dur = retryAt.Sub(now)
		if dur <= 0 {
			return defaultCountTokensRateLimitHold
		}
	} else {
		return defaultCountTokensRateLimitHold
	}
	if dur < minCountTokensRateLimitHold {
		return minCountTokensRateLimitHold
	}
	if dur > maxCountTokensRateLimitHold {
		return maxCountTokensRateLimitHold
	}
	return dur
}

func estimateAnthropicCountTokensFallback(body []byte) int {
	// Bound tokenization cost on large media payloads. HK strips opaque media
	// and signatures before estimating the visible request fields.
	if len(body) > countTokensFastScanThresholdBytes || bytes.Contains(body, []byte(`"base64"`)) {
		return max(1, balancePreauthorizationTokensFromBytes(len(sanitizeIncompleteInput(body))))
	}
	estimated, _ := EstimateAnthropicCountTokens(body)
	return max(1, max(estimated, estimateRequestInputTokens(body)))
}

// Called after request validation, and again before any 429 scheduling side effects.
func (s *GatewayService) countTokensFallback(c *gin.Context, account *Account, body []byte, resp *http.Response, responseBody []byte) bool {
	mode := account.GetCountTokensRateLimitFallbackMode()
	if mode == CountTokensRateLimitFallbackOff {
		return false
	}
	if resp == nil {
		if mode != CountTokensRateLimitFallbackLocalOnly && !countTokensRateLimit.isCoolingDown(account.ID) {
			return false
		}
	} else {
		if resp.StatusCode != http.StatusTooManyRequests || IsUpstreamFinancialError(resp.StatusCode, responseBody) {
			return false
		}
		countTokensRateLimit.noteRateLimited(account.ID, resp.Header)
	}
	if mode == CountTokensRateLimitFallbackReturn404 {
		s.countTokensError(c, http.StatusNotFound, "not_found_error", "count_tokens endpoint is temporarily rate limited by upstream")
	} else {
		c.JSON(http.StatusOK, gin.H{"input_tokens": estimateAnthropicCountTokensFallback(body)})
	}
	return true
}
