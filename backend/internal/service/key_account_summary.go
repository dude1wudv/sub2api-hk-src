package service

import (
	"context"
	"fmt"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
)

// AccountWallet is the wallet snapshot of one user, in USD.
type AccountWallet struct {
	Balance float64
	Frozen  float64
}

// KeyAccountDayUsage summarizes one user's usage across all API keys for a local calendar day.
type KeyAccountDayUsage struct {
	Requests         int64   `json:"requests"`
	InputTokens      int64   `json:"input_tokens"`
	OutputTokens     int64   `json:"output_tokens"`
	CacheReadTokens  int64   `json:"cache_read_tokens"`
	CacheWriteTokens int64   `json:"cache_write_tokens"`
	TotalTokens      int64   `json:"total_tokens"`
	Cost             float64 `json:"cost"`
	ActualCost       float64 `json:"actual_cost"`
}

// GetAccountWallet reads one user's latest wallet balance directly from userRepo.
func (s *APIKeyService) GetAccountWallet(ctx context.Context, userID int64) (*AccountWallet, error) {
	if s == nil || s.userRepo == nil || userID <= 0 {
		return nil, fmt.Errorf("get account wallet: invalid user")
	}
	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("get account wallet: %w", err)
	}
	if user == nil {
		return nil, fmt.Errorf("get account wallet: %w", ErrUserNotFound)
	}
	return &AccountWallet{Balance: user.Balance, Frozen: user.FrozenBalance}, nil
}

// ListActiveSubscriptions returns the user's active subscriptions with their groups loaded.
func (s *APIKeyService) ListActiveSubscriptions(ctx context.Context, userID int64) ([]UserSubscription, error) {
	if s == nil || s.userSubRepo == nil || userID <= 0 {
		return nil, fmt.Errorf("list active subscriptions: invalid user")
	}
	subs, err := s.userSubRepo.ListActiveByUserID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list active subscriptions: %w", err)
	}
	return subs, nil
}

const userDashboardWholeAnswerGrace = time.Hour

// GetUserDayUsageSummary returns aggregated usage counters for one user over [dayStart, dayEnd).
func (s *UsageService) GetUserDayUsageSummary(ctx context.Context, userID int64, now, dayStart, dayEnd time.Time) (*KeyAccountDayUsage, error) {
	if s == nil || s.usageRepo == nil || userID <= 0 {
		return nil, fmt.Errorf("get user day usage summary: invalid user")
	}
	if today := timezone.StartOfDay(now); dayStart.Equal(today) && dayEnd.Equal(today.AddDate(0, 0, 1)) && now.Sub(today) >= userDashboardWholeAnswerGrace {
		stats, err := s.usageRepo.GetUserDashboardStats(ctx, userID)
		if err != nil {
			return nil, fmt.Errorf("get user day usage summary: %w", err)
		}
		if stats == nil {
			return nil, fmt.Errorf("get user day usage summary: empty dashboard stats")
		}
		return &KeyAccountDayUsage{
			Requests:         stats.TodayRequests,
			InputTokens:      stats.TodayInputTokens,
			OutputTokens:     stats.TodayOutputTokens,
			CacheReadTokens:  stats.TodayCacheReadTokens,
			CacheWriteTokens: stats.TodayCacheCreationTokens,
			TotalTokens:      stats.TodayTokens,
			Cost:             stats.TodayCost,
			ActualCost:       stats.TodayActualCost,
		}, nil
	}
	stats, err := s.usageRepo.GetUserStatsAggregated(ctx, userID, dayStart, dayEnd)
	if err != nil {
		return nil, fmt.Errorf("get user day usage summary: %w", err)
	}
	if stats == nil {
		return nil, fmt.Errorf("get user day usage summary: empty stats")
	}
	return &KeyAccountDayUsage{
		Requests:         stats.TotalRequests,
		InputTokens:      stats.TotalInputTokens,
		OutputTokens:     stats.TotalOutputTokens,
		CacheReadTokens:  stats.TotalCacheReadTokens,
		CacheWriteTokens: stats.TotalCacheCreationTokens,
		TotalTokens:      stats.TotalTokens,
		Cost:             stats.TotalCost,
		ActualCost:       stats.TotalActualCost,
	}, nil
}
