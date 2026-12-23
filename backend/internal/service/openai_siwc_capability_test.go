package service

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestIsOpenAISubscriptionSharingUnsupportedCapabilityError_CodexAliases(t *testing.T) {
	codexCases := []string{
		`{"error":{"code":"codex_unsupported_capability","message":"User codex supports text, image, and file input. Remove unsupported content or use an API key instead.","param":"input","type":"invalid_request_error"}}`,
		`{"error":{"code":"codex_unsupported_capability","message":"codex 暂不支持音频或视频输入","type":"invalid_request_error"}}`,
		`{"error":{"code":"codex_unsupported_capability","message":"codex 需要完整工具与消息条目，不能只传 item_reference","type":"invalid_request_error"}}`,
		`{"error":{"code":"codex_unsupported_capability","message":"input[5]: 智能体任务正文缺失，本轮未执行。请提供原始任务文本。","type":"invalid_request_error"}}`,
		`{"response":{"error":{"code":" CODEX_UNSUPPORTED_CAPABILITY ","message":"User codex supports text, image, and file input."}}}`,
		`{"detail":{"code":"codex_unsupported_capability","message":"codex 暂不支持视频输入"}}`,
		`{"code":"codex_unsupported_capability","message":"codex unsupported"}`,
		`{"error":{"code":"unsupported_parameter","message":"max_tool_calls is not supported by the Codex OAuth channel","type":"invalid_request_error"}}`,
	}
	for _, body := range codexCases {
		require.True(t, IsOpenAISubscriptionSharingUnsupportedCapabilityError(http.StatusBadRequest, []byte(body)), body)
	}

	// Anti-spoofing and status code guards.
	require.False(t, IsOpenAISubscriptionSharingUnsupportedCapabilityError(http.StatusInternalServerError, []byte(codexCases[0])))
	require.False(t, IsOpenAISubscriptionSharingUnsupportedCapabilityError(http.StatusBadRequest, []byte(`{"error":{"code":"invalid_request_error","message":"codex_unsupported_capability echoed in prompt"}}`)))
	require.False(t, IsOpenAISubscriptionSharingUnsupportedCapabilityError(http.StatusBadRequest, []byte(`{"error":{"code":"unsupported_parameter","message":"temperature is not supported for this model"}}`)))
	require.False(t, IsOpenAISubscriptionSharingUnsupportedCapabilityError(http.StatusBadRequest, []byte(`codex_unsupported_capability`)))

	// 424 codex_search_incomplete alias.
	require.True(t, isOpenAISIWCSearchIncompleteError(http.StatusFailedDependency, []byte(`{"error":{"code":"codex_search_incomplete","message":"Codex search incomplete","type":"upstream_error"}}`)))
	require.False(t, isOpenAISIWCSearchIncompleteError(http.StatusBadRequest, []byte(`{"error":{"code":"codex_search_incomplete"}}`)))

}

func TestExtractOpenAISIWCRequiredCapabilities(t *testing.T) {
	// Standard text, image, file, function, custom, web_search, reasoning must return 0.
	standardBodies := []string{
		`{"model":"gpt-6.3-astra","input":"hello"}`,
		`{"model":"gpt-6.3-astra","input":[{"type":"message","role":"user","content":[{"type":"input_text","text":"hi"},{"type":"input_image","image_url":"data:image/png;base64,AA=="},{"type":"input_file","filename":"a.pdf"}]}],"tools":[{"type":"function","name":"f"},{"type":"custom","name":"c"},{"type":"web_search"}]}`,
		`{"model":"gpt-6.3-astra","messages":[{"role":"user","content":[{"type":"text","text":"hi"},{"type":"image_url","image_url":{"url":"https://example.com/a.png"}},{"type":"file","file":{"file_id":"f1"}}]}],"tools":[{"type":"function","function":{"name":"f"}}]}`,
		`{"model":"gpt-6.3-astra","input":[{"type":"reasoning","summary":[{"type":"summary_text","text":"ok"}]},{"type":"function_call","name":"f","arguments":"{}"},{"type":"function_call_output","call_id":"1","output":"ok"}]}`,
	}
	for _, body := range standardBodies {
		require.Equal(t, OpenAISIWCCapabilityMask(0), ExtractOpenAISIWCRequiredCapabilities([]byte(body)), body)
	}

	// Unsupported input parts & items.
	require.Equal(t, OpenAISIWCCapabilityAudio, ExtractOpenAISIWCRequiredCapabilities([]byte(`{"model":"gpt-6.3-astra","messages":[{"role":"user","content":[{"type":"text","text":"listen"},{"type":"input_audio","input_audio":{"data":"AA==","format":"wav"}}]}]}`)))
	require.Equal(t, OpenAISIWCCapabilityVideo, ExtractOpenAISIWCRequiredCapabilities([]byte(`{"model":"gpt-6.3-astra","input":[{"type":"message","role":"user","content":[{"type":"input_video","video_url":"https://example.com/a.mp4"}]}]}`)))
	require.Equal(t, OpenAISIWCCapabilityUnsupportedInput, ExtractOpenAISIWCRequiredCapabilities([]byte(`{"model":"gpt-6.3-astra","input":[{"type":"agent_message","content":"run"}]}`)))
	require.Equal(t, OpenAISIWCCapabilityUnsupportedInput, ExtractOpenAISIWCRequiredCapabilities([]byte(`{"model":"gpt-6.3-astra","modalities":["text","audio"],"messages":[{"role":"user","content":"hi"}]}`)))

	// Hosted tools outside SIWC allowlist.
	require.Equal(t, OpenAISIWCCapabilityHostedTools, ExtractOpenAISIWCRequiredCapabilities([]byte(`{"model":"gpt-6.2-astra","input":"hi","tools":[{"type":"tool_search"}]}`)))
	require.Equal(t, OpenAISIWCCapabilityHostedTools, ExtractOpenAISIWCRequiredCapabilities([]byte(`{"model":"gpt-6.2-astra","input":"hi","tools":[{"type":"code_interpreter"}]}`)))

	// item_reference & max_tool_calls.
	require.Equal(t, OpenAISIWCCapabilityItemReference, ExtractOpenAISIWCRequiredCapabilities([]byte(`{"model":"gpt-6.3-astra","input":[{"type":"item_reference","id":"rs_123"}]}`)))
	require.Equal(t, OpenAISIWCCapabilityMaxToolCalls, ExtractOpenAISIWCRequiredCapabilities([]byte(`{"model":"gpt-6.3-astra","input":"hi","max_tool_calls":4}`)))
}

func TestSIWCSchedulerSwitchAndRecovery(t *testing.T) {
	for _, mode := range []string{"false", "true"} {
		t.Run("advanced="+mode, func(t *testing.T) {
			resetOpenAIAdvancedSchedulerSettingCacheForTest()
			t.Cleanup(resetOpenAIAdvancedSchedulerSettingCacheForTest)
			group := int64(109)
			a := Account{ID: 101, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true, Priority: 1, Concurrency: 10, GroupIDs: []int64{group}, Extra: map[string]any{"openai_apikey_responses_websockets_v2_enabled": true}}
			b := a
			b.ID, b.Priority = 202, 50
			cache := &schedulerTestGatewayCache{sessionBindings: map[string]int64{"openai:s": a.ID}}
			svc := &OpenAIGatewayService{cfg: newSchedulerTestOpenAIWSV2Config(), accountRepo: schedulerTestOpenAIAccountRepo{accounts: []Account{a, b}}, cache: cache, rateLimitService: newOpenAIAdvancedSchedulerRateLimitService(mode), concurrencyService: NewConcurrencyService(schedulerTestConcurrencyCache{})}
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
			svc.GenerateExplicitSessionHash(c, []byte(`{"max_tool_calls":2,"tools":[{"type":"code_interpreter"}]}`))
			ctx := c.Request.Context()
			rejection := []byte(`{"error":{"code":"codex_unsupported_capability","param":"max_tool_calls"}}`)
			failure := svc.failoverOpenAIUpstreamHTTPError(ctx, c, &a, &http.Response{StatusCode: 400}, rejection, "rejected", "gpt-5.1")
			require.NotNil(t, failure)
			require.True(t, failure.ShouldRetryNextAccount())
			require.False(t, failure.RetryableOnSameAccount)
			require.False(t, failure.ShouldReportAccountScheduleFailure())
			require.False(t, c.Writer.Written())
			selectID := func(ctx context.Context, previous string, excluded map[int64]struct{}) int64 {
				t.Helper()
				selected, _, err := svc.SelectAccountWithScheduler(ctx, &group, previous, "s", "gpt-5.1", excluded, OpenAIUpstreamTransportAny, false)
				require.NoError(t, err)
				require.NotNil(t, selected)
				if selected.ReleaseFunc != nil {
					selected.ReleaseFunc()
				}
				return selected.Account.ID
			}
			require.Equal(t, a.ID, selectID(context.Background(), "", nil))
			tools := WithOpenAISIWCRequiredCapabilities(ctx, []byte(`{"tools":[{"type":"code_interpreter"}]}`))
			require.Equal(t, a.ID, selectID(tools, "", nil))
			require.Equal(t, b.ID, selectID(ctx, "", nil))
			require.NoError(t, svc.getOpenAIWSStateStore().BindResponseAccount(ctx, group, "resp_siwc", a.ID, time.Hour))
			require.Equal(t, a.ID, selectID(ctx, "resp_siwc", nil))
			excluded := map[int64]struct{}{b.ID: {}}
			require.Equal(t, a.ID, selectID(ctx, "", excluded))
			require.Len(t, excluded, 1)
			svc.ObserveOpenAISIWCCapabilitySuccess(tools, &a)
			require.Contains(t, svc.siwcExclusions(ctx, nil), a.ID)
			svc.ObserveOpenAISIWCCapabilitySuccess(ctx, &a)
			require.Empty(t, svc.siwcExclusions(ctx, nil))
			svc.openaiAccountStats.siwc.record(siwcRestriction{a.ID, OpenAISIWCCapabilityHostedTools}, time.Now().Add(-2*time.Hour))
			require.Empty(t, svc.siwcExclusions(ctx, nil))
		})
	}
}

func TestSIWCTurnAndContinuation(t *testing.T) {
	svc := &OpenAIGatewayService{}
	a := &Account{ID: 12, Platform: PlatformOpenAI}
	ctx := WithOpenAISIWCRequiredCapabilities(context.Background(), []byte(`{"type":"response.create","response":{"previous_response_id":"resp_123","input":[{"type":"item_reference"}]}}`))
	failure := svc.siwcStreamRejection(ctx, a, nil, []byte(`{"response":{"error":{"code":"subscription_sharing_unsupported_capability"}}}`))
	require.NotNil(t, failure)
	require.False(t, failure.ShouldRetryNextAccount())
	require.Contains(t, svc.siwcExclusions(ctx, nil), a.ID)
	ordinary := WithOpenAISIWCRequiredCapabilities(ctx, []byte(`{"input":"max_tool_calls and item_reference"}`))
	require.Empty(t, svc.siwcExclusions(ordinary, nil))
	require.Nil(t, svc.siwcStreamRejection(ctx, a, nil, []byte(`{"status":500,"error":{"code":"codex_unsupported_capability"}}`)))
	require.NotNil(t, svc.siwcRejection(ordinary, a, 424, nil, []byte(`{"detail":{"code":"codex_search_incomplete"}}`)))
}

func TestSIWCForwardBeforeCommit(t *testing.T) {
	const (
		httpError = `{"error":{"code":"unsupported_parameter","message":"max_tool_calls is not supported by the Codex OAuth channel"}}`
		failed    = `data: {"type":"response.failed","response":{"error":{"type":"invalid_request_error","code":"codex_unsupported_capability"}}}` + "\n\n"
		bare      = "event: error\n" + `data: {"code":"subscription_sharing_unsupported_capability","param":"max_tool_calls"}` + "\n\n"
		search    = `data: {"type":"error","code":"codex_search_incomplete"}` + "\n\n"
		ping      = "event: ping\n" + `data: {"usage":{"input_tokens":888}}` + "\n\n"
	)
	for _, passthrough := range []bool{false, true} {
		for _, tc := range []struct {
			name, payload, previous string
			stream                  bool
			status, wantStatus      int
		}{
			{"http", httpError, "", true, 400, 400},
			{"http_owned", httpError, "resp_owned", true, 400, 400},
			{"failed", upstreamKeepaliveEvent + ping + failed, "", true, 200, 400},
			{"bare_owned", bare, "resp_owned", true, 200, 400},
			{"buffered", failed, "", false, 200, 400},
			{"search", search, "", true, 200, 424},
		} {
			t.Run(fmt.Sprintf("passthrough=%t/%s", passthrough, tc.name), func(t *testing.T) {
				c, rec := newKeepaliveForwardContext()
				header := http.Header{"Content-Type": {"text/event-stream"}, "X-Request-Id": {"failed-attempt"}, "X-Codex-Turn-State": {"private"}}
				if tc.status != 200 {
					header.Set("Content-Type", "application/json")
				}
				upstream := &httpUpstreamRecorder{resp: &http.Response{
					StatusCode: tc.status, Header: header, Body: io.NopCloser(strings.NewReader(tc.payload)),
				}}
				svc := &OpenAIGatewayService{cfg: newSchedulerTestOpenAIWSV2Config(), httpUpstream: upstream}
				account := &Account{ID: 33, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Concurrency: 1, Credentials: map[string]any{"api_key": "test"}, Extra: map[string]any{"openai_passthrough": passthrough}, Status: StatusActive, Schedulable: true}
				body := []byte(fmt.Sprintf(`{"model":"gpt-5.1-codex","stream":%t,"input":"hello","max_tool_calls":4,"previous_response_id":%q}`, tc.stream, tc.previous))
				result, err := svc.Forward(context.Background(), c, account, body)
				var failure *UpstreamFailoverError
				require.ErrorAs(t, err, &failure)
				require.Nil(t, result)
				require.Equal(t, passthrough, c.GetBool("openai_passthrough"))
				require.False(t, IsResponseCommitted(c))
				require.Equal(t, -1, OpenAICompactKeepaliveAdjustedWrittenSize(c))
				require.Empty(t, rec.Header().Get("X-Codex-Turn-State"))
				require.Empty(t, rec.Header().Get("X-Request-Id"))
				require.Equal(t, tc.wantStatus, failure.StatusCode)
				require.Equal(t, tc.previous == "", failure.ShouldRetryNextAccount())
				require.False(t, failure.ShouldReportAccountScheduleFailure())
				require.False(t, failure.RetryableOnSameAccount)
				if tc.status == 200 {
					require.NotNil(t, failure.StreamFailedFrame)
					require.Equal(t, failure.StreamFailedFrame.Payload, failure.ResponseBody)
				} else {
					require.False(t, c.Writer.Written())
				}
				excluded := svc.siwcExclusions(WithOpenAISIWCRequiredCapabilities(context.Background(), body), nil)
				if tc.wantStatus == 424 {
					require.Empty(t, excluded)
					require.Equal(t, OpenAISIWCSearchIncompleteReason, failure.Reason)
				} else {
					require.Contains(t, excluded, account.ID)
					require.Equal(t, OpenAISIWCUnsupportedCapabilityReason, failure.Reason)
				}
			})
		}
	}
}

func TestSIWCStreamAfterOutputKeepsUsageAndLearns(t *testing.T) {
	const heartbeat = `data: {"type":"keepalive","usage":{"input_tokens":888}}` + "\n\n"
	const delta = `data: {"type":"response.output_text.delta","delta":"partial","usage":{"input_tokens":12}}` + "\n\n"
	const failed = `data: {"type":"response.failed","response":{"error":{"code":"codex_unsupported_capability","param":"max_tool_calls"}}}` + "\n\n"
	for _, passthrough := range []bool{false, true} {
		c, rec := newKeepaliveForwardContext()
		svc := newKeepaliveForwardService(0)
		account := &Account{ID: 33, Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
		ctx := WithOpenAISIWCRequiredCapabilities(c.Request.Context(), []byte(`{"max_tool_calls":4}`))
		c.Request = c.Request.WithContext(ctx)
		resp := &http.Response{StatusCode: 200, Header: http.Header{"X-Codex-Turn-State": {"owner"}}, Body: io.NopCloser(strings.NewReader(delta + heartbeat + failed))}
		var usage *OpenAIUsage
		var err error
		if passthrough {
			result, streamErr := svc.handleStreamingResponsePassthrough(ctx, resp, c, account, time.Now(), "gpt-5", "gpt-5")
			usage, err = result.usage, streamErr
		} else {
			result, streamErr := svc.handleStreamingResponse(ctx, resp, c, account, time.Now(), "gpt-5", "gpt-5")
			usage, err = result.usage, streamErr
		}
		var failure *UpstreamFailoverError
		require.Error(t, err)
		require.NotErrorAs(t, err, &failure)
		require.Contains(t, rec.Body.String(), "partial")
		require.Equal(t, "owner", rec.Result().Header.Get("X-Codex-Turn-State"))
		require.Equal(t, 12, usage.InputTokens)
		require.Equal(t, 12, svc.parseSSEUsageFromBody(delta+heartbeat).InputTokens)
		require.Contains(t, svc.siwcExclusions(ctx, nil), account.ID)
	}
}

func TestSIWCUnfinishedHeartbeatBeforeFailover(t *testing.T) {
	c, rec := newKeepaliveForwardContext()
	svc := newKeepaliveForwardService(0)
	account := &Account{ID: 33, Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
	resp := &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("event: keepalive\n" + upstreamKeepaliveData + "\n"))}
	result, err := svc.handleStreamingResponse(c.Request.Context(), resp, c, account, time.Now(), "gpt-5", "gpt-5")
	var failure *UpstreamFailoverError
	require.ErrorAs(t, err, &failure)
	require.Nil(t, result.firstTokenMs)
	require.Empty(t, rec.Body.String())
}

func TestSIWCWSHTTPBridgeBeforeAndAfterOutput(t *testing.T) {
	for _, partial := range []bool{false, true} {
		stream := `data: {"type":"response.failed","response":{"error":{"code":"codex_unsupported_capability","type":"invalid_request_error","param":"max_tool_calls"}}}` + "\n\n"
		if !partial {
			stream = `data: {"type":"ping"}` + "\n\n" + stream
		} else {
			stream = `data: {"type":"response.output_text.delta","delta":"partial"}` + "\n\n" + stream
		}
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodGet, "/v1/responses", nil)
		upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(stream))}}
		svc := &OpenAIGatewayService{cfg: newSchedulerTestOpenAIWSV2Config(), httpUpstream: upstream}
		account := &Account{ID: 123, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Concurrency: 1}
		payload := []byte(`{"type":"response.create","model":"gpt-5","input":"hi","max_tool_calls":3}`)
		ctx := WithOpenAIGuardianParentAffinity(context.Background(), c, payload, "gpt-5")
		writes := 0
		_, err := svc.proxyOpenAIWSHTTPBridgeTurn(ctx, c, account, "test", payload, len(payload), "gpt-5", "", "", "", "", 1, nil, func([]byte) error { writes++; return nil })
		require.Contains(t, svc.siwcExclusions(ctx, nil), account.ID)
		if partial {
			require.NoError(t, err)
			require.Equal(t, 2, writes)
		} else {
			var failure *UpstreamFailoverError
			require.ErrorAs(t, err, &failure)
			require.True(t, failure.ShouldRetryNextAccount())
			require.Equal(t, 1, writes, "only the heartbeat may precede failover")
		}
	}
}

func TestSIWCMediaRejectionsAreIndependent(t *testing.T) {
	s := &OpenAIGatewayService{}
	a := &Account{ID: 42, Platform: PlatformOpenAI}
	inputs := []string{
		`{"input":[{"type":"input_audio"}]}`,
		`{"messages":[{"role":"user","content":[{"type":"video_url"}]}]}`,
		`{"tools":[{"type":"video_read","execution":"client"}]}`,
		`{"input":[{"role":"user","content":[{"type":"input_video_reference","execution":"server"}]}]}`,
	}
	for i, raw := range inputs {
		ctx := WithOpenAISIWCRequiredCapabilities(context.Background(), []byte(raw))
		s.RecordOpenAISIWCUnsupportedCapability(ctx, a, 400, []byte(`{"error":{"code":"codex_unsupported_capability"}}`))
		for j, other := range inputs {
			_, excluded := s.siwcExclusions(WithOpenAISIWCRequiredCapabilities(context.Background(), []byte(other)), nil)[a.ID]
			require.Equal(t, i == j, excluded, other)
		}
		s.ObserveOpenAISIWCCapabilitySuccess(ctx, a)
		require.Empty(t, s.siwcExclusions(ctx, nil))
	}
}
