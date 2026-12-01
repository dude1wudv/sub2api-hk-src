package service

import (
	"context"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const CharityAccountBanned = "banned"

var (
	ErrCharityKeyRevoked = infraerrors.Unauthorized("CHARITY_KEY_REVOKED",
		"该公益 Key 已失效，请访问 https://free.xjtu.shop 使用 GitHub 登录并领取专属 Key。")
	ErrCharityAccountBanned       = infraerrors.Forbidden("CHARITY_ACCOUNT_BANNED", "该公益账户已被封禁")
	ErrCharityAccountTooNew       = infraerrors.Forbidden("CHARITY_ACCOUNT_TOO_NEW", "GitHub 账号尚未达到公益服务的最低注册天数")
	ErrCharityAuthRequired        = infraerrors.Unauthorized("CHARITY_AUTH_REQUIRED", "请使用 GitHub 登录公益站后继续")
	ErrCharityAccountNotFound     = infraerrors.NotFound("CHARITY_ACCOUNT_NOT_FOUND", "公益账户不存在")
	ErrCharityGitHubOAuthNotReady = infraerrors.ServiceUnavailable("CHARITY_GITHUB_OAUTH_NOT_READY",
		"公益站暂未开放 GitHub 登录")
	ErrCharityAccountDailyLimitExhausted = infraerrors.TooManyRequests("CHARITY_ACCOUNT_DAILY_LIMIT_EXHAUSTED", "账号今日公益额度已达上限，所有分组共用此额度")
	ErrCharityAccountRPMExceeded         = infraerrors.TooManyRequests("CHARITY_ACCOUNT_RPM_EXCEEDED", "该账号请求过于频繁，请稍后再试")
	ErrCharityAccountConcurrencyExceeded = infraerrors.TooManyRequests("CHARITY_ACCOUNT_CONCURRENCY_EXCEEDED",
		"该账号的公益请求并发已满，请等当前请求结束")
)

type CharityGitHubProfile struct {
	UserID    int64
	Login     string
	Name      string
	AvatarURL string
	Email     string
	CreatedAt time.Time
}

type CharityAccount struct {
	ID                     int64     `json:"id"`
	GitHubUserID           int64     `json:"github_user_id"`
	GitHubLogin            string    `json:"github_login"`
	GitHubName             string    `json:"github_name"`
	GitHubAvatarURL        string    `json:"github_avatar_url"`
	GitHubEmail            string    `json:"github_email"`
	GitHubCreatedAt        time.Time `json:"github_created_at"`
	Status                 string    `json:"status"`
	BanReason              string    `json:"ban_reason"`
	Notes                  string    `json:"notes"`
	LastLoginAt            time.Time `json:"last_login_at"`
	LastLoginIP            string    `json:"-"`
	CreatedAt              time.Time `json:"created_at"`
	UpdatedAt              time.Time `json:"updated_at"`
	DailyLimitUSDOverride  *float64  `json:"daily_limit_usd_override"`
	MaxConcurrencyOverride *int      `json:"max_concurrency_override"`
	RPMLimitOverride       *int      `json:"rpm_limit_override"`
	BypassAgeCheck         bool      `json:"bypass_age_check"`
}

type CharityAccountKey struct {
	ID               int64     `json:"-"`
	CharityAccountID int64     `json:"-"`
	GroupID          int64     `json:"group_id"`
	APIKeyID         int64     `json:"-"`
	APIKey           string    `json:"api_key"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"-"`
}

type CharityAccountKeyBinding struct {
	CharityAccountKey
	Account CharityAccount
}

type CharityAccountDailyUsage struct {
	UsageDate        string
	CharityAccountID int64
	TotalCostUSD     float64
	RequestCount     int64
	TotalTokens      int64
}

type CharityAccountLimits struct {
	DailyLimitUSD  float64 `json:"daily_limit_usd"`
	MaxConcurrency int     `json:"max_concurrency"`
	RPMLimit       int     `json:"rpm_limit"`
}

type CharityCurrentAccountView struct {
	GitHubLogin        string    `json:"github_login"`
	GitHubAvatarURL    string    `json:"github_avatar_url"`
	GitHubCreatedAt    time.Time `json:"github_created_at"`
	Status             string    `json:"status"`
	Eligible           bool      `json:"eligible"`
	BanReason          string    `json:"ban_reason,omitempty"`
	UsedTodayUSD       float64   `json:"used_today_usd"`
	RequestCountToday  int64     `json:"request_count_today"`
	CurrentConcurrency int       `json:"current_concurrency"`
	CharityAccountLimits
}

type CharityAdminAccountItem struct {
	CharityAccount
	CharityAccountLimits
	UsedTodayUSD       float64 `json:"used_today_usd"`
	RequestCountToday  int64   `json:"request_count_today"`
	IssuedKeyCount     int64   `json:"issued_key_count"`
	CurrentConcurrency int     `json:"current_concurrency"`
}

type CharityAccountStats struct {
	TotalAccounts       int64 `json:"total_accounts"`
	ActiveAccountsToday int64 `json:"active_accounts_today"`
	BannedAccounts      int64 `json:"banned_accounts"`
}

type CharityAccountFilter struct {
	Search   string
	Status   string
	Page     int
	PageSize int
}

type CharityAdminAccountListResult struct {
	Items    []CharityAdminAccountItem `json:"items"`
	Total    int64                     `json:"total"`
	Page     int                       `json:"page"`
	PageSize int                       `json:"page_size"`
}

type UpdateCharityAccountInput struct {
	Status                 string   `json:"status"`
	BanReason              string   `json:"ban_reason"`
	Notes                  string   `json:"notes"`
	DailyLimitUSDOverride  *float64 `json:"daily_limit_usd_override"`
	MaxConcurrencyOverride *int     `json:"max_concurrency_override"`
	RPMLimitOverride       *int     `json:"rpm_limit_override"`
	BypassAgeCheck         bool     `json:"bypass_age_check"`
}

type CharityOAuthStatePayload struct {
	Origin       string `json:"origin"`
	NonceHash    string `json:"nonce_hash"`
	ClientIP     string `json:"client_ip"`
	CodeVerifier string `json:"code_verifier"`
}

type CharityOAuthTicketPayload struct {
	AccountID int64  `json:"account_id"`
	Origin    string `json:"origin"`
	NonceHash string `json:"nonce_hash"`
}

type CharityAccountRepository interface {
	UpsertAccount(ctx context.Context, profile CharityGitHubProfile, clientIP string) (*CharityAccount, error)
	GetAccountByID(ctx context.Context, id int64) (*CharityAccount, error)
	ListAccounts(ctx context.Context, filter CharityAccountFilter, usageDate string) ([]CharityAdminAccountItem, int64, error)
	GetAccountStats(ctx context.Context, usageDate string) (CharityAccountStats, error)
	UpdateAccount(ctx context.Context, id int64, input *UpdateCharityAccountInput) (*CharityAccount, error)
	ListAccountKeys(ctx context.Context, accountID int64) ([]CharityAccountKey, error)
	GetAccountKeyBindingByAPIKeyID(ctx context.Context, apiKeyID int64) (*CharityAccountKeyBinding, error)
	IssueAccountKey(ctx context.Context, accountID, groupID, userID int64, rawKey string, reset bool) (*CharityAccountKey, string, error)
	RevokeAccountKeys(ctx context.Context, accountID int64) ([]string, error)
	RemoveGroupWithKeys(ctx context.Context, charityGroupID int64) ([]string, error)
	GetDailyAccountUsage(ctx context.Context, usageDate string, accountID int64) (*CharityAccountDailyUsage, error)
}

func (s *CharityPoolSettings) defaultAccountLimits() CharityAccountLimits {
	return CharityAccountLimits{
		DailyLimitUSD:  s.PerAccountDailyLimitUSD,
		MaxConcurrency: s.PerAccountMaxConcurrency,
		RPMLimit:       s.PerAccountRPMLimit,
	}
}

func (a *CharityAccount) limits(settings *CharityPoolSettings) CharityAccountLimits {
	l := settings.defaultAccountLimits()
	if a.DailyLimitUSDOverride != nil {
		l.DailyLimitUSD = *a.DailyLimitUSDOverride
	}
	if a.MaxConcurrencyOverride != nil {
		l.MaxConcurrency = *a.MaxConcurrencyOverride
	}
	if a.RPMLimitOverride != nil {
		l.RPMLimit = *a.RPMLimitOverride
	}
	return l
}

func (a *CharityAccount) eligibilityError(now time.Time, minAgeDays int) error {
	if a.Status == CharityAccountBanned {
		return ErrCharityAccountBanned
	}
	if a.Status != StatusActive {
		return ErrCharityAuthRequired
	}
	if !a.BypassAgeCheck && minAgeDays > 0 &&
		(a.GitHubCreatedAt.IsZero() || a.GitHubCreatedAt.AddDate(0, 0, minAgeDays).After(now)) {
		return ErrCharityAccountTooNew
	}
	return nil
}
