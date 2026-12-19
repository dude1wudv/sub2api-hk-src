package repository

import (
	"context"
	"errors"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

var _ service.BranchHistoryRepository = (*userRepository)(nil)

// The branch migration tool owns this table. Only undefined_table is an empty page.
func branchHistoryTableMissing(err error) bool {
	var pgErr *pq.Error
	return errors.As(err, &pgErr) && pgErr.Code == "42P01"
}

func (r *userRepository) ListBranchHistory(ctx context.Context, userID int64, kind string, page, pageSize int) ([]service.BranchHistoryItem, int64, error) {
	const scope = " FROM branch_history WHERE user_id = $1 AND kind = $2"
	items := []service.BranchHistoryItem{}
	var total int64
	err := scanSingleRow(ctx, r.sql, "SELECT COUNT(*)"+scope, []any{userID, kind}, &total)
	if branchHistoryTableMissing(err) {
		return items, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	offset := (page - 1) * pageSize
	if int64(offset) >= total {
		return items, total, nil
	}

	const query = `SELECT source_id, occurred_at, amount::text, kind, COALESCE(label, ''), COALESCE(status, ''), tokens, COALESCE(currency, '')` +
		scope + ` ORDER BY occurred_at DESC, source_id DESC LIMIT $3 OFFSET $4`
	rows, err := r.sql.QueryContext(ctx, query, userID, kind, pageSize, offset)
	if branchHistoryTableMissing(err) {
		return items, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var item service.BranchHistoryItem
		if err := rows.Scan(&item.SourceID, &item.OccurredAt, &item.Amount, &item.Kind, &item.Label, &item.Status, &item.Tokens, &item.Currency); err != nil {
			return nil, 0, err
		}
		items = append(items, item)
	}
	return items, total, rows.Err()
}
