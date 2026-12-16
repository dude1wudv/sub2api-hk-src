//go:build unit

package admin

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestCodexReasoningXHighCompatAdminSettings(t *testing.T) {
	t.Cleanup(service.ResetGatewayForwardingSettingsCacheForUnitTest())
	const key = "codex_reasoning_xhigh_compat_enabled"
	require.Equal(t, key, service.SettingKeyCodexReasoningXHighCompatEnabled)
	h, repo := newStepUpSwitchTestHandler(t, map[string]string{})
	check := func(rec *httptest.ResponseRecorder, want bool) {
		t.Helper()
		require.Equal(t, http.StatusOK, rec.Code)
		var response struct {
			Data map[string]any `json:"data"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
		require.Equal(t, want, response.Data[key])
		require.Equal(t, want, h.settingService.IsCodexReasoningXHighCompatEnabled(t.Context()))
	}
	get := func() *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/settings", nil)
		h.GetSettings(c)
		return rec
	}
	legacy := map[string]any{"site_name": "Example Gateway"}
	check(get(), true)
	check(doUpdateSettings(t, h, legacy, nil), true)
	check(doUpdateSettings(t, h, map[string]any{key: false}, nil), false)
	require.Equal(t, "false", repo.values[key])
	check(doUpdateSettings(t, h, legacy, nil), false)
	require.Equal(t, "false", repo.values[key])
	check(get(), false)
	check(doUpdateSettings(t, h, map[string]any{key: true}, nil), true)
	require.Equal(t, "true", repo.values[key])
}
