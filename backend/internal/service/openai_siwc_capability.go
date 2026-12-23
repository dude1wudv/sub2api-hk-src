package service

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/tidwall/gjson"
)

type OpenAISIWCCapabilityMask uint8

const (
	OpenAISIWCCapabilityUnsupportedInput OpenAISIWCCapabilityMask = 1 << iota
	OpenAISIWCCapabilityHostedTools
	OpenAISIWCCapabilityItemReference
	OpenAISIWCCapabilityMaxToolCalls
	OpenAISIWCCapabilityAudio
	OpenAISIWCCapabilityVideo
	OpenAISIWCCapabilityClientVideoRead
	OpenAISIWCCapabilityServerVideoRead
)

const (
	OpenAISIWCUnsupportedCapabilityReason GatewayFailureReason = "subscription_sharing_unsupported_capability"
	OpenAISIWCSearchIncompleteReason      GatewayFailureReason = "siwc_search_incomplete"
)

// Inspect typed fields only. User text, tool arguments and schemas can contain
// arbitrary strings resembling unsupported parameters or error codes.
func ExtractOpenAISIWCRequiredCapabilities(body []byte) OpenAISIWCCapabilityMask {
	return extractSIWCMask(openAIRequestPayloadView(body))
}

// Keep inline media, client-side video tools, and server-side uploads independent.
func videoReadCapability(part gjson.Result) OpenAISIWCCapabilityMask {
	if part.Get("execution").String() == "client" {
		return OpenAISIWCCapabilityClientVideoRead
	}
	return OpenAISIWCCapabilityServerVideoRead
}

func extractSIWCMask(request gjson.Result) OpenAISIWCCapabilityMask {
	var mask OpenAISIWCCapabilityMask
	if limit := request.Get("max_tool_calls"); limit.Exists() && limit.Type != gjson.Null {
		mask |= OpenAISIWCCapabilityMaxToolCalls
	}
	request.Get("modalities").ForEach(func(_, modality gjson.Result) bool {
		if modality.Type == gjson.String && modality.Str != "" && !strings.EqualFold(modality.Str, "text") {
			mask |= OpenAISIWCCapabilityUnsupportedInput
		}
		return mask&OpenAISIWCCapabilityUnsupportedInput == 0
	})
	request.Get("tools").ForEach(func(_, tool gjson.Result) bool {
		switch strings.ToLower(strings.TrimSpace(tool.Get("type").String())) {
		case "video_read":
			mask |= videoReadCapability(tool)
			return true
		case "", "function", "custom", "web_search", "web_search_preview", "web_search_preview_2025_03_11", "namespace", "programmatic_tool_calling", "apply_patch":
			return true
		}
		mask |= OpenAISIWCCapabilityHostedTools
		return true
	})
	inspectPart := func(_, part gjson.Result) bool {
		switch strings.ToLower(strings.TrimSpace(part.Get("type").String())) {
		case "input_audio", "audio_url":
			mask |= OpenAISIWCCapabilityAudio
			return true
		case "input_video", "video_url":
			mask |= OpenAISIWCCapabilityVideo
			return true
		case "input_video_reference":
			mask |= videoReadCapability(part)
			return true
		case "", "text", "input_text", "output_text", "image", "refusal", "image_url", "input_image", "input_file", "file", "summary_text", "reasoning_text":
			return true
		}
		mask |= OpenAISIWCCapabilityUnsupportedInput
		return true
	}
	for _, field := range []string{"input", "messages"} {
		items := request.Get(field)
		if !items.IsArray() {
			continue
		}
		items.ForEach(func(_, item gjson.Result) bool {
			if field == "input" {
				switch strings.ToLower(strings.TrimSpace(item.Get("type").String())) {
				case "input_audio", "audio_url", "input_video", "video_url", "input_video_reference":
					inspectPart(gjson.Result{}, item)
				case "item_reference":
					mask |= OpenAISIWCCapabilityItemReference
				case "", "text", "input_text", "output_text", "input_image", "input_file", "message", "function_call", "function_call_output", "custom_tool_call", "custom_tool_call_output", "reasoning", "web_search_call", "compaction":
				default:
					mask |= OpenAISIWCCapabilityUnsupportedInput
				}
			}
			if content := item.Get("content"); content.IsArray() {
				content.ForEach(inspectPart)
			}
			if output := item.Get("output"); output.IsArray() {
				output.ForEach(inspectPart)
			}
			return true
		})
	}
	return mask
}

type siwcRequestKey struct{}
type siwcRequest struct {
	mask         OpenAISIWCCapabilityMask
	continuation bool
}

func WithOpenAISIWCRequiredCapabilities(ctx context.Context, body []byte) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	req := parseSIWCRequest(body)
	if req == siwcRequestFromContext(ctx) {
		return ctx
	}
	return context.WithValue(ctx, siwcRequestKey{}, req)
}

func parseSIWCRequest(body []byte) siwcRequest {
	request := openAIRequestPayloadView(body)
	return siwcRequest{
		mask:         extractSIWCMask(request),
		continuation: strings.TrimSpace(request.Get("previous_response_id").String()) != "",
	}
}

func siwcRequestFromContext(ctx context.Context) siwcRequest {
	if ctx == nil {
		return siwcRequest{}
	}
	req, _ := ctx.Value(siwcRequestKey{}).(siwcRequest)
	return req
}

func siwcErrorField(body []byte, field string) string {
	for _, prefix := range []string{"error.", "response.error.", "detail.", ""} {
		v := gjson.GetBytes(body, prefix+field)
		if v.Type == gjson.String && strings.TrimSpace(v.Str) != "" {
			return strings.TrimSpace(v.Str)
		}
	}
	return ""
}

func IsOpenAISubscriptionSharingUnsupportedCapabilityError(status int, body []byte) bool {
	if status != http.StatusBadRequest || !gjson.ValidBytes(body) {
		return false
	}
	switch strings.ToLower(siwcErrorField(body, "code")) {
	case "codex_unsupported_capability", "subscription_sharing_unsupported_capability":
		return true
	case "unsupported_parameter":
		message := strings.ToLower(siwcErrorField(body, "message"))
		return strings.Contains(message, "codex oauth channel") || strings.Contains(message, "subscription sharing")
	}
	return false
}

func isOpenAISIWCSearchIncompleteError(status int, body []byte) bool {
	if status != http.StatusFailedDependency || !gjson.ValidBytes(body) {
		return false
	}
	code := strings.ToLower(siwcErrorField(body, "code"))
	return code == "siwc_search_incomplete" || code == "codex_search_incomplete"
}

func siwcFailureReason(status int, body []byte) GatewayFailureReason {
	if IsOpenAISubscriptionSharingUnsupportedCapabilityError(status, body) {
		return OpenAISIWCUnsupportedCapabilityReason
	}
	if isOpenAISIWCSearchIncompleteError(status, body) {
		return OpenAISIWCSearchIncompleteReason
	}
	return ""
}

// A rejection naming one field must not poison the other capabilities in a
// mixed request. An ambiguous rejection is safe to learn only for one bit.
func rejectedSIWCCapability(mask OpenAISIWCCapabilityMask, body []byte) OpenAISIWCCapabilityMask {
	param := strings.ToLower(siwcErrorField(body, "param"))
	message := strings.ToLower(siwcErrorField(body, "message"))
	switch {
	case param == "max_tool_calls" || strings.Contains(message, "max_tool_calls"):
		return OpenAISIWCCapabilityMaxToolCalls
	case param == "item_reference" || strings.Contains(message, "item_reference"):
		return OpenAISIWCCapabilityItemReference
	case strings.Contains(message, "video_read") || param == "video_read":
		mode := mask & (OpenAISIWCCapabilityClientVideoRead | OpenAISIWCCapabilityServerVideoRead)
		if mode == OpenAISIWCCapabilityClientVideoRead || mode == OpenAISIWCCapabilityServerVideoRead {
			return mode
		}
		return 0
	case strings.Contains(message, "audio") || strings.Contains(message, "音频") || param == "input_audio":
		return mask & OpenAISIWCCapabilityAudio
	case strings.Contains(message, "video") || strings.Contains(message, "视频") || param == "input_video":
		return mask & OpenAISIWCCapabilityVideo
	case param == "tools" || strings.HasPrefix(param, "tools[") || strings.Contains(message, "hosted tool") || strings.Contains(message, "supports only 'web_search'"):
		return OpenAISIWCCapabilityHostedTools
	case strings.Contains(message, "unsupported content") || strings.Contains(message, "text, image, and file input") || strings.Contains(message, "agent_message") || strings.Contains(message, "智能体任务"):
		return OpenAISIWCCapabilityUnsupportedInput
	}
	if mask != 0 && mask&(mask-1) == 0 && !strings.EqualFold(siwcErrorField(body, "code"), "unsupported_parameter") {
		return mask
	}
	return 0
}

type siwcRestriction struct {
	accountID  int64
	capability OpenAISIWCCapabilityMask
}

type openAISIWCCache struct {
	mu     sync.RWMutex
	expiry map[siwcRestriction]time.Time
}

func (cache *openAISIWCCache) record(key siwcRestriction, now time.Time) {
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if cache.expiry == nil {
		cache.expiry = make(map[siwcRestriction]time.Time)
	}
	if _, found := cache.expiry[key]; !found && len(cache.expiry) >= 4096 {
		var oldest siwcRestriction
		for k, expiry := range cache.expiry {
			if oldest.accountID == 0 || expiry.Before(cache.expiry[oldest]) {
				oldest = k
			}
		}
		delete(cache.expiry, oldest)
	}
	cache.expiry[key] = now.Add(time.Hour)
}

func (s *OpenAIGatewayService) RecordOpenAISIWCUnsupportedCapability(ctx context.Context, account *Account, status int, body []byte) {
	if s == nil || account == nil || account.Platform != PlatformOpenAI || account.ID <= 0 || !IsOpenAISubscriptionSharingUnsupportedCapabilityError(status, body) {
		return
	}
	mask := siwcRequestFromContext(ctx).mask
	capability := rejectedSIWCCapability(mask, body) & mask
	if capability == 0 {
		return
	}
	s.initOpenAISchedulerRuntime()
	s.openaiAccountStats.siwc.record(siwcRestriction{account.ID, capability}, time.Now())
}

func (s *OpenAIGatewayService) ObserveOpenAISIWCCapabilitySuccess(ctx context.Context, account *Account) {
	mask := siwcRequestFromContext(ctx).mask
	if mask == 0 || s == nil || account == nil || account.Platform != PlatformOpenAI {
		return
	}
	s.initOpenAISchedulerRuntime()
	cache := &s.openaiAccountStats.siwc
	cache.mu.Lock()
	defer cache.mu.Unlock()
	for mask != 0 {
		bit := mask & -mask
		delete(cache.expiry, siwcRestriction{account.ID, bit})
		mask &^= bit
	}
}

func (s *OpenAIGatewayService) siwcExclusions(ctx context.Context, excluded map[int64]struct{}) map[int64]struct{} {
	mask := siwcRequestFromContext(ctx).mask
	if mask == 0 {
		return nil
	}
	s.initOpenAISchedulerRuntime()
	cache := &s.openaiAccountStats.siwc
	cache.mu.RLock()
	defer cache.mu.RUnlock()
	now := time.Now()
	var filtered map[int64]struct{}
	for key, expiry := range cache.expiry {
		if key.capability&mask == 0 || !now.Before(expiry) {
			continue
		}
		if _, skipped := excluded[key.accountID]; skipped {
			continue
		}
		if filtered == nil {
			filtered = make(map[int64]struct{}, len(excluded)+1)
			for id := range excluded {
				filtered[id] = struct{}{}
			}
		}
		filtered[key.accountID] = struct{}{}
	}
	return filtered
}

func (s *OpenAIGatewayService) avoidSIWCSelection(ctx context.Context, account *Account, previousID string, canMove bool) bool {
	if account.Platform != PlatformOpenAI || (strings.TrimSpace(previousID) != "" && !canMove) {
		return false
	}
	_, avoid := s.siwcExclusions(ctx, nil)[account.ID]
	return avoid
}

func newSIWCFailover(status int, headers http.Header, body []byte, reason GatewayFailureReason) *UpstreamFailoverError {
	return &UpstreamFailoverError{
		StatusCode: status, ResponseHeaders: headers.Clone(), ResponseBody: body,
		Stage: GatewayFailureStageRequestCompatibility, Scope: GatewayFailureScopeRequest,
		Reason: reason, NextAccountAction: NextAccountRetry,
		ClientStatusCode: status, ClientMessage: sanitizeUpstreamErrorMessage(siwcErrorField(body, "message")),
	}
}

func (s *OpenAIGatewayService) siwcRejection(ctx context.Context, account *Account, status int, headers http.Header, body []byte) *UpstreamFailoverError {
	if account == nil || account.Platform != PlatformOpenAI {
		return nil
	}
	reason := siwcFailureReason(status, body)
	if reason == "" {
		return nil
	}
	s.RecordOpenAISIWCUnsupportedCapability(ctx, account, status, body)
	failure := newSIWCFailover(status, headers, body, reason)
	if siwcRequestFromContext(ctx).continuation {
		failure.NextAccountAction = NextAccountStop
	}
	return failure
}

// WS errors can omit HTTP status. Honor explicit statuses before inferring
// the two known status codes from their structured provider codes.
func siwcStreamFailureReason(body []byte) GatewayFailureReason {
	for _, field := range []string{"status", "status_code", "error.status", "error.status_code", "response.error.status", "response.error.status_code"} {
		if status := int(gjson.GetBytes(body, field).Int()); status >= 100 && status <= 599 {
			return siwcFailureReason(status, body)
		}
	}
	if isOpenAISIWCSearchIncompleteError(http.StatusFailedDependency, body) {
		return OpenAISIWCSearchIncompleteReason
	}
	return siwcFailureReason(http.StatusBadRequest, body)
}

func (s *OpenAIGatewayService) siwcStreamRejection(ctx context.Context, account *Account, headers http.Header, body []byte) *UpstreamFailoverError {
	if account == nil || account.Platform != PlatformOpenAI {
		return nil
	}
	switch siwcStreamFailureReason(body) {
	case OpenAISIWCSearchIncompleteReason:
		return s.siwcRejection(ctx, account, http.StatusFailedDependency, headers, body)
	case OpenAISIWCUnsupportedCapabilityReason:
		return s.siwcRejection(ctx, account, http.StatusBadRequest, headers, body)
	}
	return nil
}
