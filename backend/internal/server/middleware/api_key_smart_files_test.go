//go:build unit

package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestSmartVideoGroupSkipsDisabledAndOtherPlatforms(t *testing.T) {
	var keys []*service.APIKey
	for i, platform := range []string{service.PlatformAnthropic, service.PlatformOpenAI, service.PlatformOpenAI} {
		g := &service.Group{ID: int64(i + 1), Platform: platform}
		keys = append(keys, &service.APIKey{ID: 9, Group: g, GroupID: &g.ID})
	}
	enabled := func(key *service.APIKey) bool { return *key.GroupID != 2 }
	require.Same(t, keys[2], smartVideoFileGroup(keys, false, enabled))
	require.Nil(t, smartVideoFileGroup(keys[:2], false, enabled))
	require.Same(t, keys[1], smartVideoFileGroup(keys, true, enabled))
	keys[2].Group.ClaudeCodeOnly = true
	require.Nil(t, smartVideoFileGroup(keys, false, enabled))
}

func TestSmartVideoRejectsUnsupportedGroupAndPreservesUpload(t *testing.T) {
	group := &service.Group{ID: 122, Status: service.StatusActive, Platform: service.PlatformAnthropic}
	keys := newSmartRoutingMiddlewareKeyService(group)
	key := &service.APIKey{ID: 17, UserID: 7, GroupID: &group.ID, Group: group, RoutingGroupIDs: []int64{group.ID}}
	for _, path := range []string{"/v1/files", "/files"} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		const payload = "--b\r\nContent-Disposition: form-data; name=\"file\"; filename=\"clip.mp4\"\r\n\r\nbytes\r\n--b--\r\n"
		c.Request = httptest.NewRequest(http.MethodPost, path, strings.NewReader(payload))
		c.Request.Header.Set("Content-Type", "multipart/form-data; boundary=b")
		_, ok := resolveSmartRoutingKey(c, keys, smartRoutingGateways{openai: &service.OpenAIGatewayService{}}, key, false)
		require.False(t, ok)
		require.Equal(t, 400, c.Writer.Status())
		require.Equal(t, payload, string(mustReadMiddlewareRequestBody(t, c.Request)))
	}
}
