//go:build unit

package handler

import (
	"context"
	"fmt"

	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/openaivideo"
	"github.com/stretchr/testify/require"
)

func TestVideoPlanErrorsHideToolPaths(t *testing.T) {
	for _, tc := range []struct {
		err    error
		status int
	}{{openaivideo.ErrVideoBridgeBusy, 503}, {openaivideo.ErrVideoBridgeUnavailable, 503}, {openaivideo.ErrVideoExtractTimeout, 504}, {openaivideo.ErrVideoExpandedBodyTooLarge, 413}, {openaivideo.ErrInvalidMP4, 400}, {openaivideo.ErrVideoProbeRejected, 400}} {
		status, _, msg := videoPlanError(fmt.Errorf("%w: /tmp/secret-file.mp4", tc.err))
		require.Equal(t, tc.status, status)
		require.NotContains(t, msg, "secret-file")
	}
}
func TestVideoPlanLocalStreamNeverEligibleForNativeRelay(t *testing.T) {
	b := []byte(`{"model":"gpt-6","stream":true,"tools":[{"type":"video_read","execution":"server"}],"input":[{"role":"user","content":[{"type":"input_video_reference","execution":"server","file_id":"file-owned"}]}]}`)
	_, matched, err := openaivideo.Reference(b)
	require.True(t, matched)
	require.Error(t, err)
	id, matched, err := openaivideo.LocalReference(b)
	require.True(t, matched)
	require.NoError(t, err)
	require.Equal(t, "file-owned", id)
	ctx := openaivideo.WithFile(context.Background(), id, []byte("mp4"))
	require.Nil(t, openaivideo.File(openaivideo.WithoutFile(ctx)))
	require.NotEmpty(t, openaivideo.File(ctx))
	_, _, err = openaivideo.LocalReference([]byte(`{"stream":true,"tools":[{"type":"video_read","execution":"server"}],"input":[],"background":true}`))
	require.Error(t, err)
}
