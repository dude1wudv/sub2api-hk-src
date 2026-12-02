package middleware

import (
	"context"
	"errors"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

// NewJWTAuthMiddleware 创建 JWT 认证中间件（保留给现有单测调用）。
func NewJWTAuthMiddleware(
	authService *service.AuthService,
	userService *service.UserService,
	settingService *service.SettingService,
	auditService *service.AuditLogService,
) JWTAuthMiddleware {
	return JWTAuthMiddleware(jwtAuth(authService, userService, userService, settingService, auditService, nil, nil))
}

// NewJWTAuthMiddlewareWithPersonalAPIKey 创建支持 JWT 与用户个人接口密钥（uak_）的认证中间件（供 Wire 装配）。
func NewJWTAuthMiddlewareWithPersonalAPIKey(
	authService *service.AuthService,
	userService *service.UserService,
	settingService *service.SettingService,
	auditService *service.AuditLogService,
	personalKeyService *service.UserPersonalAPIKeyService,
	redisClient *redis.Client,
) JWTAuthMiddleware {
	return JWTAuthMiddleware(jwtAuth(
		authService,
		userService,
		userService,
		settingService,
		auditService,
		personalKeyService,
		newPersonalAPIKeyInvalidGuard(redisClient),
	))
}

type jwtUserReader interface {
	GetByID(ctx context.Context, id int64) (*service.User, error)
}

type userActivityToucher interface {
	TouchLastActiveForUser(ctx context.Context, user *service.User)
}

// jwtAuth JWT / 个人接口密钥（uak_）统一认证中间件实现
func jwtAuth(
	authService *service.AuthService,
	userService jwtUserReader,
	activityToucher userActivityToucher,
	settingService *service.SettingService,
	auditService *service.AuditLogService,
	personalKeyAuth userPersonalAPIKeyAuthenticator,
	invalidGuard personalAPIKeyInvalidAttemptGuard,
) gin.HandlerFunc {
	return func(c *gin.Context) {
		if hasConflictingPersonalAPIKeyHeaders(c) {
			AbortWithError(c, 401, "CONFLICTING_AUTH_HEADERS", "Conflicting Authorization and X-API-Key headers")
			return
		}
		if rawPersonalKey, isPersonalAttempt := extractPersonalAPIKeyFromRequest(c); isPersonalAttempt {
			authenticatePersonalAPIKey(
				c,
				rawPersonalKey,
				personalKeyAuth,
				invalidGuard,
				userService,
				activityToucher,
				auditService,
			)
			return
		}

		// 从Authorization header中提取token
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			AbortWithError(c, 401, "UNAUTHORIZED", "Authorization header is required")
			return
		}

		// 验证Bearer scheme
		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			AbortWithError(c, 401, "INVALID_AUTH_HEADER", "Authorization header format must be 'Bearer {token}'")
			return
		}

		tokenString := strings.TrimSpace(parts[1])
		if tokenString == "" {
			AbortWithError(c, 401, "EMPTY_TOKEN", "Token cannot be empty")
			return
		}

		// 验证token
		claims, err := authService.ValidateToken(tokenString)
		if err != nil {
			if errors.Is(err, service.ErrTokenExpired) {
				AbortWithError(c, 401, "TOKEN_EXPIRED", "Token has expired")
				return
			}
			AbortWithError(c, 401, "INVALID_TOKEN", "Invalid token")
			return
		}

		// 从数据库获取最新的用户信息
		user, err := userService.GetByID(c.Request.Context(), claims.UserID)
		if err != nil {
			if errors.Is(err, service.ErrUserNotFound) {
				AbortWithError(c, 401, "USER_NOT_FOUND", "User not found")
			} else {
				AbortWithError(c, 500, "INTERNAL_ERROR", "Failed to load user")
			}
			return
		}

		// 检查用户状态
		if !user.IsActive() {
			AbortWithError(c, 401, "USER_INACTIVE", "User account is not active")
			return
		}

		if err := authService.CheckAdminLoginEmail(user); err != nil {
			AbortWithError(c, 401, "INVALID_CREDENTIALS", "invalid email or password")
			return
		}

		// Security: Validate TokenVersion to ensure token hasn't been invalidated
		// This check ensures tokens issued before a password change are rejected
		if claims.TokenVersion != user.TokenVersion {
			AbortWithError(c, 401, "TOKEN_REVOKED", "Token has been revoked (password changed)")
			return
		}

		// 会话绑定校验：IP/UA 任一变化即撤销会话（功能可在系统设置中关闭）
		if !enforceSessionBinding(c, authService, settingService, auditService, claims) {
			return
		}

		c.Set(string(ContextKeyUser), AuthSubject{
			UserID:      user.ID,
			Concurrency: user.Concurrency,
		})
		c.Set(string(ContextKeyUserRole), user.Role)
		c.Set(ContextKeyAuthEmail, user.Email)
		c.Set(ContextKeySessionID, claims.SessionID)
		if activityToucher != nil {
			activityToucher.TouchLastActiveForUser(c.Request.Context(), user)
		}

		c.Next()
	}
}

// Deprecated: prefer GetAuthSubjectFromContext in auth_subject.go.
