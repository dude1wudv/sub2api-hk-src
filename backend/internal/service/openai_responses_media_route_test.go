package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRequiresNativeResponsesMedia(t *testing.T) {
	for _, raw := range []string{
		`{"tools":[{"type":"video_read","execution":"server"}]}`,
		`{"input":[{"type":"input_video_reference","execution":"client"}]}`,
		`{"input":[{"role":"user","content":[{"type":"input_video","file_id":"file-video"}]}]}`,
		`{"input":[{"type":"input_audio","audio_url":{"url":"https://example.org/clip.wav"}}]}`,
		`{"input":[{"role":"user","content":[{"type":"input_audio","file_id":"file-voice"}]}]}`,
	} {
		require.True(t, RequiresNativeResponsesMedia([]byte(raw)), raw)
	}
	for _, raw := range []string{
		`{"input":[{"type":"input_text","text":"input_video_reference"}]}`,
		`{"input":[{"type":"input_audio","audio_url":"data:audio/wav;base64,AA=="}]}`,
		`{"input":[{"type":"input_video","video_url":"https://example.org/clip.mp4"}]}`,
		`{"tools":[{"type":"function","name":"video_read"}]}`,
	} {
		require.False(t, RequiresNativeResponsesMedia([]byte(raw)), raw)
	}
}
