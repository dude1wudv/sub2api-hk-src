package service

import (
	"context"
	"net/http"
	"net/http/httptrace"
	"sync/atomic"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
)

// HTTPForwardTiming is one immutable snapshot per forward, copied before async billing.
type HTTPForwardTiming struct {
	UpstreamFirstByteMs *int
	DownstreamWriteMs   *int
}

type upstreamDispatchKey struct{}
type upstreamProbeKey struct{}
type inflightTimingKey struct{}

// WithUsageInflightTiming lets the live request view reuse the upstream sample.
// A nil sample announces a new dispatch, including a retry or a new WS turn.
func WithUsageInflightTiming(ctx context.Context, observe func(time.Time, *int)) context.Context {
	return context.WithValue(ctx, inflightTimingKey{}, observe)
}

func ReportUsageInflightTiming(ctx context.Context, sent time.Time, first *int) {
	if ctx == nil || sent.IsZero() {
		return
	}
	if observe, _ := ctx.Value(inflightTimingKey{}).(func(time.Time, *int)); observe != nil {
		observe(sent, first)
	}
}

// UpstreamProbe is local to a single HTTP account attempt. An inner retry
// replaces the previous dispatch, including its first byte.
type UpstreamProbe struct {
	latest atomic.Pointer[upstreamDispatch]
}
type upstreamDispatch struct {
	sent             time.Time
	bufferedOutputMs *int         // only accessed by the buffered response reader
	firstByte        atomic.Int64 // elapsed nanoseconds plus one, zero if transport did not report it
}

func (p *UpstreamProbe) WithContext(ctx context.Context) context.Context {
	return context.WithValue(ctx, upstreamProbeKey{}, p)
}

func (p *UpstreamProbe) FirstByteMs() *int {
	if p != nil {
		if d := p.latest.Load(); d != nil {
			if ns := d.firstByte.Load(); ns > 0 {
				ms := int(time.Duration(ns - 1).Milliseconds())
				return &ms
			}
		}
	}
	return nil
}

// TraceUpstreamDispatch starts at the HTTP transport boundary, after selecting
// the account and preparing the request. Keep the timestamp on the response's
// own request so independent attempts cannot share their TTFT origin.
func TraceUpstreamDispatch(req *http.Request) *http.Request {
	d := &upstreamDispatch{sent: time.Now()}
	ctx := context.WithValue(req.Context(), upstreamDispatchKey{}, d)
	if p, ok := ctx.Value(upstreamProbeKey{}).(*UpstreamProbe); ok {
		p.latest.Store(d)
		ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
			GotFirstResponseByte: func() { d.firstByte.CompareAndSwap(0, time.Since(d.sent).Nanoseconds()+1) },
		})
	}
	ReportUsageInflightTiming(ctx, d.sent, nil)
	return req.WithContext(ctx)
}

func responseDispatch(resp *http.Response) *upstreamDispatch {
	if resp == nil || resp.Request == nil {
		return nil
	}
	d, _ := resp.Request.Context().Value(upstreamDispatchKey{}).(*upstreamDispatch)
	return d
}

// A buffered JSON object has exactly one observable output, once complete.
// SSE converted to a single client response keeps the earlier event timestamp.
func observeBufferedJSON(resp *http.Response, body []byte) {
	d := responseDispatch(resp)
	if d == nil || d.bufferedOutputMs != nil {
		return
	}
	at := time.Now()
	if validUpstreamOutput(body) {
		d.bufferedOutputMs = upstreamFirstToken(resp, d.sent, at)
	}
}

func bufferedFirstToken(resp *http.Response) *int {
	if d := responseDispatch(resp); d != nil {
		if d.bufferedOutputMs != nil {
			ReportUsageInflightTiming(resp.Request.Context(), d.sent, d.bufferedOutputMs)
		}
		return d.bufferedOutputMs
	}
	return nil
}

func upstreamSentAt(resp *http.Response, fallback time.Time) time.Time {
	if d := responseDispatch(resp); d != nil {
		return d.sent
	}
	return fallback
}

func upstreamFirstToken(resp *http.Response, fallback, at time.Time) *int {
	start := upstreamSentAt(resp, fallback)
	if start.IsZero() || at.Before(start) {
		return nil
	}
	ms := int(at.Sub(start).Milliseconds())
	if resp != nil && resp.Request != nil {
		ReportUsageInflightTiming(resp.Request.Context(), start, &ms)
	}
	return &ms
}

// ReliableFirstTokenMs excludes end-of-stream bursts from TTFT statistics.
// For long requests, treat a first sample within both the last 2% and the
// last second as inconclusive. A genuine late answer may also be omitted.
// Keep the independent first byte and duration, never impute either as TTFT.
// Keep usageFirstTokenSQL in sync for previously stored usage.
func ReliableFirstTokenMs(first *int, durationMs int) *int {
	if first == nil || *first < 0 {
		return nil
	}
	if durationMs > 0 {
		gap := durationMs - *first
		if gap <= 0 || (durationMs >= 10_000 && gap <= min(1000, durationMs/50)) {
			return nil
		}
	}
	return first
}

func (log *UsageLog) ReliableFirstTokenMs() *int {
	var duration int
	if log.DurationMs != nil {
		duration = *log.DurationMs
	}
	return ReliableFirstTokenMs(log.FirstTokenMs, duration)
}

func validUpstreamOutput(data []byte) bool {
	return apicompat.HasUpstreamOutput(data)
}

func openAIStreamDataStartsVisibleOutput(data, eventType string) bool {
	return apicompat.ResponsesHasOutput(data, eventType)
}
