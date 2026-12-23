package service

import (
	"context"
	"errors"
	"github.com/stretchr/testify/require"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestParseBalancePayload(t *testing.T) {
	balance, unit, ok := parseBalancePayload([]byte(`{"data":{"current_balance":"12.34","unit":"USD"}}`))
	if !ok || balance != 12.34 || unit != "USD" {
		t.Fatalf("unexpected balance payload: %v %q %v", balance, unit, ok)
	}
}

func TestNormalizeUpstreamBalanceKingGroups(t *testing.T) {
	for _, group := range []string{"king 1 余额", "king 2 余额"} {
		if got := normalizeUpstreamBalance(100, &Account{Name: "king 余额"}, group); got != 8 {
			t.Fatalf("unexpected normalized balance for %q: %v", group, got)
		}
	}
}

type dashboardBalanceAccounts struct {
	AccountRepository
	accounts []Account
}

func (r dashboardBalanceAccounts) ListActive(context.Context) ([]Account, error) {
	return r.accounts, nil
}

type dashboardBalanceHTTP struct{ HTTPUpstream }

func (dashboardBalanceHTTP) Do(_ *http.Request, _ string, id int64, _ int) (*http.Response, error) {
	if id == 1 {
		return nil, errors.New("probe unavailable")
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"current_balance":10,"unit":"USD"}`))}, nil
}

type dashboardBalanceRecords struct {
	DashboardAggregationRepository
	recorded []int64
}

func (r *dashboardBalanceRecords) RecordUpstreamBalance(_ context.Context, item UpstreamBalanceAccount, _ time.Time) error {
	r.recorded = append(r.recorded, item.ID)
	return nil
}
func (*dashboardBalanceRecords) GetUpstreamBalanceConsumptionSummary(context.Context, time.Time) (UpstreamBalanceConsumptionSummary, error) {
	return UpstreamBalanceConsumptionSummary{Total: 7}, nil
}

func TestDashboardUpstreamBalanceCountsProvenWalletsOnce(t *testing.T) {
	account := func(id int64, base string, user any, group string) Account {
		return Account{ID: id, Name: "余额", Credentials: map[string]any{"api_key": "fixture", "base_url": base}, Extra: map[string]any{"upstream_billing_user_id": user, "wallet_group_key": group}}
	}
	const site = "https://relay.invalid"
	accounts := []Account{
		account(3, site+"/v1", float64(42), ""), account(1, "https://RELAY.invalid:443/claude", "42", ""), account(2, site, int64(42), ""),
		account(4, site, 43, ""), account(5, site+":8443", 42, ""), account(6, "https://other.invalid", 42, ""),
		account(7, site, nil, "u1:shared"), account(8, site, nil, ""),
		account(9, site, nil, "r1:route"), account(10, site, nil, "r1:route"),
		account(11, site, 0, ""), account(12, site, 0, ""),
	}
	accounts[7].Extra[UpstreamBillingProbeExtraKey] = UpstreamBillingProbeSnapshot{Status: UpstreamBillingProbeStatusOK, Data: map[string]any{"wallet_group_key": "u1:shared"}}
	records := &dashboardBalanceRecords{}
	svc := &DashboardService{accountRepo: dashboardBalanceAccounts{accounts: accounts}, httpUpstream: dashboardBalanceHTTP{}, aggRepo: records}
	got, err := svc.GetUpstreamBalances(context.Background())
	require.NoError(t, err)
	require.Equal(t, 90.0, got.Total)
	require.Equal(t, 7.0, got.Consumption.Total)
	require.Len(t, got.Items, len(accounts))
	for i, item := range got.Items {
		require.Equal(t, accounts[i].ID, item.ID)
	}
	require.Equal(t, "probe unavailable", got.Items[1].Error)
	require.Equal(t, 10.0, got.Items[2].Balance)
	require.ElementsMatch(t, []int64{1, 4, 5, 6, 7, 9, 10, 11, 12}, records.recorded)
}

func TestUpstreamBalanceUncertainIdentitiesStaySeparate(t *testing.T) {
	for _, value := range []any{nil, 0, -1, 2.5, float64(1 << 53), "not-an-id", "9223372036854775808"} {
		a := &Account{ID: 9, Credentials: map[string]any{"base_url": "https://relay.invalid"}, Extra: map[string]any{"upstream_billing_user_id": value, "wallet_group_key": "u1:"}}
		require.Equal(t, dashboardWalletKey{accountID: 9}, dashboardWalletIdentity(a))
	}
}
