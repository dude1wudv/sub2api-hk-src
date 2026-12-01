package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

const charityAccountColumns = `
	id, github_user_id, github_login, github_name, github_avatar_url, github_email, github_created_at,
	status, ban_reason, daily_limit_usd_override, max_concurrency_override, rpm_limit_override,
	bypass_age_check, notes, COALESCE(last_login_at, TIMESTAMPTZ '0001-01-01 00:00:00+00'),
	last_login_ip, created_at, updated_at`

type charityRowScanner interface {
	Scan(dest ...any) error
}

func scanCharityAccount(row charityRowScanner) (*service.CharityAccount, error) {
	var account service.CharityAccount
	err := row.Scan(charityAccountDest(&account)...)
	return &account, err
}

func charityAccountDest(account *service.CharityAccount) []any {
	return []any{
		&account.ID, &account.GitHubUserID, &account.GitHubLogin, &account.GitHubName,
		&account.GitHubAvatarURL, &account.GitHubEmail, &account.GitHubCreatedAt,
		&account.Status, &account.BanReason, &account.DailyLimitUSDOverride,
		&account.MaxConcurrencyOverride, &account.RPMLimitOverride, &account.BypassAgeCheck,
		&account.Notes, &account.LastLoginAt, &account.LastLoginIP, &account.CreatedAt, &account.UpdatedAt,
	}
}

func (r *charityRepository) UpsertAccount(ctx context.Context, profile service.CharityGitHubProfile, clientIP string) (*service.CharityAccount, error) {
	const query = `
		INSERT INTO charity_accounts (
			github_user_id, github_login, github_name, github_avatar_url, github_email,
			github_created_at, last_login_at, last_login_ip
		) VALUES ($1, $2, $3, $4, $5, $6, NOW(), $7)
		ON CONFLICT (github_user_id) DO UPDATE SET
			github_login = EXCLUDED.github_login,
			github_name = EXCLUDED.github_name,
			github_avatar_url = EXCLUDED.github_avatar_url,
			github_email = EXCLUDED.github_email,
			github_created_at = CASE
				WHEN EXCLUDED.github_created_at = TIMESTAMPTZ '0001-01-01 00:00:00+00'
				THEN charity_accounts.github_created_at
				ELSE EXCLUDED.github_created_at
			END,
			last_login_at = NOW(),
			last_login_ip = EXCLUDED.last_login_ip,
			updated_at = NOW()
		RETURNING ` + charityAccountColumns
	account, err := scanCharityAccount(r.db.QueryRowContext(ctx, query,
		profile.UserID, profile.Login, profile.Name, profile.AvatarURL, profile.Email,
		profile.CreatedAt, strings.TrimSpace(clientIP),
	))
	if err != nil {
		return nil, fmt.Errorf("upsert charity account: %w", err)
	}
	return account, nil
}

func (r *charityRepository) ListAccounts(ctx context.Context, filter service.CharityAccountFilter, usageDate string) ([]service.CharityAdminAccountItem, int64, error) {
	page := max(filter.Page, 1)
	pageSize := filter.PageSize
	if pageSize <= 0 {
		pageSize = 20
	}
	pageSize = min(pageSize, 100)
	search := strings.TrimSpace(filter.Search)
	pattern := "%" + escapeLikeWildcards(search) + "%"

	const filterSQL = `
		WHERE ($1 = '' OR status = $1)
		  AND ($2 = '' OR github_login ILIKE $3 OR github_name ILIKE $3
		       OR github_email ILIKE $3 OR github_user_id::text ILIKE $3)`
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = tx.Rollback() }()

	var total int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM charity_accounts `+filterSQL, filter.Status, search, pattern).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count charity accounts: %w", err)
	}
	items := make([]service.CharityAdminAccountItem, 0)
	if int64(page-1) > total/int64(pageSize) {
		return items, total, tx.Commit()
	}

	const query = `
		WITH account_page AS (
			SELECT ` + charityAccountColumns + `
			FROM charity_accounts ` + filterSQL + `
			ORDER BY id DESC LIMIT $5 OFFSET $6
		)
		SELECT account_page.*,
			COALESCE(account_page.daily_limit_usd_override, settings.per_account_daily_limit_usd, 5),
			COALESCE(account_page.max_concurrency_override, settings.per_account_max_concurrency, 2),
			COALESCE(account_page.rpm_limit_override, settings.per_account_rpm_limit, 20),
			COALESCE(usage.total_cost_usd, 0), COALESCE(usage.request_count, 0), (
			SELECT COUNT(*)
			FROM charity_account_keys cak
			JOIN api_keys ak ON ak.id = cak.api_key_id
			WHERE cak.charity_account_id = account_page.id AND ak.deleted_at IS NULL
			  AND ak.status = 'active' AND (ak.expires_at IS NULL OR ak.expires_at > NOW())
		)
		FROM account_page
		LEFT JOIN charity_pool_settings settings ON settings.id = 1
		LEFT JOIN charity_daily_account_usage usage
			ON usage.charity_account_id = account_page.id AND usage.usage_date = $4::date
		ORDER BY account_page.id DESC`
	rows, err := tx.QueryContext(ctx, query, filter.Status, search, pattern, usageDate, pageSize, int64(page-1)*int64(pageSize))
	if err != nil {
		return nil, 0, fmt.Errorf("list charity accounts: %w", err)
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var item service.CharityAdminAccountItem
		dest := append(charityAccountDest(&item.CharityAccount), &item.DailyLimitUSD, &item.MaxConcurrency, &item.RPMLimit,
			&item.UsedTodayUSD, &item.RequestCountToday, &item.IssuedKeyCount)
		if err := rows.Scan(dest...); err != nil {
			return nil, 0, fmt.Errorf("scan charity account list: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if err := tx.Commit(); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *charityRepository) GetAccountStats(ctx context.Context, usageDate string) (service.CharityAccountStats, error) {
	const query = `
		SELECT COUNT(*), COUNT(*) FILTER (WHERE usage.request_count > 0), COUNT(*) FILTER (WHERE a.status = 'banned')
		FROM charity_accounts a
		LEFT JOIN charity_daily_account_usage usage
			ON usage.charity_account_id = a.id AND usage.usage_date = $1::date`
	var stats service.CharityAccountStats
	err := r.db.QueryRowContext(ctx, query, usageDate).Scan(&stats.TotalAccounts, &stats.ActiveAccountsToday, &stats.BannedAccounts)
	if err != nil {
		return stats, fmt.Errorf("get charity account stats: %w", err)
	}
	return stats, nil
}

func (r *charityRepository) UpdateAccount(ctx context.Context, id int64, input *service.UpdateCharityAccountInput) (*service.CharityAccount, error) {
	if input == nil {
		return r.GetAccountByID(ctx, id)
	}
	const query = `
		UPDATE charity_accounts
		SET status = COALESCE(NULLIF($2, ''), status),
			ban_reason = $3,
			daily_limit_usd_override = $4,
			max_concurrency_override = $5,
			rpm_limit_override = $6,
			bypass_age_check = $7,
			notes = $8,
			updated_at = NOW()
		WHERE id = $1
		RETURNING ` + charityAccountColumns
	account, err := scanCharityAccount(r.db.QueryRowContext(ctx, query,
		id, input.Status, strings.TrimSpace(input.BanReason), input.DailyLimitUSDOverride,
		input.MaxConcurrencyOverride, input.RPMLimitOverride, input.BypassAgeCheck, strings.TrimSpace(input.Notes),
	))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrCharityAccountNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("update charity account: %w", err)
	}
	return account, nil
}

const charityAccountKeyColumns = `
	cak.id, cak.charity_account_id, cak.group_id, cak.api_key_id, ak.key, ak.created_at, cak.updated_at`

const charityAccountKeySelect = `
	SELECT ` + charityAccountKeyColumns + `
	FROM charity_account_keys cak
	JOIN api_keys ak ON ak.id = cak.api_key_id`

func charityAccountKeyDest(key *service.CharityAccountKey) []any {
	return []any{&key.ID, &key.CharityAccountID, &key.GroupID, &key.APIKeyID, &key.APIKey, &key.CreatedAt, &key.UpdatedAt}
}

func scanCharityAccountKey(row charityRowScanner) (service.CharityAccountKey, error) {
	var key service.CharityAccountKey
	err := row.Scan(charityAccountKeyDest(&key)...)
	return key, err
}

func (r *charityRepository) ListAccountKeys(ctx context.Context, accountID int64) ([]service.CharityAccountKey, error) {
	if _, err := r.GetAccountByID(ctx, accountID); err != nil {
		return nil, err
	}
	rows, err := r.db.QueryContext(ctx, charityAccountKeySelect+`
		WHERE cak.charity_account_id = $1 AND ak.deleted_at IS NULL
		  AND ak.status = 'active' AND (ak.expires_at IS NULL OR ak.expires_at > NOW())
		ORDER BY cak.group_id`, accountID)
	if err != nil {
		return nil, fmt.Errorf("list charity account keys: %w", err)
	}
	defer func() { _ = rows.Close() }()

	keys := make([]service.CharityAccountKey, 0)
	for rows.Next() {
		key, err := scanCharityAccountKey(rows)
		if err != nil {
			return nil, fmt.Errorf("scan charity account key: %w", err)
		}
		keys = append(keys, key)
	}
	return keys, rows.Err()
}

func (r *charityRepository) GetAccountKeyBindingByAPIKeyID(ctx context.Context, apiKeyID int64) (*service.CharityAccountKeyBinding, error) {
	const query = `
		SELECT ` + charityAccountKeyColumns + `, account.*
		FROM charity_account_keys cak
		JOIN api_keys ak ON ak.id = cak.api_key_id
		CROSS JOIN LATERAL (
			SELECT ` + charityAccountColumns + ` FROM charity_accounts WHERE id = cak.charity_account_id
		) account
		WHERE cak.api_key_id = $1 AND ak.deleted_at IS NULL
		  AND ak.status = 'active' AND (ak.expires_at IS NULL OR ak.expires_at > NOW())`
	var binding service.CharityAccountKeyBinding
	dest := append(charityAccountKeyDest(&binding.CharityAccountKey), charityAccountDest(&binding.Account)...)
	err := r.db.QueryRowContext(ctx, query, apiKeyID).Scan(dest...)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get charity account key binding: %w", err)
	}
	return &binding, nil
}

func (r *charityRepository) GetDailyAccountUsage(ctx context.Context, usageDate string, accountID int64) (*service.CharityAccountDailyUsage, error) {
	const query = `
		SELECT COALESCE(usage.total_cost_usd, 0), COALESCE(usage.request_count, 0), COALESCE(usage.total_tokens, 0)
		FROM charity_accounts a
		LEFT JOIN charity_daily_account_usage usage
			ON usage.charity_account_id = a.id AND usage.usage_date = $1::date
		WHERE a.id = $2`
	item := &service.CharityAccountDailyUsage{UsageDate: usageDate, CharityAccountID: accountID}
	err := r.db.QueryRowContext(ctx, query, usageDate, accountID).Scan(&item.TotalCostUSD, &item.RequestCount, &item.TotalTokens)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrCharityAccountNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get charity daily account usage: %w", err)
	}
	return item, nil
}

func (r *charityRepository) GetAccountByID(ctx context.Context, id int64) (*service.CharityAccount, error) {
	account, err := scanCharityAccount(r.db.QueryRowContext(ctx, `SELECT `+charityAccountColumns+` FROM charity_accounts WHERE id = $1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrCharityAccountNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get charity account: %w", err)
	}
	return account, nil
}

// Key mutations always lock the singleton settings row before taking account or
// group locks. This orders claim, reset, revocation, and removal of a group.
func lockCharityKeySettings(ctx context.Context, tx *sql.Tx) (bool, error) {
	var enabled bool
	err := tx.QueryRowContext(ctx, `SELECT enabled FROM charity_pool_settings WHERE id = 1 FOR UPDATE`).Scan(&enabled)
	if errors.Is(err, sql.ErrNoRows) {
		return false, service.ErrCharityDisabled
	}
	return enabled, err
}

func lockCharityAccountStatus(ctx context.Context, tx *sql.Tx, accountID int64) (string, error) {
	var status string
	err := tx.QueryRowContext(ctx, `SELECT status FROM charity_accounts WHERE id = $1 FOR UPDATE`, accountID).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return "", service.ErrCharityAccountNotFound
	}
	return status, err
}

func checkCharityKeyGroup(ctx context.Context, tx *sql.Tx, groupID int64) error {
	const query = `
		SELECT cg.enabled, g.status
		FROM charity_groups cg
		JOIN groups g ON g.id = cg.group_id AND g.deleted_at IS NULL
		WHERE cg.group_id = $1
		FOR SHARE OF cg, g`
	var enabled bool
	var status string
	err := tx.QueryRowContext(ctx, query, groupID).Scan(&enabled, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return service.ErrCharityGroupNotFound
	}
	if err == nil && (!enabled || status != service.StatusActive) {
		return service.ErrCharityGroupDisabled
	}
	return err
}

func (r *charityRepository) IssueAccountKey(ctx context.Context, accountID, groupID, userID int64, rawKey string, reset bool) (*service.CharityAccountKey, string, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = tx.Rollback() }()

	enabled, err := lockCharityKeySettings(ctx, tx)
	if err != nil {
		return nil, "", err
	}
	status, err := lockCharityAccountStatus(ctx, tx, accountID)
	if err != nil {
		return nil, "", err
	}
	if status != service.StatusActive {
		return nil, "", service.ErrCharityAccountBanned
	}
	if err := checkCharityKeyGroup(ctx, tx, groupID); err != nil {
		return nil, "", err
	}
	if !enabled {
		return nil, "", service.ErrCharityDisabled
	}

	var currentID int64
	var usable bool
	const lookup = `
		SELECT ak.id, ak.deleted_at IS NULL AND ak.status = 'active' AND (ak.expires_at IS NULL OR ak.expires_at > NOW())
		FROM charity_account_keys cak JOIN api_keys ak ON ak.id = cak.api_key_id
		WHERE cak.charity_account_id = $1 AND cak.group_id = $2
		FOR UPDATE OF ak`
	err = tx.QueryRowContext(ctx, lookup, accountID, groupID).Scan(&currentID, &usable)
	if errors.Is(err, sql.ErrNoRows) {
		if reset {
			return nil, "", service.ErrCharityKeyRevoked
		}
	} else if err != nil {
		return nil, "", fmt.Errorf("lock existing charity key: %w", err)
	}

	var revokedKey string
	if reset || !usable {
		if currentID != 0 {
			const expire = `UPDATE api_keys SET status = 'expired', updated_at = NOW() WHERE id = $1 RETURNING key`
			if err := tx.QueryRowContext(ctx, expire, currentID).Scan(&revokedKey); err != nil {
				return nil, "", fmt.Errorf("expire previous charity key: %w", err)
			}
		}

		// The remaining API key fields use the same SQL defaults as Ent.
		const insertKey = `
			INSERT INTO api_keys (user_id, group_id, key, name, status)
			VALUES ($1, $2, $3, 'Charity API Key', 'active')
			RETURNING id`
		var apiKeyID int64
		if err := tx.QueryRowContext(ctx, insertKey, userID, groupID, rawKey).Scan(&apiKeyID); err != nil {
			if isUniqueViolation(err) {
				return nil, "", service.ErrAPIKeyExists
			}
			return nil, "", fmt.Errorf("insert charity api key: %w", err)
		}
		const bind = `
			INSERT INTO charity_account_keys (charity_account_id, group_id, api_key_id)
			VALUES ($1, $2, $3)
			ON CONFLICT (charity_account_id, group_id) DO UPDATE SET
				api_key_id = EXCLUDED.api_key_id, updated_at = NOW()`
		if _, err := tx.ExecContext(ctx, bind, accountID, groupID, apiKeyID); err != nil {
			return nil, "", fmt.Errorf("bind charity api key: %w", err)
		}
	}

	key, err := scanCharityAccountKey(tx.QueryRowContext(ctx, charityAccountKeySelect+`
		WHERE cak.charity_account_id = $1 AND cak.group_id = $2`, accountID, groupID))
	if err != nil {
		return nil, "", fmt.Errorf("read issued charity api key: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, "", err
	}
	return &key, revokedKey, nil
}

func expireCharityAccountKeys(ctx context.Context, tx *sql.Tx, predicate string, id int64) ([]string, error) {
	const expire = `
		UPDATE api_keys SET status = 'expired', updated_at = NOW()
		WHERE id IN (SELECT api_key_id FROM removed)
		RETURNING key`
	rows, err := tx.QueryContext(ctx, `
		WITH removed AS (
			DELETE FROM charity_account_keys WHERE `+predicate+` = $1 RETURNING api_key_id
		) `+expire, id)
	if err != nil {
		return nil, fmt.Errorf("expire charity account keys: %w", err)
	}
	defer func() { _ = rows.Close() }()

	keys := make([]string, 0)
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, err
		}
		keys = append(keys, key)
	}
	return keys, rows.Err()
}

func (r *charityRepository) RevokeAccountKeys(ctx context.Context, accountID int64) ([]string, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := lockCharityKeySettings(ctx, tx); err != nil {
		return nil, err
	}
	if _, err := lockCharityAccountStatus(ctx, tx, accountID); err != nil {
		return nil, err
	}
	keys, err := expireCharityAccountKeys(ctx, tx, "charity_account_id", accountID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return keys, nil
}

func (r *charityRepository) RemoveGroupWithKeys(ctx context.Context, charityGroupID int64) ([]string, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := lockCharityKeySettings(ctx, tx); err != nil {
		return nil, err
	}
	var groupID int64
	err = tx.QueryRowContext(ctx, `DELETE FROM charity_groups WHERE id = $1 RETURNING group_id`, charityGroupID).Scan(&groupID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrCharityGroupNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("remove charity group: %w", err)
	}
	keys, err := expireCharityAccountKeys(ctx, tx, "group_id", groupID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return keys, nil
}
