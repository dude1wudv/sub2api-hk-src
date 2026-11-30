package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	_ "github.com/lib/pq"
)

type clearAdminPasskeysOptions struct {
	Enabled bool
	UserID  int64
	Confirm bool
}

func validateClearAdminPasskeysOptions(opts clearAdminPasskeysOptions) error {
	if !opts.Enabled {
		return nil
	}
	if opts.UserID <= 0 {
		return errors.New("invalid -user-id: must be a positive admin user ID (usage: -clear-admin-passkeys -user-id <positive ID> -confirm)")
	}
	if !opts.Confirm {
		return errors.New("missing -confirm flag (usage: -clear-admin-passkeys -user-id <positive ID> -confirm)")
	}
	return nil
}

func runClearAdminPasskeysCLI(opts clearAdminPasskeysOptions) error {
	if err := validateClearAdminPasskeysOptions(opts); err != nil {
		return err
	}
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	db, err := sql.Open("postgres", cfg.Database.DSN())
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer func() { _ = db.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	deleted, email, err := clearAdminPasskeysInDB(ctx, db, opts.UserID)
	if err != nil {
		return err
	}
	log.Printf("Cleared %d passkey(s) for admin user id=%d email=%s", deleted, opts.UserID, email)
	return nil
}

func clearAdminPasskeysInDB(ctx context.Context, db *sql.DB, userID int64) (int64, string, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, "", fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var role, email string
	if err := tx.QueryRowContext(ctx, `SELECT role, email FROM users WHERE id = $1 AND deleted_at IS NULL`, userID).Scan(&role, &email); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, "", fmt.Errorf("user id=%d not found", userID)
		}
		return 0, "", fmt.Errorf("lookup user: %w", err)
	}
	if role != service.RoleAdmin {
		return 0, "", fmt.Errorf("refusing to clear passkeys for non-admin user id=%d (role=%s)", userID, role)
	}

	res, err := tx.ExecContext(ctx, `DELETE FROM passkey_credentials WHERE user_id = $1`, userID)
	if err != nil {
		return 0, "", fmt.Errorf("delete user passkeys: %w", err)
	}
	deleted, _ := res.RowsAffected()

	if err := tx.Commit(); err != nil {
		return 0, "", fmt.Errorf("commit tx: %w", err)
	}
	return deleted, email, nil
}
