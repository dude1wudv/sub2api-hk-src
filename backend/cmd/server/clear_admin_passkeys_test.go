package main

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

func TestValidateClearAdminPasskeysOptions(t *testing.T) {
	require.NoError(t, validateClearAdminPasskeysOptions(clearAdminPasskeysOptions{Enabled: false}))
	require.Error(t, validateClearAdminPasskeysOptions(clearAdminPasskeysOptions{Enabled: true, UserID: 0, Confirm: true}))
	require.Error(t, validateClearAdminPasskeysOptions(clearAdminPasskeysOptions{Enabled: true, UserID: 1, Confirm: false}))
	require.NoError(t, validateClearAdminPasskeysOptions(clearAdminPasskeysOptions{Enabled: true, UserID: 1, Confirm: true}))
}

func TestClearAdminPasskeysInDB(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	// Reject non-admin user.
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT role, email FROM users`).WithArgs(int64(9)).
		WillReturnRows(sqlmock.NewRows([]string{"role", "email"}).AddRow("user", "u@example.com"))
	mock.ExpectRollback()
	_, _, err = clearAdminPasskeysInDB(context.Background(), db, 9)
	require.ErrorContains(t, err, "non-admin")

	// Clear admin passkeys succeeds.
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT role, email FROM users`).WithArgs(int64(1)).
		WillReturnRows(sqlmock.NewRows([]string{"role", "email"}).AddRow("admin", "admin@example.com"))
	mock.ExpectExec(`DELETE FROM passkey_credentials`).WithArgs(int64(1)).
		WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()

	deleted, email, err := clearAdminPasskeysInDB(context.Background(), db, 1)
	require.NoError(t, err)
	require.Equal(t, int64(2), deleted)
	require.Equal(t, "admin@example.com", email)
	require.NoError(t, mock.ExpectationsWereMet())
}
