package middleware

import (
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ip"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openaivideo"
	"github.com/Wei-Shaw/sub2api/internal/pkg/requestmodel"
	"github.com/Wei-Shaw/sub2api/internal/pkg/xai"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

func resolveSmartRoutingKey(c *gin.Context, keys *service.APIKeyService, gateways smartRoutingGateways, key *service.APIKey, metadataBridgeEnabled bool) (*service.APIKey, bool) {
	gateway := gateways.openai
	if gateway == nil && gateways.anthropic == nil {
		abortSmartRoutingError(c, 503, "SMART_ROUTING_UNAVAILABLE", "Smart routing is temporarily unavailable")
		return nil, false
	}
	path := c.Request.URL.Path
	for _, prefix := range []string{"/backend-api/codex", "/anthropic/v1", "/v1"} {
		path = strings.TrimPrefix(path, prefix)
	}
	discovery := c.Request.Method == http.MethodGet && (path == "/models" || strings.HasPrefix(path, "/models/"))
	inspection := c.Request.Method == http.MethodGet && (path == "/usage" || isKeySelfServicePath(c.Request.URL.Path) || isAsyncImageTaskRead(c.Request.Method, c.Request.URL.Path))
	websocket := c.Request.Method == http.MethodGet && path == "/responses"
	extra := c.Request.Method == http.MethodPost && smartEndpoint(path)
	messages := path == "/messages" || path == "/messages/count_tokens"
	countTokens := path == "/messages/count_tokens"
	textRequest := c.Request.Method == http.MethodPost && (messages || path == "/chat/completions" || path == "/responses" || path == "/responses/compact")
	// Keep DeepSeek documents and the Anthropic files alias on their existing paths.
	upload := c.Request.Method == http.MethodPost && (c.Request.URL.Path == "/files" || c.Request.URL.Path == "/v1/files")
	cleanup := c.Request.Method == http.MethodDelete && (strings.HasPrefix(c.Request.URL.Path, "/files/") || strings.HasPrefix(c.Request.URL.Path, "/v1/files/")) && openaivideo.IsStagedFileID(c.Param("file_id"))
	if !upload && !cleanup && !discovery && !inspection && !textRequest && !websocket && !extra {
		abortSmartRoutingError(c, 400, "SMART_ROUTING_ENDPOINT_UNSUPPORTED", "Use a fixed-group key for this endpoint")
		return nil, false
	}
	model, previousResponseID := "", ""
	compact := path == "/responses/compact"
	needsResponses := compact
	stagedVideo := false
	imageIntent := false
	var parsed *service.ParsedRequest
	if textRequest || extra {
		body, err := httputil.ReadRequestBodyWithPrealloc(c.Request)
		if err != nil {
			status := http.StatusBadRequest
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				status = http.StatusRequestEntityTooLarge
			}
			abortSmartRoutingError(c, status, "INVALID_REQUEST", "Unable to read request body")
			return nil, false
		}
		requestmodel.ResetRequestBody(c.Request, body)
		model = requestmodel.FromBodyForRoute(c.FullPath(), c.GetHeader("Content-Type"), body)
		if textRequest && (!gjson.ValidBytes(body) || gjson.GetBytes(body, "model").Type != gjson.String || model == "") {
			abortSmartRoutingError(c, 400, "INVALID_REQUEST", "A non-empty model is required for smart routing")
			return nil, false
		}
		// Reject ambiguous model fields before choosing any billing group.
		for _, candidate := range requestmodel.FromBodyCandidates(c.FullPath(), c.GetHeader("Content-Type"), body) {
			if candidate != model {
				abortSmartRoutingError(c, 400, "INVALID_REQUEST", "Conflicting model fields")
				return nil, false
			}
		}
		if path == "/responses" || compact {
			previousResponseID = strings.TrimSpace(gjson.GetBytes(body, "previous_response_id").String())
			needsResponses = needsResponses || service.RequiresNativeResponsesMedia(body)
			if id, matched, _ := openaivideo.Reference(body); matched && openaivideo.IsStagedFileID(id) {
				stagedVideo = true
			}
		}
		if extra {
			return resolveSmartEndpoint(c, keys, gateways, key, path, model)
		}
		// Select the group by tool capability before reserving a text account.
		// Keep the original path and body for the handler and usage log.
		if service.IsDeepSeekToolCompatibilityPath(path) {
			if kind, ok := service.DeepSeekToolKindFromLegacyRequest(body); ok {
				return resolveSmartEndpoint(c, keys, gateways, key, strings.TrimPrefix(kind.Endpoint(), "/v1"), "")
			}
		}
		imageIntent = service.IsExplicitImageGenerationIntent(path, model, body)
		if path == "/responses" && service.HasCompactionTriggerInInput(body) {
			needsResponses = true
			compact = !gjson.GetBytes(body, "stream").Bool()
		}
		protocol := "chat_completions"
		if messages {
			protocol = service.PlatformAnthropic
		} else if path == "/responses" || compact {
			protocol = "responses"
		}
		parsed, err = service.ParseGatewayRequest(service.NewRequestBodyRef(body), protocol)
		if err != nil {
			abortSmartRoutingError(c, 400, "INVALID_REQUEST", "Failed to parse request body")
			return nil, false
		}
		parsed.SessionContext = &service.SessionContext{
			ClientIP: ip.GetClientIP(c), UserAgent: c.GetHeader("User-Agent"), APIKeyID: key.ID,
		}
		// Keep the selected group/account stable for stateless API-key clients.
		// Explicit session identifiers remain strongest; otherwise use a key/model
		// scoped fallback so a growing conversation does not rotate every turn.
		sessionHash := ""
		if gateway != nil {
			sessionHash = gateway.GenerateSmartRoutingSessionHash(c, key.ID, model, body)
		}
		if sessionHash == "" && parsed.MetadataUserID != "" {
			if metadata := service.ParseMetadataUserID(parsed.MetadataUserID); metadata != nil && metadata.SessionID != "" {
				sessionHash = service.DeriveSessionHashFromSeed(metadata.SessionID)
			}
		}
		c.Request = c.Request.WithContext(service.WithSmartRoutingSessionHash(c.Request.Context(), sessionHash))
		if messages {
			service.SetClaudeCodeClientContext(c, body, parsed)
		} else {
			c.Request = c.Request.WithContext(service.SetClaudeCodeClient(c.Request.Context(), false))
		}
		c.Request = c.Request.WithContext(service.WithThinkingEnabled(c.Request.Context(), parsed.ThinkingEnabled, metadataBridgeEnabled))
	}
	candidates, err := keys.SmartRoutingKeys(c.Request.Context(), key)
	if err != nil {
		abortSmartRoutingError(c, 503, "SMART_ROUTING_UNAVAILABLE", "Unable to load routing groups")
		return nil, false
	}
	if len(candidates) == 0 {
		abortSmartRoutingError(c, 403, "SMART_ROUTING_NO_ACCESS", "No accessible routing groups")
		return nil, false
	}
	if upload || cleanup {
		if cleanup || openaivideo.IsVideoUpload(c.Request) {
			candidate := smartVideoFileGroup(candidates, cleanup, func(key *service.APIKey) bool {
				return gateway != nil && gateway.IsCodexVideoReadBridgeEnabledForAPIKey(c.Request.Context(), key)
			})
			if candidate != nil {
				return candidate, true
			}
		}
		abortSmartRoutingError(c, http.StatusBadRequest, "SMART_ROUTING_ENDPOINT_UNSUPPORTED", "No permitted group supports this file operation")
		return nil, false
	}
	if inspection {
		selected := *candidates[0]
		selected.RoutingGroupIDs = make([]int64, len(candidates))
		for i, candidate := range candidates {
			selected.RoutingGroupIDs[i] = *candidate.GroupID
		}
		return &selected, true
	}
	if websocket {
		// The model is supplied by the first WebSocket frame. The handler
		// authorizes the final route against the full list on every turn.
		for _, candidate := range candidates {
			switch candidate.Group.Platform {
			case service.PlatformOpenAI, service.PlatformGrok, service.PlatformComposite:
				return candidate, true
			}
		}
		return smartRouteMiss(c, map[string]int{"protocol": len(candidates)})
	}
	if discovery {
		requested := c.Param("model")
		models := make([]string, 0)
		for _, candidate := range candidates {
			var ids []string
			var err error
			if !domain.UsesOpenAIGateway(candidate.Group.Platform) {
				if gateways.anthropic == nil {
					abortSmartRoutingError(c, 503, "SMART_ROUTING_UNAVAILABLE", "Claude routing is temporarily unavailable")
					return nil, false
				}
				ids, err = gateways.anthropic.SmartRoutingModels(c.Request.Context(), candidate)
			} else {
				if gateway == nil {
					abortSmartRoutingError(c, 503, "SMART_ROUTING_UNAVAILABLE", "OpenAI routing is temporarily unavailable")
					return nil, false
				}
				ids, err = gateway.SmartRoutingModels(c.Request.Context(), candidate)
			}
			if err != nil {
				abortSmartRoutingError(c, 503, "SMART_ROUTING_UNAVAILABLE", "Unable to load routing models")
				return nil, false
			}
			if requested != "" && slices.Contains(ids, requested) {
				c.Request = c.Request.WithContext(service.WithSmartRoutingModels(c.Request.Context(), []string{requested}))
				return candidate, true
			}
			models = append(models, ids...)
		}
		if requested != "" {
			abortSmartRoutingError(c, http.StatusNotFound, "MODEL_NOT_FOUND", "Model is unavailable in the selected groups.")
			return nil, false
		}
		c.Request = c.Request.WithContext(service.WithSmartRoutingModels(c.Request.Context(), models))
		return candidates[0], true
	}
	ctx := service.EnsureRequestUpstreamFailureTracker(c.Request.Context())
	c.Request = c.Request.WithContext(ctx)
	remember := func(int64) {}
	if len(key.RoutingGroupIDs) > 1 {
		if gateway != nil {
			candidates, remember = gateway.PlanSmartRoutingCandidates(ctx, key, candidates, model, service.SmartRoutingSessionHashFromContext(ctx))
		} else {
			candidates, remember = gateways.anthropic.PlanSmartRoutingCandidates(ctx, key, candidates, model, service.SmartRoutingSessionHashFromContext(ctx))
		}
		defer remember(0)
	}
	reasons := make(map[string]int)
	for _, candidate := range candidates {
		if candidate.Group.ClaudeCodeOnly && !service.IsClaudeCodeClient(ctx) {
			reasons["protocol"]++
			continue
		}
		if !candidate.Group.ModelAllowlist.Allows(model) || (imageIntent && !service.GroupAllowsImageGeneration(candidate.Group)) {
			reasons["model"]++
			continue
		}
		platform := candidate.Group.Platform
		if stagedVideo && (gateway == nil || !gateway.IsCodexVideoReadBridgeEnabledForAPIKey(ctx, candidate)) {
			reasons["protocol"]++
			continue
		}
		if imageIntent && platform != service.PlatformOpenAI && platform != service.PlatformComposite {
			reasons["protocol"]++
			continue
		}
		if platform == service.PlatformComposite {
			endpoint := service.CompositeRouteEndpointResponses
			switch path {
			case "/messages":
				endpoint = service.CompositeRouteEndpointMessages
			case "/messages/count_tokens":
				endpoint = service.CompositeRouteEndpointCountTokens
			case "/chat/completions":
				endpoint = service.CompositeRouteEndpointChatCompletions
			}
			if gateways.anthropic == nil {
				reasons["protocol"]++
				continue
			}
			decision, err := gateways.anthropic.ResolveSmartComposite(ctx, *candidate.GroupID, model, endpoint)
			if err != nil {
				slog.WarnContext(ctx, "smart_route.composite_failed", "group_id", candidate.Group.ID, "error", err)
				reasons["lookup"]++
				continue
			}
			if !decision.Matched || decision.OAuthAmbiguous() {
				reasons["mapping"]++
				continue
			}
			if previousResponseID != "" {
				if gateway == nil || !domain.UsesOpenAIGateway(decision.TargetPlatform) {
					reasons["protocol"]++
					continue
				}
				owned, err := gateway.ValidateOpenAIHTTPResponseOwner(ctx, *candidate.GroupID, previousResponseID, key.UserID, key.ID)
				if err != nil || !owned {
					reasons["owner"]++
					continue
				}
			}
			if ((needsResponses || imageIntent) && decision.TargetPlatform != service.PlatformOpenAI) ||
				(path == "/responses" && decision.TargetPlatform == service.PlatformGemini) ||
				(messages && decision.TargetPlatform == service.PlatformOpenAI && !candidate.Group.AllowMessagesDispatch) {
				reasons["protocol"]++
				continue
			}
			// The composite middleware applies the public alias exactly once.
			routeCtx := service.WithCompositeRouteDecision(ctx, decision)
			if domain.UsesOpenAIGateway(decision.TargetPlatform) {
				if gateway == nil {
					reasons["protocol"]++
					continue
				}
				capability := service.OpenAIEndpointCapabilityChatCompletions
				if imageIntent || needsResponses {
					capability = service.OpenAIEndpointCapabilityResponses
				}
				if stagedVideo {
					capability = service.OpenAIEndpointCapabilityCodexVideoRead
				}
				mapping, restricted := gateway.SmartRouteMapping(routeCtx, candidate.GroupID, decision.UpstreamModel)
				if restricted {
					reasons["mapping"]++
					continue
				}
				target := decision.UpstreamModel
				if mapping.Mapped {
					target = mapping.MappedModel
				}
				available, err := gateway.SmartEndpointAvailable(routeCtx, candidate, decision.TargetPlatform, target, "", capability, "")
				if err != nil || !available {
					recordSmartEndpointMiss(c, reasons, candidate.Group.ID, err)
					continue
				}
			} else if !gateways.anthropic.SmartPlatformAvailable(routeCtx, candidate, decision.TargetPlatform, decision.UpstreamModel) {
				reasons["capacity"]++
				continue
			}
			remember(*candidate.GroupID)
			return candidate, true
		}
		if platform == service.PlatformGemini || platform == service.PlatformAntigravity {
			if needsResponses || previousResponseID != "" || (platform == service.PlatformGemini && path == "/responses") || gateways.anthropic == nil {
				reasons["protocol"]++
				continue
			}
			if !gateways.anthropic.SmartPlatformAvailable(ctx, candidate, platform, model) {
				reasons["capacity"]++
				continue
			}
			remember(*candidate.GroupID)
			return candidate, true
		}
		if platform == service.PlatformAnthropic {
			if previousResponseID != "" || needsResponses {
				reasons["owner"]++
				continue
			}
			if gateways.anthropic == nil {
				abortSmartRoutingError(c, 503, "SMART_ROUTING_UNAVAILABLE", "Claude routing is temporarily unavailable")
				return nil, false
			}
			mapping, restricted := gateways.anthropic.SmartRouteMapping(ctx, candidate.GroupID, model)
			if restricted {
				reasons["mapping"]++
				continue
			}
			routeRequest := *parsed
			if mapping.Mapped {
				routeRequest.Model = mapping.MappedModel
			}
			prepared, selected, err := gateways.anthropic.PrepareSmartRouting(ctx, candidate, &routeRequest, countTokens)
			if err != nil {
				abortSmartRoutingError(c, 503, "SMART_ROUTING_UNAVAILABLE", "Unable to select a Claude routing account")
				return nil, false
			}
			if selected {
				c.Request = c.Request.WithContext(prepared)
				remember(*candidate.GroupID)
				return candidate, true
			}
			reasons["capacity"]++
			continue
		}
		if !domain.UsesOpenAIGateway(platform) || (messages && platform == service.PlatformOpenAI && !candidate.Group.AllowMessagesDispatch) ||
			(needsResponses && platform != service.PlatformOpenAI) {
			reasons["protocol"]++
			continue
		}
		if gateway == nil {
			abortSmartRoutingError(c, 503, "SMART_ROUTING_UNAVAILABLE", "OpenAI routing is temporarily unavailable")
			return nil, false
		}
		if previousResponseID != "" {
			owned, err := gateway.ValidateOpenAIHTTPResponseOwner(c.Request.Context(), *candidate.GroupID, previousResponseID, key.UserID, key.ID)
			if err != nil {
				abortSmartRoutingError(c, 503, "SMART_ROUTING_UNAVAILABLE", "Unable to verify response ownership")
				return nil, false
			}
			if !owned {
				reasons["owner"]++
				continue
			}
		}
		routeModel := model
		if messages {
			if mapped := candidate.Group.ResolveMessagesDispatchModel(model); mapped != "" {
				routeModel = mapped
			}
		}
		mapping, restricted := gateway.SmartRouteMapping(ctx, candidate.GroupID, model)
		if restricted {
			reasons["mapping"]++
			continue
		}
		if mapping.Mapped {
			routeModel = mapping.MappedModel
		}
		capability := service.OpenAIEndpointCapabilityChatCompletions
		if (needsResponses || imageIntent) && candidate.Group.Platform == service.PlatformOpenAI {
			capability = service.OpenAIEndpointCapabilityResponses
		}
		if stagedVideo {
			capability = service.OpenAIEndpointCapabilityCodexVideoRead
		}
		if imageIntent || countTokens {
			available, err := gateway.SmartEndpointAvailable(service.WithSmartRouting(ctx), candidate, platform, routeModel, "", capability, "")
			if err != nil || !available {
				recordSmartEndpointMiss(c, reasons, candidate.Group.ID, err)
				continue
			}
			remember(*candidate.GroupID)
			return candidate, true
		}
		// PrepareSmartRouting performs the authoritative scheduler selection and
		// reservation. Avoid a separate availability scan here: doing both races
		// the live capacity check and can turn a transient account change into an
		// unnecessary jump to the next billing group.
		prepared, selected, err := gateway.PrepareSmartRouting(ctx, candidate, routeModel, previousResponseID, capability, compact)
		if err != nil {
			abortSmartRoutingError(c, 503, "SMART_ROUTING_UNAVAILABLE", "Unable to select a routing account")
			return nil, false
		}
		if !selected {
			reasons["capacity"]++
			continue
		}
		c.Request = c.Request.WithContext(prepared)
		remember(*candidate.GroupID)
		return candidate, true
	}
	return smartRouteMiss(c, reasons)
}

func recordSmartEndpointMiss(c *gin.Context, reasons map[string]int, groupID int64, err error) {
	if err == nil {
		reasons["capacity"]++
		return
	}
	slog.WarnContext(c.Request.Context(), "smart_route.lookup_failed", "group_id", groupID, "error", err)
	reasons["lookup"]++
}

func smartRouteMiss(c *gin.Context, reasons map[string]int) (*service.APIKey, bool) {
	slog.InfoContext(c.Request.Context(), "smart_route.no_match", "endpoint", c.FullPath(), "skipped", reasons)
	switch {
	case reasons["lookup"] > 0:
		abortSmartRoutingError(c, 503, "SMART_ROUTING_UNAVAILABLE", "Unable to load routing accounts. Please retry later.")
	case len(reasons) == 0:
		abortSmartRoutingError(c, 503, "SMART_ROUTING_NO_AVAILABLE_GROUP", "Routing groups are recovering. Please retry later.")
	case reasons["capacity"] > 0 || reasons["owner"] > 0:
		abortSmartRoutingError(c, 503, "SMART_ROUTING_NO_AVAILABLE_GROUP", "No available account for this model or conversation. Check the model list or retry later.")
	case reasons["mapping"] > 0:
		abortSmartRoutingError(c, 400, "SMART_ROUTING_MAPPING_RESTRICTED", "Channel mapping unavailable. Choose a model offered by the selected groups.")
	case reasons["model"] > 0:
		abortSmartRoutingError(c, 403, "SMART_ROUTING_MODEL_NOT_ALLOWED", "Choose a group that allows this model and operation.")
	default:
		abortSmartRoutingError(c, 400, "SMART_ROUTING_PROTOCOL_MISMATCH", "Add a group compatible with the requested API protocol.")
	}
	return nil, false
}

func smartEndpoint(path string) bool {
	switch path {
	case "/images/generations", "/images/edits", "/images/generations/async", "/images/edits/async",
		"/embeddings", "/alpha/search", "/web_search",
		"/tools/search", "/tools/fetch", "/tools/ocr", "/tools/asr", "/tools/tts":
		return true
	}
	return false
}

func resolveSmartEndpoint(c *gin.Context, keys *service.APIKeyService, gateways smartRoutingGateways, key *service.APIKey, path, model string) (*service.APIKey, bool) {
	ctx := service.EnsureRequestUpstreamFailureTracker(c.Request.Context())
	c.Request = c.Request.WithContext(ctx)
	gateway := gateways.openai
	if gateway == nil {
		abortSmartRoutingError(c, 503, "SMART_ROUTING_UNAVAILABLE", "Endpoint scheduler is temporarily unavailable")
		return nil, false
	}
	candidates, err := keys.SmartRoutingKeys(ctx, key)
	if err != nil {
		abortSmartRoutingError(c, 503, "SMART_ROUTING_UNAVAILABLE", "Unable to load routing groups")
		return nil, false
	}
	if len(candidates) == 0 {
		abortSmartRoutingError(c, 403, "SMART_ROUTING_NO_ACCESS", "No accessible routing groups")
		return nil, false
	}
	images := strings.HasPrefix(path, "/images/")
	tool := ""
	endpoint := service.CompositeRouteEndpointResponses
	var capability service.OpenAIEndpointCapability
	switch {
	case images:
		endpoint = service.CompositeRouteEndpointImages
		if model == "" {
			model = "gpt-image-2"
		}
	case path == "/embeddings":
		endpoint = service.CompositeRouteEndpointEmbeddings
		capability = service.OpenAIEndpointCapabilityEmbeddings
	case path == "/alpha/search":
		capability = service.OpenAIEndpointCapabilityAlphaSearch
	case path == "/web_search":
		model = xai.ResolveDefaultTextModel(xai.RuntimeModelMappingOptions().DefaultText)
	default:
		tool = strings.TrimPrefix(path, "/tools/")
		model = "deepseek-" + tool
	}
	if model == "" {
		abortSmartRoutingError(c, 400, "INVALID_REQUEST", "A non-empty model is required")
		return nil, false
	}
	candidates, remember := gateway.PlanSmartRoutingCandidates(ctx, key, candidates, model, "")
	defer remember(0)
	// Search and Fetch are authorized by account/group scope, even when the
	// group exposes only chat models in its model allowlist.
	webTool := service.DeepSeekToolKind(tool).Endpoint() != ""
	reasons := make(map[string]int)
	for _, candidate := range candidates {
		group := candidate.Group
		if group.ClaudeCodeOnly {
			reasons["protocol"]++
			continue
		}
		if (!webTool && !group.ModelAllowlist.Allows(model)) || (images && !service.GroupAllowsImageGeneration(group)) {
			reasons["model"]++
			continue
		}
		platform, target := group.Platform, model
		routeCtx := ctx
		if platform == service.PlatformComposite && tool == "" && path != "/web_search" && gateways.anthropic != nil {
			decision, err := gateways.anthropic.ResolveSmartComposite(ctx, group.ID, model, endpoint)
			if err != nil {
				recordSmartEndpointMiss(c, reasons, group.ID, err)
				continue
			}
			if !decision.Matched || decision.OAuthAmbiguous() {
				reasons["mapping"]++
				continue
			}
			platform, target = decision.TargetPlatform, decision.UpstreamModel
			routeCtx = service.WithCompositeRouteDecision(ctx, decision)
		}
		var image service.OpenAIImagesCapability
		required := capability
		switch {
		case images && platform == service.PlatformGrok && strings.HasPrefix(strings.ToLower(target), "grok-imagine"):
			required = service.OpenAIEndpointCapabilityGrokMediaGeneration
		case images && platform == service.PlatformOpenAI:
			image = service.OpenAIImagesCapabilityBasic
		case path == "/web_search" && platform == service.PlatformGrok:
		case tool != "" && (platform == service.PlatformDeepseek || platform == service.PlatformOpenAI):
			target = ""
		case capability != "" && platform == service.PlatformOpenAI:
		default:
			reasons["protocol"]++
			continue
		}
		if target != "" {
			mapping, restricted := gateway.SmartRouteMapping(routeCtx, candidate.GroupID, target)
			if restricted {
				reasons["mapping"]++
				continue
			}
			if mapping.Mapped {
				target = mapping.MappedModel
			}
		}
		available, err := gateway.SmartEndpointAvailable(routeCtx, candidate, platform, target, tool, required, image)
		if err != nil || !available {
			recordSmartEndpointMiss(c, reasons, group.ID, err)
			continue
		}
		c.Request = c.Request.WithContext(routeCtx)
		remember(group.ID)
		return candidate, true
	}
	return smartRouteMiss(c, reasons)
}

// Messages clients expect Anthropic errors even when routing fails before a handler.
func abortSmartRoutingError(c *gin.Context, status int, code, message string) {
	service.SetOpsLocalErrorType(c, "smart_routing_error", code)
	if strings.HasSuffix(c.Request.URL.Path, "/messages") || strings.HasSuffix(c.Request.URL.Path, "/messages/count_tokens") {
		errorType := "api_error"
		switch status {
		case http.StatusBadRequest, http.StatusRequestEntityTooLarge:
			errorType = "invalid_request_error"
		case http.StatusForbidden:
			errorType = "permission_error"
		case http.StatusTooManyRequests:
			errorType = "rate_limit_error"
		case http.StatusServiceUnavailable:
			errorType = "overloaded_error"
		}
		c.AbortWithStatusJSON(status, gin.H{"type": "error", "error": gin.H{"type": errorType, "message": message, "code": code}})
		return
	}
	AbortWithError(c, status, code, message)
}

// File staging has no model or charge. Re-check group and account capabilities on inference.
func smartVideoFileGroup(keys []*service.APIKey, cleanup bool, enabled func(*service.APIKey) bool) *service.APIKey {
	for _, key := range keys {
		if key == nil || key.Group == nil || key.GroupID == nil {
			continue
		}
		if key.Group.Platform != service.PlatformOpenAI && key.Group.Platform != service.PlatformComposite {
			continue
		}
		// A caller may remove their own upload even if video was disabled since upload.
		if cleanup || (!key.Group.ClaudeCodeOnly && enabled(key)) {
			return key
		}
	}
	return nil
}
