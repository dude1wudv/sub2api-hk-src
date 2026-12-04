package service

import (
	"crypto/rand"
	"encoding/hex"
	"time"
)

type RedeemCode struct {
	ID int64
	// Code 是明文卡密（仅生成当次在内存中存在，或历史未回填行）。读路径一律走 MaskedCode / DisplayCode。
	Code       string
	CodeHash   string
	CodePrefix string
	Type       string
	Value      float64
	Status     string
	UsedBy     *int64
	UsedAt     *time.Time
	Notes      string
	CreatedAt  time.Time
	ExpiresAt  *time.Time

	GroupID      *int64
	ValidityDays int

	SyntheticCode bool

	User  *User
	Group *Group
}

// EnsureCodeHash 在内存对象只有明文时补齐哈希与展示前缀。
func (r *RedeemCode) EnsureCodeHash() {
	if r == nil || r.Code == "" {
		return
	}
	if r.CodeHash == "" {
		r.CodeHash = HashRedeemCode(r.Code)
	}
	if r.CodePrefix == "" {
		r.CodePrefix = RedeemCodePrefixFromPlaintext(r.Code)
	}
}

// DisplayPrefix 返回可用于展示 / 搜索的前缀（前 8 位）。
func (r *RedeemCode) DisplayPrefix() string {
	if r == nil {
		return ""
	}
	if r.CodePrefix != "" {
		return r.CodePrefix
	}
	return RedeemCodePrefixFromPlaintext(r.Code)
}

// MaskedCode 返回对外展示用的掩码（前 4 位 + ****）。
func (r *RedeemCode) MaskedCode() string {
	if r == nil {
		return ""
	}
	return MaskRedeemCodePrefix(r.DisplayPrefix())
}

// DisplayCode 是 DTO / 导出 / 审计里唯一允许出现的卡密字符串。
func (r *RedeemCode) DisplayCode() string {
	if r == nil {
		return ""
	}
	if r.SyntheticCode {
		return r.Code
	}
	return r.MaskedCode()
}

// MatchesCode 判断给定明文是否匹配该卡密（同时兼容哈希行和历史明文行）。
func (r *RedeemCode) MatchesCode(plain string) bool {
	if r == nil {
		return false
	}
	if r.CodeHash != "" {
		return r.CodeHash == HashRedeemCode(plain)
	}
	return r.Code != "" && r.Code == NormalizeRedeemCode(plain)
}

func (r *RedeemCode) IsUsed() bool {
	return r.Status == StatusUsed
}

func (r *RedeemCode) IsExpired() bool {
	return r.IsExpiredAt(time.Now())
}

func (r *RedeemCode) IsExpiredAt(now time.Time) bool {
	if r == nil {
		return false
	}
	if r.Status == StatusExpired {
		return true
	}
	return r.Status == StatusUnused && r.ExpiresAt != nil && !r.ExpiresAt.After(now)
}

func (r *RedeemCode) CanUse() bool {
	return r.Status == StatusUnused && !r.IsExpired()
}

func GenerateRedeemCode() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
