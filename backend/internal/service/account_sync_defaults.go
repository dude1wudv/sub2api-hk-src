package service

import (
	"context"
	"errors"
	"golang.org/x/sync/errgroup"
	"log/slog"
	"maps"
	"strings"
	"time"
)

// Extend the existing probe lifecycle and leader election. The two independent
// clocks are evaluated against the last attempt, so shortening a global period
// takes effect on the next cycle without rewriting account rows.
type accountSyncRepository interface {
	ListDueAccountSyncIDs(context.Context, time.Time, ModelWhitelistAutoSyncSettings, UpstreamBillingProbeSettings) ([]int64, error)
	StoreAccountSync(context.Context, *Account, map[string]any, map[string]any) error
	ResetAccountSyncOverrides(context.Context, bool) (int64, error)
}

func (s *UpstreamBillingProbeService) runAccountSyncLoop() {
	defer s.wg.Done()
	ticker := time.NewTicker(upstreamBillingProbeCycleInterval)
	defer ticker.Stop()
	for {
		if err := s.runAccountSync(s.parentCtx); err != nil && !errors.Is(err, context.Canceled) {
			slog.Warn("account_sync_failed", "error", err)
		}
		select {
		case <-s.parentCtx.Done():
			return
		case <-ticker.C:
		}
	}
}
func (s *UpstreamBillingProbeService) runAccountSync(ctx context.Context) error {
	repo, ok := s.accountRepo.(accountSyncRepository)
	if !ok || s.accountTestService == nil || s.settingService == nil {
		return nil
	}
	models, err := s.settingService.GetModelWhitelistAutoSyncSettings(ctx)
	if err != nil {
		return err
	}
	billing, err := s.getSettings(ctx)
	if err != nil {
		return err
	}
	if !models.Enabled && !billing.Enabled {
		return nil
	}
	release, acquired, err := s.tryAcquireLeaderLock(ctx, "upstream:accounts:sync:leader")
	if err != nil || !acquired {
		return err
	}
	defer release()
	now := s.currentTime().UTC()
	ids, err := repo.ListDueAccountSyncIDs(ctx, now, *models, *billing)
	if err != nil {
		return err
	}
	var group errgroup.Group
	group.SetLimit(upstreamBillingProbeConcurrency)
	for _, id := range ids {
		group.Go(func() error {
			account, err := s.accountRepo.GetByID(ctx, id)
			if err != nil {
				return err
			}
			if !isUpstreamBillingProbeAccount(account) || !account.IsActive() || account.IsShadow() || account.IsSyntheticUITest() {
				return nil
			}
			updates := map[string]any{}
			var mapping map[string]any
			if accountSyncDue(account.Extra, ModelWhitelistAutoSyncStateExtraKey, now, modelSyncInterval(account, *models)) {
				mapping, updates[ModelWhitelistAutoSyncStateExtraKey] = s.fetchWhitelist(ctx, account, now)
			}
			if accountSyncDue(account.Extra, AccountBalanceSnapshotKey, now, balanceSyncInterval(account, *billing)) {
				updates[AccountBalanceSnapshotKey] = s.fetchBalanceSnapshot(ctx, account, now)
			}
			if len(updates) == 0 {
				return nil
			}
			return repo.StoreAccountSync(ctx, account, updates, mapping)
		})
	}
	return group.Wait()
}
func accountSyncDue(extra map[string]any, key string, now time.Time, period time.Duration) bool {
	if period <= 0 {
		return false
	}
	state, _ := extra[key].(map[string]any)
	last, _ := modelWhitelistAutoSyncHours(state["attempt_unix"])
	return now.Unix() >= int64(last)+int64(period/time.Second)
}
func modelSyncInterval(a *Account, cfg ModelWhitelistAutoSyncSettings) time.Duration {
	if !cfg.Enabled || a.IsOllamaCloud() {
		return 0
	} // Ollama additions require the admin pricing gate.
	enabled, hours := cfg.DefaultEnabled, cfg.DefaultIntervalHours
	if raw := a.Extra[ModelWhitelistAutoSyncExtraKey]; raw != nil {
		opt, _ := raw.(map[string]any)
		enabled, _ = opt["enabled"].(bool)
		if opt["use_global_default_interval"] != true {
			hours, _ = modelWhitelistAutoSyncHours(opt["interval_hours"])
		}
	}
	if !enabled || hours < 1 || hours > 720 {
		return 0
	}
	return time.Duration(hours) * time.Hour
}
func balanceSyncInterval(a *Account, cfg UpstreamBillingProbeSettings) time.Duration {
	if !cfg.Enabled || !upstreamBillingProbeEnabled(a) {
		return 0
	}
	minutes := cfg.BalanceIntervalMinutes
	if n, ok := modelWhitelistAutoSyncHours(a.Extra[UpstreamBillingProbeBalanceIntervalMinutesExtraKey]); ok {
		minutes = n
	}
	if minutes < 5 || minutes > 1440 {
		return 0
	}
	return time.Duration(minutes) * time.Minute
}
func (s *UpstreamBillingProbeService) fetchWhitelist(ctx context.Context, a *Account, now time.Time) (map[string]any, map[string]any) {
	state := map[string]any{"attempt_unix": now.Unix(), "status": "skipped"}
	// Never replace redirects, wildcard rules or a hand-curated whitelist without opt-in.
	old, _ := a.Credentials["model_mapping"].(map[string]any)
	if raw := a.Credentials["model_mapping"]; raw != nil && old == nil {
		return nil, state
	}
	for k, v := range old {
		if v != k || strings.Contains(k, "*") {
			return nil, state
		}
	}
	prev, _ := a.Extra[ModelWhitelistAutoSyncStateExtraKey].(map[string]any)
	if len(old) > 0 && a.Extra[ModelWhitelistAutoSyncExtraKey] == nil && prev["managed"] != true {
		return nil, state
	}
	state["managed"] = prev["managed"] == true
	state["status"] = "failed"
	if a.ProxyID != nil && (a.Proxy == nil || a.Proxy.ID != *a.ProxyID) {
		return nil, state
	}
	ctx, cancel := context.WithTimeout(ctx, upstreamBillingProbeRequestTimeout)
	defer cancel()
	list, err := s.accountTestService.FetchUpstreamSupportedModels(WithHTTPUpstreamRedirectsDisabled(ctx), a)
	if err != nil || len(list) == 0 || len(list) > 10000 {
		return nil, state
	}
	next := make(map[string]any, len(list))
	for _, id := range list {
		id = strings.TrimSpace(id)
		if id == "" || strings.Contains(id, "*") || len(id) > 512 {
			return nil, state
		}
		next[id] = id
	}
	state["status"] = "ok"
	state["managed"] = true
	state["count"] = len(next)
	if maps.Equal(old, next) {
		return nil, state
	}
	return next, state
}
func (s *UpstreamBillingProbeService) fetchBalanceSnapshot(ctx context.Context, a *Account, now time.Time) map[string]any {
	state := map[string]any{"attempt_unix": now.Unix(), "status": "failed"}
	reply, err := s.fetchAccountProbe(ctx, a, false, now, "/v1/usage")
	if err != nil {
		return state
	}
	value, unit, ok := parseBalancePayload(reply.body)
	if !ok {
		return state
	}
	state["status"] = "ok"
	state["balance"] = value
	if len(unit) <= 16 {
		state["unit"] = unit
	}
	return state
}
func (s *UpstreamBillingProbeService) ResetAccountSyncOverrides(ctx context.Context, models bool) (int64, error) {
	if s == nil {
		return 0, ErrUpstreamBillingProbeUnavailable
	}
	repo, ok := s.accountRepo.(accountSyncRepository)
	if !ok {
		return 0, ErrUpstreamBillingProbeUnavailable
	}
	return repo.ResetAccountSyncOverrides(ctx, models)
}
