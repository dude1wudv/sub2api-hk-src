package service

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func newBodyTopTestContext() *gin.Context {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	return c
}

func TestBodyTopMatchesGjsonDifferential(t *testing.T) {
	prevMin := bodyTopMinBytes.Swap(1)
	defer bodyTopMinBytes.Store(prevMin)

	largeInput := strings.Repeat(`{"role":"user","content":"hello \"quoted\" {braces} [brackets]"},`, 64)
	body := []byte(`{
		"model": "gpt-5.4",
		"stream": true,
		"store": false,
		"temperature": 0.25,
		"metadata": null,
		"reasoning": {"effort": "high", "summary": "auto"},
		"input": [` + strings.TrimSuffix(largeInput, ",") + `],
		"service_tier": "priority"
	}`)

	c := newBodyTopTestContext()
	top := RequestBodyTop(c, body)
	require.NotNil(t, top.idx)
	require.True(t, top.Valid())

	paths := []string{
		"model",
		"stream",
		"store",
		"temperature",
		"metadata",
		"service_tier",
		"reasoning.effort",
		"reasoning.summary",
		"reasoning.missing",
		"nonexistent",
		"input",
	}
	for _, p := range paths {
		got := top.Get(p)
		want := gjson.GetBytes(body, p)
		require.Equal(t, want.Type, got.Type, "path=%s", p)
		require.Equal(t, want.Str, got.Str, "path=%s", p)
		require.Equal(t, want.Num, got.Num, "path=%s", p)
		require.Equal(t, want.Raw, got.Raw, "path=%s", p)
		require.Equal(t, want.Index, got.Index, "path=%s", p)
	}

	// Second call reuses the same cached index.
	require.Same(t, top.idx, RequestBodyTop(c, body).idx)

	// Evicting stale slots keeps current body warm and drops superseded ones.
	body2 := []byte(`{"model":"claude-sonnet-4-5","stream":false}`)
	top2 := RequestBodyTop(c, body2)
	require.NotSame(t, top.idx, top2.idx)
	EvictStaleBodyTopSlots(c, body2)
	require.Same(t, top2.idx, RequestBodyTop(c, body2).idx)

	// ReleaseRequestBodyReferences clears all cached slots.
	ReleaseRequestBodyReferences(c)
	require.NotSame(t, top2.idx, RequestBodyTop(c, body2).idx)
}

func TestJSONShallowScanAndValidJSON(t *testing.T) {
	samples := []string{
		`{}`,
		`[]`,
		`{"a":1,"b":"hello\n\u0041","c":[true,false,null,-3.14e+2]}`,
		`{"nested":{"arr":[1,2,{"k":"v"}]}}`,
		`{"bad":`,
		`{"ctrl":"raw` + "\x01" + `"}`,
		`{"trailing":1,}`,
		`{"num":01}`,
		`{"esc":"\x"}`,
	}
	for _, s := range samples {
		b := []byte(s)
		require.Equal(t, json.Valid(b), validJSON(b), "input=%q", s)
	}

	var keys []string
	ok := jsonForEachMember(`{"a":1,"b":"two","c":[3,4]}`, func(key, _ string) bool {
		keys = append(keys, key)
		return true
	})
	require.True(t, ok)
	require.Equal(t, []string{"a", "b", "c"}, keys)

	var elems []string
	ok = jsonForEachElement(`["x",{"k":"v"},42]`, func(elem string) bool {
		elems = append(elems, elem)
		return true
	})
	require.True(t, ok)
	require.Equal(t, []string{`"x"`, `{"k":"v"}`, `42`}, elems)
}

func TestJSONSpanPatcherSinglePass(t *testing.T) {
	doc := []byte(`{"model":"gpt-4o","reasoning":{"effort":"low"},"items":[1,2]}`)
	p := newJSONSpanPatcher(doc)
	p.replace(gjson.GetBytes(doc, "model"), `"gpt-5"`)
	p.appendMember(gjson.GetBytes(doc, "reasoning"), `"summary":"auto"`)
	p.insertAfterOpen(gjson.GetBytes(doc, "items"), `0,`)

	out, changed := p.apply()
	require.True(t, changed)
	require.True(t, json.Valid(out))
	require.Equal(t, `{"model":"gpt-5","reasoning":{"effort":"low","summary":"auto"},"items":[0,1,2]}`, string(out))
}

func TestRequestBodyReleaseHookAndUpstreamPayloadRelease(t *testing.T) {
	c := newBodyTopTestContext()
	raw := bytes.Repeat([]byte("a"), 32<<10)
	preread := httputil.NewPrereadBody(raw)
	c.Request.Body = preread

	handlerReleased := false
	serviceReleased := false
	ctx, hook := WithRequestBodyReleaseHook(context.Background(), c, func(_ *Account) {
		handlerReleased = true
	})
	ctx, pop := PushServiceRequestBodyRelease(ctx, c, func(_ *Account) {
		serviceReleased = true
	})
	defer pop()

	MarkStreamInputUsageObserved(ctx, c)
	require.True(t, IsStreamInputUsageObserved(ctx, c))

	TriggerRequestBodyRelease(ctx, c, &Account{ID: 1})
	require.True(t, handlerReleased)
	require.True(t, serviceReleased)
	require.Nil(t, preread.Bytes())

	// Upstream request payload release clears Body/GetBody on both req and resp.Request.
	upReq := httptest.NewRequest(http.MethodPost, "https://api.example.com/v1/responses", httputil.NewPrereadBody([]byte(`{"ok":true}`)))
	upReq.GetBody = func() (io.ReadCloser, error) { return nil, nil }
	clonedReq := upReq.Clone(context.Background())
	clonedReq.Body = httputil.NewPrereadBody([]byte(`{"ok":true}`))
	resp := &http.Response{Request: clonedReq}
	releaseUpstreamRequestPayload(upReq, resp)
	require.Nil(t, upReq.Body)
	require.Nil(t, upReq.GetBody)
	require.Nil(t, resp.Request.Body)
	require.Nil(t, resp.Request.GetBody)

	hook.Clear(c)
}

func BenchmarkBodyTopIndex(b *testing.B) {
	largeInput := strings.Repeat(`{"role":"user","content":"`+strings.Repeat("x", 1024)+`"},`, 200)
	body := []byte(`{"input":[` + strings.TrimSuffix(largeInput, ",") + `],"model":"gpt-5.4","stream":true,"store":false,"service_tier":"priority","reasoning":{"effort":"high"}}`)
	fields := []string{"model", "stream", "store", "service_tier", "reasoning.effort", "reasoning_effort", "tools", "max_output_tokens"}

	b.Run("gjson_repeated", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			for _, f := range fields {
				_ = gjson.GetBytes(body, f)
			}
		}
	})

	b.Run("body_top_index", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			c := newBodyTopTestContext()
			top := RequestBodyTop(c, body)
			for _, f := range fields {
				_ = top.Get(f)
			}
		}
	})
}
