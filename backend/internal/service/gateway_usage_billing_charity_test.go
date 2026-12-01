package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/stretchr/testify/require"
)

type charityBillingFallbackRepo struct {
	CharityRepository
	userID     int64
	binding    *CharityAccountKeyBinding
	bindingErr error
	lookups    []int64
}

func (r *charityBillingFallbackRepo) GetSettings(context.Context) (*CharityPoolSettings, error) {
	return &CharityPoolSettings{SystemUserID: &r.userID, RotationTimezone: "Asia/Shanghai"}, nil
}

func (*charityBillingFallbackRepo) ListGroups(context.Context) ([]CharityGroup, error) {
	return nil, nil
}

func (r *charityBillingFallbackRepo) GetAccountKeyBindingByAPIKeyID(_ context.Context, apiKeyID int64) (*CharityAccountKeyBinding, error) {
	r.lookups = append(r.lookups, apiKeyID)
	return r.binding, r.bindingErr
}

func TestCharityBillingFallbackResolvesAccount(t *testing.T) {
	ctx := context.Background()
	groupID := int64(12)
	key := &APIKey{ID: 7, UserID: 8, GroupID: &groupID, Key: CharityKeyPrefix + "test"}
	binding := &CharityAccountKeyBinding{
		CharityAccountKey: CharityAccountKey{CharityAccountID: 21, GroupID: groupID, APIKeyID: key.ID},
		Account:           CharityAccount{ID: 21},
	}
	for _, tc := range []struct {
		name      string
		binding   *CharityAccountKeyBinding
		lookupErr error
		want      int64
	}{
		{name: "personal key", binding: binding, want: 21},
		{name: "legacy key"},
		{name: "binding lookup failure", lookupErr: errors.New("lookup failed")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &charityBillingFallbackRepo{userID: key.UserID, binding: tc.binding, bindingErr: tc.lookupErr}
			svc := &CharityService{repo: repo, nowFn: func() time.Time {
				return time.Date(2026, 11, 30, 20, 0, 0, 0, time.UTC)
			}}
			meta := resolveCharityBillingMeta(ctx, svc, key, " 192.0.2.5 ")
			require.NotNil(t, meta)
			require.Equal(t, tc.want, meta.CharityAccountID)
			require.Equal(t, groupID, meta.GroupID)
			require.Equal(t, "192.0.2.5", meta.ClientIP)
			require.Equal(t, "2026-12-01", meta.UsageDate)
			require.NotEmpty(t, repo.lookups)
			for _, id := range repo.lookups {
				require.Equal(t, key.ID, id)
			}

			// The admission result wins even if the key binding changed after admission.
			admission := &CharityBillingMeta{APIKeyID: key.ID, UserID: key.UserID, GroupID: groupID, CharityAccountID: 99}
			admittedCtx := context.WithValue(ctx, ctxkey.CharityBilling, admission)
			lookups := len(repo.lookups)
			require.Same(t, admission, resolveCharityBillingMeta(admittedCtx, svc, key, ""))
			require.Len(t, repo.lookups, lookups)
		})
	}
}

func TestCharityBillingUsesAdmissionAccount(t *testing.T) {
	key := &APIKey{ID: 7, UserID: 8}
	meta := &CharityBillingMeta{
		APIKeyID:         key.ID,
		UserID:           key.UserID,
		GroupID:          12,
		CharityAccountID: 21,
		UsageDate:        "2026-12-01",
		ClientIP:         "192.0.2.5",
	}
	ctx := context.WithValue(context.Background(), ctxkey.CharityBilling, meta)
	require.Same(t, meta, resolveCharityBillingMeta(ctx, nil, key, ""))

	cmd := buildUsageBillingCommand("request", &UsageLog{InputTokens: 100, OutputTokens: 20}, &postUsageBillingParams{
		Charity: meta,
		Cost:    &CostBreakdown{TotalCost: 0.5, ActualCost: 0.1},
		APIKey:  key,
		User:    &User{ID: key.UserID},
		Account: &Account{ID: 9, Type: AccountTypeAPIKey},
	})
	require.Equal(t, int64(21), cmd.CharityAccountID)
	require.Equal(t, int64(12), cmd.CharityGroupID)
	require.Equal(t, int64(120), cmd.CharityTokens)
	require.Equal(t, 0.5, cmd.CharityCostUSD)
	require.Zero(t, cmd.BalanceCost)
}
