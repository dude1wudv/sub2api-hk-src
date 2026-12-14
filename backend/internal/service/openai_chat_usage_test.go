//go:build unit

package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

const mixedChatUsage = `{"prompt_tokens":1000,"completion_tokens":50,"total_tokens":1050,
	"prompt_tokens_details":{"cached_tokens":800,"cache_creation_tokens":100,"cache_write_tokens_details":{"ttl_30m_tokens":40,"ttl_12h_tokens":60},"text_tokens":0,"image_tokens":20},
	"completion_tokens_details":{"text_tokens":0,"reasoning_tokens":10,"image_tokens":5},
	"input_tokens":200,"output_tokens":60,
	"input_tokens_details":{"cached_tokens":1,"cache_write_tokens":17,"cache_write_tokens_details":{"ttl_30m_tokens":17,"ttl_12h_tokens":0},"image_tokens":88},
	"output_tokens_details":{"reasoning_tokens":70,"image_tokens":33},
	"billing_usage":{"nested":true},"usage_source":"anthropic","usage_semantic":"openai","claude_cache_creation_5_m_tokens":100}`

func TestChatUsageBillingAndWire(t *testing.T) {
	for _, mode := range []string{"raw", "raw stream", "passthrough", "passthrough stream", "passthrough buffered SSE"} {
		t.Run(mode, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
			svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig()}
			account := rawChatCompletionsTestAccount()
			contentType := "application/json"
			usage := strings.ReplaceAll(mixedChatUsage, "\n", "")
			body := `{"object":"chat.completion","choices":[{"message":{"role":"assistant","content":"ok"}}],"usage":` + usage + `}`
			stream := strings.Contains(mode, "stream") || strings.Contains(mode, "SSE")
			if stream {
				contentType = "text/event-stream"
				chunk := `data:  {"object":"chat.completion.chunk","choices":[],"usage":` + usage + "}\r\n\r\n"
				body = `data: {"object":"chat.completion.chunk","choices":[{"delta":{"content":"ok"}}]}` + "\r\n\r\n" + chunk + chunk + "data: [DONE]\r\n\r\n"
			}
			resp := &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{
				"Content-Type": {contentType}, mshCacheWrite5mHeader: {"40"}, mshCacheWrite1hHeader: {"60"},
			}}
			var got OpenAIUsage
			switch mode {
			case "raw", "raw stream":
				svc.httpUpstream = &httpUpstreamRecorder{resp: resp}
				request := []byte(`{"model":"gpt-5.4","messages":[{"role":"user","content":"hi"}],"stream":` + strconv.FormatBool(stream) + `}`)
				result, err := svc.forwardAsRawChatCompletions(context.Background(), c, account, request, "")
				require.NoError(t, err)
				got = result.Usage
				require.Equal(t, 40, got.CacheCreation5mTokens)
				require.Equal(t, 60, got.CacheCreation1hTokens)
				require.Contains(t, rec.Body.String(), `"ephemeral_1h_input_tokens":60`)
			case "passthrough stream":
				result, err := svc.handleStreamingResponsePassthrough(context.Background(), resp, c, account, time.Now(), "", "")
				require.NoError(t, err)
				got = *result.usage
			default:
				result, err := svc.handleNonStreamingResponsePassthrough(context.Background(), resp, c, account, "", "")
				require.NoError(t, err)
				got = *result.usage
			}
			require.Equal(t, 1000, got.InputTokens)
			require.Equal(t, 50, got.OutputTokens)
			require.Equal(t, 20, got.ImageInputTokens)
			require.Equal(t, 5, got.ImageOutputTokens)
			require.Equal(t, 800, got.CacheReadInputTokens)
			require.Equal(t, 100, got.CacheCreationInputTokens)
			require.Equal(t, 40, got.CacheCreation30mInputTokens)
			require.Equal(t, 60, got.CacheCreation12hInputTokens)
			require.Equal(t, 100, got.billingUsageTokens().InputTokens)
			wire := rec.Body.String()
			if stream {
				require.Contains(t, wire, "data: [DONE]")
				require.Equal(t, 2, strings.Count(wire, `"prompt_tokens":1000`))
			}
			for _, field := range []string{"billing_usage", "usage_source", "usage_semantic", "input_tokens", "output_tokens", "input_tokens_details", "output_tokens_details", "claude_cache_creation_5_m_tokens"} {
				require.NotContains(t, wire, `"`+field+`"`)
			}
			require.Contains(t, wire, `"text_tokens":180`)
			require.Contains(t, wire, `"text_tokens":35`)
		})
	}
}

func TestChatUsageProtocolAndSettlement(t *testing.T) {
	for _, tc := range []struct {
		name, usage           string
		input, output, cached int
	}{
		{"explicit zeros", `{"prompt_tokens":0,"completion_tokens":0,"input_tokens":10,"output_tokens":20,"prompt_tokens_details":{"cached_tokens":0},"input_tokens_details":{"cached_tokens":8}}`, 0, 0, 0},
		{"missing aliases", `{"prompt_tokens":null,"input_tokens":10,"output_tokens":20}`, 10, 20, 0},
		{"Grok separate reasoning", `{"prompt_tokens":32,"completion_tokens":9,"input_tokens":11,"output_tokens":103,"total_tokens":135,"completion_tokens_details":{"reasoning_tokens":94}}`, 32, 103, 0},
		{"folded reasoning", `{"prompt_tokens":32,"completion_tokens":103,"input_tokens":11,"output_tokens":9,"total_tokens":135,"completion_tokens_details":{"reasoning_tokens":94}}`, 32, 103, 0},
		{"mixed cache", mixedChatUsage, 1000, 50, 800},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := []byte(`{"choices":[],"usage":` + tc.usage + `}`)
			got, ok := extractOpenAIUsageFromJSONBytes(body)
			require.True(t, ok)
			var tracker openAIIncompleteUsage
			tracker.Observe(body)
			tracker.Apply(&got, 0, false, "")
			require.Equal(t, tc.input, got.InputTokens)
			require.Equal(t, tc.output, got.OutputTokens)
			require.Equal(t, tc.cached, got.CacheReadInputTokens)
		})
	}
}

func TestChatUsageCacheWritePrecedence(t *testing.T) {
	for _, tc := range []struct {
		name, field string
		write, text int
	}{
		{"missing", "", 4, 6},
		{"zero", `"cache_write_tokens":0,`, 0, 10},
		{"null", `"cache_write_tokens":null,`, 0, 10},
		{"negative", `"cache_write_tokens":-2,`, 0, 10},
		{"positive", `"cache_write_tokens":2,`, 2, 10},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := []byte(`{"choices":[],"usage":{"prompt_tokens":10,"input_tokens_details":{"cache_write_tokens":8},"prompt_tokens_details":{` +
				tc.field + `"cache_creation_tokens":4,"text_tokens":6}}}`)
			got, ok := extractOpenAIUsageFromJSONBytes(body)
			require.True(t, ok)
			require.Equal(t, tc.write, got.CacheCreationInputTokens)
			clean := sanitizeChatUsageJSON(body, false)
			require.EqualValues(t, tc.text, gjson.GetBytes(clean, "usage.prompt_tokens_details.text_tokens").Int())
		})
	}
}

func TestChatUsageSanitize(t *testing.T) {
	duplicate := []byte(`{"choices":[],"usage":{"prompt_tokens":0,"prompt_tokens":42,"completion_tokens":5}}`)
	require.JSONEq(t, `{"choices":[],"usage":{"prompt_tokens":0,"completion_tokens":5}}`, string(sanitizeChatUsageJSON(duplicate, true)))
	responseUsage := strings.Replace(mixedChatUsage, `"total_tokens":1050`, `"total_tokens":260`, 1)
	for _, body := range []string{
		`{"object":"response","usage":` + responseUsage + `}`,
		`{"type":"response.completed","response":{"usage":` + responseUsage + `}}`,
	} {
		got, ok := extractOpenAIUsageFromJSONBytes([]byte(body))
		require.True(t, ok)
		require.Equal(t, 200, got.InputTokens)
		require.Equal(t, 60, got.OutputTokens)
		require.Equal(t, 1, got.CacheReadInputTokens)
		require.Equal(t, body, string(sanitizeChatUsageJSON([]byte(body), false)))
	}
	for _, body := range []string{
		`{"object":"chat.completion","usage":{"prompt_tokens":null,"input_tokens":42,"output_tokens":5}}`,
		`{"choices":[],"usage":{"prompt_tokens":100,"prompt_tokens_details":{"cached_tokens":40,"cache_write_tokens":20,"text_tokens":40}}}`,
		`{"choices":[],"usage":{"prompt_tokens":10,"usage_source":"private"`,
	} {
		require.Equal(t, body, string(sanitizeChatUsageJSON([]byte(body), true)))
	}
	line := `data:  {"object":"chat.completion.chunk","usage":{"prompt_tokens":32,"completion_tokens":9,"total_tokens":135,"input_tokens":0,"input_tokens":50,"billing\u005fusage":{},"completion_tokens_details":{"text_tokens":0,"text_tokens":-1,"reasoning_tokens":94}}}` + "\r\n"
	wire := sanitizeChatUsageSSEBody(": ping\r\n" + line + "\r\ndata: [DONE]\r\n")
	require.True(t, strings.HasPrefix(wire, ": ping\r\ndata:  {"))
	require.True(t, strings.HasSuffix(wire, "}\r\n\r\ndata: [DONE]\r\n"))
	require.NotContains(t, wire, "input_tokens")
	require.NotContains(t, wire, "billing")
	require.Equal(t, 1, strings.Count(wire, "text_tokens"))
	require.Contains(t, wire, `"text_tokens":9`)
	wrapped := []byte(`{"data":{"object":"chat.completion","usage":` + mixedChatUsage + `}}`)
	clean := sanitizeChatUsageJSON(wrapped, false)
	require.True(t, gjson.ValidBytes(clean))
	require.False(t, gjson.GetBytes(clean, "data.usage.billing_usage").Exists())
}

func TestChatUsageStreamSnapshots(t *testing.T) {
	svc := &OpenAIGatewayService{}
	var got OpenAIUsage
	svc.parseSSEUsage(`{"object":"chat.completion.chunk","usage":{"prompt_tokens":10,"completion_tokens":8}}`, &got)
	svc.parseSSEUsage(`{"object":"chat.completion.chunk","usage":{"completion_tokens":9}}`, &got)
	require.Equal(t, 10, got.InputTokens)
	require.Equal(t, 9, got.OutputTokens)
	svc.parseSSEUsage(`{"object":"chat.completion.chunk","usage":{"prompt_tokens":10,"completion_tokens":0,"output_tokens":9}}`, &got)
	require.Equal(t, 10, got.InputTokens)
	require.Zero(t, got.OutputTokens)
}
