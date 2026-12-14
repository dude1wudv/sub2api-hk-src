package middleware

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/pkg/googleapi"
	"github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ip"
	"github.com/Wei-Shaw/sub2api/internal/pkg/requestmodel"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
)

// APIKeyAuthGoogle is a Google-style error wrapper for API key auth.
func APIKeyAuthGoogle(apiKeyService *service.APIKeyService, cfg *config.Config, notifiers ...InsufficientBalanceNotifier) gin.HandlerFunc {
	return APIKeyAuthWithSubscriptionGoogle(apiKeyService, nil, cfg, notifiers...)
}

// APIKeyAuthWithSubscriptionGoogle behaves like ApiKeyAuthWithSubscription but returns Google-style errors:
// {"error":{"code":401,"message":"...","status":"UNAUTHENTICATED"}}
//
// It is intended for Gemini native endpoints (/v1beta) to match Gemini SDK expectations.
func APIKeyAuthWithSubscriptionGoogle(apiKeyService *service.APIKeyService, subscriptionService *service.SubscriptionService, cfg *config.Config, notifiers ...InsufficientBalanceNotifier) gin.HandlerFunc {
	return GoogleKeyAuthWithRouting(apiKeyService, subscriptionService, cfg, nil, notifiers...)
}

func GoogleKeyAuthWithRouting(apiKeyService *service.APIKeyService, subscriptionService *service.SubscriptionService, cfg *config.Config, gateway *service.GatewayService, notifiers ...InsufficientBalanceNotifier) gin.HandlerFunc {
	return func(c *gin.Context) {
		if rejectInvalidAuthAbuse(c, apiKeyService) {
			abortWithGoogleError(c, 429, "Too many invalid authentication attempts; retry later")
			return
		}
		if apiKeyHeadersTooLarge(c) {
			recordInvalidAuthFailure(c, apiKeyService)
			MarkIngressRejected(c, IngressRejectInvalidAPIKey)
			abortWithGoogleError(c, 401, "Invalid API key")
			return
		}
		if v := strings.TrimSpace(c.Query("api_key")); v != "" {
			recordInvalidAuthFailure(c, apiKeyService)
			MarkIngressRejected(c, IngressRejectQueryAPIKeyDeprecated)
			abortWithGoogleError(c, 400, "Query parameter api_key is deprecated. Use Authorization header or key instead.")
			return
		}
		apiKeyString := extractAPIKeyForGoogle(c)
		if apiKeyString == "" {
			recordInvalidAuthFailure(c, apiKeyService)
			if hasAPIKeyCredentialInput(c) {
				MarkIngressRejected(c, IngressRejectInvalidAPIKey)
			} else {
				MarkIngressRejected(c, IngressRejectAPIKeyRequired)
			}
			abortWithGoogleError(c, 401, "API key is required")
			return
		}
		if len(apiKeyString) > service.MaxAPIKeyCredentialBytes {
			recordInvalidAuthFailure(c, apiKeyService)
			MarkIngressRejected(c, IngressRejectInvalidAPIKey)
			abortWithGoogleError(c, 401, "Invalid API key")
			return
		}

		apiKey, err := apiKeyService.GetByKey(c.Request.Context(), apiKeyString)
		if err != nil {
			if errors.Is(err, service.ErrAPIKeyNotFound) {
				recordInvalidAuthFailure(c, apiKeyService)
				MarkIngressRejected(c, IngressRejectInvalidAPIKey)
				abortWithGoogleError(c, 401, "Invalid API key")
				return
			}
			if errors.Is(err, service.ErrAPIKeyAuthOverloaded) {
				MarkIngressRejected(c, IngressRejectAPIKeyAuthOverloaded)
				abortWithGoogleError(c, 503, "API key authentication is temporarily unavailable")
				return
			}
			if abortIfAPIKeyLookupClientGone(c, err) {
				return
			}
			abortWithGoogleError(c, 500, "Failed to validate API key")
			return
		}

		// 同 api_key_auth.go：早退中断前也写入 Ops 回退 key，便于错误日志展示
		// user/group/platform。
		SetOpsFallbackAPIKey(c, apiKey)
		if abortIfRevokedCharityKey(c, apiKey, true) {
			return
		}

		// disabled / 未知状态 → 无条件拦截（expired 和 quota_exhausted 留给计费阶段，
		// 与主中间件 api_key_auth.go 保持一致）。
		if !apiKey.IsActive() &&
			apiKey.Status != service.StatusAPIKeyExpired &&
			apiKey.Status != service.StatusAPIKeyQuotaExhausted {
			MarkIngressRejected(c, IngressRejectAPIKeyDisabled)
			abortWithGoogleError(c, 401, "API key is disabled")
			return
		}

		// 检查 IP 限制（白名单/黑名单）。与主中间件保持一致，避免 Gemini 端点绕过 Key 的 IP ACL。
		if len(apiKey.IPWhitelist) > 0 || len(apiKey.IPBlacklist) > 0 {
			clientIP := ip.GetSecurityClientIP(c, cfg.TrustForwardedIPForAPIKeyACL())
			allowed, _ := ip.CheckIPRestrictionWithCompiledRules(clientIP, apiKey.CompiledIPWhitelist, apiKey.CompiledIPBlacklist)
			if !allowed {
				if clientIP == "" {
					clientIP = "unknown"
				}
				service.MarkOpsClientBusinessLimited(c, service.OpsClientBusinessLimitedReasonIPRestriction)
				MarkIngressRejected(c, IngressRejectIPRestricted)
				abortWithGoogleError(c, 403, fmt.Sprintf("Access denied. Your IP is %s", clientIP))
				return
			}
		}

		if apiKey.User == nil {
			abortWithGoogleError(c, 401, "User associated with API key not found")
			return
		}
		if !apiKey.User.IsActive() {
			MarkIngressRejected(c, IngressRejectUserInactive)
			abortWithGoogleError(c, 401, "User account is not active")
			return
		}
		if !authorizeTeamKey(c, apiKeyService, apiKey, cfg, false, true) {
			return
		}
		admissionCleanup := InstallAPIKeyAdmissionOwner(c, apiKeyService, apiKeyString, ip.GetSecurityClientIP(c, cfg.TrustForwardedIPForAPIKeyACL()), apiKey, true)
		defer admissionCleanup()
		if len(apiKey.RoutingGroupIDs) == 1 && apiKey.GroupID != nil && apiKey.RoutingGroupIDs[0] == *apiKey.GroupID {
			fixed := *apiKey
			fixed.RoutingGroupIDs = nil
			apiKey = &fixed
		}
		if len(apiKey.RoutingGroupIDs) > 0 {
			var routed bool
			apiKey, routed = resolveGeminiRoutingKey(c, apiKeyService, gateway, apiKey)
			if !routed {
				return
			}
			defer service.ReleaseRequestRouteProbe(c.Request.Context())
			SetOpsFallbackAPIKey(c, apiKey)
		}
		// 请求头覆写变量（{{user_id}} 等）的取值来源，与 APIKeyAuth 保持一致。
		ctx := context.WithValue(c.Request.Context(), ctxkey.UserID, apiKey.User.ID)
		c.Request = c.Request.WithContext(service.WithHeaderOverrideRequestScope(ctx, apiKey.User.ID, apiKey.ID, apiKey.GroupID))
		if code, message, ok := validateAPIKeyGroupAvailable(apiKey); !ok {
			service.MarkOpsClientBusinessLimited(c, service.OpsClientBusinessLimitedReasonAPIKeyGroupUnavailable)
			if code == "GROUP_DELETED" {
				MarkIngressRejected(c, IngressRejectGroupDeleted)
			} else {
				MarkIngressRejected(c, IngressRejectGroupDisabled)
			}
			abortWithGoogleError(c, 403, message)
			return
		}
		// 专属分组授权校验：用户对该专属分组的授权被撤销后应拒绝（与主中间件一致，防止越权）。
		if !validateAPIKeyGroupAllowed(apiKey) {
			service.MarkOpsClientBusinessLimited(c, service.OpsClientBusinessLimitedReasonAPIKeyGroupUnavailable)
			MarkIngressRejected(c, IngressRejectGroupNotAllowed)
			abortWithGoogleError(c, 403, "API Key 所属专属分组不再允许当前用户使用")
			return
		}

		// 简易模式：跳过余额和订阅检查
		charityRes, charityAborted := checkCharityAPIKeyAdmission(c, apiKey, cfg, false, true)
		if charityAborted {
			return
		}
		if apiKey.TeamID == nil && (cfg.RunMode == config.RunModeSimple || (charityRes != nil && charityRes.IsCharity)) {
			if charityRes != nil && charityRes.Release != nil {
				defer charityRes.Release()
			}
			c.Set(string(ContextKeyAPIKey), apiKey)
			c.Set(string(ContextKeyUser), AuthSubject{
				UserID:      apiKey.User.ID,
				Concurrency: apiKey.User.Concurrency,
			})
			c.Set(string(ContextKeyUserRole), apiKey.User.Role)
			setGroupContext(c, apiKey.Group)
			_ = apiKeyService.TouchLastUsed(c.Request.Context(), apiKey.ID)
			c.Next()
			return
		}

		// Key 状态检查（状态字段可能因后台异步刷新而滞后，故显式拦截）。
		switch apiKey.Status {
		case service.StatusAPIKeyQuotaExhausted:
			abortWithGoogleError(c, 429, "API key 额度已用完")
			return
		case service.StatusAPIKeyExpired:
			abortWithGoogleError(c, 403, "API key 已过期")
			return
		}

		// 运行时过期/配额检查（即使状态是 active，也要检查时间和用量，与主中间件一致）。
		if apiKey.IsExpired() {
			abortWithGoogleError(c, 403, "API key 已过期")
			return
		}
		if apiKey.IsQuotaExhausted() {
			abortWithGoogleError(c, 429, "API key 额度已用完")
			return
		}

		isSubscriptionType := apiKey.Group != nil && apiKey.Group.IsSubscriptionType()
		if isSubscriptionType && subscriptionService != nil {
			subscription, err := subscriptionService.GetActiveSubscription(
				c.Request.Context(),
				apiKey.User.ID,
				apiKey.Group.ID,
			)
			if errors.Is(err, service.ErrSubscriptionNotFound) {
				abortWithGoogleError(c, 403, "No active subscription found for this group")
				return
			}
			if err != nil {
				abortWithGoogleError(c, 503, "Unable to load group subscription")
				return
			}

			needsMaintenance, err := subscriptionService.ValidateAndCheckLimits(subscription, apiKey.Group)
			if needsMaintenance {
				refreshed, maintenanceErr := subscriptionService.EnsureWindowMaintenance(c.Request.Context(), subscription)
				if maintenanceErr != nil {
					abortWithGoogleError(c, 500, "Failed to maintain subscription usage windows")
					return
				}
				subscription = refreshed
				_, err = subscriptionService.ValidateAndCheckLimits(subscription, apiKey.Group)
			}
			if err != nil {
				status := 403
				if errors.Is(err, service.ErrDailyLimitExceeded) ||
					errors.Is(err, service.ErrWeeklyLimitExceeded) ||
					errors.Is(err, service.ErrMonthlyLimitExceeded) {
					status = 429
				}
				abortWithGoogleError(c, status, err.Error())
				return
			}

			c.Set(string(ContextKeySubscription), subscription)
		} else if apiKey.TeamID == nil {
			if apiKeyBalanceBelowAuthThreshold(apiKey.User.Balance, cfg) {
				if len(notifiers) > 0 && notifiers[0] != nil {
					notifiers[0].NotifyInsufficientBalance(apiKey.User)
				}
				abortWithGoogleError(c, 403, "Insufficient account balance")
				return
			}
		}

		c.Set(string(ContextKeyAPIKey), apiKey)
		c.Set(string(ContextKeyUser), AuthSubject{
			UserID:      apiKey.User.ID,
			Concurrency: apiKey.User.Concurrency,
		})
		c.Set(string(ContextKeyUserRole), apiKey.User.Role)
		setGroupContext(c, apiKey.Group)
		_ = apiKeyService.TouchLastUsed(c.Request.Context(), apiKey.ID)
		c.Next()
	}
}

func resolveGeminiRoutingKey(c *gin.Context, keys *service.APIKeyService, gateway *service.GatewayService, key *service.APIKey) (*service.APIKey, bool) {
	const fixedCache = "Explicit context caching requires a fixed Gemini group"
	if strings.HasPrefix(c.Request.URL.Path, "/v1beta/cachedContents") {
		abortWithGoogleError(c, 400, fixedCache)
		return nil, false
	}
	if gateway == nil {
		abortWithGoogleError(c, 503, "Gemini routing is unavailable")
		return nil, false
	}
	model := groupModelAllowlistModelFromParams(c)
	var body []byte
	if c.Request.Method == http.MethodPost {
		var err error
		body, err = httputil.ReadRequestBodyWithPrealloc(c.Request)
		if err != nil {
			status := http.StatusBadRequest
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				status = http.StatusRequestEntityTooLarge
			}
			abortWithGoogleError(c, status, "Unable to read request body")
			return nil, false
		}
		requestmodel.ResetRequestBody(c.Request, body)
		if ref, err := service.FindGeminiCachedContentReference(body); err != nil || ref != nil {
			abortWithGoogleError(c, 400, fixedCache)
			return nil, false
		}
	}
	ctx := c.Request.Context()
	candidates, err := keys.SmartRoutingKeys(ctx, key)
	if errors.Is(err, service.ErrInsufficientPerms) || (err == nil && len(candidates) == 0) {
		abortWithGoogleError(c, 403, "No accessible routing groups")
		return nil, false
	}
	if err != nil {
		abortWithGoogleError(c, 503, "Unable to load routing groups")
		return nil, false
	}
	var remember func(int64)
	if c.Request.Method == http.MethodPost {
		ctx = service.EnsureRequestUpstreamFailureTracker(ctx)
		candidates, remember = gateway.PlanSmartRoutingCandidates(ctx, key, candidates, model, service.GenerateGeminiContentSessionHash(key.ID, model, body))
		defer remember(0)
	}
	forced, _ := GetForcePlatformFromContext(c)
	var selected *service.APIKey
	var models []string
	list := c.Request.Method == http.MethodGet && model == ""
	allowed := false
	for _, candidate := range candidates {
		group := candidate.Group
		if group.Platform != service.PlatformGemini && group.Platform != service.PlatformAntigravity && group.Platform != service.PlatformComposite {
			continue
		}
		if forced != "" && group.Platform != forced && group.Platform != service.PlatformComposite {
			continue
		}
		if !list && !group.ModelAllowlist.Allows(model) {
			continue
		}
		allowed = true
		routeCtx := ctx
		if group.Platform == service.PlatformComposite && !list {
			decision, err := gateway.ResolveSmartComposite(ctx, group.ID, model, service.CompositeRouteEndpointGemini)
			if err != nil {
				abortWithGoogleError(c, 503, "Unable to resolve Gemini route")
				return nil, false
			}
			if !decision.Matched || (forced != "" && forced != decision.TargetPlatform) {
				continue
			}
			routeCtx = service.WithCompositeRouteDecision(ctx, decision)
		}
		if body != nil && !strings.HasSuffix(c.Param("modelAction"), ":countTokens") && service.GeminiImageGenerationDenied(group, body, model) {
			continue
		}
		ids, err := gateway.SmartGeminiModels(routeCtx, candidate, model)
		if err != nil {
			abortWithGoogleError(c, 503, "Unable to load Gemini models")
			return nil, false
		}
		if list {
			models = append(models, ids...)
			if selected == nil || len(models) == len(ids) && len(ids) > 0 {
				selected = candidate
			}
			continue
		}
		if len(ids) > 0 {
			selected, ctx = candidate, routeCtx
			if remember != nil {
				remember(group.ID)
			}
			break
		}
	}
	if selected == nil {
		if !allowed || c.Request.Method == http.MethodGet {
			abortWithGoogleError(c, 404, "Gemini model not found")
			return nil, false
		}
		abortWithGoogleError(c, 503, "No accessible Gemini group serves this model")
		return nil, false
	}
	if selected.Group.Platform == service.PlatformAntigravity {
		ctx = context.WithValue(ctx, ctxkey.ForcePlatform, service.PlatformAntigravity)
		c.Set(string(ContextKeyForcePlatform), service.PlatformAntigravity)
	}
	if list {
		ctx = service.WithSmartRoutingModels(ctx, models)
	}
	c.Request = c.Request.WithContext(ctx)
	return selected, true
}

// Priority: x-goog-api-key > Authorization: Bearer > x-api-key > query key
func extractAPIKeyForGoogle(c *gin.Context) string {
	// 1) preferred: Gemini native header
	if k := strings.TrimSpace(c.GetHeader("x-goog-api-key")); k != "" {
		return k
	}

	// 2) fallback: Authorization: Bearer <key>
	auth := strings.TrimSpace(c.GetHeader("Authorization"))
	if auth != "" {
		parts := strings.SplitN(auth, " ", 2)
		if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
			if k := strings.TrimSpace(parts[1]); k != "" {
				return k
			}
		}
	}

	// 3) x-api-key header (backward compatibility)
	if k := strings.TrimSpace(c.GetHeader("x-api-key")); k != "" {
		return k
	}

	// 4) query parameter key (for specific paths)
	if allowGoogleQueryKey(c.Request.URL.Path) {
		if v := strings.TrimSpace(c.Query("key")); v != "" {
			return v
		}
	}

	return ""
}

func allowGoogleQueryKey(path string) bool {
	return strings.HasPrefix(path, "/v1beta") || strings.HasPrefix(path, "/antigravity/v1beta")
}

func abortWithGoogleError(c *gin.Context, status int, message string) {
	c.JSON(status, gin.H{
		"error": gin.H{
			"code":    status,
			"message": message,
			"status":  googleapi.HTTPStatusToGoogleStatus(status),
		},
	})
	c.Abort()
}
