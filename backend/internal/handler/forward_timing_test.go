package handler

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type delayedFlushWriter struct{ gin.ResponseWriter }

func (w delayedFlushWriter) Flush() {
	time.Sleep(10 * time.Millisecond)
	w.ResponseWriter.Flush()
}

func TestForwardTimingAttemptIsolation(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	c.Writer = delayedFlushWriter{c.Writer}
	base := c.Writer
	first := beginRouteHTTPAttempt(c)
	first.timing.writeNanos.Store(int64(5 * time.Second))
	second := beginRouteHTTPAttempt(c)
	require.Equal(t, base, second.timing.Unwrap())
	require.Nil(t, second.timing.snapshot().UpstreamFirstByteMs)
	require.Zero(t, *second.timing.snapshot().DownstreamWriteMs)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "ok")
	}))
	defer upstream.Close()
	req, err := http.NewRequestWithContext(second.withTiming(c.Request.Context()), http.MethodGet, upstream.URL, nil)
	require.NoError(t, err)
	resp, err := upstream.Client().Do(service.TraceUpstreamDispatch(req))
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	_, err = io.Copy(c.Writer, resp.Body)
	require.NoError(t, err)
	_, err = c.Writer.WriteString("ok")
	require.NoError(t, err)
	c.Writer.Flush()
	require.GreaterOrEqual(t, second.timing.writeNanos.Load(), int64(10*time.Millisecond))
	a := &service.OpenAIForwardResult{}
	second.finishOpenAI(c, a, nil, false)
	require.NotNil(t, a.UpstreamFirstByteMs)
	require.NotNil(t, a.DownstreamWriteMs)
	require.Nil(t, first.timing.snapshot().UpstreamFirstByteMs)
	b := &service.ForwardResult{}
	second.finishGateway(c, b, nil)
	require.Equal(t, a.HTTPForwardTiming, b.HTTPForwardTiming)
	second.timing.writeNanos.Add(int64(time.Second))
	require.NotEqual(t, *a.DownstreamWriteMs, *second.timing.snapshot().DownstreamWriteMs)
}
