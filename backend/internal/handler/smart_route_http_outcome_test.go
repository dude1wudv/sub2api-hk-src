package handler

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

var routeHTTPTestID atomic.Uint64

func TestSmartRouteHTTPOutcome(t *testing.T) {
	upstreamErr := &service.UpstreamFailoverError{StatusCode: http.StatusServiceUnavailable}
	for _, tc := range []struct {
		name    string
		outcome string
		finish  func(*gin.Context, routeHTTPAttempt)
	}{
		{"gateway success", "success", func(c *gin.Context, a routeHTTPAttempt) {
			a.finishGateway(c, &service.ForwardResult{}, nil)
		}},
		{"chat success", "success", func(c *gin.Context, a routeHTTPAttempt) {
			a.finishOpenAI(c, &service.OpenAIForwardResult{}, nil, false)
		}},
		{"wrapped failover", "failure", func(c *gin.Context, a routeHTTPAttempt) {
			a.finishOpenAI(c, nil, fmt.Errorf("forward: %w", upstreamErr), false)
		}},
		{"partial usage", "failure", func(c *gin.Context, a routeHTTPAttempt) {
			a.finishGateway(c, &service.ForwardResult{}, errors.New("stream interrupted"))
		}},
		{"in-band error", "failure", func(c *gin.Context, a routeHTTPAttempt) {
			service.MarkOpsStreamErrorValue(c, service.OpsStreamError{CountTowardsSLA: true})
			a.finishGateway(c, &service.ForwardResult{}, nil)
		}},
		{"local skip", "neutral", func(c *gin.Context, a routeHTTPAttempt) {
			a.finishGateway(c, nil, &service.UpstreamFailoverError{LocalSkipWithoutUpstream: true})
		}},
		{"credential acquisition", "neutral", func(c *gin.Context, a routeHTTPAttempt) {
			a.finishOpenAI(c, nil, &service.UpstreamFailoverError{Stage: service.GatewayFailureStageAccountAuth}, false)
		}},
		{"client disconnected", "neutral", func(c *gin.Context, a routeHTTPAttempt) {
			a.finishGateway(c, &service.ForwardResult{ClientDisconnect: true}, upstreamErr)
		}},
		{"safety refusal", "neutral", func(c *gin.Context, a routeHTTPAttempt) {
			a.finishOpenAI(c, nil, upstreamErr, true)
		}},
		{"policy stream", "neutral", func(c *gin.Context, a routeHTTPAttempt) {
			service.MarkOpsStreamErrorValue(c, service.OpsStreamError{RequestScoped: true})
			a.finishOpenAI(c, &service.OpenAIForwardResult{}, nil, false)
		}},
		{"previous attempt error", "neutral", func(c *gin.Context, a routeHTTPAttempt) {
			a.finishGateway(c, nil, errors.New("local preparation failed"))
		}},
		{"upstream HTTP error", "failure", func(c *gin.Context, a routeHTTPAttempt) {
			service.SetOpsUpstreamError(c, http.StatusBadGateway, "", "")
			a.finishOpenAI(c, nil, errors.New("upstream failed"), false)
		}},
		{"no forward result", "neutral", func(c *gin.Context, a routeHTTPAttempt) {
			a.finishOpenAI(c, nil, nil, false)
		}},
		{"image server error after flush", "failure", func(c *gin.Context, a routeHTTPAttempt) {
			c.Writer.Flush()
			a.finishOpenAI(c, nil, &service.OpenAIImagesUpstreamError{StatusCode: 502}, false)
		}},
		{"image safety refusal with partial result", "neutral", func(c *gin.Context, a routeHTTPAttempt) {
			err := &service.OpenAIImagesUpstreamError{StatusCode: 400, Code: "content_policy_violation"}
			a.finishOpenAI(c, &service.OpenAIForwardResult{ImageCount: 1}, err, false)
		}},
		{"deepseek passthrough 502", "failure", func(c *gin.Context, a routeHTTPAttempt) {
			c.Data(502, "application/json", []byte(`{"error":"unavailable"}`))
			a.finishDeepSeek(c, &service.OpenAIForwardResult{}, nil, "started")
		}},
		{"deepseek passthrough 429", "failure", func(c *gin.Context, a routeHTTPAttempt) {
			c.Status(429)
			a.finishDeepSeek(c, &service.OpenAIForwardResult{}, nil, "failed")
		}},
		{"deepseek passthrough 400", "neutral", func(c *gin.Context, a routeHTTPAttempt) {
			c.Status(400)
			a.finishDeepSeek(c, &service.OpenAIForwardResult{}, nil, "failed")
		}},
		{"deepseek preparation", "neutral", func(c *gin.Context, a routeHTTPAttempt) {
			a.finishDeepSeek(c, nil, errors.New("invalid input"), "failed")
		}},
		{"deepseek transport", "failure", func(c *gin.Context, a routeHTTPAttempt) {
			a.finishDeepSeek(c, nil, errors.New("connection refused"), "started")
		}},
		{"deepseek success", "success", func(c *gin.Context, a routeHTTPAttempt) {
			a.finishDeepSeek(c, &service.OpenAIForwardResult{}, nil, "started")
		}},
		{"search token unavailable", "neutral", func(c *gin.Context, a routeHTTPAttempt) {
			var retries routeAccountRetries
			defer retries.finish(c)
			retries.pending(a, &service.UpstreamFailoverError{StatusCode: 401, Reason: "grok_search_token"})
		}},
		{"request scoped stream error on exhausted account", "neutral", func(c *gin.Context, a routeHTTPAttempt) {
			var retries routeAccountRetries
			defer retries.finish(c)
			service.MarkOpsStreamErrorValue(c, service.OpsStreamError{RequestScoped: true})
			retries.pending(a, upstreamErr)
		}},
		{"same group retry succeeds", "success", func(c *gin.Context, a routeHTTPAttempt) {
			var retries routeAccountRetries
			defer retries.finish(c)
			retries.pending(a, upstreamErr)
			if !retries.pending(a, nil) {
				a.finishOpenAI(c, &service.OpenAIForwardResult{}, nil, false)
			}
		}},
		{"exhausted after local skip", "failure", func(c *gin.Context, a routeHTTPAttempt) {
			var retries routeAccountRetries
			defer retries.finish(c)
			retries.pending(a, upstreamErr)
			retries.pending(a, &service.UpstreamFailoverError{LocalSkipWithoutUpstream: true})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			model := fmt.Sprintf("http-route-%d", routeHTTPTestID.Add(1))
			gateway := &service.GatewayService{}
			first, second := int64(101), int64(102)
			keys := []*service.APIKey{{GroupID: &first}, {GroupID: &second}}
			plan := func(c *gin.Context) int64 {
				order, remember := gateway.PlanSmartRoutingCandidates(c.Request.Context(), keys[0], keys, model, "")
				require.Len(t, order, 2)
				id := *order[0].GroupID
				remember(id)
				return id
			}
			request := func() *gin.Context {
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				ctx := service.EnsureRequestUpstreamFailureTracker(t.Context())
				c.Request = httptest.NewRequestWithContext(ctx, http.MethodPost, "/", nil)
				return c
			}
			for range 2 {
				c := request()
				require.Equal(t, first, plan(c))
				beginRouteHTTPAttempt(c).finishGateway(c, nil, upstreamErr)
			}
			c := request()
			require.Equal(t, first, plan(c))
			service.SetOpsUpstreamError(c, http.StatusServiceUnavailable, "", "")
			tc.finish(c, beginRouteHTTPAttempt(c))
			// A late success must not settle the same selection a second time.
			service.MarkRequestUpstreamSuccess(c.Request.Context())
			if tc.outcome == "failure" {
				require.Equal(t, second, plan(c))
				require.Equal(t, second, plan(request()))
				return
			}
			require.Equal(t, first, plan(c))
			beginRouteHTTPAttempt(c).finishGateway(c, nil, upstreamErr)
			require.Equal(t, second, plan(c))
			if tc.outcome == "neutral" {
				require.Equal(t, second, plan(request()))
			} else {
				require.Equal(t, first, plan(request()))
			}
		})
	}
}
