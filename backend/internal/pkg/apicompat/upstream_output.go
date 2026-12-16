package apicompat

import (
	"strings"

	"github.com/tidwall/gjson"
)

func openAIStreamItemHasVisibleOutput(item gjson.Result) bool {
	if hasOutputString(item, "arguments", "input", "result", "text", "refusal") || nonemptyToolInput(item.Get("input")) {
		return true
	}
	for _, path := range []string{"content", "summary"} {
		for _, part := range item.Get(path).Array() {
			if hasOutputString(part, "text", "transcript", "refusal") {
				return true
			}
		}
	}
	return false
}

// Structural progress can commit an attempt and disarm first-output failover,
// but TTFT should start only when the stream carries content a client can use.
func ResponsesHasOutput(data, eventType string) bool {
	trimmed := strings.TrimSpace(data)
	if trimmed == "" || trimmed == "[DONE]" || !gjson.Valid(trimmed) {
		return false
	}
	eventType = strings.TrimSpace(eventType)
	if eventType == "" {
		eventType = strings.TrimSpace(gjson.Get(trimmed, "type").String())
	}
	if e := gjson.Get(trimmed, "error"); e.Exists() && e.Type != gjson.Null {
		return false
	}
	switch eventType {
	case "response.output_text.delta", "response.reasoning_summary_text.delta", "response.reasoning_text.delta",
		"response.audio_transcript.delta", "response.audio.delta", "response.output_audio.delta", "response.output_audio_transcript.delta",
		"response.function_call_arguments.delta", "response.custom_tool_call_input.delta", "response.refusal.delta",
		"response.code_interpreter_call_code.delta":
		return hasOutputString(gjson.Parse(trimmed), "delta")
	case "response.refusal.done":
		return hasOutputString(gjson.Parse(trimmed), "refusal")
	case "response.output_text.done",
		"response.reasoning_summary_text.done",
		"response.reasoning_text.done",
		"response.audio_transcript.done":
		return gjson.Get(trimmed, "text").String() != ""
	case "response.function_call_arguments.done":
		return gjson.Get(trimmed, "arguments").String() != ""
	case "response.custom_tool_call_input.done":
		return gjson.Get(trimmed, "input").String() != ""
	case "response.image_generation_call.partial_image":
		return gjson.Get(trimmed, "partial_image_b64").String() != ""
	case "response.content_part.added", "response.content_part.done",
		"response.reasoning_summary_part.added", "response.reasoning_summary_part.done":
		part := gjson.Get(trimmed, "part")
		return hasOutputString(part, "text", "transcript", "refusal")
	case "response.output_item.added", "response.output_item.done":
		return openAIStreamItemHasVisibleOutput(gjson.Get(trimmed, "item"))
	case "response.completed", "response.done":
		for _, item := range gjson.Get(trimmed, "response.output").Array() {
			if openAIStreamItemHasVisibleOutput(item) {
				return true
			}
		}
	}
	return false
}

// HasUpstreamOutput inspects the upstream envelope, before compatibility
// conversion can synthesize a role, a placeholder or a terminal event.
func HasUpstreamOutput(data []byte) bool {
	if !gjson.ValidBytes(data) {
		return false
	}
	root := gjson.ParseBytes(data)
	if v := root.Get("error"); v.Exists() && v.Type != gjson.Null {
		return false
	}
	if inner := root.Get("response"); inner.IsObject() && root.Get("type").String() == "" {
		root = inner
	}
	event := root.Get("type").String()
	if strings.HasPrefix(event, "response.") {
		return ResponsesHasOutput(root.Raw, event)
	}
	switch event {
	case "content_block_delta":
		delta := root.Get("delta")
		return hasOutputString(delta, "text", "thinking", "partial_json", "refusal")
	case "message":
		for _, part := range root.Get("content").Array() {
			if hasOutputString(part, "text", "thinking", "source.data") || nonemptyToolInput(part.Get("input")) {
				return true
			}
		}
		return false
	case "content_block_start":
		part := root.Get("content_block")
		return hasOutputString(part, "text", "thinking", "source.data") || nonemptyToolInput(part.Get("input"))
	case "message_start", "message_delta", "message_stop", "ping", "keepalive", "error":
		return false
	}
	for _, item := range root.Get("output").Array() {
		if openAIStreamItemHasVisibleOutput(item) {
			return true
		}
	}
	for _, choice := range root.Get("choices").Array() {
		delta := choice.Get("delta")
		if !delta.Exists() {
			delta = choice.Get("message")
		}
		if hasOutputString(choice, "text") || hasOutputString(delta, "content", "reasoning_content", "reasoning", "refusal", "function_call.arguments", "audio.data", "audio.transcript") {
			return true
		}
		for _, part := range delta.Get("content").Array() {
			if hasOutputString(part, "text", "image_url.url", "audio.data") {
				return true
			}
		}
		for _, call := range delta.Get("tool_calls").Array() {
			if hasOutputString(call, "function.arguments", "custom.input") {
				return true
			}
		}
	}
	for _, candidate := range root.Get("candidates").Array() {
		for _, part := range candidate.Get("content.parts").Array() {
			if hasOutputString(part, "text", "inlineData.data", "inline_data.data", "executableCode.code", "codeExecutionResult.output", "fileData.fileUri") ||
				nonemptyToolInput(part.Get("functionCall.args")) || nonemptyToolInput(part.Get("function_call.args")) {
				return true
			}
		}
	}
	for _, image := range root.Get("data").Array() {
		if hasOutputString(image, "b64_json", "url") {
			return true
		}
	}
	return hasOutputString(root, "b64_json", "partial_image_b64")
}

func hasOutputString(r gjson.Result, paths ...string) bool {
	for _, path := range paths {
		if v := r.Get(path); v.Type == gjson.String && v.Str != "" {
			return true
		}
	}
	return false
}

func nonemptyToolInput(v gjson.Result) bool {
	if v.Type == gjson.String {
		return v.Str != ""
	}
	if !v.IsObject() {
		return false
	}
	found := false
	v.ForEach(func(_, _ gjson.Result) bool { found = true; return false })
	return found
}
