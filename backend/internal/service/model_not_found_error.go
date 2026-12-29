package service

import (
	"net/http"
	"strings"

	"github.com/tidwall/gjson"
)

var upstreamModelNotFoundKeywords = []string{"model not found", "unknown model", "not found"}

func isUpstreamModelNotFoundError(statusCode int, body []byte) bool {
	if statusCode != http.StatusNotFound {
		return false
	}
	return classifyOpenAINotFound(body, "") == openAIModelMissing
}

// A route 404 permits Chat fallback. A missing resource belongs to this request,
// and only an unavailable model can justify a per-model cooldown.
type openAINotFoundKind uint8

const (
	openAIEndpointMissing openAINotFoundKind = iota
	openAIResourceMissing
	openAIModelMissing
)

func classifyOpenAINotFound(body []byte, upstreamMsg string) openAINotFoundKind {
	// Inspect only the error envelope. Echoed request fields can contain unrelated model names.
	root := gjson.ParseBytes(body)
	envelope := root.Get("error")
	if !envelope.IsObject() {
		envelope = root.Get("response.error")
	}
	if !envelope.IsObject() {
		envelope = root.Get("detail")
	}
	if !envelope.IsObject() {
		envelope = root
	}
	code := envelope.Get("code").String()
	if code == "" {
		code = extractUpstreamErrorCode(body)
	}
	for _, field := range []string{code, envelope.Get("type").String()} {
		key := strings.ToLower(strings.TrimSpace(field))
		switch key {
		case "invalid_url", "unknown_url", "url_not_found", "page_not_found", "route_not_found", "endpoint_not_found", "path_not_found", "unknown_endpoint", "unsupported_endpoint":
			return openAIEndpointMissing
		case "model_not_found", "model_not_available", "model_not_found_error", "unsupported_model", "invalid_model", "deploymentnotfound", "deployment_not_found":
			return openAIModelMissing
		case "no_available_channel", "channel_not_found", "no_available_account", "account_not_found":
			return openAIResourceMissing
		}
		if strings.HasSuffix(key, "_not_found") {
			return openAIResourceMissing
		}
	}
	param := strings.ToLower(strings.TrimSpace(envelope.Get("param").String()))
	switch param {
	case "", "url", "path", "endpoint", "route", "model":
	case "input":
		// Retain HK’s existing raw Chat retry for an input shape rejection.
		if !strings.EqualFold(strings.TrimSpace(code), "invalid_type") {
			return openAIResourceMissing
		}
	default:
		return openAIResourceMissing
	}
	msg := envelope.Get("message").String()
	if msg == "" || strings.HasPrefix(strings.TrimSpace(msg), "{") {
		msg = extractUpstreamErrorMessage(body)
	}
	if msg == "" && root.Get("error").Type == gjson.String {
		msg = root.Get("error").String()
	}
	if msg == "" && !gjson.ValidBytes(body) {
		msg = string(body)
	}
	for _, candidate := range []string{msg, upstreamMsg} {
		lower := strings.ToLower(strings.TrimSpace(candidate))
		if lower == "" {
			continue
		}
		if isExplicitEndpointNotFoundMessage(lower) {
			return openAIEndpointMissing
		}
		if isOpenAIModelAvailabilityOrMissingMessage(lower) || strings.HasPrefix(lower, "model:") {
			return openAIModelMissing
		}
		if isOpenAIResourceNotFoundMessage(lower) {
			return openAIResourceMissing
		}
		normalized := normalizeModelNotFoundBody([]byte(lower))
		if strings.Contains(normalized, "model") && containsModelNotFoundKeyword(normalized) {
			return openAIModelMissing
		}
	}
	if param == "model" {
		return openAIModelMissing
	}
	return openAIEndpointMissing
}

func isExplicitEndpointNotFoundMessage(lower string) bool {
	for _, phrase := range []string{
		"invalid url",
		"unknown request url",
		"endpoint not found",
		"route not found",
		"path not found",
		"page not found",
		"cannot post ",
		"no route for",
		"no route matched",
		"unsupported endpoint",
		"unknown endpoint",
		"unknown path",
		"not found: /",
	} {
		if strings.Contains(lower, phrase) {
			return true
		}
	}
	return false
}

func isOpenAIResourceNotFoundMessage(lower string) bool {
	for _, phrase := range []string{
		"no available channel",
		"no available account",
		"no configured account",
		"无可用渠道",
		"无可用账号",
		"模型不存在",
		"不支持该模型",
		"不支持此模型",
		"未找到模型",
		"找不到模型",
	} {
		if strings.Contains(lower, phrase) {
			return true
		}
	}
	if !strings.Contains(lower, "not found") && !strings.Contains(lower, "does not exist") {
		return false
	}
	if strings.Contains(lower, "previous response") || strings.Contains(lower, "previous_response_id") {
		return true
	}
	lower = strings.TrimPrefix(lower, "the ")
	for _, prefix := range []string{
		"response ", "item ", "conversation ", "file ", "container ", "prompt ",
		"vector store ", "assistant ", "thread ", "batch ", "deployment ",
	} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

func isModelNotFoundError(statusCode int, body []byte) bool {
	return isUpstreamModelNotFoundError(statusCode, body) || statusCode == http.StatusNotFound
}

// openAICodexPlanGatedModelPhrase matches the deterministic Codex 400 returned
// when a ChatGPT OAuth account's plan cannot serve the requested model, e.g.
// {"detail":"The 'gpt-5.6-sol' model is not supported when using Codex with a ChatGPT account."}
// The phrase is compared against the normalized body (lowercased, "_"/"-"
// folded to spaces), so it also matches the same message embedded in
// error.message-style payloads.
const openAICodexPlanGatedModelPhrase = "model is not supported when using codex"

// isOpenAICodexPlanGatedModelError reports whether the upstream response is the
// deterministic Codex rejection of a plan-gated model on a ChatGPT account.
// Unlike transient failures, retrying the same account cannot succeed until the
// account's plan changes, so callers should treat it like model-not-found and
// cool the (account, model) pair down instead of re-selecting the account.
func isOpenAICodexPlanGatedModelError(statusCode int, body []byte) bool {
	if statusCode != http.StatusBadRequest {
		return false
	}
	normalized := normalizeModelNotFoundBody(body)
	if normalized == "" {
		return false
	}
	return strings.Contains(normalized, openAICodexPlanGatedModelPhrase)
}

func containsModelNotFoundKeyword(normalizedBody string) bool {
	if normalizedBody == "" {
		return false
	}
	for _, keyword := range upstreamModelNotFoundKeywords {
		if strings.Contains(normalizedBody, keyword) {
			return true
		}
	}
	return false
}

func normalizeModelNotFoundBody(body []byte) string {
	if len(body) == 0 {
		return ""
	}
	normalized := strings.ToLower(string(body))
	normalized = strings.NewReplacer("_", " ", "-", " ", "\n", " ", "\r", " ", "\t", " ").Replace(normalized)
	return strings.Join(strings.Fields(normalized), " ")
}
