//go:build unit

package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func newGatewayTTFTStream(body string) (*gin.Context, *http.Response, time.Time) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
	start := time.Now().Add(-time.Hour)
	return c, &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": {"text/event-stream"}},
		Request:    TraceUpstreamDispatch(c.Request),
		Body:       io.NopCloser(strings.NewReader(body)),
	}, start
}

func requireGatewayTTFT(t *testing.T, ms *int, want bool) {
	t.Helper()
	if !want {
		require.Nil(t, ms)
		return
	}
	require.NotNil(t, ms)
	require.GreaterOrEqual(t, *ms, 0)
	require.Less(t, *ms, int(time.Minute.Milliseconds()), "the hour before HTTP dispatch belongs to duration only")
}

func TestGatewayUpstreamTTFT(t *testing.T) {
	const startEvent = `{"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","content":[],"usage":{"input_tokens":8}}}`
	const empty = `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`
	const text = `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"hello"}}`
	const stop = `{"type":"message_stop"}`
	svc := &GatewayService{rateLimitService: &RateLimitService{}}
	account := &Account{ID: 1}
	for _, output := range []bool{false, true} {
		body := "event:message_start\ndata:" + startEvent + "\n\nevent:content_block_start\ndata:" + empty + "\n\n"
		binary := string(bedrockChunkFrame(startEvent)) + string(bedrockChunkFrame(empty))
		name := "metadata"
		if output {
			name = "text"
			body += "event:content_block_delta\ndata:" + text + "\n\n"
			binary += string(bedrockChunkFrame(text))
		}
		body += "event:message_stop\ndata:" + stop + "\n\n"
		binary += string(bedrockChunkFrame(stop))
		for _, path := range []string{"messages", "passthrough", "bedrock", "chat", "responses", "bufferedChat", "bufferedResponses"} {
			t.Run(path+"/"+name, func(t *testing.T) {
				c, resp, start := newGatewayTTFTStream(body)
				ctx := context.Background()
				var stream *streamingResult
				var result *ForwardResult
				var err error
				switch path {
				case "messages":
					stream, err = svc.handleStreamingResponse(ctx, resp, c, account, start, "claude", "claude", false)
				case "passthrough":
					stream, err = svc.handleStreamingResponseAnthropicAPIKeyPassthrough(ctx, resp, c, account, start, "claude")
				case "bedrock":
					resp.Body = io.NopCloser(strings.NewReader(binary))
					stream, err = svc.handleBedrockStreamingResponse(ctx, resp, c, account, start, "claude")
				case "chat":
					result, err = svc.handleCCStreamingFromAnthropic(resp, c, "claude", "claude", nil, start)
				case "responses":
					result, err = svc.handleResponsesStreamingResponse(resp, c, "claude", "claude", nil, start, apicompat.ResponsesClientToolMapping{})
				case "bufferedChat":
					result, err = svc.handleCCBufferedFromAnthropic(resp, c, "claude", "claude", nil, start)
				case "bufferedResponses":
					result, err = svc.handleResponsesBufferedStreamingResponse(resp, c, "claude", "claude", nil, start, apicompat.ResponsesClientToolMapping{})
				}
				require.NoError(t, err)
				if stream != nil {
					requireGatewayTTFT(t, stream.firstTokenMs, output)
				} else {
					require.NotNil(t, result)
					require.GreaterOrEqual(t, result.Duration, time.Hour)
					requireGatewayTTFT(t, result.FirstTokenMs, output)
				}
			})
		}
	}
}

func TestGeminiUpstreamTTFT(t *testing.T) {
	svc := &GeminiMessagesCompatService{}
	for _, tc := range []struct {
		name, part string
		want       bool
	}{
		{"empty", `{"text":""}`, false},
		{"toolPlaceholder", `{"functionCall":{"name":"lookup","args":{}}}`, false},
		{"tool", `{"functionCall":{"name":"lookup","args":{"id":1}}}`, true},
		{"image", `{"inlineData":{"mimeType":"image/png","data":"YQ=="}}`, true},
		{"thought", `{"thought":true,"text":"think"}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := ": ping\n\ndata:{}\n\n" + `data: {"response":{"candidates":[{"content":{"parts":[` + tc.part + `]}}]}}` + "\n\n" +
				`data: {"response":{"candidates":[{"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":7}}}` + "\n\n"
			c, resp, start := newGatewayTTFTStream(body)
			native, err := svc.handleNativeStreamingResponseWithIntervals(c, resp, start, true, &Account{}, "", time.Minute, 0)
			require.NoError(t, err)
			requireGatewayTTFT(t, native.firstTokenMs, tc.want)
			c, resp, start = newGatewayTTFTStream(body)
			messages, err := svc.handleStreamingResponse(c, resp, start, "gemini")
			require.NoError(t, err)
			requireGatewayTTFT(t, messages.firstTokenMs, tc.want)
			c, resp, start = newGatewayTTFTStream(body)
			chat, err := svc.handleChatCompletionsStreamingResponseFromGemini(c, resp, start, "gemini", true, false)
			require.NoError(t, err)
			requireGatewayTTFT(t, chat.firstTokenMs, tc.want)
			_, _, stats, err := collectGeminiSSEObserved(nil, strings.NewReader(body), true, nil)
			require.NoError(t, err)
			require.Equal(t, tc.want, !stats.firstOutputAt.IsZero())
		})
	}
}

func TestAntigravityUpstreamTTFT(t *testing.T) {
	svc := newAntigravityTestService(&config.Config{})
	const metadata = ": ping\n\n" + `data: {"response":{"responseId":"r1","usageMetadata":{"promptTokenCount":8}}}` + "\n\n"
	const output = `data: {"response":{"candidates":[{"content":{"parts":[{"text":"hello"}]},"finishReason":"STOP"}]}}` + "\n\n"
	for _, path := range []string{"gemini", "geminiBuffered", "claude", "claudeBuffered", "chat", "responses"} {
		t.Run(path, func(t *testing.T) {
			c, resp, start := newGatewayTTFTStream(metadata + output)
			var stream *antigravityStreamResult
			var err error
			switch path {
			case "gemini":
				stream, err = svc.handleGeminiStreamingResponse(c, resp, start)
			case "geminiBuffered":
				stream, err = svc.handleGeminiStreamToNonStreaming(c, resp, start)
			case "claude":
				stream, err = svc.handleClaudeStreamingResponse(c, resp, start, "claude")
			case "claudeBuffered":
				_, stream, err = svc.collectClaudeStreamResponse(c, resp, start, "claude")
			case "chat":
				stream, err = svc.handleAntigravityCompatStreamAfterHeaders(c, resp, start, "gemini", newAntigravityChatStreamAdapter("gemini", false), "test")
			case "responses":
				stream, err = svc.handleAntigravityCompatStreamAfterHeaders(c, resp, start, "gemini", newAntigravityResponsesStreamAdapter("gemini"), "test")
			}
			require.NoError(t, err)
			require.NotNil(t, stream)
			requireGatewayTTFT(t, stream.firstTokenMs, true)
		})
	}
	c, resp, start := newGatewayTTFTStream(metadata)
	stream, err := svc.handleGeminiStreamingResponse(c, resp, start)
	require.NoError(t, err)
	require.Nil(t, stream.firstTokenMs)
}

func TestGatewayUpstreamTTFTQueuedOutput(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, resp, start := newGatewayTTFTStream("")
		reader, writer := io.Pipe()
		defer reader.Close()
		defer writer.Close()
		resp.Body = reader
		stream := newAnthropicCompatStream(nil, c, resp, "test", "")
		defer stream.stop()
		send := func(event string) {
			t.Helper()
			_, err := io.WriteString(writer, "data: "+event+"\n\n")
			require.NoError(t, err)
			synctest.Wait()
		}
		send(`{"type":"message_start","message":{"usage":{"input_tokens":5}}}`)
		require.Nil(t, stream.firstToken(resp, start))
		time.Sleep(125 * time.Millisecond)
		send(`{"type":"content_block_delta","delta":{"type":"thinking_delta","thinking":"a"}}`)
		time.Sleep(5 * time.Second)
		send(`{"type":"content_block_delta","delta":{"type":"text_delta","text":"b"}}`)
		require.NoError(t, writer.Close())
		for {
			if _, ok := stream.nextLine(); !ok {
				break
			}
		}
		ms := stream.firstToken(resp, start)
		require.NotNil(t, ms)
		require.Equal(t, 125, *ms)
	})
}
