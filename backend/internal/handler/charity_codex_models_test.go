package handler

import (
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestCharityCodexModelsManifestLimitsAndETag(t *testing.T) {
	source := &service.OpenAIModelsResponse{
		Body: []byte(`{"models":[{"slug":"large","context_window":1048576,"max_context_window":1048576,"auto_compact_token_limit":null},{"slug":"small","context_window":100000,"max_context_window":250000,"auto_compact_token_limit":90000}]}`),
		ETag: `"upstream"`,
	}
	manifest, err := charityCodexModelsManifest(source, source.ETag)
	require.NoError(t, err)
	require.False(t, manifest.NotModified)
	require.NotEqual(t, source.ETag, manifest.ETag)
	require.JSONEq(t, `{"models":[{"slug":"large","context_window":272000,"max_context_window":272000,"auto_compact_token_limit":240000},{"slug":"small","context_window":100000,"max_context_window":250000,"auto_compact_token_limit":90000}]}`, string(manifest.Body))

	cached, err := charityCodexModelsManifest(source, manifest.ETag)
	require.NoError(t, err)
	require.True(t, cached.NotModified)
	require.Empty(t, cached.Body)
}
