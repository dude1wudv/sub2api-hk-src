package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

const (
	codexSelectedPagePartPrefix      = "codex_apps_selected_page_part_"
	codexWritingBlockEditsPartPrefix = "codex_apps_writing_block_edits_part_"
)

// codexContextTagName is the shape of the context names Codex derives from
// its context keys; only such names are safe to embed in a tag.
var codexContextTagName = regexp.MustCompile(`^[A-Za-z0-9_]{1,128}$`)

// mayContainCodexAgentContext is the cheap gate for agent context outputs.
// Names are not enumerated: Codex keeps adding context tools, and any agent
// namespace output without a call_id is injected context, not a tool result.
// The type and namespace are JSON strings, which appear literally unless a
// \u escape spells their letters; without either the body cannot match.
func mayContainCodexAgentContext(body []byte) bool {
	if !service.JSONMayEscapePlainASCII(body) &&
		(!bytes.Contains(body, []byte("function_call_output")) || (!bytes.Contains(body, []byte("agent")) && !bytes.Contains(body, []byte("codex_app")))) {
		return false
	}
	return service.ResponsesInputHasAgentFunctionCallOutput(body)
}

// Codex injects external context as standalone outputs, without a model tool call.
// Use the legacy user-message representation for HTTP Responses interoperability.
func normalizeCodexUntrustedContext(body []byte) ([]byte, bool) {
	if !mayContainCodexAgentContext(body) || !hasUniqueJSONMembers(body) {
		return body, false
	}
	var request map[string]json.RawMessage
	if json.Unmarshal(body, &request) != nil {
		return body, false
	}
	var input []json.RawMessage
	if json.Unmarshal(request["input"], &input) != nil {
		return body, false
	}
	changed := false
	for i, raw := range input {
		var item map[string]json.RawMessage
		if json.Unmarshal(raw, &item) != nil {
			continue
		}
		readString := func(key string) string {
			var value string
			_ = json.Unmarshal(item[key], &value)
			return value
		}
		if readString("type") != "function_call_output" || !service.IsCodexContextOutput(readString("namespace"), readString("name")) {
			continue
		}
		if callID, exists := item["call_id"]; exists {
			var value string
			if bytes.Equal(bytes.TrimSpace(callID), []byte("null")) || json.Unmarshal(callID, &value) != nil || strings.TrimSpace(value) != "" {
				continue
			}
		}
		name := readString("name")
		var output *string
		if json.Unmarshal(item["output"], &output) != nil || output == nil {
			continue
		}
		text, ok := codexUntrustedContextText(name, *output)
		if !ok {
			continue
		}
		message := map[string]any{
			"type": "message",
			"role": "user",
			"content": []map[string]string{{
				"type": "input_text",
				"text": text,
			}},
		}
		encoded, err := json.Marshal(message)
		if err != nil {
			return body, false
		}
		input[i] = encoded
		changed = true
	}
	if !changed {
		return body, false
	}
	encodedInput, err := json.Marshal(input)
	if err != nil {
		return body, false
	}
	request["input"] = encodedInput
	encoded, err := json.Marshal(request)
	if err != nil {
		return body, false
	}
	return encoded, true
}

// codexUntrustedContextText renders an agent context output as user text.
// Known context names keep their existing tags and format checks. Any other
// name is still context when it comes from the agent namespace, so it is
// rendered the way Codex renders context when it does not send it as a tool
// output: <external_{name}>. The name is client supplied, so it is only used
// as a tag when it has the shape Codex derives names in; anything else falls
// back to a generic tag.
func codexUntrustedContextText(name, output string) (string, bool) {
	if !isCodexNonBlankTextContextName(name) && name != "untrusted_content" && name != "proposed_plan" && !isCodexPageContextName(name) {
		tag := "agent_context"
		if codexContextTagName.MatchString(name) {
			tag = name
		}
		return "<external_" + tag + ">" + output + "</external_" + tag + ">", true
	}
	if !validCodexUntrustedContext(name, output) {
		return "", false
	}
	text := "<external_" + name + ">" + output + "</external_" + name + ">"
	if validCodexPageContext(name, output) {
		text = "<external_" + name + ">\n" + output + "\n</external_" + name + ">"
	}
	return text, true
}

func isCodexPageContextName(name string) bool {
	return name == "codex_apps_open_page" || strings.HasPrefix(name, codexSelectedPagePartPrefix)
}

func isCodexNonBlankTextContextName(name string) bool {
	switch name {
	case "browser_info",
		"browser_tabs",
		"terminal_info",
		"codex_git_state",
		"latex_document",
		"selected_capabilities",
		"codex_code_review_current_pull_request",
		"codex_code_review_merge_conflict",
		"codex_apps_page_task_chat_reference",
		"codex_apps_artifact_outline",
		"codex_apps_artifact_platform",
		"codex_apps_writing_block_edits",
		"goal_objective",
		"untrusted_context",
		"ide_context":
		return true
	default:
		_, _, ok := parseCodexPartRange(name, codexWritingBlockEditsPartPrefix)
		return ok
	}
}

func validCodexUntrustedContext(name, output string) bool {
	switch {
	case isCodexNonBlankTextContextName(name):
		return strings.TrimSpace(output) != ""
	case name == "untrusted_content":
		// Codex's fallback for an unnamed context source can carry any text, including an empty value.
		return true
	case name == "proposed_plan":
		// Codex splits an approved plan by byte length, so a chunk can be all whitespace.
		return output != ""
	default:
		return validCodexPageContext(name, output)
	}
}

func validCodexPageContext(name, output string) bool {
	if name == "codex_apps_open_page" {
		return validCodexPageSnapshot(output)
	}
	part, total, ok := parseCodexPartRange(name, codexSelectedPagePartPrefix)
	if !ok {
		return false
	}
	header, snapshot, ok := strings.Cut(output, "\n")
	if !ok || strings.TrimSuffix(header, "\r") != fmt.Sprintf("Companion Page snapshot part %d of %d:", part, total) || strings.TrimSpace(snapshot) == "" {
		return false
	}
	// A multi-part snapshot may split inside a JSON string; preserve each chunk verbatim.
	return total > 1 || validCodexPageSnapshot(snapshot)
}

func parseCodexPartRange(name, prefix string) (part, total int, ok bool) {
	rest, hasPrefix := strings.CutPrefix(name, prefix)
	if !hasPrefix {
		return 0, 0, false
	}
	partStr, totalStr, hasSep := strings.Cut(rest, "_of_")
	if !hasSep {
		return 0, 0, false
	}
	part, ok = parsePositiveCanonicalInt(partStr)
	if !ok {
		return 0, 0, false
	}
	total, ok = parsePositiveCanonicalInt(totalStr)
	if !ok || part > total {
		return 0, 0, false
	}
	return part, total, true
}

func parsePositiveCanonicalInt(s string) (int, bool) {
	if len(s) == 0 || s[0] < '1' || s[0] > '9' {
		return 0, false
	}
	for i := 1; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 {
		return 0, false
	}
	return n, true
}

func validCodexPageSnapshot(text string) bool {
	if !hasUniqueJSONMembers([]byte(text)) {
		return false
	}
	var snapshot map[string]json.RawMessage
	if json.Unmarshal([]byte(text), &snapshot) != nil {
		return false
	}
	id, exists := snapshot["page_id"]
	if !exists {
		return false
	}
	if bytes.Equal(bytes.TrimSpace(id), []byte("null")) {
		return true
	}
	var value string
	return json.Unmarshal(id, &value) == nil && strings.TrimSpace(value) != ""
}
