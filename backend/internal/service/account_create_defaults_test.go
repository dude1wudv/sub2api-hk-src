//go:build unit

package service

import (
	"context"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

type defaultsSettingsStub struct {
	SettingRepository
	data map[string]string
}

func (r *defaultsSettingsStub) GetValue(_ context.Context, key string) (string, error) {
	if v, ok := r.data[key]; ok {
		return v, nil
	}
	return "", ErrSettingNotFound
}
func (r *defaultsSettingsStub) Set(_ context.Context, key, value string) error {
	r.data[key] = value
	return nil
}

func TestAccountCreateDefaults(t *testing.T) {
	ctx := context.Background()
	repo := &defaultsSettingsStub{data: map[string]string{}}
	settings := &SettingService{settingRepo: repo}
	svc := &adminServiceImpl{accountRepo: &upstreamBillingProbeAccountRepo{}, settingService: settings}
	in := &CreateAccountInput{Name: "sample", Type: AccountTypeAPIKey, Platform: PlatformOpenAI, Credentials: map[string]any{"api_key": "test"}, SkipDefaultGroupBind: true}
	cfg, err := settings.GetAPIKeyAccountCreateDefaults(ctx)
	require.NoError(t, err)
	require.Nil(t, cfg.UpstreamBillingProbeEnabled)
	a, err := svc.CreateAccount(ctx, in)
	require.NoError(t, err)
	require.False(t, a.IsPoolMode())
	require.False(t, upstreamBillingProbeEnabled(a))
	require.False(t, upstreamBillingRateSyncEnabled(a))
	on, off := true, false
	cfg.UpstreamBillingRateSyncEnabled = true
	require.Error(t, settings.SetAPIKeyAccountCreateDefaults(ctx, cfg))
	cfg.UpstreamBillingProbeEnabled = &on
	cfg.PoolModeEnabled = true
	cfg.PoolModeRetryCount = 11
	require.Error(t, settings.SetAPIKeyAccountCreateDefaults(ctx, cfg))
	cfg.PoolModeRetryCount = 0
	require.NoError(t, settings.SetAPIKeyAccountCreateDefaults(ctx, cfg))
	a, err = svc.CreateAccount(ctx, in)
	require.NoError(t, err)
	require.True(t, a.IsPoolMode())
	require.Zero(t, a.GetPoolModeRetryCount())
	require.True(t, upstreamBillingRateSyncEnabled(a))
	require.NotContains(t, in.Credentials, "pool_mode")
	require.Nil(t, in.ProbeEnabled)
	in.Credentials["pool_mode"] = false
	rate := 0.0
	in.RateMultiplier = &rate
	a, err = svc.CreateAccount(ctx, in)
	require.NoError(t, err)
	require.False(t, a.IsPoolMode())
	require.True(t, upstreamBillingProbeEnabled(a))
	require.False(t, upstreamBillingRateSyncEnabled(a))
	require.Zero(t, *a.RateMultiplier)
	_, err = svc.CreateAccount(WithAccountCreateRateSync(ctx, &on), in)
	require.ErrorIs(t, err, ErrUpstreamBillingRateSyncConflict)
	in.RateMultiplier = nil
	in.ProbeEnabled = &off
	_, err = svc.CreateAccount(WithAccountCreateRateSync(ctx, &on), in)
	require.Error(t, err)
	a, err = svc.CreateAccount(ctx, in)
	require.NoError(t, err)
	require.False(t, upstreamBillingProbeEnabled(a))
	require.False(t, upstreamBillingRateSyncEnabled(a))
	in.ProbeEnabled = nil
	a, err = svc.CreateAccount(WithAccountCreateRateSync(ctx, &off), in)
	require.NoError(t, err)
	require.False(t, upstreamBillingRateSyncEnabled(a))
	repo.data[SettingKeyAPIKeyAccountCreateDefaults] = "{"
	_, err = svc.CreateAccount(ctx, in)
	require.Error(t, err)
}
func TestAccountSyncValidationAndIntervals(t *testing.T) {
	models := ModelWhitelistAutoSyncSettings{Enabled: true, DefaultEnabled: true, DefaultIntervalHours: 4}
	billing := UpstreamBillingProbeSettings{Enabled: true, BalanceIntervalMinutes: 30}
	a := &Account{Type: AccountTypeAPIKey, Platform: PlatformOpenAI, Extra: map[string]any{UpstreamBillingProbeEnabledExtraKey: true}}
	require.Equal(t, 4*time.Hour, modelSyncInterval(a, models))
	require.Equal(t, 30*time.Minute, balanceSyncInterval(a, billing))
	a.Extra[ModelWhitelistAutoSyncExtraKey] = map[string]any{"enabled": true, "use_global_default_interval": true}
	a.Extra[UpstreamBillingProbeBalanceIntervalMinutesExtraKey] = 0
	require.NoError(t, validateAccountSyncExtra(a.Extra))
	require.Zero(t, balanceSyncInterval(a, billing))
	models.DefaultIntervalHours = 2
	require.Equal(t, 2*time.Hour, modelSyncInterval(a, models))
	a.Extra[ModelWhitelistAutoSyncExtraKey] = map[string]any{"enabled": true, "interval_hours": float64(720)}
	require.NoError(t, validateAccountSyncExtra(a.Extra))
	require.Equal(t, 720*time.Hour, modelSyncInterval(a, models))
	models.Enabled = false
	require.Zero(t, modelSyncInterval(a, models))
	for _, hours := range []any{0, 721, 1.1, "8"} {
		require.Error(t, validateAccountSyncExtra(map[string]any{ModelWhitelistAutoSyncExtraKey: map[string]any{"enabled": true, "interval_hours": hours}}))
	}
	for _, minutes := range []any{-1, 4, 1441, 5.5, "10"} {
		require.Error(t, validateAccountSyncExtra(map[string]any{UpstreamBillingProbeIntervalMinutesExtraKey: minutes}))
	}
	now := time.Now()
	a.Extra[AccountBalanceSnapshotKey] = map[string]any{"attempt_unix": float64(now.Unix())}
	require.False(t, accountSyncDue(a.Extra, AccountBalanceSnapshotKey, now.Add(time.Minute), 5*time.Minute))
	require.True(t, accountSyncDue(a.Extra, AccountBalanceSnapshotKey, now.Add(6*time.Minute), 5*time.Minute))
}
func TestAccountSyncProtectsMappings(t *testing.T) {
	s := &UpstreamBillingProbeService{}
	for _, target := range []string{"a", "b"} {
		a := &Account{Credentials: map[string]any{"model_mapping": map[string]any{"a": target}}}
		if target == "b" {
			a.Extra = map[string]any{ModelWhitelistAutoSyncExtraKey: map[string]any{"enabled": true}}
		}
		m, state := s.fetchWhitelist(context.Background(), a, time.Now())
		require.Nil(t, m)
		require.Equal(t, "skipped", state["status"])
	}
}
