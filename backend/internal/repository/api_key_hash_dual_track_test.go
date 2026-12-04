//go:build unit

package repository

import (
	"context"
	"database/sql"
	"fmt"
	"testing"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/apikey"
	"github.com/Wei-Shaw/sub2api/ent/enttest"
	"github.com/Wei-Shaw/sub2api/internal/pkg/atrest"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"
)

func newAPIKeyHashDualTrackRepo(t *testing.T) (*apiKeyRepository, *dbent.Client, int64) {
	t.Helper()
	db, err := sql.Open("sqlite", fmt.Sprintf("file:%s?mode=memory&cache=shared&_fk=1&_pragma=foreign_keys(1)", t.Name()))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(4)

	drv := entsql.OpenDB(dialect.SQLite, db)
	client := enttest.NewClient(t, enttest.WithOptions(dbent.Driver(drv)))
	t.Cleanup(func() { _ = client.Close() })

	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS api_key_hashes (
		api_key_id INTEGER PRIMARY KEY REFERENCES api_keys(id) ON DELETE CASCADE,
		key_hash   TEXT NOT NULL UNIQUE,
		key_prefix TEXT NOT NULL,
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL
	)`)
	require.NoError(t, err)

	u, err := client.User.Create().
		SetEmail(fmt.Sprintf("%s@example.com", t.Name())).
		SetPasswordHash("hash").
		Save(context.Background())
	require.NoError(t, err)

	repo := newAPIKeyRepositoryWithSQL(client, db)
	return repo, client, u.ID
}

func TestAPIKeyRepository_RegularKeyStoresHashOnlyAndAuthenticates(t *testing.T) {
	atrest.Reset()
	t.Cleanup(atrest.Reset)

	repo, client, userID := newAPIKeyHashDualTrackRepo(t)
	ctx := context.Background()
	raw := "sk-regular-user-key-0123456789abcdef"

	key := &service.APIKey{
		UserID: userID,
		Key:    raw,
		Name:   "regular",
		Status: service.StatusActive,
	}
	require.NoError(t, repo.Create(ctx, key))
	require.Positive(t, key.ID)

	// DB row must store ONLY hash + prefix; plaintext key and key_cipher must be empty/NULL.
	entRow, err := client.APIKey.Get(ctx, key.ID)
	require.NoError(t, err)
	require.Empty(t, entRow.Key)
	require.Nil(t, entRow.KeyCipher)
	require.Equal(t, service.HashAPIKey(raw), entRow.KeyHash)
	require.Equal(t, raw[:8], entRow.KeyPrefix)

	// Hash-first lookup + ExistsByKey both succeed.
	found, err := repo.GetByKey(ctx, raw)
	require.NoError(t, err)
	require.Equal(t, key.ID, found.ID)
	require.Equal(t, service.HashAPIKey(raw), found.KeyHash)
	require.Empty(t, found.Key)

	exists, err := repo.ExistsByKey(ctx, raw)
	require.NoError(t, err)
	require.True(t, exists)

	// Delete clears key_hash and removes api_key_hashes ledger entry.
	require.NoError(t, repo.DeleteWithAudit(ctx, key.ID))
	exists, err = repo.ExistsByKey(ctx, raw)
	require.NoError(t, err)
	require.False(t, exists)
}

func TestAPIKeyRepository_LegacyPlaintextFallbackAndManagedChatDualTrack(t *testing.T) {
	repo, client, userID := newAPIKeyHashDualTrackRepo(t)
	ctx := context.Background()

	// 1. Legacy plaintext row (key populated, key_hash empty) still authenticates via fallback.
	legacyRaw := "sk-legacy-plaintext-key-9876543210"
	legacyRow, err := client.APIKey.Create().
		SetUserID(userID).
		SetKey(legacyRaw).
		SetName("legacy").
		SetStatus(service.StatusActive).
		Save(ctx)
	require.NoError(t, err)

	foundLegacy, err := repo.GetByKey(ctx, legacyRaw)
	require.NoError(t, err)
	require.Equal(t, legacyRow.ID, foundLegacy.ID)
	require.Equal(t, legacyRaw, foundLegacy.Key)

	// 2. Managed chat key with atrest enabled: key=NULL, key_cipher encrypted, GetByID decrypts transparently.
	configureRepositoryAtRest(t)
	chatRaw := "sk-managed-chat-key-0123456789abcdef"
	chatKey := &service.APIKey{
		UserID:                userID,
		Key:                   chatRaw,
		Name:                  "Web Chat · 1",
		Status:                service.StatusActive,
		PreserveManagedSecret: true,
	}
	require.NoError(t, repo.Create(ctx, chatKey))

	entChat, err := client.APIKey.Query().Where(apikey.IDEQ(chatKey.ID)).Only(ctx)
	require.NoError(t, err)
	require.Empty(t, entChat.Key, "encrypted managed chat key must not persist plaintext")
	require.NotNil(t, entChat.KeyCipher)
	require.True(t, atrest.IsEncrypted(*entChat.KeyCipher))
	require.Equal(t, service.HashAPIKey(chatRaw), entChat.KeyHash)

	loadedChat, err := repo.GetByID(ctx, chatKey.ID)
	require.NoError(t, err)
	require.Equal(t, chatRaw, loadedChat.Key, "managed chat key must transparently decrypt on read")
	require.True(t, loadedChat.PreserveManagedSecret)

	// 3. Managed chat key with atrest disabled (default): falls back to plaintext key column for rollback safety.
	atrest.Reset()
	chatPlainRaw := "sk-managed-chat-plain-0123456789abcd"
	chatPlainKey := &service.APIKey{
		UserID:                userID,
		Key:                   chatPlainRaw,
		Name:                  "Web Chat · 2",
		Status:                service.StatusActive,
		PreserveManagedSecret: true,
	}
	require.NoError(t, repo.Create(ctx, chatPlainKey))

	entPlainChat, err := client.APIKey.Query().Where(apikey.IDEQ(chatPlainKey.ID)).Only(ctx)
	require.NoError(t, err)
	require.Equal(t, chatPlainRaw, entPlainChat.Key)
	require.Nil(t, entPlainChat.KeyCipher)
	require.Equal(t, service.HashAPIKey(chatPlainRaw), entPlainChat.KeyHash)
}
