package service

import (
	"encoding/json"
	"errors"
	"regexp"
	"strings"

	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

var (
	errDeepSeekToolCompatBody = errors.New("request body must be a JSON object")
	errDeepSeekToolCompatURL  = errors.New("last user input must contain exactly one HTTP/HTTPS URL")
)

var deepSeekToolHTTPURLPattern = regexp.MustCompile("(?i)https?://[^\\s<>\\\"'`，。！？；、（）]+")

// DeepSeekToolKindFromModel recognizes the historical model aliases. The
// endpoint action remains authoritative when this field is present.
func DeepSeekToolKindFromModel(model string) (DeepSeekToolKind, bool) {
	switch strings.TrimSpace(model) {
	case "deepseek-" + string(DeepSeekToolSearch):
		return DeepSeekToolSearch, true
	case "deepseek-" + string(DeepSeekToolFetch):
		return DeepSeekToolFetch, true
	default:
		return "", false
	}
}

// IsDeepSeekToolCompatibilityPath limits the legacy model contract to the
// OpenAI text endpoints that historically accepted a model field.
func IsDeepSeekToolCompatibilityPath(path string) bool {
	path = strings.TrimSpace(path)
	return strings.HasSuffix(path, "/chat/completions") || strings.HasSuffix(path, "/responses")
}

// DeepSeekToolKindFromLegacyRequest returns the tool selected by an exact
// historical model alias. Invalid JSON is left to the normal request parser.
func DeepSeekToolKindFromLegacyRequest(body []byte) (DeepSeekToolKind, bool) {
	model := gjson.GetBytes(body, "model")
	if model.Type != gjson.String {
		return "", false
	}
	return DeepSeekToolKindFromModel(model.String())
}

// NormalizeDeepSeekToolBody removes the optional compatibility model from a
// native /v1/tools request. The URL action remains the operation selector.
func NormalizeDeepSeekToolBody(kind DeepSeekToolKind, body []byte) ([]byte, error) {
	if kind.Endpoint() == "" || !gjson.ValidBytes(body) || !gjson.ParseBytes(body).IsObject() {
		return nil, errDeepSeekToolCompatBody
	}
	if !gjson.GetBytes(body, "model").Exists() {
		return body, nil
	}
	normalized, err := sjson.DeleteBytes(body, "model")
	if err != nil {
		return nil, errDeepSeekToolCompatBody
	}
	return normalized, nil
}

// NormalizeLegacyDeepSeekToolRequest converts a historical chat or Responses
// request into the native Search / Fetch JSON contract. Explicit query or URL
// fields have priority. Missing fields are derived only from the last user
// input so the result is deterministic.
func NormalizeLegacyDeepSeekToolRequest(protocol string, body []byte) (DeepSeekToolKind, []byte, error) {
	kind, ok := DeepSeekToolKindFromLegacyRequest(body)
	if !ok {
		return "", nil, nil
	}
	var request map[string]json.RawMessage
	// Reject duplicate keys before unmarshalling can collapse them.
	if !validDeepSeekSuiteJSON(body) || json.Unmarshal(body, &request) != nil {
		return kind, nil, errDeepSeekToolCompatBody
	}

	if kind == DeepSeekToolSearch {
		if _, exists := request["query"]; !exists && !strings.EqualFold(strings.TrimSpace(gjson.GetBytes(body, "type").Str), "image_to_image") {
			text, found := lastDeepSeekToolUserInput(protocol, body)
			if !found {
				return kind, nil, errors.New("query is required or must be available in the last user input")
			}
			value, _ := json.Marshal(strings.TrimSpace(text))
			request["query"] = value
		}
	} else {
		if _, exists := request["url"]; !exists {
			text, found := lastDeepSeekToolUserInput(protocol, body)
			if !found {
				return kind, nil, errDeepSeekToolCompatURL
			}
			rawURL, found := deepSeekToolHTTPURL(text)
			if !found {
				return kind, nil, errDeepSeekToolCompatURL
			}
			value, _ := json.Marshal(rawURL)
			request["url"] = value
		}
	}

	// These fields describe the old chat envelope and have no meaning for the
	// native tool endpoint. Documented tool options remain untouched.
	for _, field := range []string{
		"model", "messages", "input", "stream", "max_tokens", "max_output_tokens",
		"temperature", "top_p", "tools", "tool_choice", "response_format",
	} {
		delete(request, field)
	}
	normalized, err := json.Marshal(request)
	if err != nil {
		return kind, nil, errDeepSeekToolCompatBody
	}
	return kind, normalized, nil
}

func lastDeepSeekToolUserInput(protocol string, body []byte) (string, bool) {
	root := gjson.ParseBytes(body)
	if protocol == "responses" {
		input := root.Get("input")
		if input.Type == gjson.String {
			return input.String(), true
		}
		if input.IsArray() {
			items := input.Array()
			for index := len(items) - 1; index >= 0; index-- {
				item := items[index]
				role := strings.ToLower(strings.TrimSpace(item.Get("role").String()))
				typeName := strings.ToLower(strings.TrimSpace(item.Get("type").String()))
				if role != "user" && (role != "" || (typeName != "message" && typeName != "input_text")) {
					continue
				}
				text, found := deepSeekToolText(item.Get("content"))
				if !found && typeName == "input_text" {
					text, found = deepSeekToolText(item)
				}
				if found {
					return text, true
				}
				if role == "user" {
					return "", true
				}
			}
		}
		return "", false
	}

	messages := root.Get("messages")
	if !messages.IsArray() {
		return "", false
	}
	items := messages.Array()
	for index := len(items) - 1; index >= 0; index-- {
		item := items[index]
		if strings.ToLower(strings.TrimSpace(item.Get("role").String())) != "user" {
			continue
		}
		text, found := deepSeekToolText(item.Get("content"))
		if found {
			return text, true
		}
		return "", true
	}
	return "", false
}

func deepSeekToolText(value gjson.Result) (string, bool) {
	if value.Type == gjson.String {
		return value.String(), true
	}
	if value.IsArray() {
		parts := make([]string, 0, len(value.Array()))
		for _, item := range value.Array() {
			text, found := deepSeekToolText(item)
			if found && strings.TrimSpace(text) != "" {
				parts = append(parts, text)
			}
		}
		if len(parts) > 0 {
			return strings.Join(parts, "\n"), true
		}
		return "", false
	}
	if value.IsObject() {
		if text := value.Get("text"); text.Type == gjson.String {
			return text.String(), true
		}
		if content := value.Get("content"); content.Exists() {
			return deepSeekToolText(content)
		}
	}
	return "", false
}

func deepSeekToolHTTPURL(text string) (string, bool) {
	// Count schemes separately so adjacent links cannot be read as one URL.
	lower := strings.ToLower(text)
	if strings.Count(lower, "http://")+strings.Count(lower, "https://") != 1 {
		return "", false
	}
	match := deepSeekToolHTTPURLPattern.FindString(text)
	return strings.TrimRight(match, ".,!?;:)]}："), match != ""
}
