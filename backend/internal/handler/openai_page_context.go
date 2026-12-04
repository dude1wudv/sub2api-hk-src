package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

const (
	codexSelectedPagePartPrefix      = "codex_apps_selected_page_part_"
	codexWritingBlockEditsPartPrefix = "codex_apps_writing_block_edits_part_"
)

// Codex injects external context as standalone outputs without a model tool call
// (namespace=agent). Normalize recognized items into user messages for HTTP Responses
// interoperability (#8609 / #766 / #782) while preserving HK's terminal_info support.
func normalizeCodexUntrustedContext(body []byte) ([]byte, bool) {
	if !mayContainCodexCallOutputCandidate(body,
		"codex_apps_open_page", codexSelectedPagePartPrefix,
		"browser_info", "browser_tabs", "terminal_info",
		"codex_git_state", "latex_document", "selected_capabilities",
		"codex_code_review_current_pull_request", "codex_code_review_merge_conflict",
		"codex_apps_page_task_chat_reference", "codex_apps_artifact_outline",
		"codex_apps_artifact_platform", "codex_apps_writing_block_edits",
		"goal_objective", "untrusted_context", "untrusted_content", "ide_context", "proposed_plan",
	) || !hasUniqueJSONMembers(body) {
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
		if readString("type") != "function_call_output" || readString("namespace") != "agent" {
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
		if json.Unmarshal(item["output"], &output) != nil || output == nil || !validCodexUntrustedContext(name, *output) {
			continue
		}
		text := "<external_" + name + ">" + *output + "</external_" + name + ">"
		if isCodexPageContextName(name) {
			text = "<external_" + name + ">\n" + *output + "\n</external_" + name + ">"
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
