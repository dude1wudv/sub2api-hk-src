package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"net/url"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/oauth"
)

const (
	charityOAuthStateTTL  = 10 * time.Minute
	charityOAuthTicketTTL = time.Minute
	charitySessionTTL     = 7 * 24 * time.Hour
	charityKeyResetLimit  = 5
	charityKeyResetWindow = time.Hour
)

var errCharityAccountMaintenance = infraerrors.ServiceUnavailable(
	"CHARITY_ACCOUNT_UNAVAILABLE", "公益账号服务暂不可用，请稍后重试")

func (s *CharityService) GitHubOAuthReady(ctx context.Context) bool {
	if s.settings == nil {
		return false
	}
	cfg, err := s.settings.GetEmailOAuthProviderConfig(ctx, "github")
	if err != nil {
		return false
	}
	callback, err := url.Parse(cfg.RedirectURL)
	return err == nil && callback.Scheme == "https" && callback.Hostname() != "" &&
		callback.EscapedPath() == "/api/v1/auth/oauth/github/callback" &&
		callback.User == nil && !callback.ForceQuery && callback.RawQuery == "" &&
		!strings.Contains(cfg.RedirectURL, "#") && !s.IsCharityHost(ctx, callback.Host)
}

func (s *CharityService) UpsertGitHubAccount(ctx context.Context, profile CharityGitHubProfile, clientIP string) (*CharityAccount, error) {
	if profile.UserID <= 0 || strings.TrimSpace(profile.Login) == "" || profile.CreatedAt.IsZero() {
		return nil, ErrCharityAuthRequired
	}
	account, err := s.repo.UpsertAccount(ctx, profile, clientIP)
	if err != nil {
		return nil, err
	}
	if account.Status == CharityAccountBanned {
		return nil, ErrCharityAccountBanned
	}
	return account, nil
}

func (s *CharityService) SaveOAuthState(ctx context.Context, state string, payload CharityOAuthStatePayload) error {
	if s.cache == nil {
		return errCharityAccountMaintenance
	}
	value, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return s.cache.SaveOAuthState(ctx, state, string(value), charityOAuthStateTTL)
}

func (s *CharityService) ConsumeOAuthState(ctx context.Context, state string) (*CharityOAuthStatePayload, error) {
	if s.cache == nil {
		return nil, errCharityAccountMaintenance
	}
	if len(state) != len("charity_")+43 {
		return nil, ErrCharityAuthRequired
	}
	value, err := s.cache.ConsumeOAuthState(ctx, state)
	if err != nil || value == "" {
		return nil, err
	}
	var payload CharityOAuthStatePayload
	if json.Unmarshal([]byte(value), &payload) != nil {
		return nil, ErrCharityAuthRequired
	}
	return &payload, nil
}

func (s *CharityService) IssueOAuthTicket(ctx context.Context, payload CharityOAuthTicketPayload) (string, error) {
	if s.cache == nil {
		return "", errCharityAccountMaintenance
	}
	ticket, err := oauth.GenerateState()
	if err != nil {
		return "", err
	}
	value, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	if err := s.cache.SaveOAuthTicket(ctx, ticket, string(value), charityOAuthTicketTTL); err != nil {
		return "", err
	}
	return ticket, nil
}

func (s *CharityService) ConsumeOAuthTicket(ctx context.Context, ticket string) (*CharityOAuthTicketPayload, error) {
	if s.cache == nil {
		return nil, errCharityAccountMaintenance
	}
	if len(ticket) != 43 {
		return nil, ErrCharityAuthRequired
	}
	value, err := s.cache.ConsumeOAuthTicket(ctx, ticket)
	if err != nil || value == "" {
		return nil, err
	}
	var payload CharityOAuthTicketPayload
	if json.Unmarshal([]byte(value), &payload) != nil {
		return nil, ErrCharityAuthRequired
	}
	return &payload, nil
}

func charitySessionHash(session string) string {
	digest := sha256.Sum256([]byte(session))
	return hex.EncodeToString(digest[:])
}

func (s *CharityService) CreateSession(ctx context.Context, accountID int64) (string, error) {
	if s.cache == nil {
		return "", errCharityAccountMaintenance
	}
	account, err := s.repo.GetAccountByID(ctx, accountID)
	if err != nil {
		return "", err
	}
	if account.Status == CharityAccountBanned {
		return "", ErrCharityAccountBanned
	}
	token, err := oauth.GenerateState()
	if err != nil {
		return "", err
	}
	hash := charitySessionHash(token)
	if err := s.cache.CreateSession(ctx, hash, accountID, charitySessionTTL); err != nil {
		return "", errCharityAccountMaintenance
	}
	account, err = s.repo.GetAccountByID(ctx, accountID)
	if err != nil || account.Status != StatusActive {
		revokeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), charityReleaseTimeout)
		defer cancel()
		if deleteErr := s.cache.DeleteSession(revokeCtx, hash); deleteErr != nil {
			return "", errCharityAccountMaintenance
		}
		if err != nil {
			return "", err
		}
		return "", ErrCharityAccountBanned
	}
	return token, nil
}

func (s *CharityService) ResolveSessionAccount(ctx context.Context, token string) (*CharityAccount, error) {
	if len(token) != 43 {
		return nil, nil
	}
	if s.cache == nil {
		return nil, errCharityAccountMaintenance
	}
	accountID, err := s.cache.GetSession(ctx, charitySessionHash(token))
	if err != nil {
		return nil, errCharityAccountMaintenance
	}
	if accountID <= 0 {
		return nil, nil
	}
	account, err := s.repo.GetAccountByID(ctx, accountID)
	if errors.Is(err, ErrCharityAccountNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if account.Status != StatusActive {
		return nil, nil
	}
	return account, nil
}

func (s *CharityService) LogoutSession(ctx context.Context, token string) error {
	if len(token) != 43 {
		return nil
	}
	if s.cache == nil {
		return errCharityAccountMaintenance
	}
	if err := s.cache.DeleteSession(ctx, charitySessionHash(token)); err != nil {
		return errCharityAccountMaintenance
	}
	return nil
}

func (s *CharityService) ClaimUserGroupKey(ctx context.Context, accountID, groupID int64) (*CharityAccountKey, error) {
	return s.issueUserGroupKey(ctx, accountID, groupID, false)
}

func (s *CharityService) ResetUserGroupKey(ctx context.Context, accountID, groupID int64) (*CharityAccountKey, error) {
	return s.issueUserGroupKey(ctx, accountID, groupID, true)
}

func (s *CharityService) issueUserGroupKey(ctx context.Context, accountID, groupID int64, reset bool) (*CharityAccountKey, error) {
	snap, err := s.getSnapshot(ctx)
	if err != nil {
		return nil, err
	}
	if !snap.settings.Enabled {
		return nil, ErrCharityDisabled
	}
	group := snap.byGroupID[groupID]
	if group == nil || !group.Enabled || group.GroupStatus != StatusActive {
		return nil, ErrCharityGroupDisabled
	}
	account, err := s.repo.GetAccountByID(ctx, accountID)
	if err != nil {
		return nil, err
	}
	if err := account.eligibilityError(s.now(), snap.settings.MinGitHubAccountAgeDays); err != nil {
		return nil, err
	}

	ownerID := snap.settings.SystemUserID
	if ownerID == nil || *ownerID <= 0 {
		return nil, errCharityAccountMaintenance
	}
	if reset {
		if s.cache == nil {
			return nil, errCharityAccountMaintenance
		}
		allowed, err := s.cache.CheckAndIncrKeyResetRateLimit(ctx, accountID, charityKeyResetLimit, charityKeyResetWindow)
		if err != nil {
			return nil, errCharityAccountMaintenance
		}
		if !allowed {
			return nil, infraerrors.TooManyRequests("CHARITY_KEY_RESET_RATE_LIMIT", "每小时最多重置公益 Key 5 次，请稍后再试")
		}
	}
	rawKey, err := generateCharityAPIKey()
	if err != nil {
		return nil, err
	}
	key, revoked, err := s.repo.IssueAccountKey(ctx, account.ID, groupID, *ownerID, rawKey, reset)
	if err != nil {
		return nil, err
	}
	s.invalidateAccountKeyCache(ctx, revoked)
	return key, nil
}

func (s *CharityService) invalidateAccountKeyCache(ctx context.Context, keys ...string) {
	if s.apiKeyService == nil || len(keys) == 0 {
		return
	}
	cacheCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), charityReleaseTimeout)
	defer cancel()
	for _, key := range keys {
		s.apiKeyService.InvalidateAuthCacheByKey(cacheCtx, key)
	}
}

func (s *CharityService) currentAccountView(
	ctx context.Context, account *CharityAccount, settings *CharityPoolSettings, date string, now time.Time,
) (*CharityCurrentAccountView, error) {
	usage, err := s.repo.GetDailyAccountUsage(ctx, date, account.ID)
	if err != nil {
		return nil, err
	}
	var concurrency int
	if s.cache != nil {
		concurrency, _ = s.cache.GetLiveAccountConcurrency(ctx, account.ID)
	}
	return &CharityCurrentAccountView{
		GitHubLogin:          account.GitHubLogin,
		GitHubAvatarURL:      account.GitHubAvatarURL,
		GitHubCreatedAt:      account.GitHubCreatedAt,
		Status:               account.Status,
		Eligible:             account.eligibilityError(now, settings.MinGitHubAccountAgeDays) == nil,
		BanReason:            account.BanReason,
		UsedTodayUSD:         roundUSD(usage.TotalCostUSD),
		RequestCountToday:    usage.RequestCount,
		CurrentConcurrency:   concurrency,
		CharityAccountLimits: account.limits(settings),
	}, nil
}

func (s *CharityService) ListAdminAccounts(ctx context.Context, filter CharityAccountFilter) (*CharityAdminAccountListResult, error) {
	filter.Page = min(max(filter.Page, 1), 100000)
	if filter.PageSize <= 0 {
		filter.PageSize = 20
	}
	filter.PageSize = min(filter.PageSize, 100)
	filter.Search = strings.TrimSpace(filter.Search)
	if len(filter.Search) > 256 || (filter.Status != "" && filter.Status != StatusActive && filter.Status != CharityAccountBanned) {
		return nil, infraerrors.BadRequest("INVALID_FILTER", "无效的账号搜索或状态条件")
	}
	settings, err := s.repo.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	date, _, _ := CharityTimeWindow(s.now(), settings.RotationTimezone)
	items, total, err := s.repo.ListAccounts(ctx, filter, date)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []CharityAdminAccountItem{}
	}
	if s.cache != nil && len(items) > 0 {
		ids := make([]int64, len(items))
		for i := range items {
			ids[i] = items[i].ID
		}
		live, _ := s.cache.GetLiveAccountConcurrencies(ctx, ids)
		for i := range items {
			items[i].CurrentConcurrency = live[items[i].ID]
		}
	}
	for i := range items {
		items[i].CharityAccountLimits = items[i].CharityAccount.limits(settings)
		items[i].UsedTodayUSD = roundUSD(items[i].UsedTodayUSD)
	}
	return &CharityAdminAccountListResult{Items: items, Total: total, Page: filter.Page, PageSize: filter.PageSize}, nil
}

func validCharityDailyLimit(limit float64) bool {
	return limit >= 0 && limit < 1e12
}

func validCharityIntegerLimit(limit int) bool {
	return limit >= 0 && limit <= math.MaxInt32
}

func (s *CharityService) UpdateAdminAccount(ctx context.Context, id int64, input *UpdateCharityAccountInput) (*CharityAccount, error) {
	if id <= 0 || input == nil {
		return nil, infraerrors.BadRequest("INVALID_INPUT", "无效的公益账号配置")
	}
	if input.Status != "" && input.Status != StatusActive && input.Status != CharityAccountBanned {
		return nil, infraerrors.BadRequest("INVALID_STATUS", "无效的公益账号状态")
	}
	if input.DailyLimitUSDOverride != nil && !validCharityDailyLimit(*input.DailyLimitUSDOverride) ||
		input.MaxConcurrencyOverride != nil && !validCharityIntegerLimit(*input.MaxConcurrencyOverride) ||
		input.RPMLimitOverride != nil && !validCharityIntegerLimit(*input.RPMLimitOverride) {
		return nil, infraerrors.BadRequest("INVALID_LIMIT", "账号额度、并发或频率超出允许范围")
	}
	if input.Status == StatusActive {
		account, err := s.repo.GetAccountByID(ctx, id)
		if err != nil {
			return nil, err
		}
		if account.Status == CharityAccountBanned {
			if err := s.revokeAccountSessions(ctx, id); err != nil {
				return nil, err
			}
		}
	}
	account, err := s.repo.UpdateAccount(ctx, id, input)
	if err != nil {
		return nil, err
	}
	if account.Status == CharityAccountBanned {
		revokeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), charityReleaseTimeout)
		defer cancel()
		if err := s.revokeAccountSessions(revokeCtx, id); err != nil {
			return nil, infraerrors.ServiceUnavailable("CHARITY_SESSION_REVOCATION_FAILED", "账号已封禁，登录会话清理暂不可用，请重试")
		}
	}
	return account, nil
}

func (s *CharityService) revokeAccountSessions(ctx context.Context, id int64) error {
	if s.cache == nil {
		return errCharityAccountMaintenance
	}
	if err := s.cache.RevokeAccountSessions(ctx, id); err != nil {
		return errCharityAccountMaintenance
	}
	return nil
}

func (s *CharityService) RevokeAdminAccountKeys(ctx context.Context, id int64) error {
	revoked, err := s.repo.RevokeAccountKeys(ctx, id)
	if err != nil {
		return err
	}
	s.invalidateAccountKeyCache(ctx, revoked...)
	return nil
}

// GetBillingAccountID resolves the account for a billing path without admission metadata.
func (s *CharityService) GetBillingAccountID(ctx context.Context, apiKeyID int64) (int64, error) {
	binding, err := s.repo.GetAccountKeyBindingByAPIKeyID(ctx, apiKeyID)
	if err != nil || binding == nil {
		return 0, err
	}
	return binding.CharityAccountID, nil
}
