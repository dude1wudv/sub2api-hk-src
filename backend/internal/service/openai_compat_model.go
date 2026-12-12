package service

import (
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
)

func isOpenAIGPT6EffortSuffix(suffix string) bool {
	switch suffix {
	case "none", "minimal", "low", "medium", "high", "xhigh", "max":
		return true
	default:
		return false
	}
}

func NormalizeOpenAICompatRequestedModel(model string) string {
	if base := openai.GPT63ModelID(model); base != "" {
		canonical := openai.CanonicalizeOpenAIModelAliasSpelling(model)
		if suffix, ok := strings.CutPrefix(canonical, base+"-"); ok && !isOpenAIGPT6EffortSuffix(suffix) && suffix != "openai-compact" {
			return canonical
		}
		return base
	}
	if base := openai.GPT62ModelID(model); base != "" {
		return base
	}
	if openai.IsGPT61TerraModelSpelling(model) {
		return "gpt-6.1-terra"
	}
	if openai.IsGPT61SolModelSpelling(model) {
		return "gpt-6.1-sol"
	}
	trimmed := strings.TrimSpace(model)
	if trimmed == "" {
		return ""
	}

	normalized, _, ok := splitOpenAICompatReasoningModel(trimmed)
	if !ok || normalized == "" {
		return trimmed
	}
	return normalized
}

func applyOpenAICompatModelNormalization(req *apicompat.AnthropicRequest) {
	if req != nil && (openai.GPT63ModelID(req.Model) != "" || openai.GPT62ModelID(req.Model) != "" || openai.IsGPT61SolModelSpelling(req.Model) || openai.IsGPT61TerraModelSpelling(req.Model)) {
		canonical := openai.CanonicalizeOpenAIModelAliasSpelling(req.Model)
		baseModel := NormalizeOpenAICompatRequestedModel(req.Model)
		if effort, ok := strings.CutPrefix(canonical, baseModel+"-"); ok && isOpenAIGPT6EffortSuffix(effort) {
			req.Model = baseModel
			if req.OutputConfig == nil {
				req.OutputConfig = &apicompat.AnthropicOutputConfig{}
			}
			if req.OutputConfig.Effort == "" {
				req.OutputConfig.Effort = effort
			}
			return
		}
	}

	if req == nil {
		return
	}

	originalModel := strings.TrimSpace(req.Model)
	if originalModel == "" {
		return
	}

	normalizedModel, derivedEffort, hasReasoningSuffix := splitOpenAICompatReasoningModel(originalModel)
	if hasReasoningSuffix && normalizedModel != "" {
		req.Model = normalizedModel
	}

	if req.OutputConfig != nil && strings.TrimSpace(req.OutputConfig.Effort) != "" {
		return
	}

	claudeEffort := openAIReasoningEffortToClaudeOutputEffort(derivedEffort)
	if claudeEffort == "" {
		return
	}

	if req.OutputConfig == nil {
		req.OutputConfig = &apicompat.AnthropicOutputConfig{}
	}
	req.OutputConfig.Effort = claudeEffort
}

func splitOpenAICompatReasoningModel(model string) (normalizedModel string, reasoningEffort string, ok bool) {
	trimmed := strings.TrimSpace(model)
	if trimmed == "" {
		return "", "", false
	}

	modelID := trimmed
	if strings.Contains(modelID, "/") {
		parts := strings.Split(modelID, "/")
		modelID = parts[len(parts)-1]
	}
	modelID = strings.TrimSpace(modelID)
	if !strings.HasPrefix(strings.ToLower(modelID), "gpt-") {
		return trimmed, "", false
	}

	parts := strings.FieldsFunc(strings.ToLower(modelID), func(r rune) bool {
		switch r {
		case '-', '_', ' ':
			return true
		default:
			return false
		}
	})
	if len(parts) == 0 {
		return trimmed, "", false
	}

	last := strings.NewReplacer("-", "", "_", "", " ", "").Replace(parts[len(parts)-1])
	switch last {
	case "none", "minimal":
	case "low", "medium", "high":
		reasoningEffort = last
	case "xhigh", "extrahigh":
		reasoningEffort = "xhigh"
	default:
		return trimmed, "", false
	}

	return normalizeCodexModel(modelID), reasoningEffort, true
}

func openAIReasoningEffortToClaudeOutputEffort(effort string) string {
	switch strings.TrimSpace(effort) {
	case "low", "medium", "high":
		return effort
	case "xhigh":
		return "max"
	default:
		return ""
	}
}

// 协议转换后按最终上游模型恢复客户端显式指定的 max，旧模型继续使用 xhigh。
func openAICompatAnthropicReasoningEffort(req *apicompat.AnthropicRequest, upstreamModel, convertedEffort string) string {
	if convertedEffort == "none" {
		return convertedEffort
	}
	if req == nil || req.OutputConfig == nil || strings.TrimSpace(req.OutputConfig.Effort) == "" {
		// Without a client preference the bridge sends medium. DeepSeek's scale
		// is low/high/max and has no medium, so send DeepSeek's default instead.
		if convertedEffort == "medium" && isDeepSeekCodexModel(upstreamModel) {
			return deepSeekDefaultReasoningEffort
		}
		return convertedEffort
	}
	if !strings.EqualFold(strings.TrimSpace(req.OutputConfig.Effort), "max") {
		return convertedEffort
	}
	if usesLegacyOpenAIMaxEffort(upstreamModel) {
		return convertedEffort
	}
	return "max"
}

// 新模型默认保留 max。只匹配明确的旧型号及其已知后缀，避免把相似名称误判为旧模型。
func usesLegacyOpenAIMaxEffort(model string) bool {
	id := strings.TrimSuffix(canonicalizeOpenAIModelAliasSpelling(model), "-openai-compact")
	if i := strings.LastIndexByte(id, '-'); i >= 0 && isOpenAIGPT6EffortSuffix(id[i+1:]) {
		id = id[:i]
	}
	if n := len(id); n > 11 && id[n-11] == '-' && isCodexDateSuffix(id[n-10:]) {
		id = id[:n-11]
	}
	switch id {
	case "gpt-5", "gpt-5-mini", "gpt-5-nano", "gpt-5-codex", "codex-mini-latest",
		"gpt-5.1", "gpt-5.1-codex", "gpt-5.1-codex-mini",
		"gpt-5.2", "gpt-5.2-codex", "gpt-5.2-pro",
		"gpt-5.3", "gpt-5.3-codex", "gpt-5.3-codex-spark",
		"gpt-5.4", "gpt-5.4-mini", "gpt-5.4-nano", "gpt-5.4-pro", "gpt-5.4-chat-latest",
		"gpt-5.5", "gpt-5.5-pro":
		return true
	default:
		return false
	}
}
