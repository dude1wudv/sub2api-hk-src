//go:build unit

package handler

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"mime/quotedprintable"
	"net/http/httptest"
	"net/mail"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/enttest"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"
)

type recoverySessions struct {
	service.RefreshTokenCache
	refresh, mcp []int64
}

func (r *recoverySessions) DeleteUserRefreshTokens(_ context.Context, id int64) error {
	r.refresh = append(r.refresh, id)
	return nil
}
func (r *recoverySessions) RevokeAllGrants(_ context.Context, id int64) error {
	r.mcp = append(r.mcp, id)
	return nil
}

func TestPasswordRecovery(t *testing.T) {
	ctx := context.Background()
	host, port, messages := startLocalSMTPCaptureServer(t)
	settings := &forgotPasswordSettingRepoStub{values: map[string]string{
		service.SettingKeyFrontendURL: "https://console.example.com/portal/", service.SettingKeyEmailVerifyEnabled: "false",
		service.SettingKeyPasswordResetEnabled: "false", service.SettingKeySMTPHost: host, service.SettingKeySMTPPort: strconv.Itoa(port),
		service.SettingKeySMTPFrom: "noreply@example.com", service.SettingKeySMTPUsername: "smtp-user", service.SettingKeySMTPPassword: "smtp-test",
	}}
	db, err := sql.Open("sqlite", "file:password_recovery?mode=memory&cache=shared&_pragma=foreign_keys(1)")
	require.NoError(t, err)
	defer db.Close()
	client := enttest.NewClient(t, enttest.WithOptions(dbent.Driver(entsql.OpenDB(dialect.SQLite, db))))
	defer client.Close()
	_, err = db.Exec("CREATE TABLE user_personal_api_keys (user_id INTEGER PRIMARY KEY)")
	require.NoError(t, err)
	_, err = db.Exec("CREATE TABLE user_avatars (user_id INTEGER PRIMARY KEY, storage_provider, storage_key, url, content_type, byte_size, sha256)")
	require.NoError(t, err)
	repo := repository.NewUserRepository(client, db)
	srv := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: srv.Addr()})
	defer rdb.Close()
	email := service.NewEmailService(settings, repository.NewEmailCache(rdb))
	cfg := &config.Config{}
	ss := service.NewSettingService(settings, cfg)
	sessions := &recoverySessions{}
	auth := service.NewAuthService(client, repo, nil, sessions, cfg, ss, email, nil, nil, nil, nil, nil, nil)
	auth.SetMCPGrantRevoker(sessions)
	users := service.NewUserService(repo, settings, nil, nil)
	queue := service.NewEmailQueueService(email, 1)
	defer queue.Stop()
	totp := service.NewTotpService(repo, nil, repository.NewTotpCache(rdb), ss, email, queue)
	h := &Handlers{Auth: NewAuthHandler(cfg, auth, users, ss, nil, nil, totp, nil)}
	readMail := func() string {
		msg, err := mail.ReadMessage(strings.NewReader(waitCapturedEmail(t, messages)))
		require.NoError(t, err)
		body, err := io.ReadAll(quotedprintable.NewReader(msg.Body))
		require.NoError(t, err)
		return string(body)
	}
	create := func(address, role, source string) int64 {
		u, err := client.User.Create().SetEmail(address).SetRole(role).SetStatus(service.StatusActive).SetPasswordHash("placeholder").SetSignupSource(source).Save(ctx)
		require.NoError(t, err)
		_, err = db.Exec("INSERT INTO user_personal_api_keys VALUES (?)", u.ID)
		require.NoError(t, err)
		return u.ID
	}
	admin := create("admin@example.com", service.RoleAdmin, "email")
	id := create("oauth@example.com", service.RoleUser, "google")
	regular := create("regular@example.com", service.RoleUser, "email")
	identity, err := client.AuthIdentity.Create().SetUserID(id).SetProviderType("google").SetProviderKey("google").SetProviderSubject("subject").SetMetadata(map[string]any{"email": "other@example.com", "email_verified": true}).Save(ctx)
	require.NoError(t, err)
	_, err = auth.SendOAuthPasswordSetCode(ctx, id, "en")
	require.ErrorIs(t, err, service.ErrOAuthEmailPasswordResetUnavailable)
	_, err = auth.SendOAuthPasswordSetCode(ctx, regular, "en")
	require.ErrorIs(t, err, service.ErrOAuthEmailPasswordResetUnavailable)
	require.NoError(t, client.AuthIdentity.UpdateOneID(identity.ID).SetMetadata(map[string]any{"email": "oauth@example.com", "email_verified": true}).Exec(ctx))
	profile, err := users.GetProfileIdentitySummaries(ctx, id, nil)
	require.NoError(t, err)
	require.True(t, profile.EmailPasswordResetEligible)
	method, err := totp.GetVerificationMethod(ctx, id)
	require.NoError(t, err)
	require.Equal(t, "email", method.Method)
	require.NoError(t, totp.SendVerifyCode(ctx, id))
	waitCapturedEmail(t, messages)
	result, err := auth.SendOAuthPasswordSetCode(ctx, id, "zh")
	require.NoError(t, err)
	require.Equal(t, 60, result.CooldownSeconds)
	mail := readMail()
	_, err = auth.SendOAuthPasswordSetCode(ctx, id, "zh")
	require.ErrorIs(t, err, service.ErrVerifyCodeTooFrequent)
	var code string
	for _, key := range srv.Keys() {
		if strings.HasPrefix(key, "verify_code:oauth-password:") {
			data, err := repository.NewEmailCache(rdb).GetVerificationCode(ctx, strings.TrimPrefix(key, "verify_code:"))
			require.NoError(t, err)
			code = data.Code
		}
	}
	require.Len(t, code, 6)
	require.Contains(t, mail, code)
	require.True(t, srv.Exists("verify_code:oauth@example.com"))
	require.Error(t, auth.SetPasswordByEmailCode(ctx, id, code, "short", false))
	require.NoError(t, client.User.UpdateOneID(id).SetTotpEnabled(true).Exec(ctx))
	submit := func() *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest("PUT", "/api/v1/user/password/email", strings.NewReader(fmt.Sprintf(`{"verify_code":"%s","new_password":"new-password-123"}`, code)))
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: id})
		c.Set(middleware.ContextKeySessionID, "session-a")
		h.SetPasswordByEmail(c)
		return rec
	}
	rec := submit()
	require.Equal(t, 403, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), "STEP_UP_REQUIRED")
	_, err = totp.GrantStepUp(ctx, id, "session-a")
	require.NoError(t, err)
	rec = submit()
	require.Equal(t, 200, rec.Code, rec.Body.String())
	require.ErrorIs(t, auth.SetPasswordByEmailCode(ctx, id, code, "another-password", true), service.ErrInvalidVerifyCode)
	updated, err := repo.GetByID(ctx, id)
	require.NoError(t, err)
	require.True(t, updated.CheckPassword("new-password-123"))
	require.True(t, updated.TotpEnabled)
	require.False(t, auth.IsPasswordResetEnabled(ctx))
	require.Error(t, auth.RequestPasswordReset(ctx, "regular@example.com", "https://console.example.com"))
	send := func(actor int64, role, method string, target int64) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest("POST", "/", nil)
		c.Request.Header.Set("Origin", "https://wrong.example.com")
		c.Params = gin.Params{{Key: "id", Value: strconv.FormatInt(target, 10)}}
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: actor})
		c.Set(string(middleware.ContextKeyUserRole), role)
		c.Set("auth_method", method)
		h.Auth.AdminSendPasswordResetLink(c)
		return rec
	}
	require.Equal(t, 403, send(id, service.RoleUser, "jwt", regular).Code)
	require.Equal(t, 403, send(admin, service.RoleAdmin, "admin_api_key", regular).Code)
	require.Equal(t, 403, send(admin, service.RoleAdmin, "jwt", admin).Code)
	issue := func() string {
		rec := send(admin, service.RoleAdmin, "jwt", regular)
		require.Equal(t, 200, rec.Code, rec.Body.String())
		require.NotContains(t, rec.Body.String(), "token")
		require.NotContains(t, rec.Body.String(), "regular@example.com")
		require.NotContains(t, rec.Body.String(), "https://")
		mail := readMail()
		require.Contains(t, mail, "https://console.example.com/portal/reset-password?")
		require.NotContains(t, mail, "wrong.example.com")
		token := regexp.MustCompile("admin_[a-f0-9]{64}").FindString(mail)
		require.NotEmpty(t, token)
		require.NotContains(t, rec.Body.String(), token)
		return token
	}
	token := issue()
	require.Equal(t, 429, send(admin, service.RoleAdmin, "jwt", regular).Code)
	reset := func(token string) error {
		return auth.ResetPassword(ctx, "regular@example.com", token, "another-password")
	}
	srv.FastForward(31 * time.Minute)
	require.ErrorIs(t, reset(token), service.ErrInvalidResetToken)
	token = issue()
	require.Error(t, auth.ResetPassword(ctx, "regular@example.com", token, strings.Repeat("a", 73)))
	require.NoError(t, client.User.UpdateOneID(regular).SetRole(service.RoleAdmin).Exec(ctx))
	require.ErrorIs(t, reset(token), service.ErrInvalidResetToken)
	require.NoError(t, client.User.UpdateOneID(regular).SetRole(service.RoleUser).Exec(ctx))
	require.NoError(t, reset(token))
	require.ErrorIs(t, reset(token), service.ErrInvalidResetToken)
	require.Equal(t, []int64{id, regular}, sessions.refresh)
	require.Equal(t, sessions.refresh, sessions.mcp)
	var count int
	require.NoError(t, db.QueryRow("SELECT COUNT(*) FROM user_personal_api_keys WHERE user_id <> ?", admin).Scan(&count))
	require.Zero(t, count)
}
