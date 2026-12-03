package service

import (
	"context"
	"errors"
)

// teamPreauthorizationWallet binds a hold to the team wallet for its entire lifecycle.
// The user ID in the shared lifecycle remains the actor recorded in PostgreSQL.
type teamPreauthorizationWallet struct {
	TeamLiveBalanceWallet
	teamID int64
}

func (w teamPreauthorizationWallet) AuthorizeLiveBalance(ctx context.Context, _ int64, id string, balance, amount float64) (LiveBalanceResult, error) {
	return w.AuthorizeTeamLiveBalance(ctx, w.teamID, id, balance, amount)
}
func (w teamPreauthorizationWallet) AuthorizeExistingLiveBalance(ctx context.Context, _ int64, id string, amount float64) (LiveBalanceResult, error) {
	return w.AuthorizeExistingTeamLiveBalance(ctx, w.teamID, id, amount)
}
func (w teamPreauthorizationWallet) AuthorizeLiveBalanceAtWatermark(ctx context.Context, _ int64, id string, balance float64, watermark int64, amount float64) (LiveBalanceResult, error) {
	return w.AuthorizeTeamLiveBalanceAtWatermarkIfSafe(ctx, w.teamID, id, balance, watermark, amount, true)
}
func (w teamPreauthorizationWallet) AuthorizeLiveBalanceAtWatermarkIfSafe(ctx context.Context, _ int64, id string, balance float64, watermark int64, amount float64, allowInitialize bool) (LiveBalanceResult, error) {
	return w.AuthorizeTeamLiveBalanceAtWatermarkIfSafe(ctx, w.teamID, id, balance, watermark, amount, allowInitialize)
}
func (w teamPreauthorizationWallet) TopUpLiveBalance(ctx context.Context, _ int64, id string, amount float64) (LiveBalanceResult, error) {
	return w.TopUpTeamLiveBalance(ctx, w.teamID, id, amount)
}
func (w teamPreauthorizationWallet) ReadLiveBalanceAttempt(ctx context.Context, _ int64, id string) (LiveBalanceResult, error) {
	return w.ReadTeamLiveBalanceAttempt(ctx, w.teamID, id)
}
func (w teamPreauthorizationWallet) FinalizeLiveBalance(ctx context.Context, _ int64, id string, amount float64) (LiveBalanceResult, error) {
	return w.FinalizeTeamLiveBalance(ctx, w.teamID, id, amount)
}
func (w teamPreauthorizationWallet) RefundLiveBalance(ctx context.Context, _ int64, id string) (LiveBalanceResult, error) {
	return w.RefundTeamLiveBalance(ctx, w.teamID, id)
}

type teamPreauthorizationSnapshot struct {
	TeamLiveBalanceSnapshotReader
	teamID int64
}

func (r teamPreauthorizationSnapshot) LoadLiveBalanceInitializationSnapshot(ctx context.Context, _ int64) (LiveBalanceInitializationSnapshot, error) {
	return r.LoadLiveTeamBalanceInitializationSnapshot(ctx, r.teamID)
}

func (s *BalancePreauthorizationService) forTeamPreauthorization(teamID int64) (*BalancePreauthorizationService, error) {
	reader, hasReader := s.repo.(TeamLiveBalanceSnapshotReader)
	if teamID <= 0 || s.switchSource == nil || !hasReader {
		return nil, balancePreauthorizationUnavailable(errors.New("team balance preauthorization dependency is unavailable"))
	}
	cache, ok := s.switchSource.cache.(TeamLiveBalanceWallet)
	if !ok {
		return nil, balancePreauthorizationUnavailable(errors.New("team live balance wallet is unavailable"))
	}
	wallet := teamPreauthorizationWallet{TeamLiveBalanceWallet: cache, teamID: teamID}
	bound := *s
	bound.wallet = wallet
	bound.watermarkWallet = wallet
	bound.snapshotReader = teamPreauthorizationSnapshot{TeamLiveBalanceSnapshotReader: reader, teamID: teamID}
	return &bound, nil
}

func samePreauthorizationTeam(a, b *int64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
