package service

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/xai"
	"github.com/tidwall/gjson"
)

func isChatCompletionPayload(root gjson.Result, rawChat bool) bool {
	if strings.HasPrefix(root.Get("type").String(), "response.") {
		return false
	}
	switch root.Get("object").String() {
	case "chat.completion", "chat.completion.chunk":
		return true
	case "":
		return rawChat || root.Get("choices").IsArray()
	}
	return false
}

// A reported zero overrides the other protocol's counter. Null is missing.
func chatUsageCount(value gjson.Result, fallback int) int {
	if n, ok := streamOutputUsageTokenCount(value); ok {
		return n
	}
	return max(fallback, 0)
}

// An explicit cache_write_tokens owns the count, even when null or negative.
func chatCacheWriteTokens(details gjson.Result, fallback int) int {
	if write := details.Get("cache_write_tokens"); write.Exists() {
		return chatUsageCount(write, 0)
	}
	return chatUsageCount(details.Get("cache_creation_tokens"), fallback)
}

// Bucket details can split an existing write charge, never create a second one.
func setChatCacheWriteBuckets(usage *OpenAIUsage, fiveMinute, oneHour int) {
	if usage.CacheCreationInputTokens > 0 && fiveMinute <= usage.CacheCreationInputTokens &&
		oneHour == usage.CacheCreationInputTokens-fiveMinute {
		usage.CacheCreation5mTokens = fiveMinute
		usage.CacheCreation1hTokens = oneHour
	}
}

func sanitizeChatUsageLine(line string, rawChat bool) string {
	payload, ok := extractOpenAISSEDataLine(line)
	if !ok || !strings.Contains(payload, `"usage"`) || !chatUsageNeedsCheck(payload) {
		return line
	}
	body := []byte(payload)
	clean := sanitizeChatUsageJSON(body, rawChat)
	if bytes.Equal(clean, body) {
		return line
	}
	return line[:len(line)-len(payload)] + string(clean)
}

func chatUsageNeedsCheck(raw string) bool {
	for _, key := range []string{`"input_tokens`, `"output_tokens`, `"text_tokens"`, `"usage_`, `"billing_usage"`, `"claude_`, `"anthropic_usage"`, `\u`} {
		if strings.Contains(raw, key) {
			return true
		}
	}
	return strings.Count(raw, `"prompt_tokens"`) > 1 || strings.Count(raw, `"completion_tokens"`) > 1 ||
		strings.Count(raw, `"total_tokens"`) > 1
}

func sanitizeChatUsageSSEBody(body string) string {
	if !strings.Contains(body, `"usage"`) {
		return body
	}
	var out strings.Builder
	start, offset := 0, 0
	for line := range strings.SplitAfterSeq(body, "\n") {
		if clean := sanitizeChatUsageLine(line, false); clean != line {
			_, _ = out.WriteString(body[start:offset])
			_, _ = out.WriteString(clean)
			start = offset + len(line)
		}
		offset += len(line)
	}
	if start == 0 {
		return body
	}
	_, _ = out.WriteString(body[start:])
	return out.String()
}

// Only replace the usage value. Preserve the message, SSE framing and vendor
// extensions, including large numeric IDs, byte for byte outside that value.
func sanitizeChatUsageJSON(body []byte, rawChat bool) []byte {
	payload := bytes.TrimPrefix(body, []byte("\xef\xbb\xbf"))
	root := parseRawJSONView(payload)
	if root.Get("object").String() == "response" || strings.HasPrefix(root.Get("type").String(), "response.") {
		return body
	}
	envelope := root
	if !root.Get("usage").IsObject() {
		envelope = root.Get("data")
	}
	if !isChatCompletionPayload(envelope, rawChat) {
		return body
	}
	usage := envelope.Get("usage")
	if !usage.IsObject() || !chatUsageNeedsCheck(usage.Raw) || !gjson.ValidBytes(payload) {
		return body
	}
	prompt, hasPrompt := streamOutputUsageTokenCount(usage.Get("prompt_tokens"))
	completion, hasCompletion := streamOutputUsageTokenCount(usage.Get("completion_tokens"))
	fields, changed := chatUsageFields(usage)
	for name := range fields {
		drop := strings.HasPrefix(name, "claude_cache_creation_")
		switch name {
		case "usage_semantic", "usage_source", "billing_usage", "claude_usage", "anthropic_usage":
			drop = true
		case "input_tokens":
			drop = hasPrompt || usage.Get(name).Type == gjson.Null
		case "output_tokens":
			drop = hasCompletion || usage.Get(name).Type == gjson.Null
		case "input_tokens_details":
			drop = hasPrompt || usage.Get("prompt_tokens_details").IsObject() || usage.Get(name).Type == gjson.Null
		case "output_tokens_details":
			drop = hasCompletion || usage.Get("completion_tokens_details").IsObject() || usage.Get(name).Type == gjson.Null
		}
		if drop {
			delete(fields, name)
			changed = true
		}
	}
	for _, name := range []string{"prompt_tokens_details", "completion_tokens_details"} {
		value := usage.Get(name)
		if !value.IsObject() || !value.Get("text_tokens").Exists() {
			continue
		}
		var text int
		switch {
		case name == "prompt_tokens_details" && hasPrompt:
			text = remainingChatText(prompt, value, "cached_tokens", "audio_tokens", "image_tokens", "video_tokens")
			write := chatCacheWriteTokens(value, 0)
			if write > 0 && write <= text && int(value.Get("text_tokens").Int()) == text-write {
				text -= write
			}
		case name == "completion_tokens_details" && hasCompletion:
			total := int64(0)
			if hasPrompt {
				total = usage.Get("total_tokens").Int()
			}
			text = completionTextTokens(value, prompt, completion, total)
		default:
			continue
		}
		details, duplicate := chatUsageFields(value)
		expected := strconv.Itoa(text)
		if !duplicate && string(details["text_tokens"]) == expected {
			continue
		}
		details["text_tokens"] = json.RawMessage(expected)
		encoded, err := json.Marshal(details)
		if err != nil {
			return body
		}
		fields[name] = encoded
		changed = true
	}
	if !changed {
		return body
	}
	replacement, err := json.Marshal(fields)
	if err != nil {
		return body
	}
	start := len(body) - len(payload) + usage.Index
	out := make([]byte, 0, len(body)-len(usage.Raw)+len(replacement))
	out = append(out, body[:start]...)
	out = append(out, replacement...)
	return append(out, body[start+len(usage.Raw):]...)
}

// Keep the first occurrence, matching gjson's lookup during billing.
func chatUsageFields(value gjson.Result) (map[string]json.RawMessage, bool) {
	fields := make(map[string]json.RawMessage)
	duplicate := false
	value.ForEach(func(k, v gjson.Result) bool {
		if _, exists := fields[k.String()]; exists {
			duplicate = true
		} else {
			fields[k.String()] = json.RawMessage(v.Raw)
		}
		return true
	})
	return fields, duplicate
}

func remainingChatText(total int, details gjson.Result, keys ...string) int {
	for _, key := range keys {
		total = max(0, total-max(int(details.Get(key).Int()), 0))
	}
	return total
}

func completionTextTokens(details gjson.Result, prompt, completion int, total int64) int {
	visible := remainingChatText(completion, details, "audio_tokens", "image_tokens")
	reasoning := max(int(details.Get("reasoning_tokens").Int()), 0)
	// Grok can report reasoning separately. Subtract only the portion already
	// included in completion_tokens, using the same rule as billing.
	if total > 0 {
		reasoning -= int(xai.IncludeIndependentReasoningTokens(int64(prompt), int64(completion), total, int64(reasoning))) - completion
	} else if reasoning > completion || int(details.Get("text_tokens").Int()) == visible {
		reasoning = 0
	}
	text := max(0, visible-reasoning)
	if int(details.Get("text_tokens").Int()) == text {
		return text
	}
	return remainingChatText(text, details, "accepted_prediction_tokens", "rejected_prediction_tokens", "safety_tokens")
}
