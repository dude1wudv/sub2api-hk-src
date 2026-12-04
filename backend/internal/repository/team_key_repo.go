package repository

import (
	"context"
	"database/sql"
	"errors"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/apikey"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

var _ service.TeamAPIKeyWriteRepository = (*apiKeyRepository)(nil)

// Serialize key writes with team and member lifecycle changes. The team row
// comes first, followed by the key row, matching member deactivation.
func (r *apiKeyRepository) withTeamKeyWrite(ctx context.Context, teamID, actorID, ownerID int64, active, restoringDisabledKey bool, write func(context.Context, *dbent.Client, int) error) error {
	tx, err := r.client.Tx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	ctx = dbent.NewTxContext(ctx, tx)
	client := tx.Client()
	var status string
	var maxKeys int
	var allowMemberKeys bool
	err = scanSingleRow(ctx, client, `SELECT status, max_api_keys, allow_member_key_creation FROM teams WHERE id=$1 AND deleted_at IS NULL FOR NO KEY UPDATE`, []any{teamID}, &status, &maxKeys, &allowMemberKeys)
	if errors.Is(err, sql.ErrNoRows) {
		return service.ErrTeamNotFound
	}
	if err != nil {
		return err
	}
	if active && status != service.TeamStatusActive {
		return service.ErrTeamDisabled
	}
	var role string
	err = scanSingleRow(ctx, client, `SELECT role FROM team_members WHERE team_id=$1 AND user_id=$2 AND status='active' AND deleted_at IS NULL`, []any{teamID, actorID}, &role)
	if errors.Is(err, sql.ErrNoRows) {
		return service.ErrTeamNotMember
	}
	if err != nil {
		return err
	}
	if role != service.TeamRoleOwner && role != service.TeamRoleAdmin {
		if !allowMemberKeys || actorID != ownerID {
			return service.ErrTeamForbidden
		}
		if restoringDisabledKey {
			return service.ErrTeamAPIKeyDisabledByAdmin
		}
	}
	if err := write(ctx, client, maxKeys); err != nil {
		return err
	}
	return tx.Commit()
}

func checkTeamKeyLimit(ctx context.Context, client *dbent.Client, teamID int64, maxKeys int) error {
	if maxKeys <= 0 {
		return nil
	}
	count, err := client.APIKey.Query().Where(apikey.TeamIDEQ(teamID), apikey.DeletedAtIsNil(), apikey.StatusNEQ(service.StatusAPIKeyDisabled)).Count(ctx)
	if err != nil {
		return err
	}
	if count >= maxKeys {
		return service.ErrTeamAPIKeyLimitReached
	}
	return nil
}

func (r *apiKeyRepository) CreateTeamAPIKeyAtomic(ctx context.Context, key *service.APIKey) error {
	return r.withTeamKeyWrite(ctx, *key.TeamID, key.UserID, key.UserID, true, false, func(ctx context.Context, client *dbent.Client, maxKeys int) error {
		if err := checkTeamKeyLimit(ctx, client, *key.TeamID, maxKeys); err != nil {
			return err
		}
		return r.Create(ctx, key)
	})
}

func (r *apiKeyRepository) UpdateTeamAPIKeyAtomic(ctx context.Context, actorID int64, key *service.APIKey, fields service.APIKeyUpdateFields, oldKey, oldStatus string) error {
	oldCred := oldKey
	if oldCred == "" && key != nil {
		oldCred = key.AuthCacheIdentifier()
	}
	rotate := key.Key != "" && key.Key != oldKey
	statusChanged := fields.Status && key.Status != oldStatus
	restoringDisabledKey := oldStatus == service.StatusAPIKeyDisabled && (rotate || statusChanged)
	return r.withTeamKeyWrite(ctx, *key.TeamID, actorID, key.UserID, rotate || (statusChanged && key.Status == service.StatusActive), restoringDisabledKey, func(ctx context.Context, client *dbent.Client, maxKeys int) error {
		var id int64
		err := scanSingleRow(ctx, client, `SELECT id FROM api_keys WHERE id=$1 AND team_id=$2 AND user_id=$3 AND deleted_at IS NULL AND COALESCE(NULLIF(key_hash, ''), COALESCE(key, ''))=$4 AND status=$5 AND updated_at=$6 FOR UPDATE`, []any{key.ID, *key.TeamID, key.UserID, oldCred, oldStatus, key.UpdatedAt}, &id)
		if errors.Is(err, sql.ErrNoRows) {
			return service.ErrTeamAPIKeyChanged
		}
		if err != nil {
			return err
		}
		if oldStatus == service.StatusAPIKeyDisabled && statusChanged {
			if err := checkTeamKeyLimit(ctx, client, *key.TeamID, maxKeys); err != nil {
				return err
			}
		}
		if rotate {
			key.KeyHash = ""
			key.KeyPrefix = ""
			key.EnsureKeyHash()
			if err := client.APIKey.UpdateOneID(id).ClearKey().ClearKeyCipher().SetKeyHash(key.KeyHash).SetKeyPrefix(key.KeyPrefix).Exec(ctx); err != nil {
				return translatePersistenceError(err, service.ErrAPIKeyNotFound, service.ErrAPIKeyExists)
			}
			if err := r.upsertAPIKeyHash(ctx, client, id, key.KeyHash, key.KeyPrefix); err != nil {
				return err
			}
		}
		return r.Update(ctx, key, fields)
	})
}

func (r *apiKeyRepository) DeleteTeamAPIKeyAtomic(ctx context.Context, actorID int64, key *service.APIKey) error {
	return r.withTeamKeyWrite(ctx, *key.TeamID, actorID, key.UserID, false, false, func(ctx context.Context, client *dbent.Client, _ int) error {
		var id int64
		err := scanSingleRow(ctx, client, `SELECT id FROM api_keys WHERE id=$1 AND team_id=$2 AND user_id=$3 AND deleted_at IS NULL AND COALESCE(NULLIF(key_hash, ''), COALESCE(key, ''))=$4 FOR UPDATE`, []any{key.ID, *key.TeamID, key.UserID, key.AuthCacheIdentifier()}, &id)
		if errors.Is(err, sql.ErrNoRows) {
			return service.ErrTeamAPIKeyChanged
		}
		if err != nil {
			return err
		}
		return r.DeleteWithAudit(ctx, id)
	})
}
