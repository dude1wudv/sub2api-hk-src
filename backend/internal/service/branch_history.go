package service

import (
	"context"
	"errors"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

type BranchHistoryItem struct {
	SourceID   string    `json:"source_id"`
	OccurredAt time.Time `json:"occurred_at"`
	Amount     string    `json:"amount"`
	Kind       string    `json:"kind"`
	Label      string    `json:"label"`
	Status     string    `json:"status"`
	Tokens     *int64    `json:"tokens,omitempty"`
	Currency   string    `json:"currency,omitempty"`
}

type BranchHistoryRepository interface {
	ListBranchHistory(ctx context.Context, userID int64, kind string, page, pageSize int) ([]BranchHistoryItem, int64, error)
}

func (s *UserService) ListBranchHistory(ctx context.Context, userID int64, kind string, page, pageSize int) ([]BranchHistoryItem, int64, error) {
	if !config.BranchSiteEnabled() {
		return nil, 0, infraerrors.NotFound("BRANCH_HISTORY_DISABLED", "Branch history is disabled")
	}
	switch kind {
	case "billing", "usage", "redemption", "order":
	default:
		return nil, 0, infraerrors.BadRequest("INVALID_HISTORY_KIND", "Invalid history kind")
	}
	repo, ok := s.userRepo.(BranchHistoryRepository)
	if !ok {
		return nil, 0, errors.New("branch history repository unavailable")
	}
	return repo.ListBranchHistory(ctx, userID, kind, page, pageSize)
}
