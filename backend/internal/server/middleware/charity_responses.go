package middleware

import (
	"bytes"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Wei-Shaw/sub2api/internal/config"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

const charityResponsesGuide = "Send POST /v1/responses with JSON such as {\"model\":\"MODEL_FROM_V1_MODELS\",\"input\":\"Hello\"}. " +
	"Choose OpenAI Responses in your client. See https://free.xjtu.shop/docs?page=responses."

var (
	errCharityResponsesOnly    = infraerrors.BadRequest("CHARITY_RESPONSES_ONLY", "This public GPT group accepts Responses requests only. "+charityResponsesGuide)
	errCharityInvalidResponses = infraerrors.BadRequest("CHARITY_INVALID_RESPONSES", "")
	errCharityContextLimit     = infraerrors.BadRequest("CHARITY_CONTEXT_LIMIT_EXCEEDED",
		"公益 GPT 单次输入最多 272,000 token。请压缩对话历史后重试，或开启新会话。")
)

func validateCharityResponsesRequest(c *gin.Context, cfg *config.Config) ([]byte, error) {
	if c.Request.Method != http.MethodPost {
		return nil, errCharityResponsesOnly
	}
	switch strings.TrimRight(c.Request.URL.Path, "/") {
	case "/v1/responses", "/responses", "/backend-api/codex/responses":
	default:
		return nil, errCharityResponsesOnly
	}

	var maxBodySize int64
	if cfg != nil {
		maxBodySize = cfg.Gateway.MaxBodySize
	}
	body, err := httputil.ReadLenientJSONRequestBodyWithPrealloc(c.Request, maxBodySize)
	if err != nil {
		const component = "middleware.charity_responses"
		if !RejectRequestBodyReadError(c, component, err) {
			AbortWithRequestBodyReadFailure(c, component, err)
		}
		return nil, err
	}
	if problem := charityResponsesBodyProblem(body); problem != "" {
		return nil, infraerrors.BadRequest(errCharityInvalidResponses.Reason, problem+" "+charityResponsesGuide)
	}
	tokens, err := service.EstimateCharityResponsesInputTokens(body)
	if err != nil {
		return nil, infraerrors.BadRequest(errCharityInvalidResponses.Reason, "Unable to estimate Responses input tokens. "+charityResponsesGuide)
	}
	if tokens > service.CharityResponsesInputTokenLimit {
		return nil, errCharityContextLimit
	}
	return body, nil
}

func charityResponsesBodyProblem(body []byte) string {
	body = bytes.TrimLeft(body, " \t\r\n")
	if len(body) == 0 || body[0] != '{' || !utf8.Valid(body) || !gjson.ValidBytes(body) {
		return "The request body must be a UTF-8 JSON object."
	}
	if field := charityResponsesContextReference(body); field != "" {
		return fmt.Sprintf("公益 GPT 需要直接接收上下文来计算 token。移除 %q 后，请在 input 中直接发送相关消息或压缩结果。", field)
	}
	for _, field := range []string{"messages", "functions", "function_call", "max_tokens", "max_completion_tokens", "response_format", "stream_options", "n"} {
		if gjson.GetBytes(body, field).Exists() {
			return fmt.Sprintf("Field %q belongs to Chat Completions. Use Responses fields such as input, max_output_tokens and text.format.", field)
		}
	}
	if !nonEmptyCharityResponsesString(gjson.GetBytes(body, "model")) {
		return "model must be a non-empty string from GET /v1/models."
	}
	for _, field := range []string{"stream", "parallel_tool_calls"} {
		if value := gjson.GetBytes(body, field); value.Exists() && value.Type != gjson.True && value.Type != gjson.False && (field == "stream" || value.Type != gjson.Null) {
			return field + " must be a boolean."
		}
	}
	if maxTokens := gjson.GetBytes(body, "max_output_tokens"); maxTokens.Exists() && maxTokens.Type != gjson.Null {
		limit, err := strconv.ParseInt(maxTokens.Raw, 10, 64)
		if err != nil || limit <= 0 {
			return "max_output_tokens must be a positive integer."
		}
	}
	if problem := charityResponsesInputProblem(body); problem != "" {
		return problem
	}
	return charityResponsesToolProblem(body)
}

func charityResponsesContextReference(body []byte) string {
	var field string
	// Inspect each occurrence so the gate and an upstream decoder cannot
	// disagree about which duplicate value supplied the context.
	gjson.ParseBytes(body).ForEach(func(key, value gjson.Result) bool {
		switch strings.ToLower(key.Str) {
		case "previous_response_id", "conversation", "prompt":
			if value.Type != gjson.Null {
				field = key.Str
			}
		case "input":
			if !value.IsArray() {
				return true
			}
			value.ForEach(func(_, item gjson.Result) bool {
				item.ForEach(func(key, value gjson.Result) bool {
					if strings.EqualFold(key.Str, "type") && value.Str == "item_reference" {
						field = "item_reference"
					}
					return field == ""
				})
				return field == ""
			})
		}
		return field == ""
	})
	return field
}

func charityResponsesInputProblem(body []byte) string {
	input := gjson.GetBytes(body, "input")
	if input.Exists() && !nonEmptyCharityResponsesString(input) && !input.IsArray() {
		return "input must be a non-empty string or an array of Responses input items."
	}
	if (!input.Exists() || (input.IsArray() && input.Get("#").Int() == 0)) &&
		!nonEmptyCharityResponsesString(gjson.GetBytes(body, "instructions")) {
		return "Provide input or instructions."
	}
	if input.IsArray() {
		for _, item := range input.Array() {
			if !item.IsObject() || (!nonEmptyCharityResponsesString(item.Get("type")) && !nonEmptyCharityResponsesString(item.Get("role"))) {
				return "Each input item must be a Responses object with type or a message with role and content."
			}
			if item.Get("tool_calls").Exists() || item.Get("tool_call_id").Exists() || item.Get("role").String() == "tool" {
				return "Use function_call and function_call_output input items with matching call_id values for tool history."
			}
			if item.Get("type").String() == "message" || (!item.Get("type").Exists() && item.Get("role").Exists()) {
				role, content := item.Get("role"), item.Get("content")
				switch role.String() {
				case "user", "assistant", "developer", "system":
				default:
					return "A Responses message needs a user, assistant, developer or system role."
				}
				if content.Type != gjson.String && !content.IsArray() {
					return "A Responses message needs string content or an array of Responses content parts."
				}
				if content.IsArray() {
					for _, part := range content.Array() {
						switch part.Get("type").String() {
						case "text", "image_url":
							return "Use Responses content parts such as input_text and input_image."
						}
					}
				}
			}
		}
	}
	return ""
}

func charityResponsesToolProblem(body []byte) string {
	if tools := gjson.GetBytes(body, "tools"); tools.Exists() && tools.Type != gjson.Null {
		if !tools.IsArray() {
			return "tools must be an array of Responses tool definitions."
		}
		for _, tool := range tools.Array() {
			if !tool.IsObject() || !nonEmptyCharityResponsesString(tool.Get("type")) {
				return "Each tools entry must be an object with a type."
			}
			if tool.Get("type").String() == "function" {
				if tool.Get("function").Exists() || !nonEmptyCharityResponsesString(tool.Get("name")) {
					return "Responses function tools put name, description and parameters directly on the tool object, alongside type: function."
				}
				if schema := tool.Get("parameters"); schema.Exists() && schema.Type != gjson.Null && !schema.IsObject() {
					return "Function tool parameters must be a JSON Schema object."
				}
			}
		}
	}
	if choice := gjson.GetBytes(body, "tool_choice"); choice.Exists() && choice.Type != gjson.Null {
		switch {
		case choice.Type == gjson.String && (choice.String() == "auto" || choice.String() == "none" || choice.String() == "required"):
		case choice.IsObject() && nonEmptyCharityResponsesString(choice.Get("type")):
			if choice.Get("function").Exists() || (choice.Get("type").String() == "function" && !nonEmptyCharityResponsesString(choice.Get("name"))) {
				return "To force a function, set tool_choice to {\"type\":\"function\",\"name\":\"YOUR_TOOL\"}."
			}
		default:
			return "tool_choice must be auto, none, required or a Responses tool selection object."
		}
	}
	return ""
}

func nonEmptyCharityResponsesString(value gjson.Result) bool {
	return value.Type == gjson.String && strings.TrimSpace(value.String()) != ""
}
