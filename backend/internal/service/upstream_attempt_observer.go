package service

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"sync/atomic"
	"syscall"
)

// UpstreamAttemptObserver 观察每一次对上游账号发起的 HTTP 尝试的结果（重试的每一次都算一次）。
type UpstreamAttemptObserver interface {
	ObserveUpstreamAttempt(ctx context.Context, accountID int64, statusCode int, err error)
}

// UpstreamAttemptBodyPeekLimit 是传输层为改判而预读的响应体上限（字节）。
const UpstreamAttemptBodyPeekLimit = 8 << 10

// UpstreamAttemptBodyObserver 是观察者的可选扩展：个别状态码要看响应体前缀才能分对类
// （Anthropic 的组织禁用 400、Grok 的内容安全 403、Antigravity 的容量不足 503）。
type UpstreamAttemptBodyObserver interface {
	UpstreamAttemptObserver
	WantsAttemptBody(ctx context.Context, accountID int64, statusCode int) bool
	ObserveUpstreamAttemptBody(ctx context.Context, accountID int64, statusCode int, err error, bodyPrefix []byte)
}

// UpstreamAttemptObservable 由可以挂观察者的 HTTPUpstream 实现（repository 里的真实传输层）。
type UpstreamAttemptObservable interface {
	SetAttemptObserver(UpstreamAttemptObserver)
}

type attemptOutcome uint8

const (
	attemptIgnored attemptOutcome = iota
	attemptOK
	attemptFailed
)

func classifyUpstreamAttempt(ctxErr error, statusCode int, err error) attemptOutcome {
	if err != nil {
		if ctxErr != nil || errors.Is(err, context.Canceled) || isLocalResourceError(err) {
			return attemptIgnored
		}
		return attemptFailed
	}
	if statusCode <= 0 {
		return attemptIgnored
	}
	if isUpstreamFailureStatus(statusCode) {
		return attemptFailed
	}
	return attemptOK
}

func attemptBodyRefinable(platform string, statusCode int) bool {
	switch statusCode {
	case http.StatusBadRequest:
		return platform == "" || platform == PlatformAnthropic
	case http.StatusForbidden:
		return platform == "" || platform == PlatformGrok
	case http.StatusServiceUnavailable:
		return platform == "" || platform == PlatformAntigravity
	}
	return false
}

func refineAttemptOutcome(outcome attemptOutcome, platform string, statusCode int, body []byte) attemptOutcome {
	switch outcome {
	case attemptOK:
		return refineOKAttempt(platform, statusCode, body)
	case attemptFailed:
		return refineFailedAttempt(platform, statusCode, body)
	default:
		return outcome
	}
}

var (
	anthropicOrgDisabledMarker  = []byte("organization has been disabled")
	modelCapacityExhaustedBytes = []byte("MODEL_CAPACITY_EXHAUSTED")
	grokSafetyMarkers           = [][]byte{
		[]byte("content_policy_violation"),
		[]byte("violates our safety"),
		[]byte("safety policy"),
		[]byte("content moderation"),
	}
)

func refineOKAttempt(platform string, statusCode int, body []byte) attemptOutcome {
	if statusCode == http.StatusBadRequest &&
		(platform == "" || platform == PlatformAnthropic) &&
		isAnthropicOrganizationDisabledBody(body) {
		return attemptFailed
	}
	return attemptOK
}

func isAnthropicOrganizationDisabledBody(body []byte) bool {
	return containsFoldASCII(body, anthropicOrgDisabledMarker)
}

func isGrokContentPolicyBody(body []byte) bool {
	for _, marker := range grokSafetyMarkers {
		if containsFoldASCII(body, marker) {
			return true
		}
	}
	return false
}

func containsFoldASCII(haystack, lowerNeedle []byte) bool {
	n := len(lowerNeedle)
	if n == 0 {
		return true
	}
	if len(haystack) < n {
		return false
	}
	first := lowerNeedle[0]
	limit := len(haystack) - n
	for i := 0; i <= limit; i++ {
		c := haystack[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != first {
			continue
		}
		matched := true
		for j := 1; j < n; j++ {
			cb := haystack[i+j]
			if cb >= 'A' && cb <= 'Z' {
				cb += 'a' - 'A'
			}
			if cb != lowerNeedle[j] {
				matched = false
				break
			}
		}
		if matched {
			return true
		}
	}
	return false
}

func refineFailedAttempt(platform string, statusCode int, body []byte) attemptOutcome {
	switch statusCode {
	case http.StatusForbidden:
		if (platform == "" || platform == PlatformGrok) && isGrokContentPolicyBody(body) {
			return attemptOK
		}
	case http.StatusServiceUnavailable:
		if (platform == "" || platform == PlatformAntigravity) && bytes.Contains(body, modelCapacityExhaustedBytes) {
			return attemptIgnored
		}
	}
	return attemptFailed
}

func isUpstreamFailureStatus(status int) bool {
	switch status {
	case http.StatusUnauthorized, http.StatusPaymentRequired, http.StatusForbidden,
		http.StatusProxyAuthRequired, http.StatusTooManyRequests:
		return true
	case http.StatusNotImplemented, http.StatusHTTPVersionNotSupported:
		return false
	}
	return status >= 500 && status <= 599
}

func isLocalResourceError(err error) bool {
	return errors.Is(err, syscall.EMFILE) ||
		errors.Is(err, syscall.ENFILE) ||
		errors.Is(err, syscall.ENOBUFS) ||
		errors.Is(err, syscall.EADDRNOTAVAIL) ||
		errors.Is(err, syscall.ENOMEM)
}

// upstreamErrorPrivacyEnabled controls egress financial/relay error sanitization (default true).
var upstreamErrorPrivacyEnabled atomic.Bool

func init() {
	upstreamErrorPrivacyEnabled.Store(true)
}

// SetUpstreamErrorPrivacyEnabled toggles egress upstream error privacy sanitization.
func SetUpstreamErrorPrivacyEnabled(enabled bool) {
	upstreamErrorPrivacyEnabled.Store(enabled)
}

// IsUpstreamErrorPrivacyEnabled reports whether egress upstream error privacy sanitization is enabled.
func IsUpstreamErrorPrivacyEnabled() bool {
	return upstreamErrorPrivacyEnabled.Load()
}
