//go:build integration

package repository

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func createTeamDomainFixture(t *testing.T, balance float64) (int64, int64) {
	t.Helper()
	ctx := context.Background()
	owner := mustCreateUser(t, integrationEntClient, &service.User{Balance: balance})
	team, _, err := NewTeamRepository(integrationDB).CreateTeamAtomic(ctx, service.TeamCreateInput{
		OwnerUserID: owner.ID, Name: t.Name(), MaxMembers: 5, MaxAPIKeys: 1, AllowMemberKeyCreation: true,
	})
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := integrationDB.Exec(`DELETE FROM billing_balance_settlements WHERE team_id = $1`, team.ID)
		require.NoError(t, err)
		_, err = integrationDB.Exec(`DELETE FROM api_keys WHERE team_id = $1`, team.ID)
		require.NoError(t, err)
		_, err = integrationDB.Exec(`DELETE FROM teams WHERE id = $1`, team.ID)
		require.NoError(t, err)
		_, err = integrationDB.Exec(`DELETE FROM users WHERE id = $1`, owner.ID)
		require.NoError(t, err)
	})
	return team.ID, owner.ID
}

func TestTeamWalletConcurrentTransfers(t *testing.T) {
	for _, tc := range []struct {
		name       string
		withdraw   bool
		sameRef    bool
		wantTeam   string
		wantUser   string
		wantLedger int
		wantError  error
	}{
		{name: "deposit cannot overdraw personal wallet", wantTeam: "7.00000000", wantUser: "3.00000000", wantLedger: 1, wantError: service.ErrTeamUserInsufficientFunds},
		{name: "withdraw cannot overdraw team wallet", withdraw: true, wantTeam: "3.00000000", wantUser: "7.00000000", wantLedger: 2, wantError: service.ErrTeamInsufficientBalance},
		{name: "duplicate deposit is replayed", sameRef: true, wantTeam: "7.00000000", wantUser: "3.00000000", wantLedger: 1},
		{name: "duplicate withdrawal is replayed", withdraw: true, sameRef: true, wantTeam: "3.00000000", wantUser: "7.00000000", wantLedger: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			teamID, ownerID := createTeamDomainFixture(t, 10)
			repo := NewTeamRepository(integrationDB)
			transfer := repo.DepositToTeamAtomic
			if tc.withdraw {
				_, err := repo.DepositToTeamAtomic(ctx, teamID, ownerID, decimal.NewFromInt(10), "fund", "")
				require.NoError(t, err)
				transfer = repo.WithdrawFromTeamAtomic
			}

			type outcome struct {
				result *service.TeamWalletTransferResult
				err    error
			}
			start := make(chan struct{})
			outcomes := make(chan outcome, 2)
			for i := range 2 {
				ref := fmt.Sprintf("transfer-%d", i)
				if tc.sameRef {
					ref = "transfer"
				}
				go func() {
					<-start
					result, err := transfer(ctx, teamID, ownerID, decimal.NewFromInt(7), ref, "")
					outcomes <- outcome{result, err}
				}()
			}
			close(start)
			results := []outcome{<-outcomes, <-outcomes}
			var applied, replayed, rejected int
			for _, result := range results {
				switch {
				case result.err != nil:
					require.ErrorIs(t, result.err, tc.wantError)
					rejected++
				case result.result.IdempotentReplay:
					replayed++
				default:
					applied++
				}
			}
			require.Equal(t, 1, applied)
			if tc.sameRef {
				require.Equal(t, 1, replayed)
				require.Equal(t, results[0].result.Ledger.ID, results[1].result.Ledger.ID)
			} else {
				require.Equal(t, 1, rejected)
			}

			var teamBalance, userBalance string
			var ledgerCount int
			require.NoError(t, integrationDB.QueryRowContext(ctx, `
				SELECT t.balance::text, u.balance::text, (SELECT count(*) FROM team_wallet_ledger WHERE team_id = t.id)
				FROM teams t JOIN users u ON u.id = t.owner_user_id WHERE t.id = $1`, teamID,
			).Scan(&teamBalance, &userBalance, &ledgerCount))
			require.Equal(t, tc.wantTeam, teamBalance)
			require.Equal(t, tc.wantUser, userBalance)
			require.Equal(t, tc.wantLedger, ledgerCount)
		})
	}
}

func TestTeamWalletWithdrawalWaitsForUnsettledHold(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	teamID, ownerID := createTeamDomainFixture(t, 10)
	repo := NewTeamRepository(integrationDB)
	_, err := repo.DepositToTeamAtomic(ctx, teamID, ownerID, decimal.NewFromInt(10), "fund", "")
	require.NoError(t, err)

	tx, err := integrationDB.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer tx.Rollback()
	lockKey := teamBalanceWithdrawLockKey(teamID)
	_, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock_shared($1::bigint)`, lockKey)
	require.NoError(t, err)
	_, err = tx.ExecContext(ctx, `
		INSERT INTO billing_balance_settlements
			(request_id, api_key_id, request_fingerprint, authorization_fingerprint, user_id, team_id, hold_usd, status, expires_at)
		VALUES ($1, $2, '', 'hold', $2, $3, 4, 1, NOW() + INTERVAL '1 minute')`,
		fmt.Sprintf("team-wallet-hold-%d", teamID), ownerID, teamID)
	require.NoError(t, err)

	done := make(chan error, 1)
	go func() {
		_, err := repo.WithdrawFromTeamAtomic(ctx, teamID, ownerID, decimal.NewFromInt(7), "withdraw", "")
		done <- err
	}()
	require.Eventually(t, func() bool {
		var waiting bool
		err := integrationDB.QueryRowContext(ctx, `SELECT EXISTS (
			SELECT 1 FROM pg_locks
			WHERE locktype = 'advisory' AND NOT granted AND objsubid = 1
			AND classid::bigint = ($1::bigint >> 32) AND objid::bigint = ($1::bigint & 4294967295)
		)`, lockKey).Scan(&waiting)
		return err == nil && waiting
	}, 3*time.Second, 10*time.Millisecond)
	require.NoError(t, tx.Commit())
	require.ErrorIs(t, <-done, service.ErrTeamInsufficientBalance)
	result, err := repo.WithdrawFromTeamAtomic(ctx, teamID, ownerID, decimal.NewFromInt(6), "withdraw", "")
	require.NoError(t, err)
	require.Equal(t, float64(4), result.TeamBalance)
	remaining, err := (&teamRepository{db: integrationDB}).GetTeamEffectiveBalance(ctx, teamID)
	require.NoError(t, err)
	require.Zero(t, remaining)
}

func TestTeamWalletConcurrentUsageDedup(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	teamID, ownerID := createTeamDomainFixture(t, 10)
	_, err := NewTeamRepository(integrationDB).DepositToTeamAtomic(ctx, teamID, ownerID, decimal.NewFromInt(8), "fund", "")
	require.NoError(t, err)
	_, err = integrationDB.ExecContext(ctx, `UPDATE team_members SET quota_limit = 3 WHERE team_id = $1 AND user_id = $2`, teamID, ownerID)
	require.NoError(t, err)
	key := mustCreateApiKey(t, integrationEntClient, &service.APIKey{UserID: ownerID, Key: fmt.Sprintf("team-usage-%d", teamID), Name: "team usage"})
	_, err = integrationDB.ExecContext(ctx, `UPDATE api_keys SET team_id = $1 WHERE id = $2`, teamID, key.ID)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := integrationDB.Exec(`DELETE FROM usage_billing_dedup WHERE api_key_id = $1`, key.ID)
		require.NoError(t, err)
	})

	repo := NewUsageBillingRepository(integrationEntClient, integrationDB)
	type outcome struct {
		result *service.UsageBillingApplyResult
		err    error
	}
	start := make(chan struct{})
	outcomes := make(chan outcome, 4)
	for i := range 4 {
		go func() {
			<-start
			result, err := repo.Apply(ctx, &service.UsageBillingCommand{
				RequestID: fmt.Sprintf("team-usage-%d-%d", teamID, i/2), APIKeyID: key.ID, UserID: ownerID,
				TeamID: &teamID, BalanceCost: 1.5, TeamUsageActualCost: 1.5, TeamUsageTotalCost: 3,
				TeamUsageBucketDate: "2026-01-01", InputTokens: 2, OutputTokens: 3,
			})
			outcomes <- outcome{result, err}
		}()
	}
	close(start)
	var applied, quotaExhausted int
	for range 4 {
		got := <-outcomes
		require.NoError(t, got.err)
		if got.result.Applied {
			applied++
		}
		if got.result.TeamMemberQuotaExhausted {
			quotaExhausted++
		}
	}
	require.Equal(t, 2, applied)
	require.Equal(t, 1, quotaExhausted)
	var personal, balance, daily, monthly, quota, actual float64
	var requests, input, output int
	require.NoError(t, integrationDB.QueryRowContext(ctx, `
  SELECT u.balance, t.balance, t.daily_usage_usd, t.monthly_usage_usd, m.quota_used,
    d.actual_cost, d.requests, d.input_tokens, d.output_tokens
  FROM teams t
  JOIN team_members m ON m.team_id = t.id
  JOIN users u ON u.id = m.user_id
  JOIN team_usage_daily d ON d.team_id = t.id AND d.user_id = m.user_id
  WHERE t.id = $1 AND m.user_id = $2`, teamID, ownerID).Scan(&personal, &balance, &daily, &monthly, &quota, &actual, &requests, &input, &output))
	require.Equal(t, []float64{2, 5, 3, 3, 3, 3}, []float64{personal, balance, daily, monthly, quota, actual})
	require.Equal(t, []int{2, 4, 6}, []int{requests, input, output})
}
