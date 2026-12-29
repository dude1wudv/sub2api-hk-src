package config

import (
	"testing"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
)

func TestLoadVideoBridgeAudioDefaults(t *testing.T) {
	resetViperWithJWTSecret(t)

	cfg, err := Load()
	require.NoError(t, err)
	require.False(t, cfg.Gateway.VideoBridgeEnabled)
	require.Equal(t, "auto", cfg.Gateway.VideoBridgeMode)
	require.True(t, cfg.Gateway.VideoBridgeDropAudioOnUnsupported)
	require.False(t, cfg.Gateway.VideoBridgeDisableAudio)
}

func TestLoadVideoBridgeAudioFromEnvironment(t *testing.T) {
	resetViperWithJWTSecret(t)
	t.Setenv("GATEWAY_VIDEO_BRIDGE_DROP_AUDIO_ON_UNSUPPORTED", "false")
	t.Setenv("GATEWAY_VIDEO_BRIDGE_DISABLE_AUDIO", "true")

	cfg, err := Load()
	require.NoError(t, err)
	require.False(t, cfg.Gateway.VideoBridgeDropAudioOnUnsupported)
	require.True(t, cfg.Gateway.VideoBridgeDisableAudio)
}

func TestLoadVideoBridgeAudioFromYAML(t *testing.T) {
	resetViperWithJWTSecret(t)
	viper.Set("gateway.video_bridge_drop_audio_on_unsupported", false)
	viper.Set("gateway.video_bridge_disable_audio", true)

	cfg, err := Load()
	require.NoError(t, err)
	require.False(t, cfg.Gateway.VideoBridgeDropAudioOnUnsupported)
	require.True(t, cfg.Gateway.VideoBridgeDisableAudio)
}

func TestVideoBridgeModeAndBounds(t *testing.T) {
	resetViperWithJWTSecret(t)
	t.Setenv("GATEWAY_VIDEO_BRIDGE_ENABLED", "true")
	t.Setenv("GATEWAY_VIDEO_BRIDGE_MODE", " Agentic_FFmpeg ")
	cfg, err := Load()
	require.NoError(t, err)
	require.True(t, cfg.Gateway.VideoBridgeEnabled)
	require.False(t, cfg.Gateway.CodexVideoReadBridgeEnabled)
	require.Equal(t, "agentic_ffmpeg", cfg.Gateway.VideoBridgeMode)
	require.Equal(t, 2, cfg.Gateway.VideoBridgeMaxConcurrency)
	cfg.Gateway.VideoBridgeMode = "bad-mode"
	require.ErrorContains(t, cfg.Validate(), "video_bridge_mode")
	cfg.Gateway.VideoBridgeMode = "auto"
	cfg.Gateway.VideoBridgeMaxConcurrency = 65
	require.ErrorContains(t, cfg.Validate(), "video_bridge_max_concurrency")
}
