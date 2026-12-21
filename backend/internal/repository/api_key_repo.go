package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/apikey"
	"github.com/Wei-Shaw/sub2api/ent/group"
	"github.com/Wei-Shaw/sub2api/ent/schema/mixins"
	"github.com/Wei-Shaw/sub2api/ent/user"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"

	"github.com/Wei-Shaw/sub2api/internal/pkg/atrest"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"entgo.io/ent/dialect/sql/sqljson"
)

type apiKeyRepository struct {
	client *dbent.Client
	sql    sqlExecutor
}

func NewAPIKeyRepository(client *dbent.Client, sqlDB *sql.DB) service.APIKeyRepository {
	return newAPIKeyRepositoryWithSQL(client, sqlDB)
}

func newAPIKeyRepositoryWithSQL(client *dbent.Client, sqlq sqlExecutor) *apiKeyRepository {
	return &apiKeyRepository{client: client, sql: sqlq}
}

func (r *apiKeyRepository) activeQuery() *dbent.APIKeyQuery {
	// 默认过滤已软删除记录，避免删除后仍被查询到。
	return r.client.APIKey.Query().Where(apikey.DeletedAtIsNil())
}

func (r *apiKeyRepository) Create(ctx context.Context, key *service.APIKey) error {
	key.EnsureKeyHash()
	keyHash, keyPrefix := key.KeyHash, key.KeyPrefix

	// Dual-track storage:
	// - Regular user keys: hash + prefix ONLY (key = NULL, key_cipher = NULL).
	// - Managed server keys (PreserveManagedSecret, e.g. Web Chat):
	//   * when atrest.Enabled(): store AES-256-GCM ciphertext in key_cipher (key = NULL);
	//   * when !atrest.Enabled(): preserve plaintext in key for rollback safety (key_cipher = NULL).
	var storedPlaintext string
	var storedCipher string
	if key.PreserveManagedSecret && key.Key != "" {
		if atrest.Enabled() {
			cipher, err := atrest.EncryptString(key.Key)
			if err != nil {
				return fmt.Errorf("encrypt managed api key: %w", err)
			}
			storedCipher = cipher
			key.KeyCipher = cipher
		} else {
			storedPlaintext = key.Key
		}
	}

	err := r.withTx(ctx, func(exec *dbent.Client) error {
		builder := exec.APIKey.Create().
			SetRoutingGroupIds(key.RoutingGroupIDs).
			SetAnthropicCacheTTLMode(service.NormalizeAnthropicCacheTTLMode(key.AnthropicCacheTTLMode)).
			SetConcurrencyLimit(key.ConcurrencyLimit).
			SetUserID(key.UserID).
			SetName(key.Name).
			SetStatus(key.Status).
			SetNillableGroupID(key.GroupID).
			SetNillableTeamID(key.TeamID).
			SetNillableLastUsedAt(key.LastUsedAt).
			SetQuota(key.Quota).
			SetQuotaUsed(key.QuotaUsed).
			SetNillableExpiresAt(key.ExpiresAt).
			SetRateLimit5h(key.RateLimit5h).
			SetRateLimit1d(key.RateLimit1d).
			SetRateLimit7d(key.RateLimit7d)

		if keyHash != "" {
			builder.SetKeyHash(keyHash).SetKeyPrefix(keyPrefix)
		}
		if storedPlaintext != "" {
			builder.SetKey(storedPlaintext)
		}
		if storedCipher != "" {
			builder.SetKeyCipher(storedCipher)
		}
		if len(key.IPWhitelist) > 0 {
			builder.SetIPWhitelist(key.IPWhitelist)
		}
		if len(key.IPBlacklist) > 0 {
			builder.SetIPBlacklist(key.IPBlacklist)
		}

		created, err := builder.Save(ctx)
		if err != nil {
			return err
		}
		key.ID = created.ID
		key.LastUsedAt = created.LastUsedAt
		key.CreatedAt = created.CreatedAt
		key.UpdatedAt = created.UpdatedAt
		return r.upsertAPIKeyHash(ctx, exec, key.ID, keyHash, keyPrefix)
	})
	return translatePersistenceError(err, nil, service.ErrAPIKeyExists)
}

func (r *apiKeyRepository) GetByID(ctx context.Context, id int64) (*service.APIKey, error) {
	m, err := r.activeQuery().
		Where(apikey.IDEQ(id)).
		WithUser().
		WithGroup().
		Only(ctx)
	if err != nil {
		if dbent.IsNotFound(err) {
			return nil, service.ErrAPIKeyNotFound
		}
		return nil, err
	}
	return apiKeyEntityToService(m), nil
}

// GetKeyAndOwnerID 根据 API Key ID 获取其凭据标识（优先 key_hash，历史行回退明文）与所有者 ID。
func (r *apiKeyRepository) GetKeyAndOwnerID(ctx context.Context, id int64) (string, int64, error) {
	m, err := r.activeQuery().
		Where(apikey.IDEQ(id), apikey.TeamIDIsNil()).
		Select(apikey.FieldKeyHash, apikey.FieldKey, apikey.FieldUserID).
		Only(ctx)
	if err != nil {
		if dbent.IsNotFound(err) {
			return "", 0, service.ErrAPIKeyNotFound
		}
		return "", 0, err
	}
	credential := m.KeyHash
	if credential == "" {
		credential = m.Key
	}
	return credential, m.UserID, nil
}

func (r *apiKeyRepository) findByCredential(ctx context.Context, key string, decorate func(*dbent.APIKeyQuery) *dbent.APIKeyQuery) (*dbent.APIKey, error) {
	if key == "" {
		return nil, service.ErrAPIKeyNotFound
	}
	hash := service.HashAPIKey(key)
	m, err := decorate(r.activeQuery().Where(apikey.KeyHashEQ(hash))).Only(ctx)
	if err == nil {
		return m, nil
	}
	if !dbent.IsNotFound(err) {
		return nil, err
	}
	return decorate(r.activeQuery().Where(apikey.KeyEQ(key))).Only(ctx)
}

func (r *apiKeyRepository) GetByKey(ctx context.Context, key string) (*service.APIKey, error) {
	m, err := r.findByCredential(ctx, key, func(q *dbent.APIKeyQuery) *dbent.APIKeyQuery {
		return q.
			WithUser(func(q *dbent.UserQuery) {
				q.WithAllowedGroups(func(gq *dbent.GroupQuery) {
					gq.Select(group.FieldID)
				})
			}).
			WithGroup()
	})
	if err != nil {
		if dbent.IsNotFound(err) {
			return nil, service.ErrAPIKeyNotFound
		}
		return nil, err
	}
	return apiKeyEntityToService(m), nil
}

func (r *apiKeyRepository) GetByKeyForAuth(ctx context.Context, key string) (*service.APIKey, error) {
	m, err := r.findByCredential(ctx, key, func(q *dbent.APIKeyQuery) *dbent.APIKeyQuery {
		return q.Select(
			apikey.FieldID,
			apikey.FieldUserID,
			apikey.FieldGroupID,
			apikey.FieldKeyHash,
			apikey.FieldKeyPrefix,
			apikey.FieldRoutingGroupIds,
			apikey.FieldName,
			apikey.FieldStatus,
			apikey.FieldAnthropicCacheTTLMode,
			apikey.FieldConcurrencyLimit,
			apikey.FieldIPWhitelist,
			apikey.FieldIPBlacklist,
			apikey.FieldQuota,
			apikey.FieldQuotaUsed,
			apikey.FieldExpiresAt,
			apikey.FieldRateLimit5h,
			apikey.FieldRateLimit1d,
			apikey.FieldRateLimit7d,
			apikey.FieldTeamID,
			apikey.FieldDownstreamEnabled,
			apikey.FieldDownstreamSlug,
			apikey.FieldDownstreamRateMultiplier,
		).
			WithUser(func(q *dbent.UserQuery) {
				q.Select(
					user.FieldID,
					user.FieldEmail,
					user.FieldUsername,
					user.FieldStatus,
					user.FieldRole,
					user.FieldBalance,
					user.FieldConcurrency,
					user.FieldBalanceNotifyEnabled,
					user.FieldRestrictPublicGroups,
					user.FieldBalanceNotifyThresholdType,
					user.FieldBalanceNotifyThreshold,
					user.FieldBalanceNotifyExtraEmails,
					user.FieldTotalRecharged,
					user.FieldSignupSource,
					user.FieldLastLoginAt,
					user.FieldLastActiveAt,
					user.FieldRpmLimit,
				)
				q.WithAllowedGroups(func(gq *dbent.GroupQuery) {
					gq.Select(group.FieldID)
				})
			}).
			WithGroup(func(q *dbent.GroupQuery) {
				q.Select(
					group.FieldID,
					group.FieldName,
					group.FieldPlatform,
					group.FieldIsExclusive,
					group.FieldStatus,
					group.FieldSubscriptionType,
					group.FieldDailyResetMode,
					group.FieldRateMultiplier,
					group.FieldDailyLimitUsd,
					group.FieldWeeklyLimitUsd,
					group.FieldMonthlyLimitUsd,
					group.FieldAllowImageGeneration,
					group.FieldAllowBatchImageGeneration,
					group.FieldImageCountBilling,
					group.FieldImageRateIndependent,
					group.FieldImageRateMultiplier,
					group.FieldImagePrice1k,
					group.FieldImagePrice2k,
					group.FieldImagePrice4k,
					group.FieldImagePrice8k,
					group.FieldVideoRateIndependent,
					group.FieldVideoRateMultiplier,
					group.FieldVideoPrice480p,
					group.FieldVideoPrice720p,
					group.FieldVideoPrice1080p,
					group.FieldVideoModelPrices,
					group.FieldChatModelPolicies,
					group.FieldWebSearchPricePerCall,
					group.FieldSearchPricePer1k,
					group.FieldAudioRealtimePricePerMin,
					group.FieldAudioTtsPricePerMillionChars,
					group.FieldAudioSttPricePerHour,
					group.FieldGrokModerationRefusalPrice,
					group.FieldLongContextPricingEnabled,
					group.FieldModelPricing,
					group.FieldClaudeCodeOnly,
					group.FieldFallbackGroupID,
					group.FieldFallbackGroupIDOnInvalidRequest,
					group.FieldModelRoutingEnabled,
					group.FieldModelRouting,
					group.FieldMcpXMLInject,
					group.FieldSupportedModelScopes,
					group.FieldAllowMessagesDispatch,
					group.FieldAllowLive,
					group.FieldForceOpenaiFast,
					group.FieldForceOpenaiUltrafast,
					group.FieldFreeOpenaiFast,
					group.FieldFreeOpenaiUltrafast,
					group.FieldDefaultMappedModel,
					group.FieldMessagesDispatchModelConfig,
					group.FieldModelAllowlist,
					group.FieldCodexModelsManifestConfig,
					group.FieldRpmLimit,
					group.FieldMaxReasoningEffort,
					group.FieldMaxReasoningEffortOverLimit,
					group.FieldReasoningEffortMappings,
					group.FieldPeakRateEnabled,
					group.FieldPeakStart,
					group.FieldPeakEnd,
					group.FieldPeakRateMultiplier,
					// 分组利润控制：认证快照是调度门 enable 判定的直接来源，
					// 漏选会让门静默失效；新增快照分组字段时必须同步本投影，
					// 集成测试对账兜底。
					group.FieldProfitControlEnabled,
					group.FieldProfitMinMargin,
					group.FieldProfitSafetyBuffer,
					// OpenAI 选号从 ctx 分组读取隐私门，漏选会放行未设置隐私的账号。
					group.FieldRequirePrivacySet,
				)
			})
	})
	if err != nil {
		if dbent.IsNotFound(err) {
			return nil, service.ErrAPIKeyNotFound
		}
		return nil, err
	}
	result := apiKeyEntityToService(m)
	if err := r.LoadTeamAuthContext(ctx, result); err != nil {
		return nil, err
	}
	return result, nil
}

func (r *apiKeyRepository) Update(ctx context.Context, key *service.APIKey, fields service.APIKeyUpdateFields) error {
	// 空掩码代表调用方不改任何列，直接返回，避免产生一次无意义的整行写。
	if fields.IsEmpty() {
		return nil
	}

	// 使用原子操作：将软删除检查与更新合并到同一语句，避免竞态条件。
	// 之前的实现先检查 Exist 再 UpdateOneID，若在两步之间发生软删除，
	// 则会更新已删除的记录。
	// 这里选择 Update().Where()，确保只有未软删除记录能被更新。
	// 同时显式设置 updated_at，避免二次查询带来的并发可见性问题。
	client := clientFromContext(ctx, r.client)
	now := time.Now()
	builder := client.APIKey.Update().
		Where(apikey.IDEQ(key.ID), apikey.DeletedAtIsNil()).
		SetUpdatedAt(now)
	if fields.Name {
		builder.SetName(key.Name)
	}
	if fields.Status {
		builder.SetStatus(key.Status)
		if key.Status == service.StatusAPIKeyDisabled {
			builder.AddDownstreamCredentialVersion(1)
		}
	}
	if fields.Quota {
		builder.SetQuota(key.Quota)
	}
	if fields.QuotaUsed {
		builder.SetQuotaUsed(key.QuotaUsed)
	}
	if fields.RateLimits {
		builder.
			SetRateLimit5h(key.RateLimit5h).
			SetRateLimit1d(key.RateLimit1d).
			SetRateLimit7d(key.RateLimit7d)
	}
	if fields.RateLimitUsage {
		builder.
			SetUsage5h(key.Usage5h).
			SetUsage1d(key.Usage1d).
			SetUsage7d(key.Usage7d)

		// Rate limit window start times
		if key.Window5hStart != nil {
			builder.SetWindow5hStart(*key.Window5hStart)
		} else {
			builder.ClearWindow5hStart()
		}
		if key.Window1dStart != nil {
			builder.SetWindow1dStart(*key.Window1dStart)
		} else {
			builder.ClearWindow1dStart()
		}
		if key.Window7dStart != nil {
			builder.SetWindow7dStart(*key.Window7dStart)
		} else {
			builder.ClearWindow7dStart()
		}
	}
	if fields.AnthropicCacheTTLMode {
		builder.SetAnthropicCacheTTLMode(key.AnthropicCacheTTLMode)
	}
	if fields.ConcurrencyLimit {
		builder.SetConcurrencyLimit(key.ConcurrencyLimit)
	}
	if fields.RoutingGroupIDs {
		builder.SetRoutingGroupIds(key.RoutingGroupIDs)
	}
	if fields.GroupID {
		if key.GroupID != nil {
			builder.SetGroupID(*key.GroupID)
		} else {
			builder.ClearGroupID()
		}
	}

	// Expiration time
	if fields.ExpiresAt {
		if key.ExpiresAt != nil {
			builder.SetExpiresAt(*key.ExpiresAt)
		} else {
			builder.ClearExpiresAt()
		}
	}

	// IP 限制字段
	if fields.IPRules {
		if len(key.IPWhitelist) > 0 {
			builder.SetIPWhitelist(key.IPWhitelist)
		} else {
			builder.ClearIPWhitelist()
		}
		if len(key.IPBlacklist) > 0 {
			builder.SetIPBlacklist(key.IPBlacklist)
		} else {
			builder.ClearIPBlacklist()
		}
	}
	if fields.DownstreamEnabled {
		builder.SetDownstreamEnabled(key.DownstreamEnabled)
	}
	if fields.DownstreamSlug {
		if key.DownstreamSlug != nil && strings.TrimSpace(*key.DownstreamSlug) != "" {
			builder.SetDownstreamSlug(strings.TrimSpace(*key.DownstreamSlug))
		} else {
			builder.ClearDownstreamSlug()
		}
	}
	if fields.DownstreamTitle {
		builder.SetDownstreamTitle(key.DownstreamTitle)
	}
	if fields.DownstreamUsername {
		builder.SetDownstreamUsername(key.DownstreamUsername)
	}
	if fields.DownstreamPasswordHash {
		builder.SetDownstreamPasswordHash(key.DownstreamPasswordHash)
	}
	if fields.DownstreamCredentialVersion {
		builder.SetDownstreamCredentialVersion(key.DownstreamCredentialVersion)
	}
	if fields.DownstreamRateMultiplier {
		builder.SetDownstreamRateMultiplier(key.EffectiveDownstreamRateMultiplier())
	}
	if fields.DownstreamSince {
		if key.DownstreamSince != nil {
			builder.SetDownstreamSince(*key.DownstreamSince)
		} else {
			builder.ClearDownstreamSince()
		}
	}

	affected, err := builder.Save(ctx)
	if err != nil {
		return err
	}
	if affected == 0 {
		// 更新影响行数为 0，说明记录不存在或已被软删除。
		return service.ErrAPIKeyNotFound
	}

	// 使用同一时间戳回填，避免并发删除导致二次查询失败。
	key.UpdatedAt = now
	return nil
}

func (r *apiKeyRepository) Delete(ctx context.Context, id int64) error {
	return r.withTx(ctx, func(exec *dbent.Client) error {
		affected, err := exec.APIKey.Update().
			Where(apikey.IDEQ(id), apikey.DeletedAtIsNil()).
			ClearKey().
			ClearKeyHash().
			ClearKeyCipher().
			SetDeletedAt(time.Now()).
			Save(ctx)
		if err != nil {
			if dbent.IsNotFound(err) {
				return service.ErrAPIKeyNotFound
			}
			return err
		}
		if affected == 0 {
			exists, err := exec.APIKey.Query().
				Where(apikey.IDEQ(id)).
				Exist(mixins.SkipSoftDelete(ctx))
			if err != nil {
				return err
			}
			if exists {
				return nil
			}
			return service.ErrAPIKeyNotFound
		}
		return r.deleteAPIKeyHash(ctx, exec, id)
	})
}

// DeleteWithAudit keeps the legacy method name for rolling-upgrade compatibility.
// It atomically clears credential material and soft-deletes the key.
func (r *apiKeyRepository) DeleteWithAudit(ctx context.Context, id int64) error {
	return r.withTx(ctx, func(exec *dbent.Client) error {
		return r.deleteWithTombstone(ctx, exec, id)
	})
}

func (r *apiKeyRepository) deleteWithTombstone(ctx context.Context, exec *dbent.Client, id int64) error {
	now := time.Now()
	res, err := exec.ExecContext(ctx, `
		UPDATE api_keys
		SET key = NULL, key_hash = NULL, key_cipher = NULL, deleted_at = $1, updated_at = $1
		WHERE id = $2 AND deleted_at IS NULL`, now, id)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		exists, existErr := exec.APIKey.Query().
			Where(apikey.IDEQ(id)).
			Exist(mixins.SkipSoftDelete(ctx))
		if existErr != nil {
			return existErr
		}
		if exists {
			return nil
		}
		return service.ErrAPIKeyNotFound
	}
	return r.deleteAPIKeyHash(ctx, exec, id)
}

func (r *apiKeyRepository) apiKeyListByUserIDQuery(userID int64, filters service.APIKeyListFilters) *dbent.APIKeyQuery {
	q := r.activeQuery().Where(apikey.UserIDEQ(userID), apikey.TeamIDIsNil())

	if filters.Search != "" {
		q = q.Where(apikey.Or(
			apikey.NameContainsFold(filters.Search),
			apikey.KeyContainsFold(filters.Search),
			apikey.KeyPrefixContainsFold(filters.Search),
		))
	}
	if filters.Status != "" {
		q = q.Where(apikey.StatusEQ(filters.Status))
	}
	if filters.GroupID != nil {
		if *filters.GroupID == 0 {
			q = q.Where(apikey.GroupIDIsNil())
		} else {
			q = q.Where(apiKeyGroupIDPredicate(*filters.GroupID))
		}
	}
	switch strings.ToLower(strings.TrimSpace(filters.KeyScope)) {
	case "downstream":
		q = q.Where(apikey.DownstreamEnabledEQ(true))
	case "self":
		q = q.Where(apikey.DownstreamEnabledEQ(false))
	}

	return q
}

func (r *apiKeyRepository) ListByUserID(ctx context.Context, userID int64, params pagination.PaginationParams, filters service.APIKeyListFilters) ([]service.APIKey, *pagination.PaginationResult, error) {
	q := r.apiKeyListByUserIDQuery(userID, filters)

	total, err := q.Count(ctx)
	if err != nil {
		return nil, nil, err
	}

	keysQuery := q.
		WithGroup().
		Offset(params.Offset()).
		Limit(params.Limit())
	for _, order := range apiKeyListOrder(params) {
		keysQuery = keysQuery.Order(order)
	}

	keys, err := keysQuery.All(ctx)
	if err != nil {
		return nil, nil, err
	}

	outKeys := make([]service.APIKey, 0, len(keys))
	for i := range keys {
		outKeys = append(outKeys, *apiKeyEntityToService(keys[i]))
	}
	if err := r.attachLastUsedIPs(ctx, outKeys); err != nil {
		return nil, nil, err
	}

	return outKeys, paginationResultFromTotal(int64(total), params), nil
}

func (r *apiKeyRepository) ListAllByUserID(ctx context.Context, userID int64, filters service.APIKeyListFilters) ([]service.APIKey, error) {
	keys, err := r.apiKeyListByUserIDQuery(userID, filters).
		WithGroup().
		Order(dbent.Asc(apikey.FieldID)).
		All(ctx)
	if err != nil {
		return nil, err
	}

	outKeys := make([]service.APIKey, 0, len(keys))
	for i := range keys {
		outKeys = append(outKeys, *apiKeyEntityToService(keys[i]))
	}
	if err := r.attachLastUsedIPs(ctx, outKeys); err != nil {
		return nil, err
	}
	return outKeys, nil
}

func (r *apiKeyRepository) attachLastUsedIPs(ctx context.Context, keys []service.APIKey) error {
	if len(keys) == 0 || r.sql == nil {
		return nil
	}

	apiKeyIDs := make([]int64, 0, len(keys))
	for i := range keys {
		apiKeyIDs = append(apiKeyIDs, keys[i].ID)
	}

	lastUsedIPs, err := r.latestUsageLogIPs(ctx, apiKeyIDs)
	if err != nil {
		return err
	}
	for i := range keys {
		if ip, ok := lastUsedIPs[keys[i].ID]; ok {
			keys[i].LastUsedIP = &ip
		}
	}
	return nil
}

func (r *apiKeyRepository) latestUsageLogIPs(ctx context.Context, apiKeyIDs []int64) (result map[int64]string, err error) {
	if len(apiKeyIDs) == 0 || r.sql == nil {
		return map[int64]string{}, nil
	}

	query, args := latestUsageLogIPsQuery(apiKeyIDs, r.client.Driver().Dialect())
	rows, err := r.sql.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			err = closeErr
		}
	}()

	out := make(map[int64]string, len(apiKeyIDs))
	for rows.Next() {
		var apiKeyID int64
		var ipAddress string
		if err := rows.Scan(&apiKeyID, &ipAddress); err != nil {
			return nil, err
		}
		out[apiKeyID] = ipAddress
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func latestUsageLogIPsQuery(apiKeyIDs []int64, dialectName string) (string, []any) {
	if dialectName == dialect.Postgres {
		// Keep each key lookup bounded to one ordered index probe instead of ranking its full history.
		return `
		SELECT requested.api_key_id, latest.ip_address
		FROM unnest($1::bigint[]) AS requested(api_key_id)
		CROSS JOIN LATERAL (
			SELECT ul.ip_address
			FROM usage_logs AS ul
			WHERE ul.api_key_id = requested.api_key_id
				AND ul.ip_address IS NOT NULL
				AND ul.ip_address <> ''
			ORDER BY ul.created_at DESC, ul.id DESC
			LIMIT 1
		) AS latest`, []any{pq.Array(apiKeyIDs)}
	}

	placeholders := make([]string, len(apiKeyIDs))
	args := make([]any, len(apiKeyIDs))
	for i, id := range apiKeyIDs {
		placeholders[i] = "?"
		args[i] = id
	}
	return fmt.Sprintf(`
		SELECT api_key_id, ip_address
		FROM (
			SELECT api_key_id, ip_address,
				ROW_NUMBER() OVER (PARTITION BY api_key_id ORDER BY created_at DESC, id DESC) AS rn
			FROM usage_logs
			WHERE api_key_id IN (%s)
				AND ip_address IS NOT NULL
				AND ip_address <> ''
		) ranked
		WHERE rn = 1`, strings.Join(placeholders, ", ")), args
}

func (r *apiKeyRepository) VerifyOwnership(ctx context.Context, userID int64, apiKeyIDs []int64) ([]int64, error) {
	if len(apiKeyIDs) == 0 {
		return []int64{}, nil
	}

	ids, err := r.client.APIKey.Query().
		Where(apikey.UserIDEQ(userID), apikey.TeamIDIsNil(), apikey.IDIn(apiKeyIDs...), apikey.DeletedAtIsNil()).
		IDs(ctx)
	if err != nil {
		return nil, err
	}
	return ids, nil
}

func (r *apiKeyRepository) CountByUserID(ctx context.Context, userID int64) (int64, error) {
	count, err := clientFromContext(ctx, r.client).APIKey.Query().Where(apikey.DeletedAtIsNil(), apikey.UserIDEQ(userID)).Count(ctx)
	return int64(count), err
}

func (r *apiKeyRepository) ExistsByKey(ctx context.Context, key string) (bool, error) {
	if key == "" {
		return false, nil
	}
	count, err := r.activeQuery().
		Where(apikey.Or(
			apikey.KeyHashEQ(service.HashAPIKey(key)),
			apikey.KeyEQ(key),
		)).
		Count(ctx)
	return count > 0, err
}

func (r *apiKeyRepository) ListByGroupID(ctx context.Context, groupID int64, params pagination.PaginationParams) ([]service.APIKey, *pagination.PaginationResult, error) {
	q := r.activeQuery().Where(apiKeyGroupIDPredicate(groupID))

	total, err := q.Count(ctx)
	if err != nil {
		return nil, nil, err
	}

	keysQuery := q.
		WithUser().
		Offset(params.Offset()).
		Limit(params.Limit())
	for _, order := range apiKeyListOrder(params) {
		keysQuery = keysQuery.Order(order)
	}

	keys, err := keysQuery.All(ctx)
	if err != nil {
		return nil, nil, err
	}

	outKeys := make([]service.APIKey, 0, len(keys))
	for i := range keys {
		outKeys = append(outKeys, *apiKeyEntityToService(keys[i]))
	}

	return outKeys, paginationResultFromTotal(int64(total), params), nil
}

func apiKeyListOrder(params pagination.PaginationParams) []func(*entsql.Selector) {
	sortBy := strings.ToLower(strings.TrimSpace(params.SortBy))
	sortOrder := params.NormalizedSortOrder(pagination.SortOrderDesc)

	if sortBy == "group" {
		// Sort before pagination, keeping ungrouped keys last in either direction.
		opts := []entsql.OrderTermOption{entsql.OrderNullsLast()}
		tieOrder := dbent.Asc(apikey.FieldID)
		if sortOrder == pagination.SortOrderDesc {
			opts = append(opts, entsql.OrderDesc())
			tieOrder = dbent.Desc(apikey.FieldID)
		}
		return []func(*entsql.Selector){apikey.ByGroupField(group.FieldName, opts...), tieOrder}
	}

	var field string
	switch sortBy {
	case "name":
		field = apikey.FieldName
	case "status":
		field = apikey.FieldStatus
	case "expires_at":
		field = apikey.FieldExpiresAt
	case "last_used_at":
		field = apikey.FieldLastUsedAt
	case "created_at":
		field = apikey.FieldCreatedAt
	case "id":
		field = apikey.FieldID
	default:
		field = apikey.FieldID
	}

	if sortOrder == pagination.SortOrderAsc {
		orders := []func(*entsql.Selector){dbent.Asc(field)}
		if field != apikey.FieldID {
			orders = append(orders, dbent.Asc(apikey.FieldID))
		}
		return orders
	}
	orders := []func(*entsql.Selector){dbent.Desc(field)}
	if field != apikey.FieldID {
		orders = append(orders, dbent.Desc(apikey.FieldID))
	}
	return orders
}

// SearchAPIKeys searches API keys by user ID and/or keyword (name)
func (r *apiKeyRepository) SearchAPIKeys(ctx context.Context, userID int64, keyword string, limit int) ([]service.APIKey, error) {
	q := r.activeQuery()
	if userID > 0 {
		q = q.Where(apikey.UserIDEQ(userID))
	}

	if keyword != "" {
		q = q.Where(apikey.NameContainsFold(keyword))
	}

	keys, err := q.Limit(limit).Order(dbent.Desc(apikey.FieldID)).All(ctx)
	if err != nil {
		return nil, err
	}

	outKeys := make([]service.APIKey, 0, len(keys))
	for i := range keys {
		outKeys = append(outKeys, *apiKeyEntityToService(keys[i]))
	}
	return outKeys, nil
}

// ClearGroupIDByGroupID 将指定分组的所有 API Key 解绑，并从智能路由顺序中移除该分组。
func (r *apiKeyRepository) ClearGroupIDByGroupID(ctx context.Context, groupID int64) (int64, error) {
	client := clientFromContext(ctx, r.client)
	result, err := client.ExecContext(ctx, `
		UPDATE api_keys
		SET group_id = CASE WHEN group_id = $1 THEN NULL ELSE group_id END,
			routing_group_ids = CASE
				WHEN jsonb_typeof(routing_group_ids) = 'array' THEN COALESCE((
					SELECT jsonb_agg(value ORDER BY ord)
					FROM jsonb_array_elements(routing_group_ids) WITH ORDINALITY AS elements(value, ord)
					WHERE value <> to_jsonb($1::bigint)
				), '[]'::jsonb)
				ELSE '[]'::jsonb
			END,
			updated_at = NOW()
		WHERE deleted_at IS NULL
		  AND (group_id = $1 OR routing_group_ids @> to_jsonb(ARRAY[$1]::bigint[]))`, groupID)
	if err != nil {
		return 0, err
	}
	n, err := result.RowsAffected()
	return n, err
}

// UpdateGroupIDByUserAndGroup 将用户下绑定 oldGroupID 的所有 Key 迁移到 newGroupID
func (r *apiKeyRepository) UpdateGroupIDByUserAndGroup(ctx context.Context, userID, oldGroupID, newGroupID int64) (int64, error) {
	client := clientFromContext(ctx, r.client)
	result, err := client.ExecContext(ctx, `
		UPDATE api_keys
		SET group_id = CASE WHEN group_id = $2 THEN $3 ELSE group_id END,
			routing_group_ids = CASE
				WHEN jsonb_typeof(routing_group_ids) = 'array' THEN COALESCE((
					SELECT jsonb_agg(value ORDER BY ord)
					FROM (
						SELECT rewritten.value, rewritten.ord,
							ROW_NUMBER() OVER (PARTITION BY rewritten.value ORDER BY rewritten.ord) AS rn
						FROM (
							SELECT CASE
								WHEN value = to_jsonb($2::bigint) THEN to_jsonb($3::bigint)
								ELSE value
							END AS value, ord
							FROM jsonb_array_elements(routing_group_ids) WITH ORDINALITY AS elements(value, ord)
						) AS rewritten
					) AS deduplicated
					WHERE rn = 1
				), '[]'::jsonb)
				ELSE routing_group_ids
			END,
			updated_at = NOW()
		WHERE user_id = $1
		  AND deleted_at IS NULL
		  AND (group_id = $2 OR routing_group_ids @> to_jsonb(ARRAY[$2]::bigint[]))`, userID, oldGroupID, newGroupID)
	if err != nil {
		return 0, err
	}
	n, err := result.RowsAffected()
	return n, err
}

// CountByGroupID 获取分组的 API Key 数量
func (r *apiKeyRepository) CountByGroupID(ctx context.Context, groupID int64) (int64, error) {
	count, err := r.activeQuery().Where(apiKeyGroupIDPredicate(groupID)).Count(ctx)
	return int64(count), err
}

func (r *apiKeyRepository) ListKeysByUserID(ctx context.Context, userID int64) ([]string, error) {
	rows, err := r.activeQuery().
		Where(apikey.UserIDEQ(userID)).
		Select(apikey.FieldKeyHash, apikey.FieldKey).
		All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		if row.KeyHash != "" {
			out = append(out, row.KeyHash)
		} else if row.Key != "" {
			out = append(out, row.Key)
		}
	}
	return out, nil
}

func (r *apiKeyRepository) ListKeysByGroupID(ctx context.Context, groupID int64) ([]string, error) {
	rows, err := r.activeQuery().
		Where(apiKeyGroupIDPredicate(groupID)).
		Select(apikey.FieldKeyHash, apikey.FieldKey).
		All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		if row.KeyHash != "" {
			out = append(out, row.KeyHash)
		} else if row.Key != "" {
			out = append(out, row.Key)
		}
	}
	return out, nil
}

// apiKeyGroupIDPredicate matches both fixed-group keys and smart-routing keys
// that include the group in their ordered route list. Pass a numeric scalar:
// PostgreSQL JSONB containment matches array elements, and SQLite JSON_EACH
// compares each element to the scalar without binding an unsupported Go slice.
func apiKeyGroupIDPredicate(groupID int64) func(*entsql.Selector) {
	return func(selector *entsql.Selector) {
		selector.Where(entsql.Or(
			entsql.EQ(selector.C(apikey.FieldGroupID), groupID),
			sqljson.ValueContains(apikey.FieldRoutingGroupIds, groupID),
		))
	}
}

// IncrementQuotaUsed 使用 Ent 原子递增 quota_used 字段并返回新值
func (r *apiKeyRepository) IncrementQuotaUsed(ctx context.Context, id int64, amount float64) (float64, error) {
	updated, err := r.client.APIKey.UpdateOneID(id).
		Where(apikey.DeletedAtIsNil()).
		AddQuotaUsed(amount).
		Save(ctx)
	if err != nil {
		if dbent.IsNotFound(err) {
			return 0, service.ErrAPIKeyNotFound
		}
		return 0, err
	}
	return updated.QuotaUsed, nil
}

// IncrementQuotaUsedAndGetState atomically increments quota_used, conditionally marks the key
// as quota_exhausted, and returns the latest quota state in one round trip.
func (r *apiKeyRepository) IncrementQuotaUsedAndGetState(ctx context.Context, id int64, amount float64) (*service.APIKeyQuotaUsageState, error) {
	query := `
		UPDATE api_keys
		SET
			quota_used = quota_used + $1,
			status = CASE
				WHEN quota > 0 AND quota_used + $1 >= quota THEN $2
				ELSE status
			END,
			updated_at = NOW()
		WHERE id = $3 AND deleted_at IS NULL
		RETURNING quota_used, quota, COALESCE(key_hash, ''), COALESCE(key, ''), status
	`

	state := &service.APIKeyQuotaUsageState{}
	if err := scanSingleRow(ctx, r.sql, query, []any{amount, service.StatusAPIKeyQuotaExhausted, id}, &state.QuotaUsed, &state.Quota, &state.KeyHash, &state.Key, &state.Status); err != nil {
		if err == sql.ErrNoRows {
			return nil, service.ErrAPIKeyNotFound
		}
		return nil, err
	}
	return state, nil
}

func (r *apiKeyRepository) UpdateLastUsed(ctx context.Context, id int64, usedAt time.Time) error {
	affected, err := r.client.APIKey.Update().
		Where(apikey.IDEQ(id), apikey.DeletedAtIsNil()).
		SetLastUsedAt(usedAt).
		SetUpdatedAt(usedAt).
		Save(ctx)
	if err != nil {
		return err
	}
	if affected == 0 {
		return service.ErrAPIKeyNotFound
	}
	return nil
}

// IncrementRateLimitUsage atomically increments all rate limit usage counters and initializes
// window start times via COALESCE if not already set.
func (r *apiKeyRepository) IncrementRateLimitUsage(ctx context.Context, id int64, cost float64) error {
	_, err := r.sql.ExecContext(ctx, `
		UPDATE api_keys SET
			usage_5h = CASE WHEN window_5h_start IS NOT NULL AND window_5h_start + INTERVAL '5 hours' <= NOW() THEN $1 ELSE usage_5h + $1 END,
			usage_1d = CASE WHEN window_1d_start IS NOT NULL AND window_1d_start + INTERVAL '24 hours' <= NOW() THEN $1 ELSE usage_1d + $1 END,
			usage_7d = CASE WHEN window_7d_start IS NOT NULL AND window_7d_start + INTERVAL '7 days' <= NOW() THEN $1 ELSE usage_7d + $1 END,
			window_5h_start = CASE WHEN window_5h_start IS NULL OR window_5h_start + INTERVAL '5 hours' <= NOW() THEN NOW() ELSE window_5h_start END,
			window_1d_start = CASE WHEN window_1d_start IS NULL OR window_1d_start + INTERVAL '24 hours' <= NOW() THEN date_trunc('day', NOW()) ELSE window_1d_start END,
			window_7d_start = CASE WHEN window_7d_start IS NULL OR window_7d_start + INTERVAL '7 days' <= NOW() THEN date_trunc('day', NOW()) ELSE window_7d_start END,
			updated_at = NOW()
		WHERE id = $2 AND deleted_at IS NULL`,
		cost, id)
	return err
}

// ResetRateLimitWindows resets expired rate limit windows atomically.
func (r *apiKeyRepository) ResetRateLimitWindows(ctx context.Context, id int64) error {
	_, err := r.sql.ExecContext(ctx, `
		UPDATE api_keys SET
			usage_5h = CASE WHEN window_5h_start IS NOT NULL AND window_5h_start + INTERVAL '5 hours' <= NOW() THEN 0 ELSE usage_5h END,
			window_5h_start = CASE WHEN window_5h_start IS NOT NULL AND window_5h_start + INTERVAL '5 hours' <= NOW() THEN NOW() ELSE window_5h_start END,
			usage_1d = CASE WHEN window_1d_start IS NOT NULL AND window_1d_start + INTERVAL '24 hours' <= NOW() THEN 0 ELSE usage_1d END,
			window_1d_start = CASE WHEN window_1d_start IS NOT NULL AND window_1d_start + INTERVAL '24 hours' <= NOW() THEN date_trunc('day', NOW()) ELSE window_1d_start END,
			usage_7d = CASE WHEN window_7d_start IS NOT NULL AND window_7d_start + INTERVAL '7 days' <= NOW() THEN 0 ELSE usage_7d END,
			window_7d_start = CASE WHEN window_7d_start IS NOT NULL AND window_7d_start + INTERVAL '7 days' <= NOW() THEN date_trunc('day', NOW()) ELSE window_7d_start END,
			updated_at = NOW()
		WHERE id = $1 AND deleted_at IS NULL`,
		id)
	return err
}

// GetRateLimitData returns the current rate limit usage and window start times for an API key.
func (r *apiKeyRepository) GetRateLimitData(ctx context.Context, id int64) (result *service.APIKeyRateLimitData, err error) {
	rows, err := r.sql.QueryContext(ctx, `
		SELECT quota_used, usage_5h, usage_1d, usage_7d, window_5h_start, window_1d_start, window_7d_start
		FROM api_keys
		WHERE id = $1 AND deleted_at IS NULL`,
		id)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			err = closeErr
		}
	}()
	if !rows.Next() {
		return nil, service.ErrAPIKeyNotFound
	}
	data := &service.APIKeyRateLimitData{}
	if err := rows.Scan(&data.QuotaUsed, &data.Usage5h, &data.Usage1d, &data.Usage7d, &data.Window5hStart, &data.Window1dStart, &data.Window7dStart); err != nil {
		return nil, err
	}
	return data, rows.Err()
}

func apiKeyEntityToService(m *dbent.APIKey) *service.APIKey {
	if m == nil {
		return nil
	}
	rawKey := m.Key
	keyCipher := derefString(m.KeyCipher)
	// Dual-track recovery for server-managed keys (e.g. Web Chat):
	// if plaintext column is NULL and key_cipher is populated, decrypt transparently.
	if rawKey == "" && strings.TrimSpace(keyCipher) != "" {
		if plain, err := atrest.DecryptString(keyCipher); err == nil {
			rawKey = plain
		} else {
			slog.Warn("failed to decrypt managed api key cipher", "api_key_id", m.ID, "error", err)
		}
	}
	out := &service.APIKey{
		AnthropicCacheTTLMode:       m.AnthropicCacheTTLMode,
		ConcurrencyLimit:            m.ConcurrencyLimit,
		RoutingGroupIDs:             append([]int64{}, m.RoutingGroupIds...),
		ID:                          m.ID,
		TeamID:                      m.TeamID,
		UserID:                      m.UserID,
		Key:                         rawKey,
		KeyHash:                     m.KeyHash,
		KeyPrefix:                   m.KeyPrefix,
		KeyCipher:                   keyCipher,
		PreserveManagedSecret:       keyCipher != "",
		Name:                        m.Name,
		Status:                      m.Status,
		IPWhitelist:                 m.IPWhitelist,
		IPBlacklist:                 m.IPBlacklist,
		LastUsedAt:                  m.LastUsedAt,
		CreatedAt:                   m.CreatedAt,
		UpdatedAt:                   m.UpdatedAt,
		GroupID:                     m.GroupID,
		Quota:                       m.Quota,
		QuotaUsed:                   m.QuotaUsed,
		ExpiresAt:                   m.ExpiresAt,
		RateLimit5h:                 m.RateLimit5h,
		RateLimit1d:                 m.RateLimit1d,
		RateLimit7d:                 m.RateLimit7d,
		Usage5h:                     m.Usage5h,
		Usage1d:                     m.Usage1d,
		Usage7d:                     m.Usage7d,
		Window5hStart:               m.Window5hStart,
		Window1dStart:               m.Window1dStart,
		Window7dStart:               m.Window7dStart,
		DownstreamEnabled:           m.DownstreamEnabled,
		DownstreamSlug:              m.DownstreamSlug,
		DownstreamTitle:             m.DownstreamTitle,
		DownstreamUsername:          m.DownstreamUsername,
		DownstreamPasswordHash:      m.DownstreamPasswordHash,
		DownstreamCredentialVersion: m.DownstreamCredentialVersion,
		DownstreamRateMultiplier:    m.DownstreamRateMultiplier,
		DownstreamSince:             m.DownstreamSince,
	}
	if m.Edges.User != nil {
		out.User = userEntityToService(m.Edges.User)
		if allowed := m.Edges.User.Edges.AllowedGroups; len(allowed) > 0 {
			out.User.AllowedGroups = make([]int64, 0, len(allowed))
			for _, g := range allowed {
				if g != nil {
					out.User.AllowedGroups = append(out.User.AllowedGroups, g.ID)
				}
			}
		}
	}
	if m.Edges.Group != nil {
		out.Group = groupEntityToService(m.Edges.Group)
	}
	return out
}

func userEntityToService(u *dbent.User) *service.User {
	if u == nil {
		return nil
	}
	out := &service.User{
		ID:                         u.ID,
		Email:                      u.Email,
		Username:                   u.Username,
		Notes:                      u.Notes,
		PasswordHash:               u.PasswordHash,
		Role:                       u.Role,
		Balance:                    u.Balance,
		FrozenBalance:              u.FrozenBalance,
		Concurrency:                u.Concurrency,
		Status:                     u.Status,
		SignupSource:               u.SignupSource,
		LastLoginAt:                u.LastLoginAt,
		LastActiveAt:               u.LastActiveAt,
		TotpSecretEncrypted:        u.TotpSecretEncrypted,
		TotpEnabled:                u.TotpEnabled,
		TotpEnabledAt:              u.TotpEnabledAt,
		BalanceNotifyEnabled:       u.BalanceNotifyEnabled,
		RestrictPublicGroups:       u.RestrictPublicGroups,
		BalanceNotifyThresholdType: u.BalanceNotifyThresholdType,
		BalanceNotifyThreshold:     u.BalanceNotifyThreshold,
		TotalRecharged:             u.TotalRecharged,
		RPMLimit:                   u.RpmLimit,
		CreatedAt:                  u.CreatedAt,
		UpdatedAt:                  u.UpdatedAt,
		DeletedAt:                  u.DeletedAt,
	}
	// Parse extra emails JSON (supports both old []string and new []NotifyEmailEntry format)
	if u.BalanceNotifyExtraEmails != "" && u.BalanceNotifyExtraEmails != "[]" {
		out.BalanceNotifyExtraEmails = service.ParseNotifyEmails(u.BalanceNotifyExtraEmails)
	}
	return out
}

func groupEntityToService(g *dbent.Group) *service.Group {
	if g == nil {
		return nil
	}
	var modelPricing []service.ChannelModelPricing
	if len(g.ModelPricing) > 0 {
		if err := json.Unmarshal(g.ModelPricing, &modelPricing); err != nil {
			slog.Warn("group model_pricing unmarshal failed; falling back to channel/builtin pricing",
				"group_id", g.ID, "error", err)
			modelPricing = nil
		}
	}
	return &service.Group{
		SlowTTFTExemptUntil:             g.SlowTtftExemptUntil,
		ID:                              g.ID,
		Name:                            g.Name,
		Description:                     derefString(g.Description),
		I18n:                            g.I18n,
		Platform:                        g.Platform,
		RateMultiplier:                  g.RateMultiplier,
		LaunchedAt:                      g.LaunchedAt,
		LaunchRate:                      g.LaunchRate,
		IsExclusive:                     g.IsExclusive,
		Status:                          g.Status,
		Hydrated:                        true,
		DuplicateOperationID:            derefString(g.DuplicateOperationID),
		SubscriptionType:                g.SubscriptionType,
		DailyResetMode:                  service.NormalizeDailyResetMode(g.DailyResetMode),
		DailyLimitUSD:                   g.DailyLimitUsd,
		WeeklyLimitUSD:                  g.WeeklyLimitUsd,
		MonthlyLimitUSD:                 g.MonthlyLimitUsd,
		AllowImageGeneration:            g.AllowImageGeneration,
		AllowBatchImageGeneration:       g.AllowBatchImageGeneration,
		ImageCountBilling:               g.ImageCountBilling,
		ImageRateIndependent:            g.ImageRateIndependent,
		ImageRateMultiplier:             g.ImageRateMultiplier,
		ImagePrice1K:                    g.ImagePrice1k,
		ImagePrice2K:                    g.ImagePrice2k,
		ImagePrice4K:                    g.ImagePrice4k,
		BatchImageDiscountMultiplier:    g.BatchImageDiscountMultiplier,
		BatchImageHoldMultiplier:        g.BatchImageHoldMultiplier,
		VideoRateIndependent:            g.VideoRateIndependent,
		VideoRateMultiplier:             g.VideoRateMultiplier,
		VideoPrice480P:                  g.VideoPrice480p,
		VideoPrice720P:                  g.VideoPrice720p,
		VideoPrice1080P:                 g.VideoPrice1080p,
		VideoModelPrices:                service.NormalizeVideoModelPrices(g.VideoModelPrices),
		ChatModelPolicies:               service.CloneChatModelPolicies(g.ChatModelPolicies),
		WebSearchPricePerCall:           g.WebSearchPricePerCall,
		SearchPricePer1k:                g.SearchPricePer1k,
		AudioRealtimePricePerMin:        g.AudioRealtimePricePerMin,
		AudioTTSPricePerMillionChars:    g.AudioTtsPricePerMillionChars,
		AudioSTTPricePerHour:            g.AudioSttPricePerHour,
		GrokModerationRefusalPrice:      g.GrokModerationRefusalPrice,
		LongContextPricingEnabled:       g.LongContextPricingEnabled,
		ModelPricing:                    modelPricing,
		DefaultValidityDays:             g.DefaultValidityDays,
		ClaudeCodeOnly:                  g.ClaudeCodeOnly,
		FallbackGroupID:                 g.FallbackGroupID,
		FallbackGroupIDOnInvalidRequest: g.FallbackGroupIDOnInvalidRequest,
		ModelRouting:                    g.ModelRouting,
		ModelRoutingEnabled:             g.ModelRoutingEnabled,
		MCPXMLInject:                    g.McpXMLInject,
		SupportedModelScopes:            g.SupportedModelScopes,
		SortOrder:                       g.SortOrder,
		AllowMessagesDispatch:           g.AllowMessagesDispatch,
		AllowLive:                       g.AllowLive,
		ForceOpenAIFast:                 g.ForceOpenaiFast,
		ForceOpenAIUltrafast:            g.ForceOpenaiUltrafast,
		FreeOpenAIFast:                  g.FreeOpenaiFast,
		FreeOpenAIUltrafast:             g.FreeOpenaiUltrafast,
		RequireOAuthOnly:                g.RequireOauthOnly,
		RequirePrivacySet:               g.RequirePrivacySet,
		DefaultMappedModel:              g.DefaultMappedModel,
		MessagesDispatchModelConfig:     g.MessagesDispatchModelConfig,
		ModelAllowlist:                  service.GroupModelAllowlistFromDomain(g.ModelAllowlist),
		CodexModelsManifestConfig:       g.CodexModelsManifestConfig,
		RPMLimit:                        g.RpmLimit,
		MaxReasoningEffort:              g.MaxReasoningEffort,
		MaxReasoningEffortOverLimit:     g.MaxReasoningEffortOverLimit,
		ReasoningEffortMappings:         g.ReasoningEffortMappings,
		PeakRateEnabled:                 g.PeakRateEnabled,
		PeakStart:                       g.PeakStart,
		PeakEnd:                         g.PeakEnd,
		PeakRateMultiplier:              g.PeakRateMultiplier,
		ProfitControlEnabled:            g.ProfitControlEnabled,
		ProfitMinMargin:                 g.ProfitMinMargin,
		ProfitSafetyBuffer:              g.ProfitSafetyBuffer,
		CreatedAt:                       g.CreatedAt,
		UpdatedAt:                       g.UpdatedAt,
	}
}

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func (r *apiKeyRepository) LoadTeamAuthContext(ctx context.Context, key *service.APIKey) error {
	if r == nil || r.sql == nil || key == nil || key.TeamID == nil || *key.TeamID <= 0 {
		return nil
	}
	key.Team = nil
	key.TeamMember = nil
	var (
		teamID          int64
		teamName        string
		teamStatus      string
		ownerUserID     int64
		balance         float64
		dailyLimit      sql.NullFloat64
		dailyUsage      float64
		dailyWinStart   sql.NullTime
		monthlyLimit    sql.NullFloat64
		monthlyUsage    float64
		monthlyWinStart sql.NullTime

		memberID         sql.NullInt64
		memberRole       sql.NullString
		memberStatus     sql.NullString
		memberQuotaLimit sql.NullFloat64
		memberQuotaUsed  sql.NullFloat64
	)
	err := scanSingleRow(ctx, r.sql, `
		SELECT
			t.id, t.name, t.status, t.owner_user_id,
			t.balance::double precision,
			t.daily_limit_usd::double precision, t.daily_usage_usd::double precision, t.daily_window_start,
			t.monthly_limit_usd::double precision, t.monthly_usage_usd::double precision, t.monthly_window_start,
			tm.id, tm.role, tm.status,
			tm.quota_limit::double precision, tm.quota_used::double precision
		FROM teams t
		LEFT JOIN team_members tm
			ON tm.team_id = t.id AND tm.user_id = $2 AND tm.deleted_at IS NULL
		WHERE t.id = $1 AND t.deleted_at IS NULL
	`, []any{*key.TeamID, key.UserID},
		&teamID, &teamName, &teamStatus, &ownerUserID,
		&balance,
		&dailyLimit, &dailyUsage, &dailyWinStart,
		&monthlyLimit, &monthlyUsage, &monthlyWinStart,
		&memberID, &memberRole, &memberStatus,
		&memberQuotaLimit, &memberQuotaUsed,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return fmt.Errorf("load team auth context: %w", err)
	}
	teamCtx := &service.APIKeyTeamContext{
		ID:              teamID,
		Name:            teamName,
		Status:          teamStatus,
		OwnerUserID:     ownerUserID,
		Balance:         balance,
		DailyUsageUSD:   dailyUsage,
		MonthlyUsageUSD: monthlyUsage,
	}
	if dailyLimit.Valid {
		v := dailyLimit.Float64
		teamCtx.DailyLimitUSD = &v
	}
	if dailyWinStart.Valid {
		t := dailyWinStart.Time
		teamCtx.DailyWindowStart = &t
	}
	if monthlyLimit.Valid {
		v := monthlyLimit.Float64
		teamCtx.MonthlyLimitUSD = &v
	}
	if monthlyWinStart.Valid {
		t := monthlyWinStart.Time
		teamCtx.MonthlyWindowStart = &t
	}
	key.Team = teamCtx
	if memberID.Valid {
		key.TeamMember = &service.APIKeyTeamMemberContext{
			ID:         memberID.Int64,
			Role:       memberRole.String,
			Status:     memberStatus.String,
			QuotaLimit: memberQuotaLimit.Float64,
			QuotaUsed:  memberQuotaUsed.Float64,
		}
	}
	return nil
}

func (r *apiKeyRepository) apiKeyListByTeamIDQuery(teamID int64, onlyUserID *int64, filters service.APIKeyListFilters) *dbent.APIKeyQuery {
	q := r.activeQuery().Where(apikey.TeamIDEQ(teamID))
	if onlyUserID != nil && *onlyUserID > 0 {
		q = q.Where(apikey.UserIDEQ(*onlyUserID))
	}
	if filters.Search != "" {
		q = q.Where(apikey.Or(
			apikey.NameContainsFold(filters.Search),
			apikey.KeyContainsFold(filters.Search),
			apikey.KeyPrefixContainsFold(filters.Search),
		))
	}
	if filters.Status != "" {
		q = q.Where(apikey.StatusEQ(filters.Status))
	}
	if filters.GroupID != nil {
		if *filters.GroupID == 0 {
			q = q.Where(apikey.GroupIDIsNil())
		} else {
			q = q.Where(apikey.GroupIDEQ(*filters.GroupID))
		}
	}
	return q
}

func (r *apiKeyRepository) ListByTeamID(
	ctx context.Context,
	teamID int64,
	onlyUserID *int64,
	params pagination.PaginationParams,
	filters service.APIKeyListFilters,
) ([]service.APIKey, *pagination.PaginationResult, error) {
	q := r.apiKeyListByTeamIDQuery(teamID, onlyUserID, filters)

	total, err := q.Count(ctx)
	if err != nil {
		return nil, nil, err
	}

	keysQuery := q.
		WithUser().
		WithGroup().
		Offset(params.Offset()).
		Limit(params.Limit())
	for _, order := range apiKeyListOrder(params) {
		keysQuery = keysQuery.Order(order)
	}

	keys, err := keysQuery.All(ctx)
	if err != nil {
		return nil, nil, err
	}

	outKeys := make([]service.APIKey, 0, len(keys))
	for i := range keys {
		outKeys = append(outKeys, *apiKeyEntityToService(keys[i]))
	}
	if err := r.attachLastUsedIPs(ctx, outKeys); err != nil {
		return nil, nil, err
	}

	return outKeys, paginationResultFromTotal(int64(total), params), nil
}

func (r *apiKeyRepository) CountActiveByTeamID(ctx context.Context, teamID int64) (int64, error) {
	count, err := r.activeQuery().
		Where(apikey.TeamIDEQ(teamID), apikey.StatusNEQ(service.StatusAPIKeyDisabled)).
		Count(ctx)
	return int64(count), err
}

func (r *apiKeyRepository) DisableTeamKeysByTeamID(ctx context.Context, teamID int64) error {
	return r.DisableTeamKeysByTeamIDTx(ctx, nil, teamID)
}

func (r *apiKeyRepository) DisableTeamKeysByTeamIDTx(ctx context.Context, tx *sql.Tx, teamID int64) error {
	if teamID <= 0 {
		return nil
	}
	exec := r.sql
	if tx != nil {
		exec = tx
	}
	if exec == nil {
		_, err := r.client.APIKey.Update().
			Where(apikey.TeamIDEQ(teamID), apikey.DeletedAtIsNil(), apikey.StatusNEQ(service.StatusAPIKeyDisabled)).
			SetStatus(service.StatusAPIKeyDisabled).
			SetUpdatedAt(time.Now()).
			Save(ctx)
		return err
	}
	_, err := exec.ExecContext(ctx, `
		UPDATE api_keys
		   SET status = $1, updated_at = NOW()
		 WHERE team_id = $2 AND deleted_at IS NULL AND status <> $1
	`, service.StatusAPIKeyDisabled, teamID)
	return err
}

func (r *apiKeyRepository) DisableTeamKeysByTeamAndUserID(ctx context.Context, teamID, userID int64) error {
	return r.DisableTeamKeysByTeamAndUserIDTx(ctx, nil, teamID, userID)
}

func (r *apiKeyRepository) DisableTeamKeysByTeamAndUserIDTx(ctx context.Context, tx *sql.Tx, teamID, userID int64) error {
	if teamID <= 0 || userID <= 0 {
		return nil
	}
	exec := r.sql
	if tx != nil {
		exec = tx
	}
	if exec == nil {
		_, err := r.client.APIKey.Update().
			Where(apikey.TeamIDEQ(teamID), apikey.UserIDEQ(userID), apikey.DeletedAtIsNil(), apikey.StatusNEQ(service.StatusAPIKeyDisabled)).
			SetStatus(service.StatusAPIKeyDisabled).
			SetUpdatedAt(time.Now()).
			Save(ctx)
		return err
	}
	_, err := exec.ExecContext(ctx, `
		UPDATE api_keys
		   SET status = $1, updated_at = NOW()
		 WHERE team_id = $2 AND user_id = $3 AND deleted_at IS NULL AND status <> $1
	`, service.StatusAPIKeyDisabled, teamID, userID)
	return err
}

func (r *apiKeyRepository) ListKeyHashesByTeamID(ctx context.Context, teamID int64) ([]string, error) {
	return r.listTeamCacheKeys(ctx, teamID, 0)
}

func (r *apiKeyRepository) ListKeyHashesByTeamAndUserID(ctx context.Context, teamID, userID int64) ([]string, error) {
	return r.listTeamCacheKeys(ctx, teamID, userID)
}

func (r *apiKeyRepository) listTeamCacheKeys(ctx context.Context, teamID, userID int64) ([]string, error) {
	q := r.activeQuery().Where(apikey.TeamIDEQ(teamID))
	if userID > 0 {
		q.Where(apikey.UserIDEQ(userID))
	}
	rows, err := q.Select(apikey.FieldKeyHash, apikey.FieldKey).All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		if row.KeyHash != "" {
			out = append(out, row.KeyHash)
		} else if row.Key != "" {
			out = append(out, fmt.Sprintf("%x", sha256.Sum256([]byte(row.Key))))
		}
	}
	return out, nil
}
