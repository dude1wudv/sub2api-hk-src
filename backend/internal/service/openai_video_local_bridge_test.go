//go:build unit

package service

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openaivideo"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestVideoStagingIndependentGates(t *testing.T) {
	ctx := context.Background()
	cfg := &config.Config{}
	s := &OpenAIGatewayService{cfg: cfg}
	key := &APIKey{Group: &Group{Platform: PlatformOpenAI}}
	require.False(t, s.VideoStagingEnabled(ctx, key))
	require.False(t, s.LocalVideoAllowed(ctx, key))
	cfg.Gateway.VideoBridgeEnabled = true
	require.True(t, s.VideoStagingEnabled(ctx, key))
	require.False(t, s.IsCodexVideoReadBridgeEnabled(ctx, nil, key))
	require.True(t, s.PreferLocalVideo(ctx, key, "gpt-6", false))
	require.False(t, s.LocalVideoAllowed(ctx, &APIKey{Group: &Group{Platform: PlatformAnthropic}}))
	oauth := &Account{Platform: PlatformOpenAI, Type: AccountTypeOAuth}
	ak := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
	require.False(t, s.IsCodexVideoReadBridgeEnabled(ctx, ak, key))
	require.False(t, s.IsCodexVideoReadBridgeEnabled(ctx, oauth, key))
	cfg.Gateway.VideoBridgeMode = "upstream_relay"
	require.False(t, s.LocalVideoAllowed(ctx, key))
	require.False(t, s.VideoAccountAllowed(oauth, true))
	require.True(t, s.VideoAccountAllowed(ak, true))
	cfg.Gateway.VideoBridgeMode = "oauth_mcp"
	require.True(t, s.VideoAccountAllowed(oauth, true))
	require.False(t, s.VideoAccountAllowed(ak, true))
	cfg.Gateway.VideoBridgeMode = "off"
	cfg.Gateway.CodexVideoReadBridgeEnabled = true
	require.True(t, s.VideoStagingEnabled(ctx, key))
	require.False(t, s.LocalVideoAllowed(ctx, key))
	require.True(t, s.IsCodexVideoReadBridgeEnabled(ctx, oauth, key))
	require.False(t, s.IsCodexVideoReadBridgeEnabled(ctx, ak, key))
}

func TestVideoPlanFrameAuditAndAudioRetry(t *testing.T) {
	body := []byte(`{"model":"mapped","tools":[{"type":"video_read","execution":"server"}],"input":[{"role":"user","content":[{"type":"input_text","text":"describe"},{"type":"input_video_reference","execution":"server","file_id":"file-owned"}]}]}`)
	rec := &videoFileRecord{FileID: "file-owned", Filename: "clip.mp4"}
	art := &openaivideo.ExtractedVideoArtifacts{Probe: openaivideo.VideoProbeInfo{DurationSec: 10, Width: 320, Height: 240, HasAudio: true}, Frames: []openaivideo.ExtractedVideoFrame{{JPEG: []byte{0xff, 0xd8, 0xff}, Label: "[Frame 00:00.0]"}}, AudioMP3: []byte("ID3"), HasAudio: true, AudioDurationSec: 10}
	blocked := errors.New("blocked")
	ctx := openaivideo.WithFrameModerator(context.Background(), func(_ context.Context, frames []string) error { require.Len(t, frames, 1); return blocked })
	_, err := expandVideo(ctx, body, rec, art, OpenAIVideoLocalRouteOptions{})
	require.ErrorIs(t, err, blocked)
	ctx = context.Background()
	plan, err := expandVideo(ctx, body, rec, art, OpenAIVideoLocalRouteOptions{})
	require.NoError(t, err)
	require.True(t, plan.HasAudio())
	require.Equal(t, 575, plan.MediaFloor)
	require.NotContains(t, string(plan.Body), "file-owned")
	require.NotContains(t, string(plan.Body), "video_read")
	s := &OpenAIGatewayService{}
	a := &Account{ID: 123, Platform: PlatformOpenAI}
	c, w := newAgenticTestGinContext(ctx, body)
	calls := 0
	res, err := s.forwardVideoWithAudioFallback(ctx, c, a, plan.Body, plan, func(ctx context.Context, g *gin.Context, b []byte) (*OpenAIForwardResult, error) {
		calls++
		require.Equal(t, "mapped", gjson.GetBytes(b, "model").String())
		require.Contains(t, string(b), "input_image")
		if calls == 1 {
			require.Contains(t, string(b), "input_audio")
			g.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "audio_input_not_supported"}})
			return nil, errors.New("upstream rejection")
		}
		require.NotContains(t, string(b), "input_audio")
		require.Contains(t, string(b), VideoBridgeAudioFallbackNotice)
		require.Equal(t, 255, MediaInputTokenFloorFromContext(ctx))
		g.String(200, "ok")
		return &OpenAIForwardResult{Usage: OpenAIUsage{InputTokens: 111}}, nil
	})
	require.NoError(t, err)
	require.Equal(t, 2, calls)
	require.Equal(t, "ok", w.Body.String())
	require.Equal(t, 111, res.Usage.InputTokens)
	require.True(t, s.AccountHasAudioVideoUnsupported(ctx, a))
	silent, err := expandVideo(ctx, body, rec, art, OpenAIVideoLocalRouteOptions{OmitAudio: true, AudioOmitNotice: VideoBridgeAudioDisabledNotice})
	require.NoError(t, err)
	require.False(t, silent.HasAudio())
	require.NotContains(t, string(silent.Body), "input_audio")
	require.Contains(t, string(silent.Body), VideoBridgeAudioDisabledNotice)
}

func TestVideoAudioNoReplayOnOtherErrors(t *testing.T) {
	ctx := context.Background()
	s := &OpenAIGatewayService{}
	c, w := newAgenticTestGinContext(ctx, nil)
	calls := 0
	p := &VideoPlan{AudioParts: []OpenAIVideoBridgeAudioPartRef{{}}}
	_, err := s.forwardVideoWithAudioFallback(ctx, c, nil, nil, p, func(_ context.Context, g *gin.Context, _ []byte) (*OpenAIForwardResult, error) {
		calls++
		g.JSON(400, gin.H{"error": gin.H{"code": "invalid_audio_format"}})
		return nil, errors.New("invalid input")
	})
	require.Error(t, err)
	require.Equal(t, 1, calls)
	require.Equal(t, 400, w.Code)
	require.Contains(t, w.Body.String(), "invalid_audio_format")
}
