package service

import (
	"context"
	"errors"
	"fmt"
	"html"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ip"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
)

type TeamAPIKeyService struct {
	*APIKeyService
	charity *CharityService
}

func NewTeamAPIKeyService(keys *APIKeyService, charity *CharityService) *TeamAPIKeyService {
	return &TeamAPIKeyService{APIKeyService: keys, charity: charity}
}

type TeamAPIKeyWriteRepository interface {
	TeamAPIKeyRepository
	CreateTeamAPIKeyAtomic(context.Context, *APIKey) error
	UpdateTeamAPIKeyAtomic(context.Context, int64, *APIKey, APIKeyUpdateFields, string, string) error
	DeleteTeamAPIKeyAtomic(context.Context, int64, *APIKey) error
}

var (
	ErrTeamCharityGroupNotSupported  = infraerrors.Forbidden("TEAM_CHARITY_GROUP_NOT_SUPPORTED", "charity groups are unavailable for team API keys")
	ErrTeamDownstreamNotSupported    = infraerrors.Forbidden("TEAM_DOWNSTREAM_NOT_SUPPORTED", "downstream portals are unavailable for team API keys")
	ErrTeamAPIKeyRoutingNotSupported = infraerrors.BadRequest("TEAM_API_KEY_ROUTING_NOT_SUPPORTED", "team API keys require a fixed group without fallback")
	ErrTeamAPIKeyDisabledByAdmin     = infraerrors.Forbidden("API_KEY_DISABLED_BY_ADMIN", "a team administrator disabled this key")
	ErrTeamAPIKeyChanged             = infraerrors.Conflict("TEAM_API_KEY_CHANGED", "team API key changed concurrently, reload and retry")
	ErrTeamSubscriptionNotSupported  = infraerrors.Forbidden("TEAM_SUBSCRIPTION_NOT_SUPPORTED", "subscription groups are not supported for team API keys")
	ErrTeamAPIKeyLimitReached        = infraerrors.Forbidden("TEAM_API_KEY_LIMIT_REACHED", "team API key limit reached")
)

func (s *TeamAPIKeyService) ensureTeamsEnabledForKeys(ctx context.Context) error {
	if s == nil || s.APIKeyService == nil || s.apiKeyRepo == nil || s.teamRepo == nil {
		return ErrServiceUnavailable
	}
	if !s.teamSettings.IsTeamsEnabled(ctx) {
		return ErrTeamsDisabled
	}
	return nil
}

func (s *TeamAPIKeyService) teamKeyRepository() (TeamAPIKeyWriteRepository, error) {
	if s == nil || s.APIKeyService == nil || s.apiKeyRepo == nil {
		return nil, ErrServiceUnavailable
	}
	repo, ok := s.apiKeyRepo.(TeamAPIKeyWriteRepository)
	if !ok {
		return nil, ErrServiceUnavailable
	}
	return repo, nil
}

func (s *TeamAPIKeyService) loadActiveTeamAndMember(ctx context.Context, teamID, userID int64) (*Team, *TeamMember, error) {
	if err := s.ensureTeamsEnabledForKeys(ctx); err != nil {
		return nil, nil, err
	}
	if teamID <= 0 {
		return nil, nil, ErrTeamNotFound
	}
	if userID <= 0 {
		return nil, nil, ErrTeamForbidden
	}
	team, err := s.teamRepo.GetTeamByID(ctx, teamID)
	if err != nil {
		return nil, nil, err
	}
	member, err := s.teamRepo.GetMember(ctx, teamID, userID)
	if err != nil {
		return nil, nil, err
	}
	if member.Status != TeamMemberStatusActive {
		return nil, nil, ErrTeamNotMember
	}
	return team, member, nil
}

func (s *TeamAPIKeyService) validateTeamKeyGroup(ctx context.Context, user *User, groupID *int64, routes []int64) (*Group, error) {
	if len(routes) > 1 || (len(routes) == 1 && groupID != nil && *groupID != routes[0]) {
		return nil, ErrTeamAPIKeyRoutingNotSupported
	}
	if len(routes) == 1 {
		groupID = &routes[0]
	}
	if groupID == nil || *groupID <= 0 {
		return nil, teamInvalidInput("group_id is required for team API keys")
	}
	group, err := s.groupRepo.GetByID(ctx, *groupID)
	if err != nil {
		return nil, err
	}
	if group.Status != StatusActive || !user.CanBindGroup(group.ID, group.IsExclusive) {
		return nil, ErrGroupNotAllowed
	}
	if group.IsSubscriptionType() {
		return nil, ErrTeamSubscriptionNotSupported
	}
	if group.Platform == PlatformComposite || group.FallbackGroupID != nil || group.FallbackGroupIDOnInvalidRequest != nil {
		return nil, ErrTeamAPIKeyRoutingNotSupported
	}
	restricted, err := s.charity.IsTeamRestrictedCharityGroup(ctx, group.ID)
	if err != nil {
		return nil, err
	}
	if restricted {
		return nil, ErrTeamCharityGroupNotSupported
	}
	return group, nil
}

// ListTeamAPIKeys returns team-scoped API keys visible to the caller.
// Owner/Admin see all team keys; regular members see only their own keys.
func (s *TeamAPIKeyService) ListTeamAPIKeys(
	ctx context.Context,
	teamID, callerUserID int64,
	params pagination.PaginationParams,
	filters APIKeyListFilters,
) ([]APIKey, *pagination.PaginationResult, error) {
	_, member, err := s.loadActiveTeamAndMember(ctx, teamID, callerUserID)
	if err != nil {
		return nil, nil, err
	}
	repo, err := s.teamKeyRepository()
	if err != nil {
		return nil, nil, err
	}
	var onlyUserID *int64
	if member.Role != TeamRoleOwner && member.Role != TeamRoleAdmin {
		uid := callerUserID
		onlyUserID = &uid
	}
	keys, pageResult, err := repo.ListByTeamID(ctx, teamID, onlyUserID, params, filters)
	if err != nil {
		return nil, nil, fmt.Errorf("list team api keys: %w", err)
	}
	s.fillCurrentConcurrency(ctx, keys)
	return keys, pageResult, nil
}

// AuthorizeTeamAPIKeyEdit verifies that callerUserID is authorized to inspect/edit keyID inside teamID.
// Editing/updating a team key always requires the key's creator to still be an active team member.
func (s *TeamAPIKeyService) AuthorizeTeamAPIKeyEdit(ctx context.Context, teamID, keyID, callerUserID int64) (*Team, *TeamMember, *APIKey, error) {
	return s.authorizeTeamAPIKeyMutation(ctx, teamID, keyID, callerUserID, false)
}

func (s *TeamAPIKeyService) authorizeTeamAPIKeyMutation(ctx context.Context, teamID, keyID, callerUserID int64, allowOwnerCleanupOfInactiveMember bool) (*Team, *TeamMember, *APIKey, error) {
	team, member, err := s.loadActiveTeamAndMember(ctx, teamID, callerUserID)
	if err != nil {
		return nil, nil, nil, err
	}
	apiKey, err := s.apiKeyRepo.GetByID(ctx, keyID)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("get api key: %w", err)
	}
	if apiKey == nil || apiKey.TeamID == nil || *apiKey.TeamID != teamID {
		return nil, nil, nil, ErrAPIKeyNotFound
	}
	if apiKey.UserID == callerUserID {
		if member.Role != TeamRoleOwner && member.Role != TeamRoleAdmin && !team.AllowMemberKeyCreation {
			return nil, nil, nil, ErrTeamForbidden
		}
		return team, member, apiKey, nil
	}
	if member.Role != TeamRoleOwner && member.Role != TeamRoleAdmin {
		return nil, nil, nil, ErrTeamForbidden
	}
	keyOwnerMember, err := s.teamRepo.GetMember(ctx, teamID, apiKey.UserID)
	if err != nil {
		if errors.Is(err, ErrTeamNotMember) {
			if allowOwnerCleanupOfInactiveMember && member.Role == TeamRoleOwner {
				return team, member, apiKey, nil
			}
			return nil, nil, nil, ErrTeamForbidden
		}
		return nil, nil, nil, fmt.Errorf("get team key owner membership: %w", err)
	}
	if keyOwnerMember == nil || keyOwnerMember.Status != TeamMemberStatusActive {
		if allowOwnerCleanupOfInactiveMember && member.Role == TeamRoleOwner {
			return team, member, apiKey, nil
		}
		return nil, nil, nil, ErrTeamForbidden
	}
	if member.Role == TeamRoleAdmin && keyOwnerMember.Role != TeamRoleMember {
		return nil, nil, nil, ErrTeamForbidden
	}
	return team, member, apiKey, nil
}

// CreateTeamAPIKey creates a new team-scoped API key after enforcing team RBAC,
// fixed group binding, and max_api_keys limits.
func (s *TeamAPIKeyService) CreateTeamAPIKey(ctx context.Context, teamID, callerUserID int64, req CreateAPIKeyRequest) (*APIKey, error) {
	if err := validateCreateAPIKeyRequest(req); err != nil {
		return nil, err
	}
	team, member, err := s.loadActiveTeamAndMember(ctx, teamID, callerUserID)
	if err != nil {
		return nil, err
	}
	if team.Status != TeamStatusActive {
		return nil, ErrTeamDisabled
	}
	if member.Role != TeamRoleOwner && member.Role != TeamRoleAdmin && !team.AllowMemberKeyCreation {
		return nil, ErrTeamForbidden
	}
	repo, err := s.teamKeyRepository()
	if err != nil {
		return nil, err
	}

	user, err := s.userRepo.GetByID(ctx, callerUserID)
	if err != nil {
		return nil, fmt.Errorf("get user: %w", err)
	}

	if len(req.IPWhitelist) > 0 {
		if invalid := ip.ValidateIPPatterns(req.IPWhitelist); len(invalid) > 0 {
			return nil, fmt.Errorf("%w: %v", ErrInvalidIPPattern, invalid)
		}
	}
	if len(req.IPBlacklist) > 0 {
		if invalid := ip.ValidateIPPatterns(req.IPBlacklist); len(invalid) > 0 {
			return nil, fmt.Errorf("%w: %v", ErrInvalidIPPattern, invalid)
		}
	}

	group, err := s.validateTeamKeyGroup(ctx, user, req.GroupID, req.RoutingGroupIDs)
	if err != nil {
		return nil, err
	}

	var key string
	if req.CustomKey != nil && *req.CustomKey != "" {
		if err := s.checkAPIKeyRateLimit(ctx, callerUserID); err != nil {
			return nil, err
		}
		if err := s.ValidateCustomKey(*req.CustomKey); err != nil {
			return nil, err
		}
		exists, err := s.apiKeyRepo.ExistsByKey(ctx, *req.CustomKey)
		if err != nil {
			return nil, fmt.Errorf("check key exists: %w", err)
		}
		if exists {
			s.incrementAPIKeyErrorCount(ctx, callerUserID)
			return nil, ErrAPIKeyExists
		}
		key = *req.CustomKey
	} else {
		key, err = s.GenerateKey()
		if err != nil {
			return nil, fmt.Errorf("generate key: %w", err)
		}
	}

	tid := teamID
	apiKey := &APIKey{
		UserID:                callerUserID,
		TeamID:                &tid,
		Key:                   key,
		Name:                  html.EscapeString(strings.TrimSpace(req.Name)),
		GroupID:               &group.ID,
		Group:                 group,
		Status:                StatusActive,
		IPWhitelist:           req.IPWhitelist,
		IPBlacklist:           req.IPBlacklist,
		Quota:                 req.Quota,
		ConcurrencyLimit:      req.ConcurrencyLimit,
		QuotaUsed:             0,
		RateLimit5h:           req.RateLimit5h,
		RateLimit1d:           req.RateLimit1d,
		RateLimit7d:           req.RateLimit7d,
		AnthropicCacheTTLMode: NormalizeAnthropicCacheTTLMode(req.AnthropicCacheTTLMode),
	}
	if req.ExpiresInDays != nil && *req.ExpiresInDays > 0 {
		expiresAt := time.Now().AddDate(0, 0, *req.ExpiresInDays)
		apiKey.ExpiresAt = &expiresAt
	}

	apiKey.EnsureKeyHash()
	if err := repo.CreateTeamAPIKeyAtomic(ctx, apiKey); err != nil {
		return nil, fmt.Errorf("create team api key: %w", err)
	}
	s.InvalidateAuthCacheForAPIKey(ctx, apiKey)
	s.compileAPIKeyIPRules(apiKey)

	return apiKey, nil
}

// UpdateTeamAPIKey updates or rotates a team-scoped API key.
func (s *TeamAPIKeyService) UpdateTeamAPIKey(ctx context.Context, teamID, keyID, callerUserID int64, req UpdateAPIKeyRequest, rotate bool) (*APIKey, error) {
	if err := validateUpdateAPIKeyRequest(req); err != nil {
		return nil, err
	}
	team, _, apiKey, err := s.AuthorizeTeamAPIKeyEdit(ctx, teamID, keyID, callerUserID)
	if err != nil {
		return nil, err
	}
	// Only the creator of a team key may rotate it and receive a fresh plaintext credential.
	if rotate && apiKey.UserID != callerUserID {
		return nil, ErrTeamForbidden
	}
	if team.Status != TeamStatusActive && (rotate || (req.Status != nil && *req.Status == StatusActive)) {
		return nil, ErrTeamDisabled
	}

	if req.IPWhitelist != nil && len(*req.IPWhitelist) > 0 {
		if invalid := ip.ValidateIPPatterns(*req.IPWhitelist); len(invalid) > 0 {
			return nil, fmt.Errorf("%w: %v", ErrInvalidIPPattern, invalid)
		}
	}
	if req.IPBlacklist != nil && len(*req.IPBlacklist) > 0 {
		if invalid := ip.ValidateIPPatterns(*req.IPBlacklist); len(invalid) > 0 {
			return nil, fmt.Errorf("%w: %v", ErrInvalidIPPattern, invalid)
		}
	}

	var fields APIKeyUpdateFields
	originalStatus := apiKey.Status

	// Keys disabled by platform admin / team deactivation cannot be reactivated,
	// downgraded to inactive, or rotated by ANY team role (owner/admin/member).
	if originalStatus == StatusAPIKeyDisabled {
		if rotate || (req.Status != nil && *req.Status != StatusAPIKeyDisabled) {
			return nil, ErrTeamAPIKeyDisabledByAdmin
		}
	}

	oldKey := apiKey.AuthCacheIdentifier()
	if rotate {
		apiKey.Key, err = s.GenerateKey()
		if err != nil {
			return nil, err
		}
		if apiKey.Status == "inactive" {
			apiKey.Status = StatusActive
		}
	}

	if req.ConcurrencyLimit != nil {
		apiKey.ConcurrencyLimit = *req.ConcurrencyLimit
		fields.ConcurrencyLimit = true
	}
	if req.Name != nil {
		apiKey.Name = html.EscapeString(strings.TrimSpace(*req.Name))
		fields.Name = true
	}

	needsGroupCheck := req.GroupID != nil || req.RoutingGroupIDs != nil || rotate
	if req.Status != nil && *req.Status == StatusActive {
		needsGroupCheck = true
	}

	if req.Status != nil {
		apiKey.Status = *req.Status
		if apiKey.Status == "inactive" && apiKey.UserID != callerUserID {
			apiKey.Status = StatusAPIKeyDisabled
		}
		fields.Status = true
	}
	if req.Quota != nil {
		apiKey.Quota = *req.Quota
		fields.Quota = true
		if team.Status == TeamStatusActive && apiKey.Status == StatusAPIKeyQuotaExhausted && (*req.Quota <= 0 || *req.Quota > apiKey.QuotaUsed) {
			apiKey.Status = StatusActive
		}
	}
	if req.ResetQuota != nil && *req.ResetQuota {
		apiKey.QuotaUsed = 0
		fields.QuotaUsed = true
		if team.Status == TeamStatusActive && apiKey.Status == StatusAPIKeyQuotaExhausted {
			apiKey.Status = StatusActive
		}
	}
	if req.ClearExpiration {
		apiKey.ExpiresAt = nil
		fields.ExpiresAt = true
		if team.Status == TeamStatusActive && apiKey.Status == StatusAPIKeyExpired {
			apiKey.Status = StatusActive
		}
	} else if req.ExpiresAt != nil {
		apiKey.ExpiresAt = req.ExpiresAt
		fields.ExpiresAt = true
		if team.Status == TeamStatusActive && apiKey.Status == StatusAPIKeyExpired && time.Now().Before(*req.ExpiresAt) {
			apiKey.Status = StatusActive
		}
	}
	if req.IPWhitelist != nil {
		apiKey.IPWhitelist = *req.IPWhitelist
		fields.IPRules = true
	}
	if req.IPBlacklist != nil {
		apiKey.IPBlacklist = *req.IPBlacklist
		fields.IPRules = true
	}
	if req.RateLimit5h != nil {
		apiKey.RateLimit5h = *req.RateLimit5h
		fields.RateLimits = true
	}
	if req.RateLimit1d != nil {
		apiKey.RateLimit1d = *req.RateLimit1d
		fields.RateLimits = true
	}
	if req.RateLimit7d != nil {
		apiKey.RateLimit7d = *req.RateLimit7d
		fields.RateLimits = true
	}
	if req.AnthropicCacheTTLMode != nil {
		apiKey.AnthropicCacheTTLMode = NormalizeAnthropicCacheTTLMode(*req.AnthropicCacheTTLMode)
		fields.AnthropicCacheTTLMode = true
	}
	resetRateLimit := req.ResetRateLimitUsage != nil && *req.ResetRateLimitUsage
	if resetRateLimit {
		apiKey.Usage5h = 0
		apiKey.Usage1d = 0
		apiKey.Usage7d = 0
		apiKey.Window5hStart = nil
		apiKey.Window1dStart = nil
		apiKey.Window7dStart = nil
		fields.RateLimitUsage = true
	}
	if apiKey.Status != originalStatus {
		fields.Status = true
	}

	if needsGroupCheck || (fields.Status && apiKey.Status == StatusActive) {
		owner, err := s.userRepo.GetByID(ctx, apiKey.UserID)
		if err != nil {
			return nil, fmt.Errorf("get key owner: %w", err)
		}
		groupID, routes := apiKey.GroupID, apiKey.RoutingGroupIDs
		if req.GroupID != nil {
			groupID, routes = req.GroupID, nil
		}
		if req.RoutingGroupIDs != nil {
			routes = *req.RoutingGroupIDs
			if len(routes) != 0 {
				groupID = req.GroupID
			}
		}
		group, err := s.validateTeamKeyGroup(ctx, owner, groupID, routes)
		if err != nil {
			return nil, err
		}
		apiKey.GroupID, apiKey.Group = &group.ID, group
		apiKey.RoutingGroupIDs = []int64{}
		fields.GroupID, fields.RoutingGroupIDs = true, true
	}
	repo, err := s.teamKeyRepository()
	if err != nil {
		return nil, err
	}
	if err := repo.UpdateTeamAPIKeyAtomic(ctx, callerUserID, apiKey, fields, oldKey, originalStatus); err != nil {
		return nil, err
	}
	s.InvalidateAuthCacheByCredential(ctx, oldKey)
	s.InvalidateAuthCacheForAPIKey(ctx, apiKey)
	s.compileAPIKeyIPRules(apiKey)

	if (fields.QuotaUsed || fields.Quota) && s.rateLimitCacheInvalid != nil {
		type apiKeyQuotaUsageInvalidator interface {
			InvalidateAPIKeyQuotaUsage(ctx context.Context, keyID int64) error
		}
		if invalidator, ok := s.rateLimitCacheInvalid.(apiKeyQuotaUsageInvalidator); ok && invalidator != nil {
			_ = invalidator.InvalidateAPIKeyQuotaUsage(ctx, apiKey.ID)
		}
	}
	if resetRateLimit && s.rateLimitCacheInvalid != nil {
		_ = s.rateLimitCacheInvalid.InvalidateAPIKeyRateLimit(ctx, apiKey.ID)
	}

	return apiKey, nil
}

// DeleteTeamAPIKey soft-deletes a team-scoped API key and invalidates its auth cache.
// Team owners may delete orphaned/disabled keys left behind by removed or suspended members.
func (s *TeamAPIKeyService) DeleteTeamAPIKey(ctx context.Context, teamID, keyID, callerUserID int64) error {
	_, _, apiKey, err := s.authorizeTeamAPIKeyMutation(ctx, teamID, keyID, callerUserID, true)
	if err != nil {
		return err
	}
	repo, err := s.teamKeyRepository()
	if err != nil {
		return err
	}
	if err := repo.DeleteTeamAPIKeyAtomic(ctx, callerUserID, apiKey); err != nil {
		return fmt.Errorf("delete team api key: %w", err)
	}
	s.InvalidateAuthCacheForAPIKey(ctx, apiKey)
	s.lastUsedTouchL1.Delete(keyID)
	return nil
}

// GetTeamWallet reads the spendable team wallet balance (subtracting unsettled
// team settlement charges when supported) and batch-job frozen balance for /v1/sub2api/account.
func (s *APIKeyService) GetTeamWallet(ctx context.Context, teamID int64) (*AccountWallet, error) {
	if s == nil || s.teamRepo == nil || teamID <= 0 {
		return nil, fmt.Errorf("get team wallet: invalid team")
	}
	team, err := s.teamRepo.GetTeamByID(ctx, teamID)
	if err != nil {
		return nil, fmt.Errorf("get team wallet: %w", err)
	}
	if team == nil {
		return nil, fmt.Errorf("get team wallet: %w", ErrTeamNotFound)
	}
	spendable := team.Balance
	if reader, ok := s.teamRepo.(teamSpendableBalanceReader); ok {
		eff, effErr := reader.GetTeamEffectiveBalance(ctx, teamID)
		if effErr != nil {
			return nil, fmt.Errorf("get team effective wallet balance: %w", effErr)
		}
		spendable = eff
	}
	return &AccountWallet{Balance: spendable, Frozen: team.FrozenBalance}, nil
}

// GetTeamDayUsageSummary reads the team's daily aggregate usage from team_usage_daily for /v1/sub2api/account.
func (s *APIKeyService) GetTeamDayUsageSummary(ctx context.Context, teamID int64, date time.Time) (*usagestats.APIKeyUsageSummary, error) {
	if s == nil || s.teamRepo == nil || teamID <= 0 {
		return nil, fmt.Errorf("get team day usage summary: invalid team")
	}
	localDate := date
	if loc := timezone.Location(); loc != nil {
		localDate = date.In(loc)
	}
	day := time.Date(localDate.Year(), localDate.Month(), localDate.Day(), 0, 0, 0, 0, time.UTC)
	summary, err := s.teamRepo.GetTeamUsageSummary(ctx, teamID, day, day, nil)
	if err != nil {
		return nil, fmt.Errorf("get team day usage summary: %w", err)
	}
	if summary == nil {
		return nil, fmt.Errorf("get team day usage summary: empty summary")
	}
	return &usagestats.APIKeyUsageSummary{
		Date:            localDate.Format("2006-01-02"),
		Requests:        summary.Requests,
		InputTokens:     summary.InputTokens,
		OutputTokens:    summary.OutputTokens,
		CacheReadTokens: summary.CacheTokens,
		TotalTokens:     summary.InputTokens + summary.OutputTokens + summary.CacheTokens,
		Cost:            summary.TotalCost,
		ActualCost:      summary.ActualCost,
	}, nil
}
