//go:build unit

package middleware

import (
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestAdminPasswordResetLimits(t *testing.T) {
	f := &fakePanelAllower{}
	limiter := &PanelRateLimiter{limiter: f}
	run := func(id int64) int {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest("POST", "/", nil)
		c.Set(string(ContextKeyUser), AuthSubject{UserID: id})
		limiter.AdminPasswordReset()(c)
		return rec.Code
	}
	require.Equal(t, 401, run(0))
	for i := 0; i < 3; i++ {
		require.Equal(t, 200, run(1))
	}
	require.Equal(t, 429, run(1))
	require.Equal(t, 200, run(2))
	f.counts["panel:admin_password_reset:1h0m0s:2"] = 20
	require.Equal(t, 429, run(2))
	f.err = errors.New("offline")
	require.Equal(t, 503, run(3))
}
