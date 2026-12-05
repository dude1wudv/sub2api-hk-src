package handler

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/supportticket"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestSupportTicketScope(t *testing.T) {
	for _, test := range []struct {
		name       string
		flag       string
		role       string
		admin      bool
		restricted bool
		want       int
	}{
		{name: "absent flag", role: "admin", admin: true, want: http.StatusNotFound},
		{name: "user workspace", flag: "true", role: "user", want: http.StatusNoContent},
		{name: "administrator uses own workspace", flag: "true", role: "admin", want: http.StatusNoContent},
		{name: "anonymous", flag: "true", want: http.StatusUnauthorized},
		{name: "user on administration route", flag: "true", role: "user", admin: true, want: http.StatusForbidden},
		{name: "restricted administrator", flag: "true", role: "admin", admin: true, restricted: true, want: http.StatusForbidden},
		{name: "full administrator", flag: "true", role: "admin", admin: true, want: http.StatusNoContent},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("SUPPORT_TICKETS_ENABLED", test.flag)
			router := gin.New()
			handler := NewTicketHandler(nil)
			router.Use(func(c *gin.Context) {
				if test.role != "" {
					c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 9})
					c.Set(string(middleware.ContextKeyUserRole), test.role)
				}
				if test.restricted {
					c.Request = c.Request.WithContext(adminaccess.WithPrincipal(c.Request.Context(), &adminaccess.Principal{}))
				}
			})
			router.GET("/tickets", handler.Scope(test.admin), func(c *gin.Context) {
				require.Equal(t, supportticket.Actor{ID: 9, Admin: test.admin}, ticketActor(c))
				c.Status(http.StatusNoContent)
			})
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/tickets", nil))
			require.Equal(t, test.want, recorder.Code)
			require.Equal(t, "private, no-store", recorder.Header().Get("Cache-Control"))
		})
	}
}

func TestSupportTicketMultipartRejectsInjectedOwner(t *testing.T) {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	require.NoError(t, form.WriteField("subject", "Help"))
	require.NoError(t, form.WriteField("body", "My message"))
	require.NoError(t, form.WriteField("user_id", "8"))
	require.NoError(t, form.Close())
	request := httptest.NewRequest(http.MethodPost, "/tickets", &body)
	request.Header.Set("Content-Type", form.FormDataContentType())
	_, err := readTicketForm(request, true, false)
	require.ErrorIs(t, err, supportticket.ErrInput)
}
