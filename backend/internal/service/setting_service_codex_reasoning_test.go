package service

import (
	"context"
	"errors"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

type codexReasoningSettingRepo struct {
	gatewayTTLSettingRepo
	reads int
	err   error
}

func (r *codexReasoningSettingRepo) GetMultiple(ctx context.Context, keys []string) (map[string]string, error) {
	r.reads++
	if r.err != nil {
		return nil, r.err
	}
	return r.gatewayTTLSettingRepo.GetMultiple(ctx, keys)
}

func TestCodexReasoningXHighCompatDefaults(t *testing.T) {
	resetGatewayForwardingSettingsCacheForTest(t)
	ctx := context.Background()
	repo := &gatewayTTLSettingRepo{data: map[string]string{}}
	svc := NewSettingService(repo, &config.Config{})
	require.True(t, svc.IsCodexReasoningXHighCompatEnabled(ctx))
	settings, err := svc.GetAllSettings(ctx)
	require.NoError(t, err)
	require.True(t, settings.CodexReasoningXHighCompatEnabled)
	require.NoError(t, svc.InitializeDefaultSettings(ctx))
	require.Equal(t, "true", repo.data[SettingKeyCodexReasoningXHighCompatEnabled])
}

func TestCodexReasoningXHighCompatCache(t *testing.T) {
	resetGatewayForwardingSettingsCacheForTest(t)
	ctx := context.Background()
	repo := &codexReasoningSettingRepo{}
	repo.data = map[string]string{SettingKeyCodexReasoningXHighCompatEnabled: "false"}
	svc := NewSettingService(repo, &config.Config{})
	require.False(t, svc.IsCodexReasoningXHighCompatEnabled(ctx))
	require.False(t, svc.IsCodexReasoningXHighCompatEnabled(ctx))
	svc.GetGatewayForwardingSettings(ctx)
	require.Equal(t, 1, repo.reads)

	// 未初始化的服务即使遇到已关闭的共享缓存也使用默认值。
	var missing *SettingService
	require.True(t, missing.IsCodexReasoningXHighCompatEnabled(ctx))
	require.True(t, (&SettingService{}).IsCodexReasoningXHighCompatEnabled(ctx))

	settings, err := svc.GetAllSettings(ctx)
	require.NoError(t, err)
	require.False(t, settings.CodexReasoningXHighCompatEnabled)
	settings.CodexReasoningXHighCompatEnabled = true
	require.NoError(t, svc.UpdateSettings(ctx, settings))
	require.Equal(t, "true", repo.data[SettingKeyCodexReasoningXHighCompatEnabled])
	reads := repo.reads
	require.True(t, svc.IsCodexReasoningXHighCompatEnabled(ctx))
	require.Equal(t, reads, repo.reads)
}

func TestCodexReasoningXHighCompatReadError(t *testing.T) {
	resetGatewayForwardingSettingsCacheForTest(t)
	repo := &codexReasoningSettingRepo{err: errors.New("settings unavailable")}
	svc := NewSettingService(repo, &config.Config{})
	require.True(t, svc.IsCodexReasoningXHighCompatEnabled(context.Background()))
	require.True(t, svc.IsCodexReasoningXHighCompatEnabled(context.Background()))
	require.Equal(t, 1, repo.reads)
}
