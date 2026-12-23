package service

import (
	"log/slog"
	"strings"

	"github.com/tidwall/gjson"
)

// Preserve only the forwarding signals that existing usage columns lose.
func zeroOutputEvidence(output int, disconnected, refused bool) string {
	switch {
	case output != 0:
		return ""
	case refused:
		return "grok_safety_refusal"
	case disconnected:
		return "client_disconnect"
	default:
		return ""
	}
}

// ZeroOutputSignals is shared by individual logs and grouped usage rows.
type ZeroOutputSignals struct {
	Media            bool
	RequestType      RequestType
	Stream           bool
	WS               bool
	Evidence         string
	EstimationReason string
}

func (s ZeroOutputSignals) Reason() string {
	stream, ws := ApplyLegacyRequestFields(s.RequestType, s.Stream, s.WS)
	switch {
	case s.Media:
		return "media"
	case s.RequestType == RequestTypeCyberBlocked || s.Evidence == "grok_safety_refusal":
		return "refusal"
	case s.EstimationReason == "client_cancelled":
		return "client_cancelled"
	case (stream || ws) && s.EstimationReason == "upstream_eof":
		return "upstream_truncated"
	case s.EstimationReason == "upstream_timeout", s.EstimationReason == "upstream_error":
		return s.EstimationReason
	case s.Evidence == "upstream_zero_output":
		return s.Evidence
	case s.Evidence == "client_disconnect":
		return "client_cancelled"
	default:
		return "unknown"
	}
}

func (u *UsageLog) ZeroOutputReason() string {
	if u.OutputTokens != 0 {
		return ""
	}
	return ZeroOutputSignals{
		Media:            u.ImageCount > 0 || u.ImageOutputTokens > 0 || u.VideoCount > 0,
		RequestType:      u.RequestType,
		Stream:           u.Stream,
		WS:               u.OpenAIWSMode,
		Evidence:         u.ZeroOutputEvidence,
		EstimationReason: u.UsageEstimationReason,
	}.Reason()
}

// Inspect only the upstream envelope at parse time. A missing count, a partial
// usage snapshot or a terminal usage-only frame does not prove an empty answer.
func confirmedEmptyOpenAIOutput(envelope gjson.Result, chat bool) bool {
	if envelope.Get("error").Type != gjson.Null || envelope.Get("output_text").String() != "" {
		return false
	}
	if chat {
		if !explicitZero(envelope.Get("usage.completion_tokens")) {
			return false
		}
		choices := envelope.Get("choices")
		if !choices.IsArray() || choices.Get("#").Int() == 0 {
			return false
		}
		empty := true
		choices.ForEach(func(_, choice gjson.Result) bool {
			msg := choice.Get("message")
			empty = choice.Get("finish_reason").String() == "stop" && msg.IsObject() && msg.Get("content").Exists()
			if !empty {
				return false
			}
			msg.ForEach(func(k, v gjson.Result) bool {
				if k.String() != "role" && v.Type != gjson.Null && !(v.Type == gjson.String && v.Str == "") && !(v.IsArray() && v.Get("#").Int() == 0) {
					empty = false
				}
				return empty
			})
			return empty
		})
		return empty
	}
	output := envelope.Get("output")
	return explicitZero(envelope.Get("usage.output_tokens")) && envelope.Get("status").String() == "completed" && output.IsArray() && output.Get("#").Int() == 0
}

func confirmedEmptyClaudeOutput(envelope gjson.Result) bool {
	content := envelope.Get("content")
	return envelope.Get("error").Type == gjson.Null && explicitZero(envelope.Get("usage.output_tokens")) && envelope.Get("stop_reason").String() == "end_turn" && content.IsArray() && content.Get("#").Int() == 0
}

func explicitZero(value gjson.Result) bool { return value.Type == gjson.Number && value.Raw == "0" }

// HK has no upstream body capture. Preserve explicit fees and interrupted or
// estimated usage. Only a completed token request with no output qualifies.
func shouldWaiveZeroOutputUserCharge(u *UsageLog, cost *CostBreakdown, hasNonTokenOutput bool) bool {
	if u == nil || cost == nil || u.OutputTokens != 0 || hasNonTokenOutput ||
		(cost.TotalCost <= 0 && cost.ActualCost <= 0) || u.ZeroOutputEvidence != "" ||
		u.RequestType == RequestTypeCyberBlocked || u.RequestType == RequestTypeLive ||
		u.OpenAIWSMode || u.RequestType == RequestTypeWSV2 || u.FirstTokenMs != nil ||
		u.InputTokensEstimated || u.OutputTokensEstimated || u.CacheReadTokensEstimated || u.UsageEstimationReason != "" ||
		u.CacheCreationTokens > 0 || u.CacheCreation5mTokens > 0 || u.CacheCreation1hTokens > 0 ||
		u.CacheCreation30mTokens > 0 || u.CacheCreation12hTokens > 0 || cost.CacheCreationCost > 0 ||
		u.ImageCount > 0 || u.ImageOutputTokens > 0 || u.VideoCount > 0 || u.MediaType != nil ||
		isForcedUsageBillingRequestID(u.RequestID) {
		return false
	}
	if mode := strings.TrimSpace(cost.BillingMode); mode != "" && mode != string(BillingModeToken) {
		return false
	}
	if u.BillingMode != nil {
		if mode := strings.TrimSpace(*u.BillingMode); mode != "" && mode != string(BillingModeToken) {
			return false
		}
	}
	for _, endpoint := range []*string{u.InboundEndpoint, u.UpstreamEndpoint} {
		if endpoint == nil {
			continue
		}
		lower := strings.ToLower(*endpoint)
		for _, pattern := range []string{"/embeddings", "/rerank", ":counttokens", "/count_tokens", ":embedcontent", ":batchembedcontents", "/cachedcontents", "/audio/", "/images/", "/videos/", "/ocr"} {
			if strings.Contains(lower, pattern) {
				return false
			}
		}
	}
	return !isExcludedZeroOutputDiagnosticModel(u.Model) && !isExcludedZeroOutputDiagnosticModel(u.RequestedModel) &&
		(u.UpstreamModel == nil || !isExcludedZeroOutputDiagnosticModel(*u.UpstreamModel))
}

func applyZeroOutputBilling(u *UsageLog, cost *CostBreakdown, hasNonTokenOutput bool) {
	if !shouldWaiveZeroOutputUserCharge(u, cost, hasNonTokenOutput) {
		return
	}
	if u.AccountStatsCost == nil {
		upstreamCost := cost.TotalCost
		u.AccountStatsCost = &upstreamCost
	}
	u.ZeroOutputEvidence = "upstream_zero_output"
	slog.Info("billing.zero_output_waived", "user_id", u.UserID, "account_id", u.AccountID, "request_id", u.RequestID, "model", u.Model,
		"waive_reason", u.ZeroOutputEvidence, "pre_waive_total_cost", cost.TotalCost, "pre_waive_actual_cost", cost.ActualCost)
	*cost = CostBreakdown{BillingMode: cost.BillingMode, LongContextBillingApplied: cost.LongContextBillingApplied}
	u.InputCost, u.ImageInputCost, u.OutputCost, u.ImageOutputCost = 0, 0, 0, 0
	u.CacheCreationCost, u.CacheReadCost, u.TotalCost, u.ActualCost = 0, 0, 0, 0
}

func isExcludedZeroOutputDiagnosticModel(model string) bool {
	lower := strings.ToLower(strings.TrimSpace(model))
	if lower == "" {
		return false
	}
	if strings.HasPrefix(lower, "deepseek-tools-") ||
		strings.Contains(lower, "embedding") ||
		strings.Contains(lower, "rerank") ||
		strings.HasPrefix(lower, "whisper") ||
		strings.HasPrefix(lower, "tts-") ||
		strings.Contains(lower, "-tts") ||
		strings.Contains(lower, "-asr") ||
		strings.Contains(lower, "-ocr") ||
		strings.HasPrefix(lower, "gpt-image") ||
		strings.HasPrefix(lower, "dall-e") ||
		strings.HasPrefix(lower, "imagen") ||
		strings.HasPrefix(lower, "sora") ||
		strings.HasPrefix(lower, "veo") ||
		strings.HasPrefix(lower, "kling") ||
		strings.HasPrefix(lower, "cogvideo") {
		return true
	}
	return false
}
