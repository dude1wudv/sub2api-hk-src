package service

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

const (
	defaultGrokSafetyRefusalPrice = 0.10
	grokSafetyRefusalKey          = "grok_safety_refusal"
)

func grokSafetyRefusalPrice(group *Group) float64 {
	if group != nil && group.GrokModerationRefusalPrice != nil {
		return *group.GrokModerationRefusalPrice
	}
	return defaultGrokSafetyRefusalPrice
}

// Observe only upstream failures. Successful text may quote a refusal or contain
// the same words as a provider error without making the request billable.
func observeGrokSafetyRefusal(c *gin.Context, account *Account, status int, body []byte) bool {
	if c == nil || account == nil || !account.IsGrok() || !isBillableGrokSafetyRefusal(status, body) {
		return false
	}
	c.Set(grokSafetyRefusalKey, true)
	return true
}

func isBillableGrokSafetyRefusal(status int, body []byte) bool {
	failure := gjson.GetBytes(body, "response.error")
	if !failure.Exists() {
		failure = gjson.GetBytes(body, "error")
	}
	if status == http.StatusOK {
		event := gjson.GetBytes(body, "type").String()
		if event != "error" && event != "response.failed" &&
			gjson.GetBytes(body, "status").String() != "failed" &&
			(!failure.Exists() || gjson.GetBytes(body, "choices.0").Exists()) {
			return false
		}
	} else if status != http.StatusBadRequest && status != http.StatusForbidden && status != http.StatusUnprocessableEntity {
		return false
	}

	code := firstNonEmpty(failure.Get("code").String(), failure.Get("error_code").String(), gjson.GetBytes(body, "code").String())
	kind := firstNonEmpty(failure.Get("type").String(), gjson.GetBytes(body, "error_type").String())
	message := strings.ToLower(strings.TrimSpace(firstNonEmpty(
		failure.Get("message").String(), grokUpstreamErrorMessage(body),
	)))
	if message == "" && status != http.StatusOK && !gjson.ValidBytes(body) {
		message = strings.ToLower(strings.TrimSpace(string(body)))
	}
	if isGrokAccountAccessCode(code) || isGrokAccountAccessCode(kind) || grokAccountAccessMessage(message) ||
		strings.Contains(message, "moderation feature is not available") {
		return false
	}
	if isGrokContentPolicyCode(code) || isGrokContentPolicyCode(kind) || normalizeGrokErrorMarker(code) == "safety_check_type" {
		return true
	}
	// Routing can treat ambiguous policy errors as terminal. Charging requires
	// an explicit content or safety signal in the provider's error message.
	return strings.Contains(message, "failed check: safety_check_type") ||
		grokContentPolicyMessage(message) && (strings.Contains(message, "content policy") ||
			strings.Contains(message, "content moderation") || strings.Contains(message, "is sensitive") ||
			strings.Contains(message, "usage guidelines"))
}

// GrokSafetyRefusalUsage replaces the regular token result once a provider
// refusal is confirmed. It never uses token estimates for the fixed fee.
func GrokSafetyRefusalUsage(c *gin.Context, model string, stream bool) *OpenAIForwardResult {
	if c == nil || !c.GetBool(grokSafetyRefusalKey) {
		return nil
	}
	return &OpenAIForwardResult{
		Model:             model,
		Stream:            stream,
		GrokSafetyRefusal: true,
	}
}

func ClearGrokSafetyRefusal(c *gin.Context) {
	if c != nil && c.GetBool(grokSafetyRefusalKey) {
		c.Set(grokSafetyRefusalKey, false)
	}
}
