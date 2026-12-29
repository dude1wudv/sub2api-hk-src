//go:build unit

package service

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// Under synctest, metadata arrives immediately, the first output after 30 ms,
// and the frame delimiter and terminal event another 30 ms later.
func compatTimingResponse(c *gin.Context, prefix, output, tail string) *http.Response {
	return &http.Response{
		Request:    TraceUpstreamDispatch(c.Request),
		Header:     http.Header{"Content-Type": {"text/event-stream"}},
		StatusCode: http.StatusOK,
		Body: io.NopCloser(io.MultiReader(strings.NewReader(prefix),
			&openAIChatFallbackDelayReader{Reader: strings.NewReader(output)},
			&openAIChatFallbackDelayReader{Reader: strings.NewReader(tail)})),
	}
}

type compatSlowClient struct {
	gin.ResponseWriter
	delayed bool
}

func (w *compatSlowClient) Write(data []byte) (int, error) {
	if !w.delayed {
		w.delayed = true
		time.Sleep(150 * time.Millisecond)
	}
	return w.ResponseWriter.Write(data)
}

func TestOpenAICompatTTFTResponses(t *testing.T) {
	for _, route := range []string{"chat", "messages", "chat-queued", "messages-queued", "chat-buffered", "messages-buffered"} {
		t.Run(route, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				_, c, _ := newPreContentContext()
				svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig()}
				if strings.HasSuffix(route, "-queued") {
					svc.cfg.Gateway.StreamKeepaliveInterval = 10
					if route == "messages-queued" {
						c.Writer = &compatSlowClient{ResponseWriter: c.Writer}
					}
				}
				start := time.Now().Add(-time.Minute)
				resp := compatTimingResponse(c, preContentCreatedFrame+
					`data: {"type":"response.output_text.delta","delta":""}`+"\n\n",
					"event: response.output_text.delta\n"+`data: {"delta":"hi","output_index":0,"content_index":0}`+"\n",
					"\n"+`data: {"type":"response.completed","response":{"id":"resp_pre","status":"completed","output":[],"usage":{"input_tokens":3,"output_tokens":1}}}`)
				var result *OpenAIForwardResult
				var err error
				account := rawChatCompletionsTestAccount()
				switch route {
				case "chat", "chat-queued":
					result, err = svc.handleChatStreamingResponse(resp, c, account, "m", "m", "m", start, 0)
				case "messages", "messages-queued":
					result, err = svc.handleAnthropicStreamingResponse(resp, c, account, "m", "m", "m", start)
				case "chat-buffered":
					result, err = svc.handleChatBufferedStreamingResponse(resp, c, account, "m", "m", "m", start)
				case "messages-buffered":
					result, err = svc.handleAnthropicBufferedStreamingResponse(resp, c, account, "m", "m", "m", start)
				}
				require.NoError(t, err)
				require.NotNil(t, result.FirstTokenMs)
				require.Equal(t, 30, *result.FirstTokenMs)
				if route == "messages-queued" {
					// Holding pre-content lifecycle frames defers the first client write
					// until the first complete delta at 60 ms. TTFT above remains 30 ms.
					require.Equal(t, time.Minute+210*time.Millisecond, result.Duration)
				} else {
					require.Equal(t, time.Minute+60*time.Millisecond, result.Duration)
				}
				require.Equal(t, 1, result.Usage.OutputTokens)
			})
		})
	}
}

func TestOpenAICompatTTFTChat(t *testing.T) {
	for _, raw := range []bool{true, false} {
		for _, output := range []string{"", `data: {"choices":[{"delta":{"reasoning_content":"thought"}}]}`} {
			synctest.Test(t, func(t *testing.T) {
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
				svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig()}
				start := time.Now().Add(-time.Minute)
				resp := compatTimingResponse(c, `data: {"choices":[{"delta":{"role":"assistant","content":""}}]}`+"\n\n"+
					`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call","function":{"name":"lookup","arguments":""}}]}}]}`+"\n\n",
					output+"\n", "\n"+`data: {"choices":[],"usage":{"prompt_tokens":3,"completion_tokens":1}}`+"\n\ndata: [DONE]\n\n")
				var first *int
				if raw {
					result, err := svc.streamRawChatCompletions(c, resp, rawChatCompletionsTestAccount(), "m", "m", "m", nil, nil, start, 0)
					require.NoError(t, err)
					require.True(t, c.Writer.Written())
					first = result.FirstTokenMs
				} else {
					scan := svc.scanCCStream(c, resp, rawChatCompletionsTestAccount(), "m", "test", "", start, func(*apicompat.ChatCompletionsChunk) {})
					require.NoError(t, scan.Err)
					require.True(t, scan.SawDone)
					first = scan.FirstTokenMs
				}
				if output == "" {
					require.Nil(t, first)
				} else {
					require.NotNil(t, first)
					require.Equal(t, 30, *first)
				}
			})
		}
	}
}

func TestOpenAICompatTTFTNativeAnthropic(t *testing.T) {
	for _, route := range []string{"chat", "responses", "chat-buffered", "responses-buffered", "messages"} {
		t.Run(route, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				_, c, _ := newPreContentContext()
				svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig()}
				start := time.Now().Add(-time.Minute)
				sse, err := io.ReadAll(nativeAnthropicStreamResponse().Body)
				require.NoError(t, err)
				before, after, ok := strings.Cut(string(sse), "event: content_block_delta")
				require.True(t, ok)
				delta, tail, ok := strings.Cut(after, "event: content_block_stop")
				require.True(t, ok)
				resp := compatTimingResponse(c, before, "event: content_block_delta"+delta, "event: content_block_stop"+tail)
				var result *OpenAIForwardResult
				switch route {
				case "chat":
					result, err = svc.handleCCStreamingFromNativeAnthropic(resp, c, "m", "m", "m", nil, start)
				case "chat-buffered":
					result, err = svc.handleCCBufferedFromNativeAnthropic(resp, c, "m", "m", "m", nil, start)
				case "responses":
					result, err = svc.handleResponsesStreamingFromNativeAnthropic(resp, c, "m", "m", "m", nil, start, apicompat.ResponsesClientToolMapping{})
				case "responses-buffered":
					result, err = svc.handleResponsesBufferedFromNativeAnthropic(resp, c, "m", "m", "m", nil, start, apicompat.ResponsesClientToolMapping{})
				case "messages":
					result, err = svc.handleNativeAnthropicStreamingResponse(c.Request.Context(), resp, c, nativeAnthropicTestAccount(), "m", "m", "m", nil, start)
				}
				require.NoError(t, err)
				require.NotNil(t, result.FirstTokenMs)
				require.Equal(t, 30, *result.FirstTokenMs)
				require.Equal(t, time.Minute+60*time.Millisecond, result.Duration)
			})
		})
	}
}

func TestOpenAICompatTTFTImages(t *testing.T) {
	for _, route := range []string{"images", "images-queued", "oauth", "oauth-queued", "oauth-buffered"} {
		t.Run(route, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/generations", nil)
				svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig()}
				if strings.HasSuffix(route, "-queued") {
					svc.cfg.Gateway.ImageStreamKeepaliveInterval = 10
				}
				start := time.Now().Add(-time.Minute)
				partial := `data: {"type":"image_generation.partial_image","b64_json":"AA=="}`
				terminal := `data: {"type":"image_generation.completed","b64_json":"AQ=="}`
				if strings.HasPrefix(route, "oauth") {
					partial = `data: {"type":"response.image_generation_call.partial_image","partial_image_b64":"AA=="}`
					terminal = `data: {"type":"response.completed","response":{"status":"completed","output":[{"type":"image_generation_call","result":"AQ=="}]}}`
				}
				prefix := ": ping\n\n" + `data: {"type":"response.created"}` + "\n\n"
				if route == "oauth-buffered" {
					prefix += partial[:12]
					partial = partial[12:]
				}
				resp := compatTimingResponse(c, prefix, partial+"\n", "\n"+terminal+"\n\n")
				var first *int
				var count int
				var err error
				switch route {
				case "images", "images-queued":
					_, count, _, first, err = svc.handleOpenAIImagesStreamingResponse(resp, c, start, nil)
				case "oauth", "oauth-queued":
					_, count, _, first, err = svc.handleOpenAIImagesOAuthStreamingResponse(resp, c, start, "b64_json", "image_generation", "gpt-image-2")
				case "oauth-buffered":
					_, count, _, first, err = svc.handleOpenAIImagesOAuthNonStreamingResponse(resp, c, "b64_json", "gpt-image-2", start)
				}
				require.NoError(t, err)
				require.Equal(t, 1, count)
				require.NotNil(t, first)
				require.Equal(t, 30, *first)
			})
		})
	}
}

func TestOpenAICompatTTFTNoOutput(t *testing.T) {
	_, c, _ := newPreContentContext()
	svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig()}
	sse := preContentCreatedFrame + `data: {"type":"response.completed","response":{"status":"completed","output":[],"usage":{"input_tokens":3,"output_tokens":0}}}` + "\n\n"
	resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(sse))}
	result, err := svc.handleAnthropicStreamingResponse(resp, c, rawChatCompletionsTestAccount(), "m", "m", "m", time.Now())
	require.NoError(t, err)
	require.True(t, c.Writer.Written())
	require.Nil(t, result.FirstTokenMs)
	require.Equal(t, 3, result.Usage.InputTokens)

	c, _ = gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/generations", nil)
	resp.Body = io.NopCloser(strings.NewReader(": ping\n\n" + `data: {"type":"error","error":{"code":"server_error"}}` + "\n\ndata: [DONE]\n\n"))
	_, count, _, first, err := svc.handleOpenAIImagesStreamingResponse(resp, c, time.Now(), nil)
	require.NoError(t, err)
	require.Zero(t, count)
	require.Nil(t, first)
}
