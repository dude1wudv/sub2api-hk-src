package service

import (
	"context"
	"errors"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"go.uber.org/zap"
)

var errCircuitBreakerNoRepo = errors.New("account circuit breaker: account repository is not configured")

// SchedulerAccountRefresher enqueues an account_changed event into scheduler_outbox
// so a tripped account returns to scheduling buckets after cooldown expires.
type SchedulerAccountRefresher interface {
	RefreshSchedulerAccount(ctx context.Context, accountID int64) error
}

func (s *RateLimitService) SetAccountCircuitBreaker(b *AccountCircuitBreaker) {
	if s == nil {
		return
	}
	s.circuitBreaker = b
}

func (s *RateLimitService) AccountCircuitBreaker() *AccountCircuitBreaker {
	if s == nil {
		return nil
	}
	return s.circuitBreaker
}

func (s *RateLimitService) AccountCircuitOpen(accountID int64) bool {
	if s == nil {
		return false
	}
	return s.circuitBreaker.IsOpen(accountID)
}

func (s *RateLimitService) persistAccountCircuitTrip(ctx context.Context, trip AccountCircuitTrip) error {
	if s == nil || s.accountRepo == nil {
		return errCircuitBreakerNoRepo
	}
	if err := s.accountRepo.SetTempUnschedulable(ctx, trip.AccountID, trip.Until, trip.Reason); err != nil {
		return err
	}
	s.notifyAccountSchedulingBlocked(&Account{ID: trip.AccountID, Platform: trip.Platform, Name: trip.AccountName}, trip.Until, "circuit_breaker")
	logger.L().With(zap.String("component", "service.account_circuit_breaker")).Info(
		"account_circuit_breaker.persisted",
		zap.Int64("account_id", trip.AccountID),
		zap.Time("until", trip.Until),
		zap.Duration("cooldown", trip.Cooldown.Round(time.Second)),
	)
	return nil
}

func (s *RateLimitService) CircuitRecoveryIn() (time.Duration, bool) {
	if s == nil {
		return 0, false
	}
	return s.circuitBreaker.EarliestRecovery()
}

func (s *GatewayService) AccountCircuitOpen(accountID int64) bool {
	return s != nil && s.rateLimitService.AccountCircuitOpen(accountID)
}

func (s *GatewayService) CircuitRecoveryIn() (time.Duration, bool) {
	if s == nil {
		return 0, false
	}
	return s.rateLimitService.CircuitRecoveryIn()
}

func (s *OpenAIGatewayService) AccountCircuitOpen(accountID int64) bool {
	return s != nil && s.rateLimitService.AccountCircuitOpen(accountID)
}

func (s *OpenAIGatewayService) CircuitRecoveryIn() (time.Duration, bool) {
	if s == nil {
		return 0, false
	}
	return s.rateLimitService.CircuitRecoveryIn()
}
