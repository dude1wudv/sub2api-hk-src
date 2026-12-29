package service

import (
	"context"
	"math"
	"strings"

	"github.com/tidwall/gjson"
)

const DefaultBalancePreauthorizationInputTokens = 500

// BalancePreauthorizationTokenEstimate is derived entirely from the current
// request. It deliberately carries no historical usage dependency: reserve
// sizing must not turn every gateway request into an aggregate database query.
type BalancePreauthorizationTokenEstimate struct {
	InputTokens  int
	InputSource  string
	OutputTokens int
}

// EstimateBalancePreauthorizationTokens follows the request-local pre-consume
// model: size a small output reserve and estimate prompt tokens from the
// request. Neither estimate is written as actual provider usage.
func EstimateBalancePreauthorizationTokens(body []byte) BalancePreauthorizationTokenEstimate {
	isStream := gjson.GetBytes(body, "stream").Bool()
	return EstimateBalancePreauthorizationTokensForStream(body, isStream)
}

// EstimateBalancePreauthorizationTokensForContext uses an explicit transport-level
// stream hint on ctx when present (e.g. Gemini URL actions :streamGenerateContent
// vs :generateContent, where JSON "stream" is ignored or spoofable) and otherwise
// falls back to the JSON body's "stream" boolean.
func EstimateBalancePreauthorizationTokensForContext(ctx context.Context, body []byte) BalancePreauthorizationTokenEstimate {
	isStream, hasHint := BalancePreauthorizationStreamHintFromContext(ctx)
	if !hasHint {
		isStream = gjson.GetBytes(body, "stream").Bool()
	}
	est := EstimateBalancePreauthorizationTokensForStream(body, isStream)
	if floor := MediaInputTokenFloorFromContext(ctx); floor > est.InputTokens {
		est.InputTokens = floor
		est.InputSource = "video_bridge"
	}
	return est
}

// EstimateBalancePreauthorizationTokensForStream estimates prompt and initial
// output reserve tokens with an explicit streaming flag. A client-supplied
// output limit can lower the reserve, but never raises it above the window.
func EstimateBalancePreauthorizationTokensForStream(body []byte, isStream bool) BalancePreauthorizationTokenEstimate {
	inputTokens, inputSource := estimateBalancePreauthorizationInputTokens(body)
	if inputTokens < DefaultBalancePreauthorizationInputTokens {
		inputTokens = DefaultBalancePreauthorizationInputTokens
		inputSource = "minimum"
	}

	defaultWindow := DefaultBalancePreauthorizationNonStreamOutputWindow
	if isStream {
		defaultWindow = DefaultBalancePreauthorizationOutputWindow
	}
	outputTokens := requestedBalancePreauthorizationOutputTokens(body, defaultWindow)
	if outputTokens <= 0 || outputTokens > defaultWindow {
		outputTokens = defaultWindow
	}

	return BalancePreauthorizationTokenEstimate{
		InputTokens:  inputTokens,
		InputSource:  inputSource,
		OutputTokens: outputTokens,
	}
}

// HasExplicitBalancePreauthorizationOutputLimit reports whether body specifies
// a positive explicit output token limit for its inferred protocol shape.
// Thinking budgets alone do not count as an explicit output cap.
func HasExplicitBalancePreauthorizationOutputLimit(body []byte) bool {
	root := gjson.ParseBytes(body)
	hasContents, hasInput, hasMessages := detectPreauthProtocolShapes(root)
	shapes := boolToInt(hasContents) + boolToInt(hasInput) + boolToInt(hasMessages)
	if shapes > 1 {
		// Ambiguous multi-protocol body: never treat a foreign cap as authoritative
		// unless every present protocol specifies an explicit limit.
		if hasContents && maxPositiveJSONInt64(root, "generationConfig.maxOutputTokens", "generation_config.max_output_tokens") <= 0 {
			return false
		}
		if hasInput && maxPositiveJSONInt64(root, "max_output_tokens", "max_tokens") <= 0 {
			return false
		}
		if hasMessages && maxPositiveJSONInt64(root, "max_completion_tokens", "max_tokens") <= 0 {
			return false
		}
		return true
	}
	switch {
	case hasContents:
		return maxPositiveJSONInt64(root, "generationConfig.maxOutputTokens", "generation_config.max_output_tokens") > 0
	case hasInput:
		return maxPositiveJSONInt64(root, "max_output_tokens", "max_tokens") > 0
	case hasMessages:
		return maxPositiveJSONInt64(root, "max_completion_tokens", "max_tokens") > 0
	default:
		return maxPositiveJSONInt64(root,
			"max_output_tokens",
			"max_completion_tokens",
			"max_tokens",
			"generationConfig.maxOutputTokens",
			"generation_config.max_output_tokens",
		) > 0
	}
}

func estimateBalancePreauthorizationInputTokens(body []byte) (int, string) {
	if estimated := estimateRequestInputTokensRaw(body); estimated > 0 {
		return estimated, "protocol"
	}
	return balancePreauthorizationTokensFromBytes(len(body)), "bytes_div_4"
}

func balancePreauthorizationTokensFromBytes(byteCount int) int {
	return byteCount/4 + boolToInt(byteCount%4 != 0)
}

func estimateRequestInputTokensRaw(body []byte) int {
	if len(body) == 0 {
		return 0
	}
	root := gjson.ParseBytes(body)
	if req := root.Get("request"); req.IsObject() {
		root = req
		body = []byte(req.Raw)
	}
	hasContents, hasInput, hasMessages := detectPreauthProtocolShapes(root)
	best := 0
	if hasContents {
		n := 0
		for _, path := range []string{"systemInstruction", "system_instruction", "contents", "tools"} {
			if value := root.Get(path); value.Exists() {
				n += estimateTokensForText(value.Raw)
			}
		}
		if n > best {
			best = n
		}
	}
	if hasInput {
		if n, err := EstimateOpenAIResponsesInputTokens(body); err == nil && n > best {
			best = n
		}
	}
	if hasMessages {
		if codec, err := openAIInputTokensCodecForModel(root.Get("model").String()); err == nil {
			n := 0
			ok := true
			for _, path := range []string{"system", "messages", "tools", "tool_choice"} {
				value := root.Get(path)
				if !value.Exists() {
					continue
				}
				count, countErr := codec.Count(value.Raw)
				if countErr != nil {
					ok = false
					break
				}
				n += count
			}
			if ok && n > best {
				best = n
			}
		}
	}
	return best
}

func requestedBalancePreauthorizationOutputTokens(body []byte, defaultOutputWindow int) int {
	root := gjson.ParseBytes(body)
	hasContents, hasInput, hasMessages := detectPreauthProtocolShapes(root)
	shapes := boolToInt(hasContents) + boolToInt(hasInput) + boolToInt(hasMessages)

	var maximum int64
	switch {
	case shapes == 1 && hasContents:
		maximum = geminiPreauthOutputTokens(root, defaultOutputWindow)
	case shapes == 1 && hasInput:
		maximum = responsesPreauthOutputTokens(root)
	case shapes == 1 && hasMessages:
		maximum = messagesPreauthOutputTokens(root, defaultOutputWindow)
	case shapes > 1:
		// Multi-protocol body (e.g. messages + smuggled contents/generationConfig):
		// compute each present protocol's reserve (using defaultOutputWindow when
		// that protocol omits its own explicit limit) and take the maximum so a
		// foreign field can never downgrade a non-streaming request from 4096 to 1.
		if hasContents {
			v := geminiPreauthOutputTokens(root, defaultOutputWindow)
			if v <= 0 {
				v = int64(defaultOutputWindow)
			}
			if v > maximum {
				maximum = v
			}
		}
		if hasInput {
			v := responsesPreauthOutputTokens(root)
			if v <= 0 {
				v = int64(defaultOutputWindow)
			}
			if v > maximum {
				maximum = v
			}
		}
		if hasMessages {
			v := messagesPreauthOutputTokens(root, defaultOutputWindow)
			if v <= 0 {
				v = int64(defaultOutputWindow)
			}
			if v > maximum {
				maximum = v
			}
		}
	default:
		// Unrecognized shape (e.g. Responses with previous_response_id + instructions
		// or legacy prompt): check OpenAI/Anthropic limits without letting a
		// foreign Gemini cap downgrade an unrelated request.
		explicitMaxOutput := maxPositiveJSONInt64(root,
			"max_output_tokens",
			"max_completion_tokens",
			"max_tokens",
		)
		anthropicThinkingBudget := maxPositiveJSONInt64(root, "thinking.budget_tokens")
		if explicitMaxOutput > 0 {
			maximum = explicitMaxOutput
			if anthropicThinkingBudget > maximum {
				maximum = anthropicThinkingBudget
			}
		} else if anthropicThinkingBudget > 0 {
			maximum = int64(defaultOutputWindow)
			if anthropicThinkingBudget > maximum {
				maximum = anthropicThinkingBudget
			}
		}
	}

	if maximum <= 0 {
		return 0
	}
	if uint64(maximum) > uint64(math.MaxInt) {
		return math.MaxInt
	}
	return int(maximum)
}

func detectPreauthProtocolShapes(root gjson.Result) (hasContents, hasInput, hasMessages bool) {
	hasContents = hasNonEmptyPreauthJSONField(root, "contents") ||
		hasNonEmptyPreauthJSONField(root, "systemInstruction") ||
		hasNonEmptyPreauthJSONField(root, "system_instruction")
	hasInput = hasNonEmptyPreauthJSONField(root, "input")
	hasMessages = hasNonEmptyPreauthJSONField(root, "messages")
	return hasContents, hasInput, hasMessages
}

func hasNonEmptyPreauthJSONField(root gjson.Result, path string) bool {
	value := root.Get(path)
	if !value.Exists() || value.Type == gjson.Null {
		return false
	}
	switch {
	case value.IsArray():
		return len(value.Array()) > 0
	case value.IsObject():
		return len(value.Map()) > 0
	case value.Type == gjson.String:
		return strings.TrimSpace(value.String()) != ""
	default:
		return true
	}
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func geminiPreauthOutputTokens(root gjson.Result, defaultOutputWindow int) int64 {
	explicitMaxOutput := maxPositiveJSONInt64(root,
		"generationConfig.maxOutputTokens",
		"generation_config.max_output_tokens",
	)
	geminiThinkingBudget := maxPositiveJSONInt64(root,
		"generationConfig.thinkingConfig.thinkingBudget",
		"generation_config.thinking_config.thinking_budget",
	)
	maximum := explicitMaxOutput
	// Gemini thinking tokens can be emitted alongside answer tokens. When
	// maxOutputTokens is omitted while thinkingBudget > 0, reserve at least
	// thinkingBudget + defaultOutputWindow (4096 for non-streaming, 256 for
	// streaming); when maxOutputTokens is set, take max(explicit, thinkingBudget).
	if geminiThinkingBudget > 0 {
		candidate := geminiThinkingBudget
		if explicitMaxOutput == 0 {
			window := int64(defaultOutputWindow)
			if window < 0 {
				window = 0
			}
			if candidate > math.MaxInt64-window {
				candidate = math.MaxInt64
			} else {
				candidate += window
			}
		}
		if candidate > maximum {
			maximum = candidate
		}
	}
	return maximum
}

func responsesPreauthOutputTokens(root gjson.Result) int64 {
	return maxPositiveJSONInt64(root,
		"max_output_tokens",
		"max_tokens",
	)
}

func messagesPreauthOutputTokens(root gjson.Result, defaultOutputWindow int) int64 {
	explicitMaxOutput := maxPositiveJSONInt64(root,
		"max_completion_tokens",
		"max_tokens",
	)
	anthropicThinkingBudget := maxPositiveJSONInt64(root,
		"thinking.budget_tokens",
	)
	if explicitMaxOutput > 0 {
		// Anthropic's max_tokens includes thinking tokens, so max(explicit, budget)
		// honors the thinking budget without double-counting when max_tokens is set.
		if anthropicThinkingBudget > explicitMaxOutput {
			return anthropicThinkingBudget
		}
		return explicitMaxOutput
	}
	if anthropicThinkingBudget > 0 {
		// Without an explicit output cap, thinking.budget_tokens alone must never
		// downgrade the default output reserve (e.g. non-stream 4096 -> 1).
		window := int64(defaultOutputWindow)
		if anthropicThinkingBudget > window {
			return anthropicThinkingBudget
		}
		return window
	}
	return 0
}

func maxPositiveJSONInt64(root gjson.Result, paths ...string) int64 {
	maximum := int64(0)
	for _, path := range paths {
		value := root.Get(path)
		if !value.Exists() || value.Type != gjson.Number {
			continue
		}
		candidate := value.Int()
		if candidate > maximum {
			maximum = candidate
		}
	}
	return maximum
}
