//go:build unit

package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGeminiNativeStreaming_KeepaliveScenariosAndTimeout(t *testing.T) {
	gin.SetMode(gin.TestMode)
	target := "/v1beta/models/gemini-2.5-pro:streamGenerateContent?alt=sse"

	t.Run("scenario B: delayed first SSE event emits data:{} keepalive without skewing TTFT", func(t *testing.T) {
		pr, pw := io.Pipe()
		go func() {
			defer func() { _ = pw.Close() }()
			time.Sleep(75 * time.Millisecond)
			_, _ = io.WriteString(pw, `data: {"candidates":[{"content":{"parts":[{"text":"hello"}],"role":"model"},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":11,"candidatesTokenCount":3,"totalTokenCount":14}}`+"\n\n")
		}()

		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, target, nil)

		svc := &GeminiMessagesCompatService{}
		resp := &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"text/event-stream; charset=utf-8"}},
			Body:       pr,
		}
		start := time.Now()
		res, err := svc.handleNativeStreamingResponseWithIntervals(c, resp, start, false, geminiSignalTestAccount(), "req-b", 0, 20*time.Millisecond)
		require.NoError(t, err)
		require.NotNil(t, res)
		require.NotNil(t, res.firstTokenMs)
		require.GreaterOrEqual(t, *res.firstTokenMs, 50, "keepalive frames must not trigger premature TTFT")
		require.Equal(t, 11, res.usage.InputTokens)
		require.Equal(t, 3, res.usage.OutputTokens)
		require.True(t, res.finished)
		require.False(t, res.clientDisconnect)

		body := rec.Body.String()
		require.Contains(t, body, "data: {}\n\n")
		require.NotContains(t, body, ": keepalive")
		require.Contains(t, body, `"text":"hello"`)
	})

	t.Run("scenario C: mid-stream pause emits keepalive, respects MidEvent, and suppresses after finishReason", func(t *testing.T) {
		pr, pw := io.Pipe()
		go func() {
			defer func() { _ = pw.Close() }()
			// Emit first complete event.
			_, _ = io.WriteString(pw, `data: {"candidates":[{"content":{"parts":[{"text":"part1"}],"role":"model"}}]}`+"\n\n")
			// Pause mid-stream while no event is open -> keepalive should fire.
			time.Sleep(65 * time.Millisecond)
			// Open a multi-line event block and pause before closing it -> MidEvent must prevent splitting.
			_, _ = io.WriteString(pw, "event: message\n")
			time.Sleep(45 * time.Millisecond)
			_, _ = io.WriteString(pw, `data: {"candidates":[{"content":{"parts":[{"text":"part2"}],"role":"model"},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":9,"candidatesTokenCount":6,"totalTokenCount":15}}`+"\n\n")
			// Pause after terminal finishReason -> SuppressKeepalive must prevent trailing data: {}.
			time.Sleep(65 * time.Millisecond)
		}()

		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, target, nil)

		svc := &GeminiMessagesCompatService{}
		resp := &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
			Body:       pr,
		}
		res, err := svc.handleNativeStreamingResponseWithIntervals(c, resp, time.Now(), false, geminiSignalTestAccount(), "req-c", 0, 20*time.Millisecond)
		require.NoError(t, err)
		require.NotNil(t, res)
		require.Equal(t, 9, res.usage.InputTokens)
		require.Equal(t, 6, res.usage.OutputTokens)

		body := rec.Body.String()
		require.Contains(t, body, "data: {}\n\n")
		// MidEvent guard: event: message must be followed directly by its data line, never split by data: {}.
		require.Contains(t, body, "event: message\ndata: {\"candidates\"")
		// SuppressKeepalive guard: final frame must be the finishReason chunk, never a trailing data: {}.
		trimmed := strings.TrimSpace(body)
		require.False(t, strings.HasSuffix(trimmed, "data: {}"), "must not emit keepalive after terminal finishReason: %q", body)
	})

	t.Run("keepalive does not reset stream data interval timeout", func(t *testing.T) {
		pr, pw := io.Pipe()
		defer func() { _ = pw.Close() }()

		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, target, nil)

		svc := &GeminiMessagesCompatService{}
		resp := &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
			Body:       pr,
		}
		res, err := svc.handleNativeStreamingResponseWithIntervals(c, resp, time.Now(), false, geminiSignalTestAccount(), "req-timeout", 80*time.Millisecond, 20*time.Millisecond)
		require.Error(t, err)
		require.Contains(t, err.Error(), "stream data interval timeout")
		require.Nil(t, res)
		require.Contains(t, rec.Body.String(), "data: {}\n\n")
		require.Contains(t, rec.Body.String(), `"status":"DEADLINE_EXCEEDED"`)
	})

	t.Run("client disconnect stops keepalive and reader goroutine cleanly", func(t *testing.T) {
		pr, pw := io.Pipe()
		defer func() { _ = pw.Close() }()

		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		ctx, cancel := context.WithCancel(context.Background())
		c.Request = httptest.NewRequest(http.MethodPost, target, nil).WithContext(ctx)

		go func() {
			time.Sleep(55 * time.Millisecond)
			cancel()
		}()

		svc := &GeminiMessagesCompatService{}
		resp := &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
			Body:       pr,
		}
		res, err := svc.handleNativeStreamingResponseWithIntervals(c, resp, time.Now(), false, geminiSignalTestAccount(), "req-cancel", 0, 20*time.Millisecond)
		require.ErrorIs(t, err, context.Canceled)
		require.Nil(t, res)
	})
}

func TestGeminiNativeStreamingHeartbeatOnly(t *testing.T) {
	svc := newGeminiSignalService("text/event-stream", ": upstream\n\ndata: { }\n\ndata: {}\n\n")
	c, rec := newGeminiNativeTestContext(t)
	c.Request.Header.Set("X-Goog-Api-Client", "google-genai-sdk/1.71.0 gl-go/go1.28")
	result, err := svc.ForwardNative(context.Background(), c, geminiSignalTestAccount(), "gemini-3.7-flash", "streamGenerateContent", true, geminiSignalTestRequest())
	require.NoError(t, err)
	require.Nil(t, result.FirstTokenMs)
	require.Zero(t, result.ImageCount)
	require.Zero(t, result.Usage)
	require.Equal(t, -1, OpenAICompactKeepaliveAdjustedWrittenSize(c))
	require.Equal(t, strings.Repeat("data: {}\n\n", 3), rec.Body.String())
	require.Equal(t, geminiSignalEmptyStreamReason, GetOpsStreamErrors(c)[0].Code)
}

func TestGeminiNativeStreamingTimeoutBeforeCommit(t *testing.T) {
	pr, pw := io.Pipe()
	defer func() { _ = pw.Close() }()
	c, _ := newGeminiNativeTestContext(t)
	svc := &GeminiMessagesCompatService{}
	resp := &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: pr}
	_, err := svc.handleNativeStreamingResponseWithIntervals(c, resp, time.Now(), false, geminiSignalTestAccount(), "before", 20*time.Millisecond, time.Hour)
	var failure *UpstreamFailoverError
	require.ErrorAs(t, err, &failure)
	require.Equal(t, 504, failure.StatusCode)
	require.False(t, c.Writer.Written())
	require.True(t, failure.ShouldRetryNextAccount())
}

func TestGeminiNativeStreamingUpstreamCommentsDoNotStarveHeartbeat(t *testing.T) {
	pr, pw := io.Pipe()
	go func() {
		defer func() { _ = pw.Close() }()
		for i := 0; i < 12; i++ {
			if _, err := io.WriteString(pw, ": comment\n\n"); err != nil {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
	}()
	c, rec := newGeminiNativeTestContext(t)
	svc := &GeminiMessagesCompatService{}
	resp := &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: pr}
	res, err := svc.handleNativeStreamingResponseWithIntervals(c, resp, time.Now(), false, geminiSignalTestAccount(), "comments", 0, 20*time.Millisecond)
	require.NoError(t, err)
	require.Nil(t, res.firstTokenMs)
	require.Contains(t, rec.Body.String(), "data: {}\n\n")
	require.NotContains(t, rec.Body.String(), ": comment")
	require.Equal(t, -1, OpenAICompactKeepaliveAdjustedWrittenSize(c))
}
