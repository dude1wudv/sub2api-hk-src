package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"
)

const (
	settlementLowBalanceCooldown           = 30 * time.Minute
	settlementLowBalanceCooldownMaxEntries = 4096
	settlementLowBalanceLoadTimeout        = 3 * time.Second
	settlementLowBalanceLoadAttempts       = 3
	settlementLowBalanceLoadBackoff        = 150 * time.Millisecond
)

// balanceNotifyUserReader 是提醒服务取完整用户（收件人、用户名）所需的最小接口。
type balanceNotifyUserReader interface {
	GetByID(ctx context.Context, id int64) (*User, error)
}

// SetUserReader 注入读取用户的仓储。合并结算的低余额提醒只在真的穿越阈值时才读一次用户；
// 未注入时结算观察者什么也不做。
func (s *BalanceNotifyService) SetUserReader(reader balanceNotifyUserReader) {
	s.userReader = reader
}

// settlementAlertTracker 是按用户的提醒冷却表。
type settlementAlertTracker struct {
	mu sync.Mutex
	at map[int64]time.Time
}

func (t *settlementAlertTracker) claim(userID int64, now time.Time, cooldown time.Duration) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if last, ok := t.at[userID]; ok && now.Sub(last) < cooldown {
		return false
	}
	if t.at == nil {
		t.at = make(map[int64]time.Time)
	}
	if len(t.at) >= settlementLowBalanceCooldownMaxEntries {
		for id, last := range t.at {
			if now.Sub(last) >= cooldown {
				delete(t.at, id)
			}
		}
	}
	t.at[userID] = now
	return true
}

func (t *settlementAlertTracker) release(userID int64, claimedAt time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if last, ok := t.at[userID]; ok && last.Equal(claimedAt) {
		delete(t.at, userID)
	}
}

func (t *settlementAlertTracker) syncCooldown(userID int64, claimedAt, now time.Time, cooldown, retryAfter time.Duration) {
	if retryAfter <= 0 {
		retryAfter = time.Second
	}
	if retryAfter > cooldown {
		retryAfter = cooldown
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if last, ok := t.at[userID]; ok && last.Equal(claimedAt) {
		t.at[userID] = now.Add(retryAfter - cooldown)
	}
}

func (s *BalanceNotifyService) settlementNow() time.Time {
	if s.clock != nil {
		return s.clock()
	}
	return time.Now()
}

// ObserveBalanceSettlements 实现 UsageBalanceSettlementObserver：对一次已提交的结算 flush
// 里的每个用户判断余额提醒：向下穿越阈值时发邮件（30m 冷却）并推 Bark；已低于阈值且开启
// Bark 的用户每 1 分钟跨节点重复推送一次实时余额。
func (s *BalanceNotifyService) ObserveBalanceSettlements(ctx context.Context, results []UsageBalanceSettlementResult) {
	if s == nil || s.userReader == nil || (s.emailService == nil && s.getPushNotifier() == nil) || s.settingRepo == nil || len(results) == 0 {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if ctx.Err() != nil {
		return
	}
	hasCandidate := false
	for i := range results {
		if results[i].NotifyEnabled && results[i].Amount > 0 {
			hasCandidate = true
			break
		}
	}
	if !hasCandidate {
		return
	}
	cfgCtx, cancel := context.WithTimeout(ctx, settlementLowBalanceLoadTimeout)
	globalEnabled, globalThreshold, rechargeURL := s.getBalanceNotifyConfig(cfgCtx)
	cancel()
	if !globalEnabled || ctx.Err() != nil {
		return
	}
	var siteName string
	var siteNameLoaded bool
	for i := range results {
		if ctx.Err() != nil {
			return
		}
		s.observeSettledBalance(ctx, &results[i], globalThreshold, rechargeURL, &siteName, &siteNameLoaded)
	}
}

func (s *BalanceNotifyService) observeSettledBalance(
	ctx context.Context,
	r *UsageBalanceSettlementResult,
	globalThreshold float64,
	rechargeURL string,
	siteName *string,
	siteNameLoaded *bool,
) {
	if !r.NotifyEnabled || r.Amount <= 0 {
		return
	}
	probe := &User{
		ID:                         r.UserID,
		BalanceNotifyEnabled:       true,
		BalanceNotifyThreshold:     r.NotifyThreshold,
		BalanceNotifyThresholdType: r.NotifyThresholdType,
		TotalRecharged:             r.TotalRecharged,
	}
	threshold, ok := resolveUserEffectiveThresholdFromGlobal(probe, globalThreshold)
	if !ok {
		return
	}
	newBalance := r.NewBalance
	oldBalance := newBalance + r.Amount
	if newBalance >= threshold {
		return
	}
	if ctx.Err() != nil {
		return
	}
	crossed := crossedDownward(oldBalance, newBalance, threshold)
	claimedAt := s.settlementNow()

	if crossed && s.settlementAlerts.claim(r.UserID, claimedAt, settlementLowBalanceCooldown) {
		userCtx, cancel := context.WithTimeout(ctx, settlementLowBalanceLoadTimeout)
		defer cancel()

		user, err := s.loadAlertUser(userCtx, r.UserID)
		if err != nil {
			s.settlementAlerts.release(r.UserID, claimedAt)
			slog.Warn("settlement low balance alert skipped: user unavailable", "user_id", r.UserID, "error", err)
			return
		}
		if !user.BalanceNotifyEnabled {
			s.settlementAlerts.release(r.UserID, claimedAt)
			return
		}
		if ctx.Err() != nil {
			s.settlementAlerts.release(r.UserID, claimedAt)
			return
		}
		if !*siteNameLoaded {
			*siteName = s.getSiteName(userCtx)
			if ctx.Err() != nil {
				s.settlementAlerts.release(r.UserID, claimedAt)
				return
			}
			*siteNameLoaded = true
		}
		deductionKey := fmt.Sprintf("settlement:%d:%d", r.UserID, claimedAt.UnixNano())
		if s.claimLocalPushCooldown(r.UserID, claimedAt) {
			s.dispatchLowBalancePushAsync(r.UserID, newBalance, threshold, claimedAt)
		}
		if s.emailService != nil {
			recipients := s.collectBalanceNotifyRecipients(user)
			s.sendBalanceLowEmails(userCtx, recipients, user.ID, user.Username, user.Email, newBalance, threshold, *siteName, rechargeURL, deductionKey)
		}
		return
	}

	if !r.BarkNotifyEnabled {
		return
	}
	if !s.claimLocalPushCooldown(r.UserID, claimedAt) {
		return
	}
	s.dispatchLowBalancePushAsync(r.UserID, newBalance, threshold, claimedAt)
}

func (s *BalanceNotifyService) loadAlertUser(ctx context.Context, userID int64) (*User, error) {
	backoff := settlementLowBalanceLoadBackoff
	if s.loadRetryBackoff > 0 {
		backoff = s.loadRetryBackoff
	}
	var lastErr error
	for attempt := 0; attempt < settlementLowBalanceLoadAttempts; attempt++ {
		if ctx.Err() != nil {
			return nil, errors.Join(lastErr, ctx.Err())
		}
		if attempt > 0 {
			timer := time.NewTimer(time.Duration(attempt) * backoff)
			select {
			case <-ctx.Done():
				timer.Stop()
				return nil, errors.Join(lastErr, ctx.Err())
			case <-timer.C:
			}
		}
		user, err := s.userReader.GetByID(ctx, userID)
		if err == nil && user != nil && user.ID == userID {
			return user, nil
		}
		if err == nil {
			err = ErrUserNotFound
		}
		lastErr = err
		if errors.Is(err, ErrUserNotFound) || ctx.Err() != nil {
			break
		}
	}
	return nil, lastErr
}
