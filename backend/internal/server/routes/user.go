package routes

import (
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
)

// RegisterUserRoutes 注册用户相关路由（需要认证）
func RegisterUserRoutes(
	v1 *gin.RouterGroup,
	h *handler.Handlers,
	jwtAuth middleware.JWTAuthMiddleware,
	auditLog middleware.AuditLogMiddleware,
	settingService *service.SettingService,
	panelRateLimiter *middleware.PanelRateLimiter,
) {
	authenticated := v1.Group("")
	authenticated.Use(gin.HandlerFunc(jwtAuth))
	authenticated.Use(middleware.BackendModeUserGuard(settingService))
	// 面板全局按用户限流：防止单个账号高频刷接口打爆数据库
	authenticated.Use(panelRateLimiter.Global())
	// 用户管理面变更类操作入审计（含 TOTP 启用/禁用、step-up 验证、密码修改等安全事件）
	authenticated.Use(gin.HandlerFunc(auditLog))
	{
		registerTicketRoutes(authenticated, h.Ticket, false, panelRateLimiter)

		// 用户接口
		user := authenticated.Group("/user")
		{
			user.GET("/profile", h.User.GetProfile)
			if h.Admin != nil && h.Admin.PromptAudit != nil {
				user.GET("/security/summary", h.Admin.PromptAudit.MyPenaltySummary)
				user.GET("/security/events", h.Admin.PromptAudit.MyPenaltyEvents)
			}
			if h.MCPOAuth != nil {
				user.GET("/mcp/config", h.MCPOAuth.ConnectionConfig)
				user.GET("/mcp/grants", h.MCPOAuth.ListGrants)
				user.DELETE("/mcp/grants/:id", h.MCPOAuth.RevokeGrant)
				user.GET("/mcp/authorize", h.MCPOAuth.Preview)
				user.POST("/mcp/authorize", h.MCPOAuth.Decide)
			}
			if h.IPWhitelistAssist != nil {
				user.GET("/ip-whitelist-assist", h.IPWhitelistAssist.Get)
			}
			user.PUT("/password", h.User.ChangePassword)
			user.POST("/password/email-code", panelRateLimiter.PasswordRecovery(), h.Auth.SendPasswordEmailCode)
			user.PUT("/password/email", panelRateLimiter.PasswordRecovery(), h.SetPasswordByEmail)
			user.PUT("", h.User.UpdateProfile)
			user.GET("/aff", h.User.GetAffiliate)
			user.POST("/aff/transfer", h.User.TransferAffiliateQuota)
			user.POST("/account-bindings/email/send-code", h.User.SendEmailBindingCode)
			user.POST("/account-bindings/email", h.User.BindEmailIdentity)
			user.DELETE("/account-bindings/:provider", h.User.UnbindIdentity)
			user.POST("/auth-identities/bind/start", h.User.StartIdentityBinding)
			user.GET("/api-keys/:id/usage", panelRateLimiter.Heavy(), h.Usage.GetMyAPIKeyUsage)
			user.GET("/api-keys/:id/usage/daily", panelRateLimiter.Heavy(), h.Usage.GetMyAPIKeyDailyUsage)
			user.GET("/platform-quotas", h.User.GetMyPlatformQuotas)

			// API Key 三选一身份校验（密码 / TOTP / Passkey）与浏览器端封存密文
			user.GET("/security/verification-factors", h.APIKey.GetVerificationFactors)
			user.PUT("/security/api-key-create-verification", panelRateLimiter.KeyVerification(), h.APIKey.SetAPIKeyCreateVerification)
			user.POST("/security/passkey/verify/begin", panelRateLimiter.KeyVerification(), h.APIKey.BeginKeyPasskeyVerification)
			user.POST("/security/passkey/verify/finish", panelRateLimiter.KeyVerification(), h.APIKey.FinishKeyPasskeyVerification)
			user.POST("/api-keys/:id/reveal-authorize", panelRateLimiter.KeyVerification(), h.APIKey.AuthorizeReveal)
			user.PUT("/api-keys/:id/secret-seal", panelRateLimiter.SecretSealWrite(), middleware.RequestBodyLimit(service.APIKeySecretMaxBodyBytes), h.APIKey.PutSecretSeal)
			user.GET("/api-keys/:id/secret-seal", panelRateLimiter.SecretSealRead(), h.APIKey.GetSecretSeal)
			user.DELETE("/api-keys/:id/secret-seal", h.APIKey.DeleteSecretSeal)

			// 个人管理 API Key（uak_，默认只读）
			user.GET("/personal-api-key", h.APIKey.GetPersonalAPIKey)
			user.POST("/personal-api-key", panelRateLimiter.Heavy(), h.APIKey.CreateOrRegeneratePersonalAPIKey)
			user.PUT("/personal-api-key", panelRateLimiter.Heavy(), h.APIKey.UpdatePersonalAPIKeyPermissions)
			user.DELETE("/personal-api-key", h.APIKey.DeletePersonalAPIKey)

			// 通知邮箱管理
			notifyEmail := user.Group("/notify-email")
			{
				notifyEmail.POST("/send-code", h.User.SendNotifyEmailCode)
				notifyEmail.POST("/verify", h.User.VerifyNotifyEmail)
				notifyEmail.PUT("/toggle", h.User.ToggleNotifyEmail)
				notifyEmail.DELETE("", h.User.RemoveNotifyEmail)
			}

			// Bark 手机推送配置
			if h.Bark != nil {
				bark := user.Group("/bark")
				{
					bark.GET("", h.Bark.GetBarkSettings)
					bark.PUT("", h.Bark.UpdateBarkSettings)
					bark.POST("/test", panelRateLimiter.Heavy(), h.Bark.TestBarkPush)
				}
			}

			// TOTP 双因素认证
			totp := user.Group("/totp")
			{
				totp.GET("/status", h.Totp.GetStatus)
				totp.GET("/verification-method", h.Totp.GetVerificationMethod)
				totp.POST("/send-code", h.Totp.SendVerifyCode)
				totp.POST("/setup", h.Totp.InitiateSetup)
				totp.POST("/enable", h.Totp.Enable)
				totp.POST("/disable", h.Totp.Disable)
				// 敏感操作二次验证：授予当前会话一段时间的 step-up 权限
				totp.POST("/step-up", h.Totp.StepUp)
			}

			passkeys := user.Group("/passkeys")
			{
				passkeys.GET("", h.Passkey.List)
				passkeys.POST("/register/begin", h.Passkey.BeginRegistration)
				passkeys.POST("/register/finish", h.Passkey.FinishRegistration)
				passkeys.PATCH("/:id", h.Passkey.Rename)
				passkeys.DELETE("/:id", h.Passkey.Delete)
			}

			stepUp := user.Group("/step-up")
			{
				stepUp.GET("/methods", h.Passkey.StepUpMethods)
				stepUp.POST("/passkey/begin", h.Passkey.StepUpBegin)
				stepUp.POST("/passkey/finish", h.Passkey.StepUpFinish)
			}
		}

		// API Key管理
		keys := authenticated.Group("/keys")
		{
			keys.GET("", h.APIKey.List)
			keys.GET("/concurrency", h.APIKey.GetConcurrencyQueue)
			keys.GET("/:id", h.APIKey.GetByID)
			keys.POST("", h.APIKey.Create)
			keys.PUT("/:id", h.APIKey.Update)
			keys.PUT("/:id/downstream", h.APIKey.UpdateDownstream)
			keys.DELETE("/:id", h.APIKey.Delete)
		}

		// 用户可用分组（非管理员接口）
		groups := authenticated.Group("/groups")
		{
			groups.GET("/available", h.APIKey.GetAvailableGroups)
			groups.GET("/rates", h.APIKey.GetUserGroupRates)
		}

		// 用户可用渠道（非管理员接口）
		channels := authenticated.Group("/channels")
		{
			channels.GET("/available", h.AvailableChannel.List)
		}

		if config.BranchSiteEnabled() {
			authenticated.GET("/branch-history", panelRateLimiter.Heavy(), h.User.ListBranchHistory)
		}

		// 使用记录（聚合统计属重查询，叠加更严格的按用户限流）
		usage := authenticated.Group("/usage")
		usage.Use(panelRateLimiter.Heavy())
		{
			usage.GET("", h.Usage.List)
			usage.GET("/inflight", h.Usage.Inflight)
			usage.GET("/traffic", h.Usage.Traffic)
			usage.GET("/traffic/keys", h.Usage.TrafficKeys)
			usage.GET("/errors", h.Usage.ListErrors)
			usage.GET("/errors/:id", h.Usage.GetErrorDetail)
			usage.GET("/:id", h.Usage.GetByID)
			usage.GET("/stats", h.Usage.Stats)
			// User dashboard endpoints
			usage.GET("/dashboard/stats", h.Usage.DashboardStats)
			usage.GET("/dashboard/trend", h.Usage.DashboardTrend)
			usage.GET("/dashboard/models", h.Usage.DashboardModels)
			usage.GET("/dashboard/snapshot-v2", h.Usage.DashboardSnapshotV2)
			usage.POST("/dashboard/api-keys-usage", h.Usage.DashboardAPIKeysUsage)
		}

		// 公告（用户可见）
		announcements := authenticated.Group("/announcements")
		{
			announcements.GET("", h.Announcement.List)
			announcements.POST("/:id/read", h.Announcement.MarkRead)
		}

		// 分组订阅与变更通知（改价 / 变黑不可用 / 恢复绿色）
		if h.GroupWatch != nil {
			groupWatch := authenticated.Group("/group-watch")
			{
				groupWatch.GET("/subscriptions", h.GroupWatch.ListSubscriptions)
				groupWatch.PUT("/subscriptions/:group_id", h.GroupWatch.Subscribe)
				groupWatch.DELETE("/subscriptions/:group_id", h.GroupWatch.Unsubscribe)
				groupWatch.GET("/notifications/summary", h.GroupWatch.NotificationSummary)
				groupWatch.GET("/notifications", h.GroupWatch.ListNotifications)
				groupWatch.POST("/notifications/:id/read", h.GroupWatch.MarkNotificationRead)
				groupWatch.POST("/notifications/read-all", h.GroupWatch.MarkAllNotificationsRead)
			}
		}

		// 卡密兑换
		redeem := authenticated.Group("/redeem")
		{
			redeem.POST("", h.Redeem.Redeem)
			redeem.GET("/history", h.Redeem.GetHistory)
		}

		// 用户订阅
		subscriptions := authenticated.Group("/subscriptions")
		{
			subscriptions.GET("", h.Subscription.List)
			subscriptions.GET("/availability", h.Subscription.Availability)
			subscriptions.GET("/active", h.Subscription.GetActive)
			subscriptions.GET("/progress", h.Subscription.GetProgress)
			subscriptions.GET("/summary", h.Subscription.GetSummary)
		}

		// 渠道监控（用户只读）
		monitors := authenticated.Group("/channel-monitors")
		{
			monitors.GET("", h.ChannelMonitor.List)
			monitors.GET("/:id/status", h.ChannelMonitor.GetStatus)
		}

		// 模型厂商官方状态聚合（用户只读，含受限流保护的 ?refresh=1 强制刷新）
		if !config.BranchSiteEnabled() && h.VendorStatus != nil {
			authenticated.GET("/vendor-status", h.VendorStatus.Get)
		}

		// V2 passive views require feature on + mode=v2.
		monitorV2 := authenticated.Group("/channel-monitor-v2")
		monitorV2.Use(panelRateLimiter.Heavy())
		monitorV2.Use(channelMonitorModeV2Guard(settingService))
		{
			monitorV2.GET("/dimensions", h.ChannelMonitorV2.Dimensions)
			monitorV2.GET("/snapshot", h.ChannelMonitorV2.Snapshot)
			monitorV2.GET("/models", h.ChannelMonitorV2.Models)
			monitorV2.GET("/matrix", h.ChannelMonitorV2.Matrix)
			monitorV2.GET("/errors", h.ChannelMonitorV2.Errors)
			monitorV2.GET("/users", h.ChannelMonitorV2.Users)
		}
		// Imported artifacts are available with either monitor mode.
		if !config.BranchSiteEnabled() {
			quality := authenticated.Group("/channel-monitor-v2/external-quality")
			quality.Use(panelRateLimiter.Heavy(), channelMonitorAdminFeatureGuard(settingService))
			quality.GET("", h.ChannelMonitorV2.ExternalQuality)
			quality.GET("/:id/artwork", h.ChannelMonitorV2.ExternalQualityArtwork)
		}
	}
}
