package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"strings"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const (
	SettingKeyAPIKeyAccountCreateDefaults              = "apikey_account_create_defaults"
	SettingKeyModelWhitelistAutoSyncSettings           = "model_whitelist_auto_sync_settings"
	ModelWhitelistAutoSyncStateExtraKey                = "model_whitelist_auto_sync_state"
	UpstreamBillingProbeIntervalMinutesExtraKey        = "upstream_billing_probe_interval_minutes"
	UpstreamBillingProbeBalanceIntervalMinutesExtraKey = "upstream_billing_probe_balance_interval_minutes"
	AccountBalanceSnapshotKey                          = "upstream_balance_snapshot"
)

// A missing probe default preserves HK's split defaults: manual form on, API/import off.
type APIKeyAccountCreateDefaults struct {
	PoolModeEnabled                bool  `json:"pool_mode_enabled"`
	PoolModeRetryCount             int   `json:"pool_mode_retry_count"`
	UpstreamBillingProbeEnabled    *bool `json:"upstream_billing_probe_enabled"`
	UpstreamBillingRateSyncEnabled bool  `json:"upstream_billing_rate_sync_enabled"`
}

type ModelWhitelistAutoSyncSettings struct {
	Enabled              bool `json:"enabled"`
	DefaultEnabled       bool `json:"default_enabled"`
	DefaultIntervalHours int  `json:"default_interval_hours"`
}

func (s *SettingService) readAccountSetting(ctx context.Context, key string, dst any) error {
	if s == nil || s.settingRepo == nil {
		return nil
	}
	value, err := s.settingRepo.GetValue(ctx, key)
	if errors.Is(err, ErrSettingNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", key, err)
	}
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return json.Unmarshal([]byte(value), dst)
}
func (s *SettingService) writeAccountSetting(ctx context.Context, key string, cfg any) error {
	if s == nil || s.settingRepo == nil {
		return ErrUpstreamBillingProbeUnavailable
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	return s.settingRepo.Set(ctx, key, string(data))
}
func (v *APIKeyAccountCreateDefaults) validate() error {
	if v == nil || v.PoolModeRetryCount < 0 || v.PoolModeRetryCount > maxPoolModeRetryCount {
		return infraerrors.BadRequest("INVALID_ACCOUNT_CREATE_DEFAULTS", "pool_mode_retry_count must be 0–10")
	}
	if v.UpstreamBillingRateSyncEnabled && (v.UpstreamBillingProbeEnabled == nil || !*v.UpstreamBillingProbeEnabled) {
		return infraerrors.BadRequest("UPSTREAM_BILLING_RATE_SYNC_REQUIRES_PROBE", "rate sync requires probe")
	}
	return nil
}
func (s *SettingService) GetAPIKeyAccountCreateDefaults(ctx context.Context) (*APIKeyAccountCreateDefaults, error) {
	cfg := &APIKeyAccountCreateDefaults{PoolModeRetryCount: defaultPoolModeRetryCount}
	if err := s.readAccountSetting(ctx, SettingKeyAPIKeyAccountCreateDefaults, cfg); err != nil {
		return nil, err
	}
	return cfg, cfg.validate()
}
func (s *SettingService) SetAPIKeyAccountCreateDefaults(ctx context.Context, cfg *APIKeyAccountCreateDefaults) error {
	if err := cfg.validate(); err != nil {
		return err
	}
	return s.writeAccountSetting(ctx, SettingKeyAPIKeyAccountCreateDefaults, cfg)
}
func (v *ModelWhitelistAutoSyncSettings) validate() error {
	if v == nil || v.DefaultIntervalHours < 1 || v.DefaultIntervalHours > 720 {
		return infraerrors.BadRequest("INVALID_MODEL_SYNC_INTERVAL", "default_interval_hours must be 1–720")
	}
	return nil
}
func (s *SettingService) GetModelWhitelistAutoSyncSettings(ctx context.Context) (*ModelWhitelistAutoSyncSettings, error) {
	cfg := &ModelWhitelistAutoSyncSettings{DefaultIntervalHours: 24}
	if err := s.readAccountSetting(ctx, SettingKeyModelWhitelistAutoSyncSettings, cfg); err != nil {
		return nil, err
	}
	return cfg, cfg.validate()
}
func (s *SettingService) SetModelWhitelistAutoSyncSettings(ctx context.Context, cfg *ModelWhitelistAutoSyncSettings) error {
	if err := cfg.validate(); err != nil {
		return err
	}
	return s.writeAccountSetting(ctx, SettingKeyModelWhitelistAutoSyncSettings, cfg)
}

// Carry only the typed admin option. Untrusted extra never enables rate write-back.
type createRateSyncKey struct{}

func WithAccountCreateRateSync(ctx context.Context, enabled *bool) context.Context {
	if enabled == nil {
		return ctx
	}
	return context.WithValue(ctx, createRateSyncKey{}, *enabled)
}
func (s *adminServiceImpl) applyAccountDefaults(ctx context.Context, in *CreateAccountInput) (bool, error) {
	syncRate, explicit := ctx.Value(createRateSyncKey{}).(bool)
	if in.Type != AccountTypeAPIKey {
		if syncRate {
			return false, ErrUpstreamBillingProbeAccountInvalid
		}
		return false, nil
	}
	cfg, err := s.settingService.GetAPIKeyAccountCreateDefaults(ctx)
	if err != nil {
		return false, err
	}
	if in.Credentials != nil {
		if in.Credentials["pool_mode"] == nil && cfg.PoolModeEnabled {
			in.Credentials["pool_mode"] = true
		}
		if in.Credentials["pool_mode"] == true && in.Credentials["pool_mode_retry_count"] == nil && cfg.PoolModeRetryCount != defaultPoolModeRetryCount {
			in.Credentials["pool_mode_retry_count"] = cfg.PoolModeRetryCount
		}
	}
	group := in.GroupSyncEnabled != nil && *in.GroupSyncEnabled
	if in.ProbeEnabled == nil {
		if group || syncRate {
			on := true
			in.ProbeEnabled = &on
		} else {
			in.ProbeEnabled = cfg.UpstreamBillingProbeEnabled
		}
	}
	probe := in.ProbeEnabled != nil && *in.ProbeEnabled
	if !explicit {
		syncRate = probe && cfg.UpstreamBillingRateSyncEnabled && in.RateMultiplier == nil
	}
	if syncRate && !probe {
		return false, infraerrors.BadRequest("UPSTREAM_BILLING_RATE_SYNC_REQUIRES_PROBE", "rate sync requires probe")
	}
	if syncRate && in.RateMultiplier != nil {
		return false, ErrUpstreamBillingRateSyncConflict
	}
	return syncRate, nil
}
func copyCreateAccountInput(input *CreateAccountInput) *CreateAccountInput {
	in := *input
	in.Credentials = maps.Clone(input.Credentials)
	in.Extra = maps.Clone(input.Extra)
	return &in
}

const ModelWhitelistAutoSyncExtraKey = "model_whitelist_auto_sync"

// ModelWhitelistAutoSyncModeWhitelist is the only supported mirror mode: the
// fetched upstream catalog replaces the account's model whitelist.
const ModelWhitelistAutoSyncModeWhitelist = "whitelist"

const (
	modelWhitelistAutoSyncDefaultIntervalHours = 1
	modelWhitelistAutoSyncMinIntervalHours     = 1
	modelWhitelistAutoSyncMaxIntervalHours     = 720
)

var errModelWhitelistAutoSyncInvalid = infraerrors.BadRequest(
	"MODEL_WHITELIST_AUTO_SYNC_INVALID",
	"model_whitelist_auto_sync must be an object {enabled: bool, interval_hours: 1-720, mode: \"whitelist\"}",
)

// ValidateModelWhitelistAutoSyncExtra validates and normalizes the config in
// place so the stored JSON uses stable types (int hours, literal bool/mode).
// A nil value clears the key (explicit opt-out); an absent key is a no-op;
// unknown sibling keys inside the object are preserved for forward compatibility.
func ValidateModelWhitelistAutoSyncExtra(extra map[string]any) error {
	if extra == nil {
		return nil
	}
	raw, exists := extra[ModelWhitelistAutoSyncExtraKey]
	if !exists {
		return nil
	}
	if raw == nil {
		// JSON null is an explicit reset. Repositories remove it when merging.
		return nil
	}

	config, ok := raw.(map[string]any)
	if !ok {
		return errModelWhitelistAutoSyncInvalid
	}

	enabled := false
	if value, ok := config["enabled"]; ok && value != nil {
		flag, ok := value.(bool)
		if !ok {
			return errModelWhitelistAutoSyncInvalid
		}
		enabled = flag
	}

	useGlobalDefaultInterval := false
	if value, ok := config["use_global_default_interval"]; ok && value != nil {
		flag, ok := value.(bool)
		if !ok {
			return errModelWhitelistAutoSyncInvalid
		}
		useGlobalDefaultInterval = flag
	}

	interval := modelWhitelistAutoSyncDefaultIntervalHours
	if useGlobalDefaultInterval {
		if value, ok := config["interval_hours"]; ok && value != nil {
			return errModelWhitelistAutoSyncInvalid
		}
		delete(config, "interval_hours")
	} else if value, ok := config["interval_hours"]; ok && value != nil {
		parsed, ok := modelWhitelistAutoSyncHours(value)
		if !ok || parsed < modelWhitelistAutoSyncMinIntervalHours || parsed > modelWhitelistAutoSyncMaxIntervalHours {
			return errModelWhitelistAutoSyncInvalid
		}
		interval = parsed
	}

	mode := ModelWhitelistAutoSyncModeWhitelist
	if value, ok := config["mode"]; ok && value != nil {
		text, ok := value.(string)
		if !ok || text != ModelWhitelistAutoSyncModeWhitelist {
			return errModelWhitelistAutoSyncInvalid
		}
		mode = text
	}

	config["enabled"] = enabled
	if useGlobalDefaultInterval {
		config["use_global_default_interval"] = true
	} else {
		delete(config, "use_global_default_interval")
		config["interval_hours"] = interval
	}
	config["mode"] = mode
	extra[ModelWhitelistAutoSyncExtraKey] = config
	return nil
}
func modelWhitelistAutoSyncHours(value any) (int, bool) {
	switch typed := value.(type) {
	case int:
		return typed, true
	case int32:
		return int(typed), true
	case int64:
		return int(typed), true
	case float64:
		if math.IsNaN(typed) || math.IsInf(typed, 0) || typed != math.Trunc(typed) {
			return 0, false
		}
		return int(typed), true
	default:
		return 0, false
	}
}

func validateAccountSyncExtra(extra map[string]any) error {
	if err := ValidateCountTokensRateLimitFallbackExtra(extra); err != nil {
		return err
	}
	if err := ValidateModelWhitelistAutoSyncExtra(extra); err != nil {
		return err
	}
	for _, key := range []string{UpstreamBillingProbeIntervalMinutesExtraKey, UpstreamBillingProbeBalanceIntervalMinutesExtraKey} {
		if extra[key] == nil {
			continue
		}
		minutes, ok := modelWhitelistAutoSyncHours(extra[key])
		if !ok || minutes > 1440 || (minutes < 5 && !(minutes == 0 && key == UpstreamBillingProbeBalanceIntervalMinutesExtraKey)) {
			return infraerrors.BadRequest("INVALID_ACCOUNT_PROBE_INTERVAL", key+" must be 5–1440 minutes (0 disables balance sync)")
		}
		extra[key] = minutes
	}
	delete(extra, ModelWhitelistAutoSyncStateExtraKey)
	delete(extra, AccountBalanceSnapshotKey)
	return nil
}
