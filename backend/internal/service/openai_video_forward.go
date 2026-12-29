package service

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/openaivideo"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// Keep account, model mapping, caller, quota and admission unchanged for a
// frames-only retry. The native gateway remains responsible for HTTP transport.
func (s *OpenAIGatewayService) ForwardVideoPlan(ctx context.Context, c *gin.Context, account *Account, body []byte, p *VideoPlan) (*OpenAIForwardResult, error) {
	if p == nil || !s.VideoAccountAllowed(account, false) {
		return nil, openaivideo.ErrUnsupported
	}
	ctx, cancel := context.WithTimeout(openaivideo.WithoutFile(ctx), 5*time.Minute)
	defer cancel()
	if p.Agentic != nil {
		return s.ForwardAgenticFFmpegVideoBridge(ctx, c, account, p.Agentic, body)
	}
	return s.forwardVideoWithAudioFallback(ctx, c, account, body, p, func(ctx context.Context, c *gin.Context, body []byte) (*OpenAIForwardResult, error) {
		return s.ForwardWithClientVideoBridge(ctx, c, account, body, p.Client)
	})
}

type videoForwardFunc func(context.Context, *gin.Context, []byte) (*OpenAIForwardResult, error)

func (s *OpenAIGatewayService) forwardVideoWithAudioFallback(ctx context.Context, c *gin.Context, account *Account, body []byte, p *VideoPlan, forward videoForwardFunc) (*OpenAIForwardResult, error) {
	ctx = WithReplacedMediaInputTokenFloor(ctx, p.MediaFloor)
	if !p.HasAudio() || !s.VideoBridgeDropAudioOnUnsupported() {
		return forward(ctx, c, body)
	}
	if !p.AudioRetried && !s.AccountHasAudioVideoUnsupported(ctx, account) {
		shadow := c.Copy()
		shadow.Request = c.Request.Clone(ctx)
		w := &videoRejectionWriter{ResponseWriter: c.Writer, header: make(http.Header), status: http.StatusOK, size: -1}
		shadow.Writer = w
		res, err := forward(ctx, shadow, body)
		status, reason := w.status, w.pending
		var failover *UpstreamFailoverError
		if errors.As(err, &failover) {
			status, reason = failover.StatusCode, failover.ResponseBody
		}
		if res != nil || w.sent || ctx.Err() != nil || c.Writer.Written() || IsResponseCommitted(c) || !IsOpenAIVideoBridgeUnsupportedAudioError(status, reason) {
			for k, v := range shadow.Keys {
				if len(k) >= 4 && k[:4] == "ops_" {
					c.Set(k, v)
				}
			}
			if IsResponseCommitted(shadow) {
				MarkResponseCommitted(c)
			}
			if w.Written() && !w.sent {
				if writeErr := w.commit(); err == nil {
					err = writeErr
				}
			}
			return res, err
		}
		s.rememberVideoAudioRejection(account, status, reason)
	}
	p.AudioRetried = true
	stripped, floor, err := p.framesOnly(body)
	if err != nil {
		return nil, err
	}
	ctx = WithOpenAISIWCRequiredCapabilities(WithReplacedMediaInputTokenFloor(ctx, floor), stripped)
	c.Request = c.Request.WithContext(WithOpenAISIWCRequiredCapabilities(WithReplacedMediaInputTokenFloor(c.Request.Context(), floor), stripped))
	return forward(ctx, c, stripped)
}

func (p *VideoPlan) framesOnly(body []byte) ([]byte, int, error) {
	if p.Client != nil {
		// Re-translate only the media input. Preserve all attempt-specific settings.
		translated, err := TranslateInboundClientVideoReadRequestWithOptions(p.Original, ClientVideoBridgeTranslateOptions{OmitAudio: true, AudioOmitNotice: VideoBridgeAudioFallbackNotice})
		if err != nil {
			return nil, 0, err
		}
		out, err := sjson.SetRawBytes(body, "input", []byte(gjson.GetBytes(translated.TranslatedBody, "input").Raw))
		return out, translated.MediaInputTokenFloor, err
	}
	out, n, _, err := StripVideoBridgeInputAudioFromBodyWithRefs(body, VideoBridgeAudioFallbackNotice, p.AudioParts)
	if err != nil {
		return nil, 0, err
	}
	if n != len(p.AudioParts) {
		return nil, 0, openaivideo.ErrUnsupported
	}
	return out, ComputeVideoBridgeMediaInputTokenFloor(p.FrameCount, false, 0), nil
}

// Only hold potential audio-rejection responses. Successful JSON/SSE bytes
// flow immediately. Large errors pass through unchanged and disable replay.
type videoRejectionWriter struct {
	gin.ResponseWriter
	header       http.Header
	status, size int
	pending      []byte
	sent         bool
}

func (w *videoRejectionWriter) Header() http.Header {
	if w.sent {
		return w.ResponseWriter.Header()
	}
	return w.header
}
func (w *videoRejectionWriter) WriteHeader(status int) {
	if !w.Written() {
		w.status = status
	}
}
func (w *videoRejectionWriter) WriteHeaderNow() {
	if w.size < 0 {
		w.size = 0
	}
}
func (w *videoRejectionWriter) Written() bool                     { return w.size >= 0 }
func (w *videoRejectionWriter) Size() int                         { return w.size }
func (w *videoRejectionWriter) Status() int                       { return w.status }
func (w *videoRejectionWriter) WriteString(s string) (int, error) { return w.Write([]byte(s)) }
func (w *videoRejectionWriter) Write(b []byte) (int, error) {
	w.WriteHeaderNow()
	w.size += len(b)
	if !w.sent && (w.status == 400 || w.status == 422) && w.size <= 64<<10 {
		w.pending = append(w.pending, b...)
		return len(b), nil
	}
	if err := w.commit(); err != nil {
		return 0, err
	}
	return w.ResponseWriter.Write(b)
}
func (w *videoRejectionWriter) Flush() {
	if w.sent {
		w.ResponseWriter.Flush()
	}
}
func (w *videoRejectionWriter) commit() error {
	if w.sent {
		return nil
	}
	w.sent = true
	for k, v := range w.header {
		w.ResponseWriter.Header()[k] = v
	}
	w.ResponseWriter.WriteHeader(w.status)
	if len(w.pending) > 0 {
		_, err := w.ResponseWriter.Write(w.pending)
		return err
	}
	return nil
}
