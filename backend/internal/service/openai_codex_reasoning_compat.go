package service

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const codexTurnMetadataPath = "client_metadata." + openAIWSTurnMetadataHeader

// A public alias can hide GPT-6.3 until the channel/account is selected.
// Revisit only disabled, so an already mapped fixed effort is never mapped twice.
func (s *OpenAIGatewayService) normalizeMappedPersistent(ctx context.Context, account *Account, body []byte, model string, hooks *OpenAIWSIngressHooks) ([]byte, error) {
	if !account.IsOpenAI() || openai.GPT63ModelID(model) == "" || !s.settingService.IsCodexReasoningXHighCompatEnabled(ctx) {
		return body, nil
	}
	policy := openAIReasoningPolicyFromContext(ctx)
	if hooks != nil {
		policy = openAIReasoningEffortPolicy{maxEffort: hooks.MaxReasoningEffort, mappings: hooks.ReasoningEffortMappings, overLimit: hooks.MaxReasoningEffortOverLimit}
	}
	out, _, err := applyReasoningEffortPolicy(body, model, policy.maxEffort, policy.mappings, policy.overLimit, "", effortPolicyMappedPersistent)
	return out, err
}

func (s *OpenAIGatewayService) applyMappedWSReasoning(ctx context.Context, account *Account, body []byte, model string, hooks *OpenAIWSIngressHooks) ([]byte, error) {
	mapped, err := s.normalizeMappedPersistent(ctx, account, body, model, hooks)
	if err != nil {
		return body, err
	}
	return enforceOpenAIWSGPT63PersistentCeiling(mapped, model, hooks)
}

func codexWorkflow(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "ultra":
		return "ultra"
	case "persistent", "persistant":
		return "persistent"
	}
	return ""
}

func codexMetadataWorkflow(raw string) string {
	if raw == "" || !gjson.Valid(raw) {
		return ""
	}
	return codexWorkflow(gjson.Get(raw, "reasoning_effort").Str)
}

// A Codex turn carries the UI selection separately from the API effort. In
// 0.178 Ultra typically sends xhigh, Persistent sends disabled, and Max is
// also a selectable standalone effort. Never infer Ultra from max alone.
func codexEffortWorkflow(effort, model, selection string) string {
	switch strings.ToLower(strings.TrimSpace(effort)) {
	case "disabled":
		if selection == "persistent" || isGPT63PersistentEffort(model, effort) {
			return "persistent"
		}
	case "max", "xhigh":
		return selection
	}
	return codexWorkflow(effort)
}

// NormalizeCodexReasoning turns the current workflow into an explicit effort
// before normal group mappings and ceilings. The returned name is for usage
// attribution. Inactive configuration_update history remains cache-stable.
func NormalizeCodexReasoning(body []byte, model, header string) ([]byte, string, error) {
	view := parseRawJSONView(body)
	meta := view.Get(codexTurnMetadataPath).Str
	selection := codexMetadataWorkflow(meta)
	if meta == "" {
		selection = codexMetadataWorkflow(header)
	}
	update, latest := -1, ""
	if bytes.Contains(body, []byte(responsesConfigurationUpdate)) || JSONMayEscapePlainASCII(body) {
		if input := view.Get("input"); input.IsArray() {
			update, latest = activeReasoningUpdate(input, func(v string) bool {
				return normalizeReasoningEffortMappingSource(v) != "" || codexEffortWorkflow(v, model, selection) != ""
			})
		}
	}
	out := body
	var err error
	workflow := ""
	// Only the active slot can use the current turn's metadata to disambiguate
	// max. Top-level effort may still describe the first turn of the session.
	topSelection := selection
	if update >= 0 {
		topSelection = ""
	}
	for _, path := range []string{"reasoning.effort", "reasoning_effort"} {
		raw := view.Get(path).Str
		if name := codexEffortWorkflow(raw, model, topSelection); name != "" {
			workflow = name
			if raw != "xhigh" {
				out, err = sjson.SetBytes(out, path, "xhigh")
				if err != nil {
					return body, "", err
				}
			}
		}
	}
	if view.Get("reasoning.experimental.persistent").IsObject() {
		workflow = "persistent"
		out, err = replacePersistentReasoning(out, "reasoning", "xhigh")
		if err != nil {
			return body, "", err
		}
	}
	if update >= 0 {
		workflow = codexEffortWorkflow(latest, model, selection)
		if workflow != "" && latest != "xhigh" {
			path := fmt.Sprintf("input.%d.reasoning", update)
			if workflow == "persistent" && view.Get(path+".experimental.persistent").IsObject() {
				out, err = replacePersistentReasoning(out, path, "xhigh")
			} else {
				out, err = sjson.SetBytes(out, path+".effort", "xhigh")
			}
			if err != nil {
				return body, "", err
			}
		}
	}
	if meta != "" && selection != "" {
		updated, err := sjson.Set(meta, "reasoning_effort", "xhigh")
		if err != nil {
			return body, "", err
		}
		out, err = sjson.SetBytes(out, codexTurnMetadataPath, updated)
		if err != nil {
			return body, "", err
		}
	}
	return out, workflow, nil
}

func replacePersistentReasoning(body []byte, reasoningPath, effort string) ([]byte, error) {
	path := reasoningPath + ".experimental"
	if len(gjson.GetBytes(body, path).Map()) > 1 {
		path += ".persistent"
	}
	out, err := sjson.DeleteBytes(body, path)
	if err != nil {
		return body, err
	}
	return sjson.SetBytes(out, reasoningPath+".effort", effort)
}

func (s *OpenAIGatewayService) normalizeCodexTurnHeader(ctx context.Context, account *Account, headers http.Header) error {
	raw := headers.Get(openAIWSTurnMetadataHeader)
	if account == nil || !account.IsOpenAI() || codexMetadataWorkflow(raw) == "" || !s.settingService.IsCodexReasoningXHighCompatEnabled(ctx) {
		return nil
	}
	updated, err := sjson.Set(raw, "reasoning_effort", "xhigh")
	if err == nil {
		headers.Set(openAIWSTurnMetadataHeader, updated)
	}
	return err
}
