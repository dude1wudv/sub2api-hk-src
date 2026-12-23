//go:build unit

package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

const (
	balanceQueueInsertSQL = `(?s)INSERT INTO billing_balance_settlements \(\s*request_id,\s*api_key_id,\s*request_fingerprint,\s*user_id,\s*team_id,\s*amount_usd,\s*status\s*\)\s+VALUES \(\$1, \$2, \$3, \$4, \$5, \$6, \$7\)\s+ON CONFLICT \(request_id, api_key_id\) DO NOTHING\s+RETURNING status`
)

type noopSettlementRepo struct{}

func (noopSettlementRepo) FlushPendingBalanceSettlements(context.Context, int) ([]service.UsageBalanceSettlementResult, error) {
	return nil, nil
}

func (noopSettlementRepo) DeleteAppliedBalanceSettlements(context.Context, time.Time, int) (int64, error) {
	return 0, nil
}

// startSettlementConsumerForTest makes the process-wide consumer flag true so
// the repository takes the merge path. The no-op repo backend keeps the worker
// away from the sqlmock database.
func startSettlementConsumerForTest(t *testing.T) {
	t.Helper()
	worker := service.NewUsageBalanceSettlementWorker(noopSettlementRepo{})
	require.True(t, service.UsageBalanceSettlementConsumerRunning())
	t.Cleanup(worker.Stop)
}

func TestUsageBillingApply_MergeEnabledQueuesBalanceInsteadOfUpdatingIt(t *testing.T) {
	startSettlementConsumerForTest(t)
	ctx := context.Background()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	repo := &usageBillingRepository{db: db, mergeBalanceSettlement: true}

	cmd := &service.UsageBillingCommand{
		RequestID:   "req-merge-1",
		APIKeyID:    7,
		UserID:      42,
		AccountType: service.AccountTypeAPIKey,
		BalanceCost: 2.5,
	}

	expectDedupClaim(mock, "req-merge-1")
	mock.ExpectQuery(balanceQueueInsertSQL).
		WithArgs("req-merge-1", int64(7), sqlmock.AnyArg(), int64(42), sqlmock.AnyArg(), 2.5, service.BalanceSettlementPending).
		WillReturnRows(sqlmock.NewRows([]string{"status"}).AddRow(service.BalanceSettlementPending))
	mock.ExpectCommit()

	result, err := repo.Apply(ctx, cmd)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.True(t, result.Applied)
	require.True(t, result.BalanceSettlementDeferred)
	// The durable queue owns the deduction now: no synchronous balance is returned
	// and the users.balance UPDATE must not appear in this transaction.
	require.Nil(t, result.NewBalance)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUsageBillingApply_MergeDisabledKeepsSynchronousDeduction(t *testing.T) {
	ctx := context.Background()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	repo := &usageBillingRepository{db: db, mergeBalanceSettlement: false}

	cmd := &service.UsageBillingCommand{
		RequestID:   "req-legacy-1",
		APIKeyID:    7,
		UserID:      42,
		AccountType: service.AccountTypeAPIKey,
		BalanceCost: 2.5,
	}

	expectDedupClaim(mock, "req-legacy-1")
	mock.ExpectQuery(conditionalBalanceDeductSQL).
		WithArgs(2.5, int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"balance"}).AddRow(97.5))
	mock.ExpectCommit()

	result, err := repo.Apply(ctx, cmd)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.True(t, result.Applied)
	require.False(t, result.BalanceSettlementDeferred)
	require.NotNil(t, result.NewBalance)
	require.InDelta(t, 97.5, *result.NewBalance, 0.000001)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUsageBillingApply_MergeEnabledButNoConsumerFallsBackToSynchronousDeduction(t *testing.T) {
	// Make sure this process has no settlement consumer: stopping any worker clears
	// the process-wide flag. Starting and immediately stopping one establishes the
	// known-clean state even if another test left a worker running.
	stopWorker := service.NewUsageBalanceSettlementWorker(noopSettlementRepo{})
	stopWorker.Stop()
	require.False(t, service.UsageBalanceSettlementConsumerRunning())

	ctx := context.Background()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	repo := &usageBillingRepository{db: db, mergeBalanceSettlement: true}

	cmd := &service.UsageBillingCommand{
		RequestID:   "req-fallback-1",
		APIKeyID:    7,
		UserID:      42,
		AccountType: service.AccountTypeAPIKey,
		BalanceCost: 1.5,
	}

	expectDedupClaim(mock, "req-fallback-1")
	mock.ExpectQuery(conditionalBalanceDeductSQL).
		WithArgs(1.5, int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"balance"}).AddRow(8.5))
	expectEffectiveBalance(mock, "-0.00000001")
	mock.ExpectCommit()

	result, err := repo.Apply(ctx, cmd)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.True(t, result.Applied)
	require.False(t, result.BalanceSettlementDeferred)
	require.NotNil(t, result.NewBalance)
	require.Equal(t, -0.00000001, *result.NewBalance)
	require.True(t, result.BalanceOverdrafted)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUsageBillingApply_MergeQueueInsertMapsMissingUserToErrUserNotFound(t *testing.T) {
	startSettlementConsumerForTest(t)
	ctx := context.Background()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	repo := &usageBillingRepository{db: db, mergeBalanceSettlement: true}

	cmd := &service.UsageBillingCommand{
		RequestID:   "req-missing-user",
		APIKeyID:    7,
		UserID:      4242,
		AccountType: service.AccountTypeAPIKey,
		BalanceCost: 1,
	}

	expectDedupClaim(mock, "req-missing-user")
	mock.ExpectQuery(balanceQueueInsertSQL).
		WithArgs("req-missing-user", int64(7), sqlmock.AnyArg(), int64(4242), sqlmock.AnyArg(), 1.0, service.BalanceSettlementPending).
		WillReturnError(&pq.Error{Code: "23503", Message: "insert or update on table \"billing_balance_settlements\" violates foreign key constraint"})
	mock.ExpectRollback()

	result, err := repo.Apply(ctx, cmd)
	require.Nil(t, result)
	require.Error(t, err)
	require.True(t, errors.Is(err, service.ErrUserNotFound), "want ErrUserNotFound, got %v", err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUsageBillingApply_MergeRollsBackClaimAndQueueOnQuotaError(t *testing.T) {
	startSettlementConsumerForTest(t)
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	repo := &usageBillingRepository{db: db, mergeBalanceSettlement: true}
	cmd := guardTestCommand("rollback", 1.25)
	cmd.APIKeyQuotaCost = 1.25
	expectDedupClaim(mock, cmd.RequestID)
	mock.ExpectQuery(balanceQueueInsertSQL).WillReturnRows(sqlmock.NewRows([]string{"status"}).AddRow(service.BalanceSettlementPending))
	writeErr := errors.New("quota write failed")
	mock.ExpectQuery(apiKeyQuotaIncrementSQL).WillReturnError(writeErr)
	mock.ExpectRollback()
	result, err := repo.Apply(context.Background(), cmd)
	require.ErrorIs(t, err, writeErr)
	require.Nil(t, result)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUsageBillingBatchMergeOnlyQueuesClaimedCharges(t *testing.T) {
	startSettlementConsumerForTest(t)
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	repo := &usageBillingRepository{db: db, mergeBalanceSettlement: true}
	cmds := []*service.UsageBillingCommand{guardTestCommand("claimed", 1.25), guardTestCommand("duplicate", 1.25), guardTestCommand("zero", 0)}
	for _, cmd := range cmds {
		cmd.Normalize()
	}
	outcomes := make([]service.UsageBillingBatchOutcome, len(cmds))
	outcomes[0].Result = &service.UsageBillingApplyResult{Applied: true}
	mock.ExpectBegin()
	tx, err := db.Begin()
	require.NoError(t, err)
	mock.ExpectQuery(balanceQueueInsertSQL).WithArgs("claimed", int64(7), cmds[0].RequestFingerprint, int64(42), nil, 1.25, service.BalanceSettlementPending).WillReturnRows(sqlmock.NewRows([]string{"status"}).AddRow(service.BalanceSettlementPending))
	mock.ExpectCommit()
	require.NoError(t, repo.applyUsageBillingBatchBalance(context.Background(), tx, 42, cmds, []bool{true, false, true}, outcomes))
	require.True(t, outcomes[0].Result.BalanceSettlementDeferred)
	require.Nil(t, outcomes[0].Result.NewBalance)
	require.NoError(t, tx.Commit())
	require.NoError(t, mock.ExpectationsWereMet())
}
