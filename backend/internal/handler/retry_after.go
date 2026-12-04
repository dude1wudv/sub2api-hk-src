package handler

import (
	"math"
	"math/rand/v2"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
)

type retryAfterKind uint8

const (
	retryAfterNone retryAfterKind = iota
	retryAfterUserLimit
	retryAfterNoCapacity
)

const (
	retryAfterUserLimitMin      = 1
	retryAfterUserLimitMax      = 3
	retryAfterNoCapacityMin     = 3
	retryAfterNoCapacityMax     = 10
	retryAfterCooldownJitterMin = 1
	retryAfterCooldownJitterMax = 5
	retryAfterCooldownCap       = 30
)

var (
	gatewayRetryAfterEnabled atomic.Bool
	circuitRecoveryHint      atomic.Pointer[func() (time.Duration, bool)]
)

func init() {
	gatewayRetryAfterEnabled.Store(true)
}

type circuitRecoveryHinter interface {
	CircuitRecoveryIn() (time.Duration, bool)
}

func registerCircuitRecoveryHint(svc any) {
	if hinter, ok := svc.(circuitRecoveryHinter); ok {
		fn := hinter.CircuitRecoveryIn
		circuitRecoveryHint.Store(&fn)
	}
}

func setGatewayRetryAfterEnabled(enabled bool) {
	gatewayRetryAfterEnabled.Store(enabled)
}

func circuitRecoveryIn() (time.Duration, bool) {
	if fn := circuitRecoveryHint.Load(); fn != nil {
		return (*fn)()
	}
	return 0, false
}

func isQuotaLimitMarker(v string) bool {
	switch v {
	case "rate_limit_exceeded", "API_KEY_QUOTA_EXHAUSTED", "insufficient_quota":
		return true
	}
	return false
}

func classifyGatewayRetryAfter(status int, errType, code, message string) retryAfterKind {
	switch status {
	case http.StatusServiceUnavailable:
		return retryAfterNoCapacity
	case http.StatusTooManyRequests:
		if isQuotaLimitMarker(errType) || isQuotaLimitMarker(code) {
			return retryAfterNone
		}
		if strings.HasPrefix(message, "No available accounts") || strings.Contains(message, "currently rate-limited") {
			return retryAfterNoCapacity
		}
		if strings.HasPrefix(message, "Too many pending requests") || strings.Contains(strings.ToLower(message), "concurrency") {
			return retryAfterUserLimit
		}
	}
	return retryAfterNone
}

func randRetryAfterSeconds(lo, hi int) int {
	if hi <= lo {
		return lo
	}
	return lo + rand.IntN(hi-lo+1) //nolint:gosec // G404: jitter does not require crypto rand
}

func gatewayRetryAfterSeconds(kind retryAfterKind) int {
	switch kind {
	case retryAfterUserLimit:
		return randRetryAfterSeconds(retryAfterUserLimitMin, retryAfterUserLimitMax)
	case retryAfterNoCapacity:
		if remaining, ok := circuitRecoveryIn(); ok && remaining > 0 {
			secs := int(math.Ceil(remaining.Seconds())) + randRetryAfterSeconds(retryAfterCooldownJitterMin, retryAfterCooldownJitterMax)
			return min(secs, retryAfterCooldownCap)
		}
		return randRetryAfterSeconds(retryAfterNoCapacityMin, retryAfterNoCapacityMax)
	}
	return 0
}

func setGatewayRetryAfter(c *gin.Context, status int, errType, code, message string) {
	if c == nil || !gatewayRetryAfterEnabled.Load() {
		return
	}
	if c.Writer.Written() || c.Writer.Header().Get("Retry-After") != "" {
		return
	}
	kind := classifyGatewayRetryAfter(status, errType, code, message)
	if kind == retryAfterNone {
		return
	}
	if secs := gatewayRetryAfterSeconds(kind); secs > 0 {
		c.Header("Retry-After", strconv.Itoa(secs))
	}
}

// setRetryAfterOnBudgetExhausted5xx sets a 5-10s Retry-After header when a
// request's retry budget is exhausted on a 5xx upstream error and the upstream
// did not supply its own Retry-After header.
func setRetryAfterOnBudgetExhausted5xx(c *gin.Context, status int, budgetExhausted bool) {
	if c == nil || !budgetExhausted || status < http.StatusInternalServerError {
		return
	}
	s := currentRetryGuard()
	if !gatewayRetryAfterEnabled.Load() || !s.retryAfterEnabled {
		return
	}
	if c.Writer.Written() || c.Writer.Header().Get("Retry-After") != "" {
		return
	}
	lo, hi := s.retryAfterMinSeconds, s.retryAfterMaxSeconds
	if lo <= 0 || hi <= 0 {
		lo, hi = 5, 10
	}
	if hi > 10 {
		hi = 10
	}
	if lo > hi {
		lo = hi
	}
	if secs := randRetryAfterSeconds(lo, hi); secs > 0 {
		c.Header("Retry-After", strconv.Itoa(secs))
	}
}
