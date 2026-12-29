package service

import (
	"strings"

	"github.com/tidwall/gjson"
)

// IsCodexContextOutput identifies context injected by Codex separately from tool replies.
func IsCodexContextOutput(namespace, name string) bool {
	return namespace == "agent" || (namespace == "codex_app" && name == "connector_reconnected")
}

// ResponsesInputHasAgentFunctionCallOutput reports whether the top-level input
// array holds a context or connector event function_call_output without a
// call_id. Codex injects external agent context this way, including context
// tools this gateway does not know by name. Keys and string values are compared
// after JSON unescaping, through a zero-copy view of body. When a member is
// duplicated, the first occurrence is read; callers that decode the body treat
// duplicate members separately.
func ResponsesInputHasAgentFunctionCallOutput(body []byte) bool {
	input := parseRawJSONView(body).Get("input")
	if !input.IsArray() {
		return false
	}
	found := false
	input.ForEach(func(_, item gjson.Result) bool {
		if !item.IsObject() || item.Get("type").String() != "function_call_output" || !IsCodexContextOutput(item.Get("namespace").String(), item.Get("name").String()) {
			return true
		}
		if strings.TrimSpace(item.Get("call_id").String()) != "" {
			return true
		}
		found = true
		return false
	})
	return found
}

// ResponsesInputHasFunctionCallOutputNamed reports whether the top-level input
// array holds an object item whose type is "function_call_output" and whose
// name starts with one of namePrefixes. Keys and string values are compared
// after JSON unescaping, through a zero-copy view of body. When a member is
// duplicated, the first occurrence is read; callers that decode the body
// treat duplicate members separately.
func ResponsesInputHasFunctionCallOutputNamed(body []byte, namePrefixes ...string) bool {
	input := parseRawJSONView(body).Get("input")
	if !input.IsArray() {
		return false
	}
	found := false
	input.ForEach(func(_, item gjson.Result) bool {
		if !item.IsObject() || item.Get("type").String() != "function_call_output" {
			return true
		}
		name := item.Get("name").String()
		for _, prefix := range namePrefixes {
			if strings.HasPrefix(name, prefix) {
				found = true
				return false
			}
		}
		return true
	})
	return found
}
