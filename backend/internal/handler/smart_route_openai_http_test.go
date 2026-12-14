//go:build unit

package handler

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestSmartRouteOpenAIHTTPFailover(t *testing.T) {
	for _, endpoint := range []string{"responses", "messages"} {
		t.Run(endpoint, func(t *testing.T) {
			upstream := &openAIResponsesFailoverCancelUpstream{}
			h := newOpenAIResponsesFailoverTestHandler(t, upstream)
			t.Cleanup(h.gatewayService.CloseOpenAIWSPool)
			ctx := service.EnsureRequestUpstreamFailureTracker(t.Context())
			c, rec := newOpenAIResponsesFailoverTestContext(t, ctx)
			key, ok := middleware2.GetAPIKeyFromContext(c)
			require.True(t, ok)
			next := *key.GroupID + 1
			keys := []*service.APIKey{key, {GroupID: &next}}
			model := fmt.Sprintf("http-route-%d", routeHTTPTestID.Add(1))
			order, remember := h.gatewayService.PlanSmartRoutingCandidates(ctx, key, keys, model, "")
			require.Equal(t, key.GroupID, order[0].GroupID)
			remember(*key.GroupID)

			if endpoint == "messages" {
				key.Group.AllowMessagesDispatch = true
				body := `{"model":"gpt-5.1","max_tokens":32,"messages":[{"role":"user","content":"hello"}]}`
				c.Request = httptest.NewRequestWithContext(ctx, http.MethodPost, "/v1/messages", strings.NewReader(body))
				c.Request.Header.Set("Content-Type", "application/json")
				h.Messages(c)
			} else {
				h.Responses(c)
			}

			require.NotEmpty(t, upstream.calls(), rec.Body.String())
			require.Equal(t, http.StatusBadGateway, rec.Code)
			order, release := h.gatewayService.PlanSmartRoutingCandidates(ctx, key, keys, model, "")
			defer release(0)
			require.Equal(t, next, *order[0].GroupID)
		})
	}
}
