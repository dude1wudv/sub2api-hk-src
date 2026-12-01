//go:build integration

package repository

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/stretchr/testify/require"
)

func TestCharityAccountStorage(t *testing.T) {
	ctx := context.Background()
	repo := &charityRepository{db: integrationDB}
	settings, err := repo.GetSettings(ctx)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := repo.UpdateSettings(ctx, settings)
		require.NoError(t, err)
		_, err = integrationDB.ExecContext(ctx, `UPDATE charity_pool_settings SET updated_at = $1 WHERE id = 1`, settings.UpdatedAt)
		require.NoError(t, err)
	})
	enabled := *settings
	enabled.Enabled = true
	enabled.PerAccountDailyLimitUSD = 5
	enabled.PerAccountMaxConcurrency = 2
	enabled.PerAccountRPMLimit = 20
	enabled.MinGitHubAccountAgeDays = 30
	storedSettings, err := repo.UpdateSettings(ctx, &enabled)
	require.NoError(t, err)
	require.Equal(t, 30, storedSettings.MinGitHubAccountAgeDays)
	require.False(t, storedSettings.AutoRotateDaily)

	unique := time.Now().UnixNano()
	label := fmt.Sprintf("charity-storage-%d", unique)
	user := mustCreateUser(t, integrationEntClient, &service.User{Email: label + "@example.test"})
	t.Cleanup(func() {
		// Deleting the fixture user also deletes all current and expired fixture API keys.
		_, err := integrationDB.ExecContext(ctx, `DELETE FROM users WHERE id = $1`, user.ID)
		require.NoError(t, err)
	})
	group := mustCreateGroup(t, integrationEntClient, &service.Group{Name: label})
	t.Cleanup(func() {
		// Group deletion cascades to its charity enrollment and remaining key bindings.
		_, err := integrationDB.ExecContext(ctx, `DELETE FROM groups WHERE id = $1`, group.ID)
		require.NoError(t, err)
	})
	disabledGroup := mustCreateGroup(t, integrationEntClient, &service.Group{Name: label + "-disabled"})
	t.Cleanup(func() {
		_, err := integrationDB.ExecContext(ctx, `DELETE FROM groups WHERE id = $1`, disabledGroup.ID)
		require.NoError(t, err)
	})
	enrollment, err := repo.CreateGroup(ctx, &service.CharityGroup{GroupID: group.ID, Enabled: true})
	require.NoError(t, err)
	_, err = repo.CreateGroup(ctx, &service.CharityGroup{GroupID: disabledGroup.ID})
	require.NoError(t, err)

	profile := service.CharityGitHubProfile{UserID: unique, Login: label, Email: "github-" + user.Email, CreatedAt: time.Now().AddDate(-1, 0, 0).Truncate(time.Second)}
	account, err := repo.UpsertAccount(ctx, profile, "192.0.2.18")
	require.NoError(t, err)
	t.Cleanup(func() {
		// The ledger references the account without ON DELETE CASCADE.
		_, err := integrationDB.ExecContext(ctx, `DELETE FROM charity_daily_account_usage WHERE charity_account_id = $1`, account.ID)
		require.NoError(t, err)
		_, err = integrationDB.ExecContext(ctx, `DELETE FROM charity_accounts WHERE id = $1`, account.ID)
		require.NoError(t, err)
	})
	require.False(t, account.CreatedAt.IsZero())
	require.True(t, account.GitHubCreatedAt.Equal(profile.CreatedAt))
	profile.Login += "-renamed"
	profile.CreatedAt = time.Time{}
	renamed, err := repo.UpsertAccount(ctx, profile, "2001:db8::18")
	require.NoError(t, err)
	require.Equal(t, account.ID, renamed.ID)
	require.Equal(t, profile.Login, renamed.GitHubLogin)
	require.Equal(t, "2001:db8::18", renamed.LastLoginIP)
	require.True(t, account.CreatedAt.Equal(renamed.CreatedAt))
	require.True(t, account.GitHubCreatedAt.Equal(renamed.GitHubCreatedAt))
	missingBinding, err := repo.GetAccountKeyBindingByAPIKeyID(ctx, 0)
	require.NoError(t, err)
	require.Nil(t, missingBinding)

	baseRaw := "charity-test-" + label
	_, _, err = repo.IssueAccountKey(ctx, account.ID, group.ID, user.ID, baseRaw, true)
	require.ErrorIs(t, err, service.ErrCharityKeyRevoked)
	_, _, err = repo.IssueAccountKey(ctx, account.ID, disabledGroup.ID, user.ID, baseRaw, false)
	require.ErrorIs(t, err, service.ErrCharityGroupDisabled)
	_, err = integrationDB.ExecContext(ctx, `UPDATE groups SET status = 'disabled' WHERE id = $1`, group.ID)
	require.NoError(t, err)
	_, _, err = repo.IssueAccountKey(ctx, account.ID, group.ID, user.ID, baseRaw, false)
	require.ErrorIs(t, err, service.ErrCharityGroupDisabled)
	_, err = integrationDB.ExecContext(ctx, `UPDATE groups SET status = 'active' WHERE id = $1`, group.ID)
	require.NoError(t, err)
	_, _, err = repo.IssueAccountKey(ctx, account.ID, group.ID+1000000000, user.ID, baseRaw, false)
	require.ErrorIs(t, err, service.ErrCharityGroupNotFound)
	_, _, err = repo.IssueAccountKey(ctx, account.ID+1000000000, group.ID, user.ID, baseRaw, false)
	require.ErrorIs(t, err, service.ErrCharityAccountNotFound)

	type claim struct {
		key     *service.CharityAccountKey
		revoked string
		err     error
	}
	const contenders = 8
	results := make(chan claim, contenders)
	for i := range contenders {
		go func() {
			key, revoked, err := repo.IssueAccountKey(ctx, account.ID, group.ID, user.ID, fmt.Sprintf("%s-%d", baseRaw, i), false)
			results <- claim{key, revoked, err}
		}()
	}
	var issued *service.CharityAccountKey
	for range contenders {
		result := <-results
		require.NoError(t, result.err)
		require.Empty(t, result.revoked)
		if issued == nil {
			issued = result.key
		}
		require.Equal(t, issued.APIKeyID, result.key.APIKeyID)
	}
	var keyRows int
	require.NoError(t, integrationDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM api_keys WHERE user_id = $1`, user.ID).Scan(&keyRows))
	require.Equal(t, 1, keyRows)

	_, _, err = repo.IssueAccountKey(ctx, account.ID, group.ID, user.ID, issued.APIKey, true)
	require.ErrorIs(t, err, service.ErrAPIKeyExists)
	binding, err := repo.GetAccountKeyBindingByAPIKeyID(ctx, issued.APIKeyID)
	require.NoError(t, err)
	require.Equal(t, account.ID, binding.Account.ID)
	require.Equal(t, issued.APIKey, binding.APIKey)

	reset, revoked, err := repo.IssueAccountKey(ctx, account.ID, group.ID, user.ID, baseRaw+"-reset", true)
	require.NoError(t, err)
	require.Equal(t, issued.APIKey, revoked)
	require.NotEqual(t, issued.APIKeyID, reset.APIKeyID)
	var resetCreatedAt time.Time
	require.NoError(t, integrationDB.QueryRowContext(ctx, `SELECT created_at FROM api_keys WHERE id = $1`, reset.APIKeyID).Scan(&resetCreatedAt))
	require.True(t, reset.CreatedAt.Equal(resetCreatedAt))
	requireCharityTestKeyExpired(t, ctx, repo, issued.APIKeyID)

	day := "2042-09-12"
	usage, err := repo.GetDailyAccountUsage(ctx, day, account.ID)
	require.NoError(t, err)
	require.Zero(t, usage.RequestCount)
	_, err = integrationDB.ExecContext(ctx, `
		INSERT INTO charity_daily_account_usage (usage_date, charity_account_id, total_cost_usd, request_count, total_tokens)
		VALUES ($1, $2, 1.25, 3, 100)`, day, account.ID)
	require.NoError(t, err)

	zero := 0
	override := 7.5
	banTx, err := integrationDB.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer banTx.Rollback()
	var banPID int
	require.NoError(t, banTx.QueryRowContext(ctx, "SELECT pg_backend_pid()").Scan(&banPID))
	_, err = banTx.ExecContext(ctx, `UPDATE charity_accounts SET status = 'banned' WHERE id = $1`, account.ID)
	require.NoError(t, err)
	issueCtx, cancelIssue := context.WithTimeout(ctx, 10*time.Second)
	defer cancelIssue()
	banResult := make(chan error, 1)
	go func() {
		_, _, err := repo.IssueAccountKey(issueCtx, account.ID, group.ID, user.ID, baseRaw+"-concurrent-ban", true)
		banResult <- err
	}()
	requireCharityTestBlockedBy(t, issueCtx, banPID)
	require.NoError(t, banTx.Commit())
	require.ErrorIs(t, <-banResult, service.ErrCharityAccountBanned)

	updated, err := repo.UpdateAccount(ctx, account.ID, &service.UpdateCharityAccountInput{
		Status: service.CharityAccountBanned, BanReason: "test", BypassAgeCheck: true,
		DailyLimitUSDOverride: &override, RPMLimitOverride: &zero,
	})
	require.NoError(t, err)
	require.Equal(t, service.CharityAccountBanned, updated.Status)
	_, _, err = repo.IssueAccountKey(ctx, account.ID, group.ID, user.ID, baseRaw+"-banned", true)
	require.ErrorIs(t, err, service.ErrCharityAccountBanned)
	items, total, err := repo.ListAccounts(ctx, service.CharityAccountFilter{Search: profile.Email, Status: service.CharityAccountBanned}, day)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, items, 1)
	require.Equal(t, 7.5, items[0].DailyLimitUSD)
	require.Equal(t, 2, items[0].MaxConcurrency)
	require.Zero(t, items[0].RPMLimit)
	require.Equal(t, 1.25, items[0].UsedTodayUSD)
	require.EqualValues(t, 3, items[0].RequestCountToday)
	require.EqualValues(t, 1, items[0].IssuedKeyCount)
	_, total, err = repo.ListAccounts(ctx, service.CharityAccountFilter{Search: profile.Login, Page: 2, PageSize: 1}, day)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	stats, err := repo.GetAccountStats(ctx, day)
	require.NoError(t, err)
	require.Positive(t, stats.TotalAccounts)
	require.Positive(t, stats.ActiveAccountsToday)
	require.Positive(t, stats.BannedAccounts)

	restored, err := repo.UpdateAccount(ctx, account.ID, &service.UpdateCharityAccountInput{Status: service.StatusActive})
	require.NoError(t, err)
	require.Nil(t, restored.DailyLimitUSDOverride)
	require.Nil(t, restored.RPMLimitOverride)

	// Hold the account row so that revoke acquires the settings lock before reset.
	revokeTx, err := integrationDB.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer revokeTx.Rollback()
	var revokeBlockerPID int
	require.NoError(t, revokeTx.QueryRowContext(ctx, `
		SELECT pg_backend_pid() FROM charity_accounts WHERE id = $1 FOR UPDATE`, account.ID).Scan(&revokeBlockerPID))
	revokeCtx, cancelRevoke := context.WithTimeout(ctx, 10*time.Second)
	defer cancelRevoke()
	type revocation struct {
		keys []string
		err  error
	}
	revokeResult := make(chan revocation, 1)
	go func() {
		keys, err := repo.RevokeAccountKeys(revokeCtx, account.ID)
		revokeResult <- revocation{keys, err}
	}()
	requireCharityTestBlockedBy(t, revokeCtx, revokeBlockerPID)
	resetResult := make(chan error, 1)
	go func() {
		_, _, err := repo.IssueAccountKey(revokeCtx, account.ID, group.ID, user.ID, baseRaw+"-concurrent-revoke", true)
		resetResult <- err
	}()
	require.NoError(t, revokeTx.Commit())
	result := <-revokeResult
	require.NoError(t, result.err)
	require.Equal(t, []string{reset.APIKey}, result.keys)
	require.ErrorIs(t, <-resetResult, service.ErrCharityKeyRevoked)
	requireCharityTestKeyExpired(t, ctx, repo, reset.APIKeyID)
	list, err := repo.ListAccountKeys(ctx, account.ID)
	require.NoError(t, err)
	require.Empty(t, list)

	last, _, err := repo.IssueAccountKey(ctx, account.ID, group.ID, user.ID, baseRaw+"-last", false)
	require.NoError(t, err)
	savedGroup, err := repo.GetGroupByID(ctx, enrollment.ID)
	require.NoError(t, err)
	require.EqualValues(t, 1, savedGroup.IssuedKeyCount)
	keys, err := repo.RemoveGroupWithKeys(ctx, enrollment.ID)
	require.NoError(t, err)
	require.Equal(t, []string{last.APIKey}, keys)
	requireCharityTestKeyExpired(t, ctx, repo, last.APIKeyID)
	usage, err = repo.GetDailyAccountUsage(ctx, day, account.ID)
	require.NoError(t, err)
	require.Equal(t, 1.25, usage.TotalCostUSD)
	require.EqualValues(t, 100, usage.TotalTokens)
}

func requireCharityTestBlockedBy(t *testing.T, ctx context.Context, pid int) {
	t.Helper()
	require.Eventually(t, func() bool {
		var waiting bool
		err := integrationDB.QueryRowContext(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM pg_stat_activity
				WHERE datname = current_database() AND $1 = ANY(pg_blocking_pids(pid))
			)`, pid).Scan(&waiting)
		return err == nil && waiting
	}, 5*time.Second, 20*time.Millisecond)
}

func requireCharityTestKeyExpired(t *testing.T, ctx context.Context, repo *charityRepository, apiKeyID int64) {
	t.Helper()
	binding, err := repo.GetAccountKeyBindingByAPIKeyID(ctx, apiKeyID)
	require.NoError(t, err)
	require.Nil(t, binding)
	var status string
	require.NoError(t, repo.db.QueryRowContext(ctx, `SELECT status FROM api_keys WHERE id = $1`, apiKeyID).Scan(&status))
	require.Equal(t, service.StatusExpired, status)
}

func TestCharityAccountMigrationRetainsLegacyLedger(t *testing.T) {
	ctx := context.Background()
	tx, err := integrationDB.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer tx.Rollback()
	revision, err := migrations.FS.ReadFile("358_charity_github_accounts.sql")
	require.NoError(t, err)

	label := fmt.Sprintf("charity-legacy-%d", time.Now().UnixNano())
	var uid, gid, legacyKeyID int64
	require.NoError(t, tx.QueryRowContext(ctx, `INSERT INTO users (email, password_hash) VALUES ($1, 'test') RETURNING id`, label+"@example.test").Scan(&uid))
	require.NoError(t, tx.QueryRowContext(ctx, `INSERT INTO groups (name) VALUES ($1) RETURNING id`, label).Scan(&gid))
	require.NoError(t, tx.QueryRowContext(ctx, `INSERT INTO api_keys (user_id, group_id, key, name) VALUES ($1, $2, $3, 'test') RETURNING id`, uid, gid, label).Scan(&legacyKeyID))
	_, err = tx.ExecContext(ctx, `INSERT INTO charity_groups (group_id, active_api_key_id) VALUES ($1, $2)`, gid, legacyKeyID)
	require.NoError(t, err)
	_, err = tx.ExecContext(ctx, `INSERT INTO charity_daily_group_usage (usage_date, group_id, total_cost_usd) VALUES (DATE '2042-09-12', $1, 3.25)`, gid)
	require.NoError(t, err)

	for range 2 {
		_, err = tx.ExecContext(ctx, string(revision))
		require.NoError(t, err)
	}
	var status string
	var bindingCleared bool
	var cost float64
	require.NoError(t, tx.QueryRowContext(ctx, `SELECT status FROM api_keys WHERE id = $1`, legacyKeyID).Scan(&status))
	require.NoError(t, tx.QueryRowContext(ctx, `SELECT active_api_key_id IS NULL FROM charity_groups WHERE group_id = $1`, gid).Scan(&bindingCleared))
	require.NoError(t, tx.QueryRowContext(ctx, `SELECT total_cost_usd FROM charity_daily_group_usage WHERE group_id = $1`, gid).Scan(&cost))
	require.Equal(t, service.StatusExpired, status)
	require.True(t, bindingCleared)
	require.Equal(t, 3.25, cost)
}
