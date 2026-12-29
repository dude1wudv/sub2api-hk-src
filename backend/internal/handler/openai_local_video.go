package handler

import (
	"errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openaivideo"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"net/http"
)

func (h *OpenAIGatewayHandler) prepareLocalVideo(c *gin.Context, body []byte, client, streamStarted bool) (*service.VideoPlan, func()) {
	lease, err := h.gatewayService.VideoStore().AcquireWorkingLease()
	if err != nil {
		h.handleStreamingAwareError(c, http.StatusServiceUnavailable, "server_error", err.Error(), streamStarted)
		return nil, nil
	}
	// Reserve the expanded body, media and a rewrite buffer before decoding.
	// The same Store accounts for native video_read operations and local work.
	const workingBudget = 2*service.MaxClientVideoBridgeBodyBytes + openaivideo.AgenticMaxTotalMediaBytes
	if err := lease.SetDocBytes(workingBudget); err != nil {
		lease.ReleaseAll()
		h.handleStreamingAwareError(c, http.StatusServiceUnavailable, "server_error", err.Error(), streamStarted)
		return nil, nil
	}
	ctx := openaivideo.WithWorkingLease(c.Request.Context(), lease)
	plan, err := h.gatewayService.PrepareVideoPlan(ctx, body, client)
	if err != nil {
		lease.ReleaseAll()
		if service.IsResponseCommitted(c) {
			return nil, nil
		}
		status, kind, message := videoPlanError(err)
		if errors.Is(err, openaivideo.ErrVideoBridgeBusy) {
			c.Header("Retry-After", "5")
		}
		h.handleStreamingAwareError(c, status, kind, message, streamStarted)
		return nil, nil
	}
	ctx = openaivideo.WithoutFile(ctx)
	ctx = service.WithOpenAISIWCRequiredCapabilities(ctx, plan.Body)
	ctx = service.WithReplacedMediaInputTokenFloor(ctx, plan.MediaFloor)
	c.Request = c.Request.WithContext(ctx)
	return plan, func() { plan.Close(); lease.ReleaseAll() }
}
func videoPlanError(err error) (int, string, string) {
	var routing *service.VideoRoutingError
	switch {
	case errors.As(err, &routing):
		return routing.Status, routing.Code, routing.Message
	case errors.Is(err, openaivideo.ErrVideoBridgeBusy):
		return http.StatusServiceUnavailable, "server_error", openaivideo.ErrVideoBridgeBusy.Error()
	case errors.Is(err, openaivideo.ErrVideoBridgeUnavailable):
		return http.StatusServiceUnavailable, "server_error", openaivideo.ErrVideoBridgeUnavailable.Error()
	case errors.Is(err, openaivideo.ErrVideoExtractTimeout):
		return http.StatusGatewayTimeout, "server_error", openaivideo.ErrVideoExtractTimeout.Error()
	case errors.Is(err, openaivideo.ErrVideoExpandedBodyTooLarge):
		return http.StatusRequestEntityTooLarge, "invalid_request_error", openaivideo.ErrVideoExpandedBodyTooLarge.Error()
	default:
		return http.StatusBadRequest, "invalid_request_error", "Invalid or unsupported video input"
	}
}
