package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
)

func (s *BalancePreauthorizationService) RecoverBalancePreauthorization(
	ctx context.Context,
	record BalancePreauthorizationRecord,
) error {
	if record.TeamID != nil && s != nil {
		var err error
		s, err = s.forTeamPreauthorization(*record.TeamID)
		if err != nil {
			return err
		}
	}
	if s == nil || s.wallet == nil || s.repo == nil {
		return balancePreauthorizationUnavailable(errors.New("balance preauthorization recovery dependency is unavailable"))
	}
	if strings.TrimSpace(record.RequestID) == "" || record.APIKeyID <= 0 || record.UserID <= 0 ||
		record.HoldAmount < 0 || record.Amount < 0 ||
		math.IsNaN(record.HoldAmount) || math.IsInf(record.HoldAmount, 0) ||
		math.IsNaN(record.Amount) || math.IsInf(record.Amount, 0) {
		return balancePreauthorizationUnavailable(ErrInvalidBillingPreauthorizationEstimate)
	}
	ctx = nonNilContext(ctx)
	switch record.Status {
	case BalanceSettlementPrepared:
		if err := s.repo.BeginBalancePreauthorizationRefund(ctx, record.RequestID, record.APIKeyID); err != nil {
			return balancePreauthorizationUnavailable(err)
		}
		return s.recoverBalancePreauthorizationRefund(ctx, record)
	case BalanceSettlementAuthorized:
		if strings.HasPrefix(strings.TrimSpace(record.RequestID), BalancePreauthorizationDirectPGHoldPrefix) {
			if err := s.repo.BeginBalancePreauthorizationRefund(ctx, record.RequestID, record.APIKeyID); err != nil {
				return balancePreauthorizationUnavailable(err)
			}
			return s.recoverBalancePreauthorizationRefund(ctx, record)
		}
		var err error
		record, err = s.reconcileAuthorizedBalancePreauthorizationHold(ctx, record)
		if err != nil {
			return err
		}
		record.Amount = QuantizeUsageBillingAmount(record.HoldAmount)
		record.RequestFingerprint = balancePreauthorizationRecoveryHoldFingerprint(record)
		if err := s.repo.BeginBalancePreauthorizationFinalization(
			ctx, record.RequestID, record.APIKeyID, record.Amount, record.RequestFingerprint,
		); err != nil {
			return balancePreauthorizationUnavailable(err)
		}
		if record.Amount == 0 {
			return s.recoverBalancePreauthorizationRefund(ctx, record)
		}
		return s.recoverBalancePreauthorizationSettlement(ctx, record)
	case BalanceSettlementFinalizationPending:
		if QuantizeUsageBillingAmount(record.Amount) == 0 {
			return s.recoverBalancePreauthorizationRefund(ctx, record)
		}
		return s.recoverBalancePreauthorizationSettlement(ctx, record)
	default:
		return balancePreauthorizationUnavailable(fmt.Errorf("unsupported recoverable balance preauthorization status %d", record.Status))
	}
}

func (s *BalancePreauthorizationService) reconcileAuthorizedBalancePreauthorizationHold(
	ctx context.Context,
	record BalancePreauthorizationRecord,
) (BalancePreauthorizationRecord, error) {
	holdRepo, ok := s.repo.(balancePreauthorizationHoldRepository)
	if !ok {
		return record, balancePreauthorizationUnavailable(errors.New("balance preauthorization hold repository is unavailable"))
	}
	reader, ok := s.wallet.(balancePreauthorizationAttemptReader)
	if !ok {
		return record, balancePreauthorizationUnavailable(errors.New("balance preauthorization attempt reader is unavailable"))
	}
	attemptID := BalancePreauthorizationAttemptID(record.RequestID, record.APIKeyID)
	result, err := reader.ReadLiveBalanceAttempt(ctx, record.UserID, attemptID)
	if err != nil {
		return record, balancePreauthorizationUnavailable(err)
	}
	if result.Outcome == LiveBalanceOutcomeNotFound {
		return record, nil
	}
	if !liveBalanceAuthorizationSucceeded(result, record.HoldAmount) {
		return record, balancePreauthorizationUnavailable(fmt.Errorf(
			"recover hold returned outcome=%d state=%d",
			result.Outcome,
			result.State,
		))
	}
	cumulativeHold := QuantizeUsageBillingAmount(result.ReservedAmount)
	if err := holdRepo.AdvanceBalancePreauthorizationHold(
		ctx,
		record.RequestID,
		record.APIKeyID,
		cumulativeHold,
	); err != nil {
		return record, balancePreauthorizationUnavailable(err)
	}
	record.HoldAmount = math.Max(record.HoldAmount, cumulativeHold)
	return record, nil
}

func balancePreauthorizationRecoveryHoldFingerprint(record BalancePreauthorizationRecord) string {
	cmd := &UsageBillingCommand{
		UserID:             record.UserID,
		APIKeyID:           record.APIKeyID,
		BillingType:        BillingTypeBalance,
		BalanceCost:        QuantizeUsageBillingAmount(record.HoldAmount),
		RequestPayloadHash: "authorized-hold-recovery:v1:" + strings.TrimSpace(record.RequestID) + ":" + strings.TrimSpace(record.AuthorizationFingerprint),
	}
	cmd.Normalize()
	return cmd.RequestFingerprint
}

func (s *BalancePreauthorizationService) recoverBalancePreauthorizationRefund(
	ctx context.Context,
	record BalancePreauthorizationRecord,
) error {
	attemptID := BalancePreauthorizationAttemptID(record.RequestID, record.APIKeyID)
	result, err := s.wallet.RefundLiveBalance(ctx, record.UserID, attemptID)
	if err != nil {
		return balancePreauthorizationUnavailable(err)
	}
	if result.Outcome != LiveBalanceOutcomeNotFound && !liveBalanceRefundSucceeded(result) {
		return balancePreauthorizationUnavailable(fmt.Errorf("recover refund returned outcome=%d state=%d", result.Outcome, result.State))
	}
	if err := s.repo.CompleteBalancePreauthorizationRefund(ctx, record.RequestID, record.APIKeyID); err != nil {
		return balancePreauthorizationUnavailable(err)
	}
	return nil
}

func (s *BalancePreauthorizationService) recoverBalancePreauthorizationSettlement(
	ctx context.Context,
	record BalancePreauthorizationRecord,
) error {
	actual := QuantizeUsageBillingAmount(record.Amount)
	if strings.TrimSpace(record.RequestFingerprint) == "" {
		return balancePreauthorizationUnavailable(ErrInvalidBillingPreauthorizationEstimate)
	}
	attemptID := BalancePreauthorizationAttemptID(record.RequestID, record.APIKeyID)
	result, err := s.wallet.FinalizeLiveBalance(ctx, record.UserID, attemptID, actual)
	if err != nil {
		return balancePreauthorizationUnavailable(err)
	}
	if !liveBalanceFinalizationSucceeded(result, actual) {
		return balancePreauthorizationUnavailable(fmt.Errorf("recover settlement returned outcome=%d state=%d", result.Outcome, result.State))
	}
	if err := s.repo.CompleteBalancePreauthorizationSettlement(ctx, record.RequestID, record.APIKeyID); err != nil {
		return balancePreauthorizationUnavailable(err)
	}
	return nil
}
