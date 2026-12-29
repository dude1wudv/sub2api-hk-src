package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"net/url"
	"strconv"
	"strings"
	"time"

	dbuser "github.com/Wei-Shaw/sub2api/ent/user"
	"github.com/Wei-Shaw/sub2api/internal/config"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/passwordpolicy"
)

var ErrOAuthEmailPasswordResetUnavailable = infraerrors.Forbidden("OAUTH_EMAIL_PASSWORD_RESET_UNAVAILABLE", "a verified OAuth email is required")

func recoveryAccount(u *User) bool {
	if u == nil || u.ID <= 0 || u.Role != RoleUser || !u.IsActive() || u.DeletedAt != nil {
		return false
	}
	email := strings.ToLower(strings.TrimSpace(u.Email))
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || len(email) > 255 || isReservedEmail(email) {
		return false
	}
	domain := email[strings.LastIndexByte(email, '@')+1:]
	return strings.Contains(domain, ".") && !strings.HasSuffix(domain, ".local") && !strings.HasSuffix(domain, ".invalid") && !strings.HasSuffix(domain, ".")
}

// Login backfills an email identity even for OAuth sessions. Require the signup
// provider's verified claim for the current primary address.
func verifiedOAuthInbox(u *User, records []UserAuthIdentityRecord) bool {
	if !recoveryAccount(u) || normalizeOAuthSignupSource(u.SignupSource) == "email" {
		return false
	}
	for _, r := range records {
		if r.ProviderType != u.SignupSource || r.ProviderSubject == "" {
			continue
		}
		address, _ := r.Metadata["email"].(string)
		if r.Metadata["email_verified"] == true && strings.EqualFold(strings.TrimSpace(address), strings.TrimSpace(u.Email)) {
			return true
		}
	}
	return false
}

func oauthInboxAvailable(ctx context.Context, repo UserRepository, email *EmailService, u *User) (bool, error) {
	if !recoveryAccount(u) || normalizeOAuthSignupSource(u.SignupSource) == "email" {
		return false, nil
	}
	records, err := repo.ListUserAuthIdentities(ctx, u.ID)
	if err != nil {
		return false, ErrServiceUnavailable
	}
	if !verifiedOAuthInbox(u, records) || email == nil {
		return false, nil
	}
	if _, err = email.GetSMTPConfig(ctx); errors.Is(err, ErrEmailNotConfigured) {
		return false, nil
	} else if err != nil {
		return false, ErrServiceUnavailable
	}
	return true, nil
}

// Bind each proof to the current mailbox and password as well as the user ID.
func recoveryKey(purpose string, u *User) string {
	return fmt.Sprintf("%s:%d:%d", purpose, u.ID, resolvedTokenVersion(u))
}

// Scope only the mailer's code storage. Keep the real recipient and existing
// templates, resend cooldown and verification attempt limits.
type passwordCodeCache struct {
	EmailCache
	key string
}

func (c passwordCodeCache) GetVerificationCode(ctx context.Context, _ string) (*VerificationCodeData, error) {
	return c.EmailCache.GetVerificationCode(ctx, c.key)
}
func (c passwordCodeCache) SetVerificationCode(ctx context.Context, _ string, data *VerificationCodeData, ttl time.Duration) error {
	return c.EmailCache.SetVerificationCode(ctx, c.key, data, ttl)
}

type PasswordMailResult struct {
	EmailMasked      string `json:"email_masked"`
	ExpiresInMinutes int    `json:"expires_in_minutes"`
	CooldownSeconds  int    `json:"cooldown_seconds,omitempty"`
	UserID           int64  `json:"user_id,omitempty"`
}

func (s *AuthService) oauthPasswordUser(ctx context.Context, id int64) (*User, error) {
	if s.emailService == nil || s.emailService.cache == nil || s.settingService == nil {
		return nil, ErrServiceUnavailable
	}
	u, err := s.userRepo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	ok, err := oauthInboxAvailable(ctx, s.userRepo, s.emailService, u)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrOAuthEmailPasswordResetUnavailable
	}
	return u, nil
}

func (s *AuthService) SendOAuthPasswordSetCode(ctx context.Context, id int64, locale string) (*PasswordMailResult, error) {
	u, err := s.oauthPasswordUser(ctx, id)
	if err != nil {
		return nil, err
	}
	mailer := *s.emailService
	mailer.cache = passwordCodeCache{mailer.cache, recoveryKey("oauth-password", u)}
	if err := mailer.SendVerifyCode(ctx, u.Email, s.settingService.GetSiteName(ctx), locale); err != nil {
		if errors.Is(err, ErrVerifyCodeTooFrequent) {
			return nil, err
		}
		return nil, ErrServiceUnavailable
	}
	return &PasswordMailResult{EmailMasked: MaskEmail(u.Email), ExpiresInMinutes: int(verifyCodeTTL / time.Minute), CooldownSeconds: int(verifyCodeCooldown / time.Second)}, nil
}

func (s *AuthService) SetPasswordByEmailCode(ctx context.Context, id int64, code, password string, stepUpGranted bool) error {
	if err := passwordpolicy.Validate(password); err != nil {
		return err
	}
	u, err := s.oauthPasswordUser(ctx, id)
	if err != nil {
		return err
	}
	if u.TotpEnabled && !stepUpGranted {
		return infraerrors.Forbidden("STEP_UP_REQUIRED", "recent two-factor verification required")
	}
	if err := s.emailService.VerifyCode(ctx, recoveryKey("oauth-password", u), code); err != nil {
		return err
	}
	return s.commitRecoveryPassword(ctx, u, password)
}

const adminResetPrefix = "admin_"

func (s *AuthService) AdminSendPasswordResetLink(ctx context.Context, actorID, targetID int64, locale string) (*PasswordMailResult, error) {
	if actorID <= 0 || actorID == targetID {
		return nil, infraerrors.Forbidden("ADMIN_PASSWORD_RESET_SELF_TARGET", "another account is required")
	}
	if s.emailService == nil || s.emailService.cache == nil || s.settingService == nil {
		return nil, ErrServiceUnavailable
	}
	actor, err := s.userRepo.GetByID(ctx, actorID)
	if err != nil {
		return nil, err
	}
	if actor == nil || !actor.IsAdmin() || !actor.IsActive() || actor.DeletedAt != nil {
		return nil, infraerrors.Forbidden("ADMIN_REQUIRED", "active administrator required")
	}
	u, err := s.userRepo.GetByID(ctx, targetID)
	if err != nil {
		return nil, err
	}
	if !recoveryAccount(u) {
		return nil, infraerrors.BadRequest("ADMIN_PASSWORD_RESET_UNAVAILABLE", "an active standard account with a deliverable email is required")
	}
	base, err := config.ValidateFrontendBaseURL(s.settingService.GetFrontendURL(ctx))
	if err != nil {
		return nil, infraerrors.InternalServer("FRONTEND_URL_NOT_CONFIGURED", "invalid frontend URL")
	}
	mailer := s.emailService
	if _, err = mailer.GetSMTPConfig(ctx); err != nil {
		return nil, err
	}
	if mailer.cache.IsPasswordResetEmailInCooldown(ctx, u.Email) {
		return nil, ErrVerifyCodeTooFrequent
	}
	if err = mailer.cache.SetPasswordResetEmailCooldown(ctx, u.Email, passwordResetEmailCooldown); err != nil {
		return nil, ErrServiceUnavailable
	}
	raw, err := mailer.GeneratePasswordResetToken()
	if err != nil {
		return nil, ErrServiceUnavailable
	}
	token := adminResetPrefix + raw
	key := recoveryKey("admin-reset", u)
	data := &PasswordResetTokenData{Token: hashPasswordResetToken(token), CreatedAt: time.Now()}
	if err = mailer.cache.SetPasswordResetToken(ctx, key, data, passwordResetTokenTTL); err != nil {
		return nil, ErrServiceUnavailable
	}
	link := strings.TrimRight(base, "/") + "/reset-password?email=" + url.QueryEscape(u.Email) + "&token=" + token
	if err = mailer.deliverAdminReset(ctx, u.Email, s.settingService.GetSiteName(ctx), link, locale); err != nil {
		_, _ = mailer.cache.ConsumePasswordResetToken(context.WithoutCancel(ctx), key, data.Token)
		return nil, ErrServiceUnavailable
	}
	return &PasswordMailResult{UserID: u.ID, EmailMasked: MaskEmail(u.Email), ExpiresInMinutes: int(passwordResetTokenTTL / time.Minute)}, nil
}

func (s *EmailService) deliverAdminReset(ctx context.Context, email, siteName, link, locale string) error {
	if s.notificationEmailService != nil {
		err := s.notificationEmailService.Send(ctx, NotificationEmailSendInput{Event: NotificationEmailEventAuthPasswordReset, Locale: locale, RecipientEmail: email, RecipientName: emailRecipientName(email), Variables: map[string]string{"reset_url": link, "expires_in_minutes": strconv.Itoa(int(passwordResetTokenTTL / time.Minute))}})
		if err == nil || !shouldFallbackNotificationEmail(err) {
			return err
		}
	}
	return s.SendEmail(ctx, email, fmt.Sprintf("[%s] 密码重置请求", siteName), s.buildPasswordResetEmailBody(link, siteName))
}

func (s *AuthService) resetWithAdminLink(ctx context.Context, email, token, password string) error {
	if err := passwordpolicy.Validate(password); err != nil {
		return err
	}
	if s.emailService == nil || s.emailService.cache == nil {
		return ErrServiceUnavailable
	}
	u, err := s.userRepo.GetByEmail(ctx, email)
	if err != nil && !errors.Is(err, ErrUserNotFound) {
		return ErrServiceUnavailable
	}
	if err != nil || !recoveryAccount(u) || !strings.EqualFold(u.Email, email) {
		return ErrInvalidResetToken
	}
	if err = s.emailService.ConsumePasswordResetToken(ctx, recoveryKey("admin-reset", u), token); err != nil {
		return err
	}
	return s.commitRecoveryPassword(ctx, u, password)
}

// Conditional update also serializes simultaneous correct OTP submissions. A
// stale proof cannot overwrite a changed password, role, TOTP state or mailbox.
func (s *AuthService) commitRecoveryPassword(ctx context.Context, u *User, password string) error {
	if s.entClient == nil {
		return ErrServiceUnavailable
	}
	hash, err := s.HashNewPassword(password)
	if err != nil {
		return err
	}
	tx, err := s.entClient.Tx(ctx)
	if err != nil {
		return ErrServiceUnavailable
	}
	defer func() { _ = tx.Rollback() }()
	n, err := tx.User.Update().Where(
		dbuser.IDEQ(u.ID), dbuser.EmailEQ(u.Email), dbuser.PasswordHashEQ(u.PasswordHash),
		dbuser.RoleEQ(RoleUser), dbuser.StatusEQ(StatusActive), dbuser.DeletedAtIsNil(),
		dbuser.TotpEnabledEQ(u.TotpEnabled), dbuser.SignupSourceEQ(u.SignupSource),
	).SetPasswordHash(hash).Save(ctx)
	if err != nil {
		return ErrServiceUnavailable
	}
	if n != 1 {
		return ErrInvalidResetToken
	}
	if _, err = tx.Client().ExecContext(ctx, "DELETE FROM user_personal_api_keys WHERE user_id = $1", u.ID); err != nil {
		return ErrServiceUnavailable
	}
	if err = tx.Commit(); err != nil {
		return ErrServiceUnavailable
	}
	revokeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err = s.RevokeAllUserTokens(revokeCtx, u.ID); err != nil {
		slog.Error("password recovery session revocation failed", "user_id", u.ID, "error", err)
	}
	return nil
}
