package service

import (
	"context"
	"errors"
	"time"
)

// ErrRefreshTokenNotFound is returned when a refresh token is not found in cache.
// This is used to abstract away the underlying cache implementation (e.g., redis.Nil).
var ErrRefreshTokenNotFound = errors.New("refresh token not found")

// RefreshTokenData 存储在Redis中的Refresh Token数据
type RefreshTokenData struct {
	UserID            int64     `json:"user_id"`
	TokenVersion      int64     `json:"token_version"`                // 用于检测密码更改后的Token失效
	FamilyID          string    `json:"family_id"`                    // Token家族ID，用于防重放攻击
	BindingHash       string    `json:"binding_hash,omitempty"`       // 会话精确指纹哈希（IP+UA）
	CoarseFingerprint string    `json:"coarse_fingerprint,omitempty"` // 粗粒度指纹（浏览器家族|OS家族|IP家族|网段哈希）
	SessionStartedAt  time.Time `json:"session_started_at,omitempty"` // 会话首次签发时间（计算绝对寿命上限）
	CreatedAt         time.Time `json:"created_at"`
	ExpiresAt         time.Time `json:"expires_at"`

	// 轮换墓碑字段（用于短宽限窗内的弱网/并发重试容错）
	Consumed          bool      `json:"consumed,omitempty"`
	ConsumedAt        time.Time `json:"consumed_at,omitempty"`
	ConsumedByBinding string    `json:"consumed_by_binding,omitempty"`
	ConsumedByCoarse  string    `json:"consumed_by_coarse,omitempty"`
	LeewayReissues    int       `json:"leeway_reissues,omitempty"`
}

// SessionStart 返回会话首次签发时间；兼容升级前未写 SessionStartedAt 的旧记录。
func (d *RefreshTokenData) SessionStart() time.Time {
	if d == nil {
		return time.Time{}
	}
	if !d.SessionStartedAt.IsZero() {
		return d.SessionStartedAt
	}
	return d.CreatedAt
}

// RefreshConsumeOutcome 表示原子将活跃 Refresh Token 转为墓碑的结果。
type RefreshConsumeOutcome uint8

const (
	RefreshConsumeMissing RefreshConsumeOutcome = iota
	RefreshConsumeWon
	RefreshConsumeAlready
)

// RefreshLeewayOutcome 表示宽限窗内尝试占用重发名额的结果。
type RefreshLeewayOutcome uint8

const (
	RefreshLeewayMissing RefreshLeewayOutcome = iota
	RefreshLeewayReserved
	RefreshLeewayCapped
	RefreshLeewayNotConsumed
)

// RefreshTokenAtomicStore 是可选扩展接口：支持原子将 Refresh Token 转为短宽限期墓碑
// 并在宽限窗内原子限制重发次数，避免弱网响应丢失导致用户掉登录。
type RefreshTokenAtomicStore interface {
	ConsumeRefreshTokenToTombstone(ctx context.Context, tokenHash string, tombstone *RefreshTokenData, ttl time.Duration) (RefreshConsumeOutcome, error)
	ReserveLeewayReissue(ctx context.Context, tokenHash string, maxReissues int) (RefreshLeewayOutcome, int, error)
}

// RefreshTokenCache 管理Refresh Token的Redis缓存
// 用于JWT Token刷新机制，支持Token轮转和防重放攻击
//
// Key 格式:
//   - refresh_token:{token_hash}     -> RefreshTokenData (JSON)
//   - user_refresh_tokens:{user_id}  -> Set<token_hash>
//   - token_family:{family_id}       -> Set<token_hash>
type RefreshTokenCache interface {
	// StoreRefreshToken 存储Refresh Token
	// tokenHash: Token的SHA256哈希值（不存储原始Token）
	// data: Token关联的数据
	// ttl: Token过期时间
	StoreRefreshToken(ctx context.Context, tokenHash string, data *RefreshTokenData, ttl time.Duration) error

	// GetRefreshToken 获取Refresh Token数据
	// 返回 (data, nil) 如果Token存在
	// 返回 (nil, ErrRefreshTokenNotFound) 如果Token不存在
	// 返回 (nil, err) 如果发生其他错误
	GetRefreshToken(ctx context.Context, tokenHash string) (*RefreshTokenData, error)

	// DeleteRefreshToken 删除单个Refresh Token
	// 用于Token轮转时使旧Token失效
	DeleteRefreshToken(ctx context.Context, tokenHash string) error

	// ConsumeRefreshToken 原子地读取并删除 Refresh Token。
	// 并发轮转时只有一个调用能成功，其余返回 ErrRefreshTokenNotFound，
	// 用于避免同一个 Refresh Token 被重复兑换（double-spend）。
	ConsumeRefreshToken(ctx context.Context, tokenHash string) (*RefreshTokenData, error)

	// DeleteUserRefreshTokens 删除用户的所有Refresh Token
	// 用于密码更改或用户主动登出所有设备
	DeleteUserRefreshTokens(ctx context.Context, userID int64) error

	// DeleteTokenFamily 删除整个Token家族
	// 用于检测到Token重放攻击时，撤销整个会话链
	DeleteTokenFamily(ctx context.Context, familyID string) error

	// AddToUserTokenSet 将Token添加到用户的Token集合
	// 用于跟踪用户的所有活跃Refresh Token
	AddToUserTokenSet(ctx context.Context, userID int64, tokenHash string, ttl time.Duration) error

	// AddToFamilyTokenSet 将Token添加到家族Token集合
	// 用于跟踪同一登录会话的所有Token
	AddToFamilyTokenSet(ctx context.Context, familyID string, tokenHash string, ttl time.Duration) error

	// GetUserTokenHashes 获取用户的所有Token哈希
	// 用于批量删除用户Token
	GetUserTokenHashes(ctx context.Context, userID int64) ([]string, error)

	// GetFamilyTokenHashes 获取家族的所有Token哈希
	// 用于批量删除家族Token
	GetFamilyTokenHashes(ctx context.Context, familyID string) ([]string, error)

	// IsTokenInFamily 检查Token是否属于指定家族
	// 用于验证Token家族关系
	IsTokenInFamily(ctx context.Context, familyID string, tokenHash string) (bool, error)
}
