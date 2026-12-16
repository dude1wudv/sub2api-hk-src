package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

var errGeminiStreamDataTimeout = errors.New("stream data interval timeout")

type geminiStreamLine struct {
	readAt time.Time
	text   string
	err    error
}

// Keep all writes and stream state on the forwarding goroutine. A single
// bounded reader can block on the upstream while we wait for the next line.
func geminiStreamReader(c *gin.Context, body io.ReadCloser, reader *boundedSSELineReader, opts StreamSSEKeepaliveOptions, timeout time.Duration, canPing func() bool) (func() (string, time.Time, error), func()) {
	readUpstream := func() (string, time.Time, error) {
		line, err := reader.ReadLineString()
		return line, time.Now(), err
	}
	if opts.Interval <= 0 && timeout <= 0 {
		return readUpstream, func() {}
	}
	lines := make(chan geminiStreamLine)
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer func() {
			if recovered := recover(); recovered != nil {
				select {
				case lines <- geminiStreamLine{err: fmt.Errorf("gemini stream reader panic: %v", recovered)}:
				case <-stop:
				}
			}
		}()
		for {
			line, readAt, err := readUpstream()
			select {
			case lines <- geminiStreamLine{text: line, readAt: readAt, err: err}:
			case <-stop:
				return
			}
			if err != nil {
				return
			}
		}
	}()
	var clientDone <-chan struct{}
	if c.Request != nil {
		clientDone = c.Request.Context().Done()
	}
	var deadline, heartbeat *time.Timer
	var timeoutCh, pingCh <-chan time.Time
	if timeout > 0 {
		deadline = time.NewTimer(timeout)
		timeoutCh = deadline.C
	}
	if opts.Interval > 0 {
		heartbeat = time.NewTimer(opts.Interval)
		pingCh = heartbeat.C
	}
	closeReader := func() {
		if deadline != nil {
			deadline.Stop()
		}
		if heartbeat != nil {
			heartbeat.Stop()
		}
		close(stop)
		_ = body.Close()
		<-done
	}
	lastSize := c.Writer.Size()
	read := func() (string, time.Time, error) {
		// Suppressed comments count as upstream activity only. They must not
		// prevent a heartbeat from reaching an idle downstream client.
		if heartbeat != nil && c.Writer.Size() != lastSize {
			lastSize = c.Writer.Size()
			heartbeat.Reset(opts.Interval)
		}
		for {
			select {
			case <-clientDone:
				return "", time.Time{}, context.Canceled
			case event := <-lines:
				if deadline != nil {
					deadline.Reset(timeout)
				}
				return event.text, event.readAt, event.err
			case <-timeoutCh:
				return "", time.Time{}, errGeminiStreamDataTimeout
			case <-pingCh:
				if canPing() {
					if err := writeStreamSSEKeepalive(c, opts.Payload); err != nil {
						return "", time.Time{}, fmt.Errorf("gemini heartbeat: %w", err)
					}
					lastSize = c.Writer.Size()
				}
				heartbeat.Reset(opts.Interval)
			}
		}
	}
	return read, closeReader
}

func writeGeminiNativeTimeout(c *gin.Context, midEvent bool) {
	const message = "Upstream stream data interval timeout"
	MarkOpsStreamErrorValue(c, OpsStreamError{ErrType: "DEADLINE_EXCEEDED", Code: "stream_data_interval_timeout", Message: message, IntendedStatus: http.StatusGatewayTimeout, CountTowardsSLA: true})
	prefix := ""
	if midEvent {
		prefix = "\n"
	}
	MarkResponseCommitted(c)
	if _, err := c.Writer.WriteString(prefix + `data: {"error":{"code":504,"message":"Upstream stream data interval timeout","status":"DEADLINE_EXCEEDED"}}` + "\n\n"); err != nil {
		_ = c.Error(err)
		return
	}
	c.Writer.Flush()
}

func isGeminiEmptyKeepalivePayload(raw []byte) bool {
	raw = bytes.TrimSpace(raw)
	return len(raw) >= 2 && raw[0] == '{' && raw[len(raw)-1] == '}' && len(bytes.TrimSpace(raw[1:len(raw)-1])) == 0
}
