//go:build unit

package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestUpstreamProbeRetryAndResponseOrigin(t *testing.T) {
	var probe UpstreamProbe
	req := httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	var observed *int
	var origin time.Time
	ctx := WithUsageInflightTiming(req.Context(), func(sent time.Time, ms *int) {
		origin, observed = sent, ms
	})
	req = req.WithContext(probe.WithContext(ctx))
	first := TraceUpstreamDispatch(req)
	d := first.Context().Value(upstreamDispatchKey{}).(*upstreamDispatch)
	d.sent = d.sent.Add(-5 * time.Second)
	httptrace.ContextClientTrace(first.Context()).GotFirstResponseByte()
	require.GreaterOrEqual(t, *probe.FirstByteMs(), 5000)
	next := TraceUpstreamDispatch(req)
	require.Nil(t, probe.FirstByteMs())
	// A late callback on the old attempt cannot supply the next sample.
	httptrace.ContextClientTrace(first.Context()).GotFirstResponseByte()
	require.Nil(t, probe.FirstByteMs())
	httptrace.ContextClientTrace(next.Context()).GotFirstResponseByte()
	resp := &http.Response{Request: next}
	sent := upstreamSentAt(resp, time.Time{})
	require.False(t, sent.IsZero())
	require.Equal(t, sent, origin)
	require.Nil(t, observed)
	require.Equal(t, 7, *upstreamFirstToken(resp, d.sent, sent.Add(7*time.Millisecond)))
	require.Equal(t, 7, *observed)
	require.Nil(t, upstreamFirstToken(resp, d.sent, sent.Add(-time.Millisecond)))
	require.NotNil(t, probe.FirstByteMs())
}

type dispatchTestTransport struct{ http.RoundTripper }

func (t dispatchTestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return t.RoundTripper.RoundTrip(TraceUpstreamDispatch(req))
}

func TestUpstreamTimingTransportKeepsOrigin(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "ok")
	}))
	defer upstream.Close()
	var probe UpstreamProbe
	client := upstream.Client()
	client.Transport = dispatchTestTransport{client.Transport}
	req, err := http.NewRequestWithContext(probe.WithContext(context.Background()), http.MethodGet, upstream.URL, nil)
	require.NoError(t, err)
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	_, err = io.Copy(io.Discard, resp.Body)
	require.NoError(t, err)
	require.NotNil(t, probe.FirstByteMs())
	require.Same(t, probe.latest.Load(), responseDispatch(resp))
}

type slowFirstFlush struct {
	gin.ResponseWriter
	entered time.Time
}

func (w *slowFirstFlush) Flush() {
	if w.entered.IsZero() {
		w.entered = time.Now()
		time.Sleep(80 * time.Millisecond)
	}
	w.ResponseWriter.Flush()
}

func TestUpstreamTimingBeforeSlowFlush(t *testing.T) {
	for _, tc := range []struct {
		name        string
		passthrough bool
		guard       int
	}{
		{"native", false, 0}, {"guarded", false, 60}, {"passthrough", true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &OpenAIGatewayService{cfg: &config.Config{Gateway: config.GatewayConfig{
				MaxLineSize: defaultMaxLineSize, OpenAIFirstOutputTimeoutSeconds: tc.guard,
			}}}
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
			writer := &slowFirstFlush{ResponseWriter: c.Writer}
			c.Writer = writer
			body := "data: {\"type\":\"response.created\"}\n\n" +
				"data: {\"type\":\"response.output_text.delta\",\"delta\":\"ok\"}\n\n" +
				"data: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_latency\",\"usage\":{\"output_tokens\":1}}}\n\n"
			resp := &http.Response{Request: TraceUpstreamDispatch(c.Request), StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}
			account := &Account{ID: 1, Platform: PlatformOpenAI}
			sent := upstreamSentAt(resp, time.Time{})
			start := sent.Add(-2 * time.Second)
			var ms *int
			if tc.passthrough {
				result, err := svc.handleStreamingResponsePassthrough(context.Background(), resp, c, account, start, "test", "test")
				require.NoError(t, err)
				ms = result.firstTokenMs
			} else {
				result, err := svc.handleStreamingResponse(context.Background(), resp, c, account, start, "test", "test")
				require.NoError(t, err)
				ms = result.firstTokenMs
			}
			require.NotNil(t, ms)
			require.False(t, writer.entered.IsZero())
			require.LessOrEqual(t, *ms, int(writer.entered.Sub(sent).Milliseconds()))
			require.GreaterOrEqual(t, time.Since(start), 2080*time.Millisecond)
		})
	}
}

func TestValidUpstreamOutput(t *testing.T) {
	for _, data := range []string{
		`[DONE]`, `{}`, `{"type":"response.queued"}`, `{"type":"error","message":"bad"}`,
		`{"type":"response.invalid.delta","delta":"unrelated"}`,
		`{"type":"response.output_text.delta","delta":{}}`,
		`{"choices":[{"delta":{"role":"assistant","content":""}}]}`,
		`{"choices":[],"usage":{"output_tokens":13}}`,
		`{"type":"content_block_start","content_block":{"type":"tool_use","input":{}}}`,
		`{"type":"content_block_delta","delta":{"signature":"opaque"}}`,
		`{"candidates":[{"content":{"parts":[{"thoughtSignature":"signature"}]}}]}`,
	} {
		require.False(t, validUpstreamOutput([]byte(data)), data)
	}
	for _, data := range []string{
		`{"type":"response.output_text.delta","delta":"ok"}`,
		`{"choices":[{"delta":{"reasoning_content":"think"}}]}`,
		`{"choices":[{"delta":{"tool_calls":[{"function":{"arguments":"{}"}}]}}]}`,
		`{"type":"content_block_delta","delta":{"partial_json":"{"}}`,
		`{"type":"content_block_delta","delta":{"thinking":"one"}}`,
		`{"response":{"candidates":[{"content":{"parts":[{"text":"ok"}]}}]}}`,
		`{"candidates":[{"content":{"parts":[{"inlineData":{"data":"img"}}]}}]}`,
	} {
		require.True(t, validUpstreamOutput([]byte(data)), data)
	}
}

func TestUpstreamTimingSchedulerAndProtection(t *testing.T) {
	first := 5
	result := &OpenAIForwardResult{FirstTokenMs: &first}
	require.Nil(t, result.SchedulingFirstTokenMs())
	result.Stream = true
	require.Same(t, &first, result.SchedulingFirstTokenMs())
	result.ImageCount = 1
	require.Nil(t, result.SchedulingFirstTokenMs())
	stats := newOpenAIAccountRuntimeStats()
	ms, invalid, slow := 0, -1, 60000
	stats.report(71, true, &ms)
	stats.report(71, true, nil)
	stats.report(71, true, &invalid)
	stats.report(71, false, &slow)
	_, value, measured := stats.snapshot(71)
	require.True(t, measured)
	require.Zero(t, value)
	s, repo, cache := slowTTFTTestService(true)
	log := slowTTFTUsageLog("a", ms)
	log.DurationMs = &slow
	log.DownstreamWriteMs = &slow
	s.ObserveUsageFirstToken(context.Background(), log, repo.account.SlowTTFTConfig())
	s.ObserveUsageFirstToken(context.Background(), slowTTFTUsageLog("b", invalid), repo.account.SlowTTFTConfig())
	_, samples := cache.snapshot()
	require.Equal(t, []bool{false}, samples)
}

func TestUpstreamTimingBufferedJSON(t *testing.T) {
	req := TraceUpstreamDispatch(httptest.NewRequest(http.MethodPost, "/v1/responses", nil))
	resp := &http.Response{Request: req}
	observeBufferedJSON(resp, []byte(`{"usage":{"output_tokens":1},"output":[]}`))
	require.Nil(t, bufferedFirstToken(resp))
	observeBufferedJSON(resp, []byte(`{"output":[{"type":"message","content":[{"type":"output_text","text":"ok"}]}]}`))
	first := bufferedFirstToken(resp)
	require.NotNil(t, first)
	observeBufferedJSON(resp, []byte(`{"choices":[{"message":{"content":"late"}}]}`))
	require.Same(t, first, bufferedFirstToken(resp))
}

func TestUpstreamTimingEndOfStreamSamples(t *testing.T) {
	for _, tc := range []struct {
		first, duration int
		keep            bool
	}{
		{79766, 80008, false}, {80008, 80008, false}, {80009, 80008, false},
		{79008, 80008, false}, {79007, 80008, true},
		{9800, 10000, false}, {9799, 10000, true}, {9800, 9999, true},
		{5900, 9190, true}, {0, 10000, true}, {0, 0, true},
	} {
		got := ReliableFirstTokenMs(&tc.first, tc.duration)
		require.Equal(t, tc.keep, got != nil, "first=%d duration=%d", tc.first, tc.duration)
	}

	first, total, packet := 79766, 80008, 24442
	result := &OpenAIForwardResult{FirstTokenMs: &first, Stream: true, Duration: time.Duration(total) * time.Millisecond}
	require.Nil(t, result.SchedulingFirstTokenMs())
	svc, repo, cache := slowTTFTTestService(true)
	log := slowTTFTUsageLog("late", first)
	log.DurationMs, log.UpstreamFirstByteMs = &total, &packet
	svc.ObserveUsageFirstToken(context.Background(), log, repo.account.SlowTTFTConfig())
	_, samples := cache.snapshot()
	require.Empty(t, samples)
	require.Equal(t, 24442, *log.UpstreamFirstByteMs)
	require.Equal(t, 80008, *log.DurationMs)
}
