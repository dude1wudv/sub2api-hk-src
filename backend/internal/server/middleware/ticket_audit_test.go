//go:build unit

package middleware

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestSupportTicketAuditOmitsPrivateBodies(t *testing.T) {
	repo := &auditCaptureRepository{}
	audit := service.NewAuditLogService(repo, nil)
	audit.Start()
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set(string(ContextKeyUser), AuthSubject{UserID: 77}) })
	router.Use(gin.HandlerFunc(NewAuditLogMiddleware(audit)))
	for _, base := range []string{"/api/v1/tickets", "/api/v1/admin/tickets"} {
		for _, path := range []string{base, base + "/:id/replies"} {
			router.POST(path, func(c *gin.Context) {
				body, err := io.ReadAll(c.Request.Body)
				require.NoError(t, err)
				require.Equal(t, "private-ticket-canary", string(body))
				c.Status(http.StatusCreated)
			})
			recorder := httptest.NewRecorder()
			target := strings.Replace(path, ":id", "1", 1)
			router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, target, strings.NewReader("private-ticket-canary")))
			require.Equal(t, http.StatusCreated, recorder.Code)
		}
	}
	audit.Stop()
	repo.mu.Lock()
	defer repo.mu.Unlock()
	require.Len(t, repo.logs, 4)
	for _, entry := range repo.logs {
		require.Equal(t, "<private support ticket body omitted>", entry.RequestBody)
	}
	require.False(t, ticketAuditRoute("/api/v1/tickets-other"))
}
