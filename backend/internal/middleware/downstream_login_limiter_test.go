package middleware

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func sendDownstreamLoginReq(router http.Handler, slug, username string) *httptest.ResponseRecorder {
	body, _ := json.Marshal(map[string]string{"username": username, "password": "wrong"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/downstream/"+slug+"/login", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func TestDownstreamLoginLimiter_UserAndSlugLockouts(t *testing.T) {
	_, client := newLoginEmailRateLimitTestRedis(t)
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.POST("/api/v1/downstream/:slug/login", NewDownstreamLoginLimiter(client).Middleware(), func(c *gin.Context) {
		c.Status(http.StatusUnauthorized)
	})

	// Per-(slug, username) triggers cooldown after 5 failed attempts
	for i := 0; i < loginDelayThreshold; i++ {
		w := sendDownstreamLoginReq(router, "slugalpha123", "Alice")
		require.Equal(t, http.StatusUnauthorized, w.Code)
	}
	locked := sendDownstreamLoginReq(router, "slugalpha123", "alice")
	require.Equal(t, http.StatusTooManyRequests, locked.Code)
	require.NotEmpty(t, locked.Header().Get("Retry-After"))

	// Another username on the same slug still works until aggregate slug threshold (15)
	other := sendDownstreamLoginReq(router, "slugalpha123", "bob")
	require.Equal(t, http.StatusUnauthorized, other.Code)

	// Different slug starts fresh and locks out across distinct usernames at downstreamSlugDelayThreshold
	for i := 0; i < downstreamSlugDelayThreshold; i++ {
		w := sendDownstreamLoginReq(router, "slugbeta999", "spray-"+strconv.Itoa(i))
		require.Equal(t, http.StatusUnauthorized, w.Code)
	}
	slugLocked := sendDownstreamLoginReq(router, "slugbeta999", "fresh-user")
	require.Equal(t, http.StatusTooManyRequests, slugLocked.Code)

	// Multibyte usernames share the same policy as ASCII usernames of the same length.
	username := strings.Repeat("客", 32)
	for i := 0; i < loginDelayThreshold; i++ {
		require.Equal(t, http.StatusUnauthorized, sendDownstreamLoginReq(router, "sluggamma999", username).Code)
	}
	require.Equal(t, http.StatusTooManyRequests, sendDownstreamLoginReq(router, "sluggamma999", username).Code)
}
