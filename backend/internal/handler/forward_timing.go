package handler

import (
	"context"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// Measure only time spent inside downstream writes. A successful Flush does
// not establish when a proxy delivered the event to the end user.
type forwardTimingWriter struct {
	gin.ResponseWriter
	probe      service.UpstreamProbe
	writeNanos atomic.Int64
}

func (a routeHTTPAttempt) withTiming(ctx context.Context) context.Context {
	return a.timing.probe.WithContext(ctx)
}

func (w *forwardTimingWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *forwardTimingWriter) Write(b []byte) (int, error) {
	start := time.Now()
	n, err := w.ResponseWriter.Write(b)
	w.writeNanos.Add(time.Since(start).Nanoseconds())
	return n, err
}

func (w *forwardTimingWriter) WriteString(s string) (int, error) {
	start := time.Now()
	n, err := w.ResponseWriter.WriteString(s)
	w.writeNanos.Add(time.Since(start).Nanoseconds())
	return n, err
}

func (w *forwardTimingWriter) Flush() {
	start := time.Now()
	w.ResponseWriter.Flush()
	w.writeNanos.Add(time.Since(start).Nanoseconds())
}

func (w *forwardTimingWriter) snapshot() service.HTTPForwardTiming {
	ms := int(time.Duration(w.writeNanos.Load()).Milliseconds())
	return service.HTTPForwardTiming{UpstreamFirstByteMs: w.probe.FirstByteMs(), DownstreamWriteMs: &ms}
}

func (w *forwardTimingWriter) apply(t *service.HTTPForwardTiming) {
	snapshot := w.snapshot()
	if t.UpstreamFirstByteMs == nil {
		t.UpstreamFirstByteMs = snapshot.UpstreamFirstByteMs
	}
	t.DownstreamWriteMs = snapshot.DownstreamWriteMs
}
