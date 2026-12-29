package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const (
	deepSeekNativeReasoningMaxBytes = 2 << 20
	deepSeekNativeReasoningMaxItems = 128
)

// The client can send an arbitrary item ID. Bind the cache to this API key,
// conversation, model and opaque value. Do not use the Chat fallback's ID-only keys.
type deepSeekNativeReasoning struct {
	cache GatewayCache
	scope string
	items map[int]*deepSeekReasoningItem
	bytes int
}

type deepSeekReasoningItem struct {
	ids     map[string]string
	parts   map[int]*strings.Builder
	content string
}

func (s *OpenAIGatewayService) newDeepSeekNativeReasoning(c *gin.Context, account *Account, body []byte) *deepSeekNativeReasoning {
	if s == nil || s.cache == nil || account == nil || account.Platform != PlatformDeepseek || !account.UsesNativeCNResponses() || c == nil || c.Request == nil {
		return nil
	}
	keyID := getAPIKeyIDFromContext(c)
	model := resolveMappedUpstreamModel(account, body, "")
	if keyID <= 0 || !isDeepSeekCatalogModel(model) {
		return nil
	}
	conversation, _ := resolveOpenAIWSExecutionScope(c, body, keyID)
	if conversation == "" {
		conversation = deriveOpenAIAnchoredContentSessionSeed(body)
	}
	if conversation == "" {
		return nil
	}
	scope := fmt.Sprintf("%d:%d:%s:%d:%s", keyID, len(conversation), conversation, len(model), model)
	return &deepSeekNativeReasoning{cache: s.cache, scope: scope, items: make(map[int]*deepSeekReasoningItem)}
}

func (r *deepSeekNativeReasoning) key(id, encrypted string) string {
	raw := fmt.Sprintf("%s:%d:%s:%s", r.scope, len(id), id, encrypted)
	return fmt.Sprintf("deepseek-native-v1:%x", sha256.Sum256([]byte(raw)))
}

func (r *deepSeekNativeReasoning) restore(body []byte) []byte {
	if r == nil {
		return body
	}
	input := gjson.GetBytes(body, "input")
	if !input.IsArray() {
		return body
	}
	var ctx context.Context
	var cancel context.CancelFunc
	var edits bytes.Buffer
	copied := 0
	total, lookups := 0, 0
	input.ForEach(func(_, item gjson.Result) bool {
		raw := item.Raw
		if item.Get("type").Str == "reasoning" && lookups < deepSeekNativeReasoningMaxItems {
			id := item.Get("id").Str
			content := item.Get("content")
			if id != "" && len(id) <= 1024 && (content.Type == gjson.Null || content.IsArray() && !hasDeepSeekNonRestorableReasoningContent(content)) {
				if ctx == nil {
					ctx, cancel = context.WithTimeout(context.Background(), 2*time.Second)
				}
				lookups++
				cached, err := r.cache.GetReasoningContent(ctx, r.key(id, item.Get("encrypted_content").Str))
				if err == nil && len(cached) <= deepSeekNativeReasoningMaxBytes-total && gjson.Valid(cached) && hasDeepSeekNativeReasoningText(gjson.Parse(cached)) {
					if restored, err := sjson.SetRaw(raw, "content", cached); err == nil {
						if item.Index < copied || item.Index+len(raw) > len(body) {
							return false
						}
						edits.Write(body[copied:item.Index])
						edits.WriteString(restored)
						copied = item.Index + len(raw)
						total += len(cached)
					}
				}
				if err != nil || ctx.Err() != nil {
					lookups = deepSeekNativeReasoningMaxItems
				}
			}
		}
		return true
	})
	if cancel != nil {
		cancel()
	}
	if total == 0 {
		return body
	}
	edits.Write(body[copied:])
	return edits.Bytes()
}

// Stage deltas and item snapshots until the terminal event. A filtered or
// interrupted stream must not leave an earlier item.done in the replay cache.
func (r *deepSeekNativeReasoning) observe(eventType string, data []byte) {
	if r == nil || r.items == nil {
		return
	}
	switch eventType {
	case "response.output_item.added", "response.output_item.done", "response.reasoning_text.delta", "response.reasoning_text.done", "response.completed", "response.done", "response.incomplete", "response.failed", "response.cancelled", "response.canceled", "error":
	default:
		return
	}
	if !gjson.ValidBytes(data) {
		return
	}
	root := gjson.ParseBytes(data)
	switch eventType {
	case "response.completed", "response.done", "response.incomplete":
		resp := root.Get("response")
		if eventType == "response.incomplete" && resp.Get("incomplete_details.reason").Str != "max_output_tokens" {
			r.items = nil
			return
		}
		r.finish(resp)
	case "response.failed", "response.cancelled", "response.canceled", "error":
		r.items = nil
	case "response.output_item.added", "response.output_item.done":
		r.snapshot(int(root.Get("output_index").Int()), root.Get("item"))
	default:
		index := int(root.Get("content_index").Int())
		item := r.item(int(root.Get("output_index").Int()), root.Get("item_id").Str, "")
		if item == nil || index < 0 || index >= deepSeekNativeReasoningMaxItems {
			return
		}
		text := root.Get("delta").Str
		if eventType == "response.reasoning_text.done" {
			text = root.Get("text").Str
			if prev := item.parts[index]; prev != nil {
				r.bytes -= prev.Len()
				prev.Reset()
			}
		}
		r.bytes += len(text)
		if r.bytes > deepSeekNativeReasoningMaxBytes {
			r.items = nil
			return
		}
		if item.parts[index] == nil {
			item.parts[index] = &strings.Builder{}
		}
		item.parts[index].WriteString(text)
	}
}

func (r *deepSeekNativeReasoning) item(index int, id, encrypted string) *deepSeekReasoningItem {
	if r.items == nil || index < 0 || index >= deepSeekNativeReasoningMaxItems {
		return nil
	}
	item := r.items[index]
	if item == nil {
		item = &deepSeekReasoningItem{ids: make(map[string]string), parts: make(map[int]*strings.Builder)}
		r.items[index] = item
	}
	if id != "" && len(id) <= 1024 && len(item.ids) < 4 {
		if _, exists := item.ids[id]; !exists || encrypted != "" {
			item.ids[strings.Clone(id)] = r.key(id, encrypted)
		}
	}
	return item
}

func (r *deepSeekNativeReasoning) snapshot(index int, raw gjson.Result) {
	if raw.Get("type").Str != "reasoning" {
		return
	}
	item := r.item(index, raw.Get("id").Str, raw.Get("encrypted_content").Str)
	content := raw.Get("content")
	if item == nil || !hasDeepSeekNativeReasoningText(content) {
		return
	}
	r.bytes += len(content.Raw) - len(item.content)
	if r.bytes > deepSeekNativeReasoningMaxBytes {
		r.items = nil
		return
	}
	item.content = strings.Clone(content.Raw)
}

func (r *deepSeekNativeReasoning) finish(resp gjson.Result) {
	if r == nil || r.items == nil {
		return
	}
	defer func() { r.items = nil }()
	if !resp.IsObject() || resp.Get("error").Exists() && resp.Get("error").Type != gjson.Null {
		return
	}
	switch resp.Get("status").Str {
	case "completed", "":
	case "incomplete":
		if resp.Get("incomplete_details.reason").Str != "max_output_tokens" {
			return
		}
	default:
		return
	}
	if reason := resp.Get("incomplete_details.reason").Str; reason != "" && reason != "max_output_tokens" {
		return
	}
	for i, raw := range resp.Get("output").Array() {
		r.snapshot(i, raw)
	}
	if len(r.items) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	for _, item := range r.items {
		if item.content == "" {
			var indices []int
			for i, b := range item.parts {
				if b.Len() > 0 {
					indices = append(indices, i)
				}
			}
			if len(indices) == 0 {
				continue
			}
			sort.Ints(indices)
			var parts []map[string]string
			for _, i := range indices {
				parts = append(parts, map[string]string{"type": "reasoning_text", "text": item.parts[i].String()})
			}
			raw, err := json.Marshal(parts)
			if err != nil || len(raw) > deepSeekNativeReasoningMaxBytes {
				continue
			}
			item.content = string(raw)
		}
		for _, key := range item.ids {
			if err := r.cache.SetReasoningContent(ctx, key, item.content, responsesReasoningCacheTTL); err != nil {
				return
			}
		}
	}
}

func hasDeepSeekNativeReasoningText(content gjson.Result) bool {
	if !content.IsArray() {
		return false
	}
	found := false
	content.ForEach(func(_, part gjson.Result) bool {
		if part.Get("type").String() == "reasoning_text" {
			text := part.Get("text")
			if text.Type == gjson.String && text.Str != "" {
				found = true
				return false
			}
		}
		return true
	})
	return found
}

// hasDeepSeekNonRestorableReasoningContent reports whether a non-empty content
// array contains client-authored entries other than summary_text or empty
// reasoning_text slots.
func hasDeepSeekNonRestorableReasoningContent(content gjson.Result) bool {
	if !content.IsArray() {
		return false
	}
	nonRestorable := false
	content.ForEach(func(_, part gjson.Result) bool {
		if !part.IsObject() {
			nonRestorable = true
			return false
		}
		switch strings.TrimSpace(part.Get("type").String()) {
		case "summary_text":
			return true
		case "reasoning_text":
			text := part.Get("text")
			if !text.Exists() || text.Type == gjson.Null || (text.Type == gjson.String && text.Str == "") {
				return true
			}
			nonRestorable = true
			return false
		default:
			nonRestorable = true
			return false
		}
	})
	return nonRestorable
}

const deepSeekReplayKey = "deepseek_native_replay"

func deepSeekReplayFromContext(c *gin.Context) *deepSeekNativeReasoning {
	if c == nil {
		return nil
	}
	value, _ := c.Get(deepSeekReplayKey)
	replay, _ := value.(*deepSeekNativeReasoning)
	return replay
}

func (r *deepSeekNativeReasoning) observeBody(body []byte) {
	if r == nil {
		return
	}
	if bodyHasSSEFraming(body) {
		forEachOpenAISSEFrame(string(body), r.observe)
		return
	}
	if gjson.ValidBytes(body) {
		r.finish(gjson.ParseBytes(body))
	}
}
