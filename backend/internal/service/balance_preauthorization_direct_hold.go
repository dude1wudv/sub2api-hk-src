package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	BalancePreauthorizationDirectPGHoldPrefix            = "pg-hold:"
	BalancePreauthorizationDirectPGHoldFingerprintPrefix = "pg-direct-hold:"
	balancePreauthorizationDirectPGHoldTTL               = 2 * time.Minute
)

func BalancePreauthorizationDirectPGHoldRequestID(rawID string) string {
	trimmed := strings.TrimSpace(rawID)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, BalancePreauthorizationDirectPGHoldPrefix) {
		return trimmed
	}
	return BalancePreauthorizationDirectPGHoldPrefix + trimmed
}

func (s *BalancePreauthorizationService) PreauthorizeDirectPGHold(
	ctx context.Context,
	rawRequestID string,
	apiKeyID int64,
	userID int64,
	holdAmount float64,
) (*BalancePreauthorizationGuard, error) {
	if s == nil {
		return nil, nil
	}
	ctx = nonNilContext(ctx)
	if !s.balanceHoldRuntimeEnabled(ctx) {
		return nil, nil
	}
	if invalidNonnegativeMoney(holdAmount) {
		return nil, balancePreauthorizationUnavailable(ErrInvalidBillingPreauthorizationEstimate)
	}
	quantized := QuantizeUsageBillingAmount(holdAmount)
	if quantized <= 0 {
		return nil, nil
	}
	requestID := BalancePreauthorizationDirectPGHoldRequestID(rawRequestID)
	if requestID == "" || apiKeyID <= 0 || userID <= 0 {
		return nil, balancePreauthorizationUnavailable(ErrInvalidBillingPreauthorizationEstimate)
	}
	authFingerprint := BalancePreauthorizationDirectPGHoldFingerprintPrefix + requestID
	expiresAt := time.Now().UTC().Add(balancePreauthorizationDirectPGHoldTTL)
	return s.authorizeFixedHold(ctx, requestID, apiKeyID, userID, authFingerprint, quantized, expiresAt)
}

func (s *BalancePreauthorizationService) PreauthorizeFixedAmount(
	ctx context.Context,
	requestID string,
	apiKeyID int64,
	userID int64,
	authorizationFingerprint string,
	holdAmount float64,
) (*BalancePreauthorizationGuard, error) {
	if s == nil {
		return nil, balancePreauthorizationUnavailable(errors.New("balance preauthorization service is nil"))
	}
	ctx = nonNilContext(ctx)
	if !s.balanceHoldRuntimeEnabled(ctx) {
		return nil, nil
	}
	requestID = strings.TrimSpace(requestID)
	authorizationFingerprint = strings.TrimSpace(authorizationFingerprint)
	if requestID == "" || authorizationFingerprint == "" || apiKeyID <= 0 || userID <= 0 || invalidNonnegativeMoney(holdAmount) {
		return nil, balancePreauthorizationUnavailable(ErrInvalidBillingPreauthorizationEstimate)
	}
	quantized := quantizeBillingHoldUpFromFloat(holdAmount)
	return s.authorizeFixedHold(ctx, requestID, apiKeyID, userID, authorizationFingerprint, quantized, time.Time{})
}

func (s *BalancePreauthorizationService) authorizeFixedHold(
	ctx context.Context,
	requestID string,
	apiKeyID int64,
	userID int64,
	authorizationFingerprint string,
	holdAmount float64,
	expiresAt time.Time,
) (*BalancePreauthorizationGuard, error) {
	if s.snapshotReader == nil || s.wallet == nil || s.watermarkWallet == nil || s.repo == nil {
		return nil, balancePreauthorizationUnavailable(errors.New("balance preauthorization dependency is unavailable"))
	}
	record, err := s.repo.PrepareBalancePreauthorization(ctx, &BalancePreauthorizationCommand{
		RequestID:                requestID,
		APIKeyID:                 apiKeyID,
		UserID:                   userID,
		AuthorizationFingerprint: authorizationFingerprint,
		HoldAmount:               holdAmount,
		ExpiresAt:                expiresAt,
	})
	if err != nil {
		return nil, balancePreauthorizationUnavailable(err)
	}
	if record == nil || record.RequestID != requestID || record.APIKeyID != apiKeyID ||
		record.UserID != userID ||
		record.HoldAmount != holdAmount ||
		(record.Status != BalanceSettlementPrepared && record.Status != BalanceSettlementAuthorized) {
		return nil, balancePreauthorizationUnavailable(fmt.Errorf("unexpected balance preauthorization state: %v", balancePreauthorizationRecordStatus(record)))
	}

	attemptID := BalancePreauthorizationAttemptID(requestID, apiKeyID)
	authorized, err := s.authorizePreauthWallet(ctx, userID, attemptID, record.HoldAmount)
	if err != nil {
		s.compensateAuthorizationFailure(requestID, apiKeyID, userID)
		return nil, balancePreauthorizationUnavailable(fmt.Errorf("authorize live balance: %w", err))
	}
	if authorized.Outcome == LiveBalanceOutcomeInsufficient {
		s.compensateAuthorizationFailure(requestID, apiKeyID, userID)
		return nil, ErrBalanceWithholdingFailed
	}
	if !liveBalanceAuthorizationSucceeded(authorized, record.HoldAmount) {
		s.compensateAuthorizationFailure(requestID, apiKeyID, userID)
		return nil, balancePreauthorizationUnavailable(fmt.Errorf(
			"authorize live balance returned outcome=%d state=%d",
			authorized.Outcome,
			authorized.State,
		))
	}
	if err := s.repo.MarkBalancePreauthorizationAuthorized(ctx, requestID, apiKeyID); err != nil {
		s.compensateAuthorizationFailure(requestID, apiKeyID, userID)
		return nil, balancePreauthorizationUnavailable(err)
	}

	core := &balancePreauthorizationGuardCore{
		service:       s,
		requestID:     requestID,
		apiKeyID:      apiKeyID,
		userID:        userID,
		attemptID:     attemptID,
		holdAmount:    record.HoldAmount,
		outputWindow:  0,
		ownerToken:    1,
		terminalState: balancePreauthorizationGuardActive,
	}
	return &BalancePreauthorizationGuard{core: core, ownerToken: 1}, nil
}
