package service

import (
	"bytes"
	"encoding/json"
	"math"
	"strings"
	"sync/atomic"

	"github.com/tidwall/gjson"
)

// Policy adapted from kiss-kedaya/sub2api at 2fb59635e90f98e9977bb189c500ca251cb52dd3
// and extended with #862 incomplete output capping and runaway SSE flood protection.
// These are discounted estimates, never evidence of an upstream cache hit.
const (
	incompleteInputCacheReadPercent  = 95
	maxIncompleteInputTokens         = 2_000_000
	defaultIncompleteOutputTokensCap = 128_000
	maxIncompleteOutputTokensHardCap = 1_000_000
	minRunawayModelMaxOutputTokens   = 4_096
	runawayStreamOutputMultiplier    = 5

	anthropicRunawayStreamErrorMessage = "upstream stream exceeded maximum output limit"
	anthropicRunawayStreamErrorPayload = `{"type":"error","error":{"type":"upstream_error","message":"upstream stream exceeded maximum output limit"}}`
)

// anthropicRunawayStreamError signals that an upstream Anthropic SSE stream was
// aborted mid-stream due to a runaway output flood. Billing is waived for this error.
type anthropicRunawayStreamError struct {
	Message string
}

func (e *anthropicRunawayStreamError) Error() string {
	if e == nil || e.Message == "" {
		return anthropicRunawayStreamErrorMessage
	}
	return e.Message
}

var defaultOutputCapPricingService atomic.Pointer[PricingService]

// SetDefaultOutputCapPricingService registers the process-wide PricingService used
// to resolve model physical max_output_tokens when capping incomplete output estimates.
func SetDefaultOutputCapPricingService(ps *PricingService) {
	defaultOutputCapPricingService.Store(ps)
}

func parsePositiveJSONIntResult(v gjson.Result) int {
	if v.Type != gjson.Number {
		return 0
	}
	f := v.Float()
	if f <= 0 || math.IsNaN(f) || math.IsInf(f, 0) || math.Trunc(f) != f {
		return 0
	}
	if f > float64(maxIncompleteOutputTokensHardCap) {
		return maxIncompleteOutputTokensHardCap
	}
	return int(f)
}

func extractNestedPositiveIntResult(obj gjson.Result, keys ...string) int {
	if !obj.IsObject() {
		return 0
	}
	best := 0
	obj.ForEach(func(k, v gjson.Result) bool {
		ks := k.String()
		for _, want := range keys {
			if ks == want {
				if n := parsePositiveJSONIntResult(v); n > best {
					best = n
				}
				break
			}
		}
		return true
	})
	return best
}

// extractRequestedMaxOutputTokens reads the caller's requested output token limit
// from an Anthropic, OpenAI (Chat Completions / Responses), or Gemini request body
// (including Antigravity {"request": {...}} wrappers). Returns 0 when absent or invalid.
func extractRequestedMaxOutputTokens(body []byte) int {
	if len(body) == 0 {
		return 0
	}
	trimmed := bytes.TrimPrefix(body, []byte{0xEF, 0xBB, 0xBF})
	if !gjson.ValidBytes(trimmed) {
		return 0
	}
	root := gjson.ParseBytes(trimmed)
	if !root.IsObject() {
		return 0
	}
	if wrapped := root.Get("request"); wrapped.IsObject() {
		root = wrapped
	}
	explicitCap := 0
	thinkingBudget := 0
	root.ForEach(func(k, v gjson.Result) bool {
		switch k.String() {
		case "max_tokens", "max_output_tokens", "max_completion_tokens":
			if n := parsePositiveJSONIntResult(v); n > explicitCap {
				explicitCap = n
			}
		case "thinking":
			if n := extractNestedPositiveIntResult(v, "budget_tokens"); n > thinkingBudget {
				thinkingBudget = n
			}
		case "generationConfig", "generation_config":
			if v.IsObject() {
				v.ForEach(func(sk, sv gjson.Result) bool {
					switch sk.String() {
					case "maxOutputTokens", "max_output_tokens":
						if n := parsePositiveJSONIntResult(sv); n > explicitCap {
							explicitCap = n
						}
					case "thinkingConfig", "thinking_config":
						if n := extractNestedPositiveIntResult(sv, "thinkingBudget", "thinking_budget"); n > thinkingBudget {
							thinkingBudget = n
						}
					}
					return true
				})
			}
		}
		return true
	})
	if explicitCap <= 0 {
		return 0
	}
	if thinkingBudget > explicitCap {
		explicitCap = thinkingBudget
	}
	if explicitCap > maxIncompleteOutputTokensHardCap {
		return maxIncompleteOutputTokensHardCap
	}
	return explicitCap
}

// resolveModelMaxOutputTokens looks up the physical max_output_tokens of a model
// deterministically per candidate: for each candidate model (typically upstreamModel
// followed by originalModel), it checks PricingService.GetIdentifiedModelPricing
// first and then account-level upstream_model_metadata before advancing to the next
// fallback candidate. Returns 0 when unknown.
func resolveModelMaxOutputTokens(billing *BillingService, account *Account, models ...string) int {
	var ps *PricingService
	if billing != nil && billing.pricingService != nil {
		ps = billing.pricingService
	} else {
		ps = defaultOutputCapPricingService.Load()
	}
	var snapshot *UpstreamModelMetadataSnapshot
	snapshotLoaded := false
	for _, raw := range models {
		m := strings.TrimSpace(raw)
		if m == "" {
			continue
		}
		if ps != nil {
			if p := ps.GetIdentifiedModelPricing(m); p != nil && p.MaxOutputTokens > 0 {
				if p.MaxOutputTokens > maxIncompleteOutputTokensHardCap {
					return maxIncompleteOutputTokensHardCap
				}
				return p.MaxOutputTokens
			}
		}
		if account != nil {
			if !snapshotLoaded {
				snapshot = account.GetUpstreamModelMetadataSnapshot()
				snapshotLoaded = true
			}
			if snapshot != nil {
				if meta, ok := snapshot.Models[m]; ok && meta.MaxOutputTokens > 0 {
					if meta.MaxOutputTokens > int64(maxIncompleteOutputTokensHardCap) {
						return maxIncompleteOutputTokensHardCap
					}
					return int(meta.MaxOutputTokens)
				}
			}
		}
	}
	return 0
}

// resolveIncompleteOutputTokenCap combines the request's explicit output limit and
// the model's physical output limit into a single positive ceiling for estimated
// incomplete-stream output tokens.
func resolveIncompleteOutputTokenCap(requestedMaxTokens, modelMaxOutputTokens int) int {
	if requestedMaxTokens > maxIncompleteOutputTokensHardCap {
		requestedMaxTokens = maxIncompleteOutputTokensHardCap
	}
	if modelMaxOutputTokens > maxIncompleteOutputTokensHardCap {
		modelMaxOutputTokens = maxIncompleteOutputTokensHardCap
	}
	switch {
	case requestedMaxTokens > 0 && modelMaxOutputTokens > 0:
		if requestedMaxTokens < modelMaxOutputTokens {
			return requestedMaxTokens
		}
		return modelMaxOutputTokens
	case modelMaxOutputTokens > 0:
		return modelMaxOutputTokens
	case requestedMaxTokens > 0:
		return requestedMaxTokens
	default:
		return defaultIncompleteOutputTokensCap
	}
}

// clampIncompleteOutputTokens bounds an estimated incomplete-stream output count to
// capTokens (defaulting to defaultIncompleteOutputTokensCap when capTokens <= 0).
func clampIncompleteOutputTokens(estimated, capTokens int) (clamped int, wasCapped bool) {
	if estimated <= 0 {
		return 0, false
	}
	if capTokens <= 0 {
		capTokens = defaultIncompleteOutputTokensCap
	}
	if estimated > capTokens {
		return capTokens, true
	}
	return estimated, false
}

// resolveRunawayStreamOutputLimit returns the cliff-free BPE-approx token ceiling
// above which an uncompleted upstream stream is aborted as a runaway SSE flood.
func resolveRunawayStreamOutputLimit(modelMaxOutputTokens int) int {
	base := modelMaxOutputTokens
	if base <= 0 {
		base = defaultIncompleteOutputTokensCap
	} else if base < minRunawayModelMaxOutputTokens {
		base = minRunawayModelMaxOutputTokens
	} else if base > maxIncompleteOutputTokensHardCap {
		base = maxIncompleteOutputTokensHardCap
	}
	return base * runawayStreamOutputMultiplier
}

type incompleteInputEstimate struct{ Total, CacheRead, Fresh int }

func splitIncompleteInput(total int) incompleteInputEstimate {
	if total <= 0 {
		return incompleteInputEstimate{}
	}
	total = clampIncompleteInputTokens(total)
	cached := total * incompleteInputCacheReadPercent / 100
	return incompleteInputEstimate{Total: total, CacheRead: cached, Fresh: total - cached}
}

func clampIncompleteInputTokens(tokens int) int { return min(maxIncompleteInputTokens, max(0, tokens)) }

// sanitizeIncompleteInput drops known non-text state even when it is shorter than
// the opaque-run cutoff. Blob folding is only an estimate safeguard: it does not
// mutate the actual upstream request or assign imaginary image/context tokens.
func sanitizeIncompleteInput(body []byte) []byte {
	var value any
	if json.Unmarshal(stripOpaqueBlobs(body), &value) != nil {
		return nil
	}
	var clean func(any)
	clean = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			for key, child := range v {
				switch strings.ToLower(key) {
				case "encrypted_content", "signature", "thoughtsignature", "thinking_signature", "file_data", "inlinedata", "inline_data", "filedata", "file_data_uri":
					delete(v, key)
				default:
					if text, ok := child.(string); ok && len(text) >= 5 && strings.EqualFold(text[:5], "data:") &&
						strings.Contains(strings.ToLower(text), ";base64,") {
						// Even a small image/file data URL is opaque input. The
						// generic long-run folder alone would miss short blobs.
						v[key] = "[blob]"
					} else if key == "data" && (v["type"] == "base64" || v["encoding"] == "base64") {
						delete(v, key)
					} else {
						clean(child)
					}
				}
			}
		case []any:
			for _, child := range v {
				clean(child)
			}
		}
	}
	clean(value)
	out, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	return out
}

func EstimateAnthropicCountTokens(body []byte) (int, error) {
	return estimateAnthropicCountTokensLocally(body)
}

func EstimateOpenAIResponsesInputTokens(body []byte) (int, error) {
	var request openAIInputTokensCountRequest
	if err := json.Unmarshal(body, &request); err != nil {
		return 0, err
	}
	return estimateOpenAIInputTokens(request)
}

func estimateRequestInputTokens(body []byte) int {
	body = sanitizeIncompleteInput(body)
	if len(body) == 0 {
		return 0
	}
	root := gjson.ParseBytes(body)
	// Antigravity wraps the real Gemini request; wrapper IDs are not input.
	if request := root.Get("request"); request.IsObject() {
		root = request
		body = []byte(request.Raw)
	}
	var n int
	var err error
	switch {
	case root.Get("contents").Exists() || root.Get("systemInstruction").Exists():
		// Include function calls/responses and tool declarations as visible input,
		// not just .text. Opaque media and signatures were removed above.
		for _, path := range []string{"systemInstruction", "contents", "tools"} {
			if value := root.Get(path); value.Exists() {
				n += estimateTokensForText(value.Raw)
			}
		}
	case root.Get("input").Exists() || root.Get("instructions").Exists():
		n, err = EstimateOpenAIResponsesInputTokens(body)
	case root.Get("messages").Exists():
		// Chat and Messages differ in tool/message shapes; tokenizing only the
		// transmitted semantic fields covers both without inventing server state.
		codec, codecErr := openAIInputTokensCodecForModel(root.Get("model").String())
		if codecErr != nil {
			return 0
		}
		for _, path := range []string{"system", "messages", "tools", "tool_choice"} {
			value := root.Get(path)
			if !value.Exists() {
				continue
			}
			count, countErr := codec.Count(value.Raw)
			if countErr != nil {
				return 0
			}
			n += count
		}
	default:
		return 0
	}
	if err != nil {
		return 0
	}
	return clampIncompleteInputTokens(n)
}
