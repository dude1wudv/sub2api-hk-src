//go:build unit

package service

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestDeepSeekNativeReplayTruncationAndIsolation(t *testing.T) {
	const body = `{"model":"deepseek-flash","input":[{"role":"user","content":"first"},{"type":"reasoning","id":"rs_x","content":[{"type":"summary_text","text":"short"}]},{"role":"assistant","content":"answer"}]}`
	for _, reason := range []string{"max_output_tokens", "content_filter", "interrupted"} {
		t.Run(reason, func(t *testing.T) {
			cache := &reasoningRecordingCache{}
			svc := &OpenAIGatewayService{cache: cache}
			c := newDeepSeekChatFallbackContext(t, []byte(body))
			c.Set("api_key", &APIKey{ID: 1})
			c.Request.Header.Set("session-id", "a")
			account := deepSeekNativeResponsesImageAccount()
			r := svc.newDeepSeekNativeReasoning(c, account, []byte(body))
			require.NotNil(t, r)
			r.observe("response.output_item.added", []byte(`{"output_index":0,"item":{"type":"reasoning","id":"rs_x"}}`))
			r.observe("response.reasoning_text.delta", []byte(`{"output_index":0,"delta":"raw "}`))
			r.observe("response.reasoning_text.delta", []byte(`{"output_index":0,"delta":"thinking"}`))
			r.observe("response.output_item.done", []byte(`{"output_index":0,"item":{"type":"reasoning","id":"rs_x","summary":[]}}`))
			if reason != "interrupted" {
				r.observe("response.incomplete", []byte(`{"response":{"status":"incomplete","incomplete_details":{"reason":"`+reason+`"}}}`))
			}
			cache.getResp = cache.snapshotSets()
			if reason != "max_output_tokens" {
				require.Empty(t, cache.getResp)
				return
			}
			require.Len(t, cache.getResp, 1)
			replay := func(in string) string {
				return string(svc.newDeepSeekNativeReasoning(c, account, []byte(in)).restore([]byte(in)))
			}
			out := replay(body)
			require.Equal(t, "raw thinking", gjson.Get(out, "input.1.content.0.text").String())
			require.Equal(t, "assistant", gjson.Get(out, "input.2.role").String())
			for _, in := range []string{strings.Replace(body, "summary_text", "reasoning_text", 1), strings.Replace(body, "summary_text", "vendor_data", 1), strings.Replace(body, "deepseek-flash", "deepseek-v4-pro", 1), strings.Replace(body, `"id":"rs_x"`, `"id":"rs_x","encrypted_content":"other"`, 1)} {
				require.Equal(t, in, replay(in))
			}
			c.Set("api_key", &APIKey{ID: 2})
			require.Equal(t, body, replay(body))
			c.Set("api_key", &APIKey{ID: 1})
			c.Request.Header.Set("session-id", "b")
			require.Equal(t, body, replay(body))
		})
	}
}

func TestDeepSeekNativeReplayBufferedAndSSE(t *testing.T) {
	for _, sse := range []bool{false, true} {
		b := []byte(`{"model":"deepseek-flash","input":[{"role":"user","content":"first"},{"type":"reasoning","id":"rs_y","encrypted_content":"opaque"}]}`)
		c := newDeepSeekChatFallbackContext(t, b)
		c.Set("api_key", &APIKey{ID: 45})
		c.Request.Header.Set("session-id", "a")
		cache := &reasoningRecordingCache{}
		svc := &OpenAIGatewayService{cache: cache}
		r := svc.newDeepSeekNativeReasoning(c, deepSeekNativeResponsesImageAccount(), b)
		snapshot := `{"status":"completed","output":[{"type":"reasoning","id":"rs_y","encrypted_content":"opaque","content":[{"type":"reasoning_text","text":"replayed"}]}]}`
		if sse {
			snapshot = "event: response.completed\ndata: {\"response\":" + snapshot + "}\n\n"
		}
		r.observeBody([]byte(snapshot))
		cache.getResp = cache.snapshotSets()
		require.Len(t, cache.getResp, 1)
		require.Equal(t, "replayed", gjson.GetBytes(r.restore(b), "input.1.content.0.text").Str)
	}
}

func TestDeepSeekStreamIntervalOverride(t *testing.T) {
	ds := &Account{Platform: PlatformDeepseek}
	require.Equal(t, 30*time.Minute, applyDeepSeekStreamIntervalOverride(ds, 3*time.Minute))
	require.Equal(t, time.Hour, applyDeepSeekStreamIntervalOverride(ds, time.Hour))
	require.Zero(t, applyDeepSeekStreamIntervalOverride(ds, 0))
	require.Equal(t, 3*time.Minute, applyDeepSeekStreamIntervalOverride(&Account{Platform: PlatformOpenAI}, 3*time.Minute))
}

func TestDeepSeekNativeToolPairingAndHostedImages(t *testing.T) {
	for _, model := range []string{"deepseek-flash", "deepseek-ocr", "kimi-k3.1-pro", "glm-5.3", "qwen4-max", "minimax-m4"} {
		t.Run(model, func(t *testing.T) {
			body := []byte(`{"model":"` + model + `","input":[{"role":"user","content":[{"type":"input_image","image_url":"data:image/png;base64,AQID"}]},{"type":"function_call","call_id":"call_a","name":"f","arguments":"{}"},{"type":"function_call_output","call_id":"call_a","output":"first"},{"role":"user","content":"next"},{"type":"function_call","call_id":"call_a","name":"f","arguments":"{}"},{"type":"function_call_output","call_id":"call_a","output":"second"}]}`)
			account := deepSeekNativeResponsesImageAccount()
			account.Credentials["base_url"] = "https://relay.example.com"
			c := newDeepSeekChatFallbackContext(t, body)
			upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"id":"resp_img","object":"response","status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"ok"}]}],"usage":{"input_tokens":5,"output_tokens":2,"total_tokens":7}}`))}}
			svc := &OpenAIGatewayService{cfg: deepSeekChatFallbackTestConfig(), httpUpstream: upstream}
			_, err := svc.Forward(context.Background(), c, account, body)
			require.NoError(t, err)
			input := gjson.GetBytes(upstream.lastBody, "input")
			require.Equal(t, "data:image/png;base64,AQID", input.Get("0.content.0.image_url").Str)
			var ids []string
			for _, it := range input.Array() {
				if id := it.Get("call_id").Str; id != "" {
					ids = append(ids, id)
				}
			}
			require.Len(t, ids, 4)
			require.Equal(t, ids[0], ids[1])
			require.Equal(t, ids[2], ids[3])
			if strings.HasPrefix(model, "deepseek") {
				require.Equal(t, "call_a_dup2", ids[2])
			}
		})
	}
}
