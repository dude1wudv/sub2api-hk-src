package supportticket

import (
	"bytes"
	"context"
	"database/sql"
	"image"
	"image/png"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func TestSupportTicketImage(t *testing.T) {
	var raw bytes.Buffer
	require.NoError(t, png.Encode(&raw, image.NewRGBA(image.Rect(0, 0, 1, 1))))
	_, err := raw.WriteString("trailing-private-metadata")
	require.NoError(t, err)
	cleaned, err := ReadImage(&raw)
	require.NoError(t, err)
	require.Equal(t, "image/png", cleaned.ContentType)
	require.NotContains(t, string(cleaned.Content), "trailing-private-metadata")
	_, err = png.Decode(bytes.NewReader(cleaned.Content))
	require.NoError(t, err)

	_, err = ReadImage(strings.NewReader(`<svg xmlns="http://www.w3.org/2000/svg"/>`))
	require.ErrorIs(t, err, ErrImageFormat)
	_, err = ReadImage(bytes.NewReader(make([]byte, MaxImageBytes+1)))
	require.ErrorIs(t, err, ErrImageSize)
}

func TestSupportTicketPostgresLifecycle(t *testing.T) {
	dsn := os.Getenv("SUPPORT_TICKET_TEST_POSTGRES_URL")
	if dsn == "" {
		t.Skip("set SUPPORT_TICKET_TEST_POSTGRES_URL to an isolated PostgreSQL instance")
	}
	target, err := url.Parse(dsn)
	require.NoError(t, err)
	require.Contains(t, []string{"postgres", "postgresql"}, target.Scheme)
	ctx := t.Context()
	base, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer func() { require.NoError(t, base.Close()) }()
	schema := pq.QuoteIdentifier("support_ticket_test_" + uuid.NewString())
	_, err = base.ExecContext(ctx, "CREATE SCHEMA "+schema)
	require.NoError(t, err)
	defer func() {
		_, err := base.ExecContext(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
		require.NoError(t, err)
	}()
	params := target.Query()
	params.Set("search_path", schema)
	target.RawQuery = params.Encode()
	db, err := sql.Open("postgres", target.String())
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()
	_, err = db.ExecContext(ctx, `CREATE TABLE users (id BIGINT PRIMARY KEY, deleted_at TIMESTAMPTZ);
		INSERT INTO users (id) VALUES (1), (2), (3), (4);`)
	require.NoError(t, err)
	migration, err := os.ReadFile("../../migrations/385_support_tickets.sql")
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, string(migration))
	require.NoError(t, err)

	store := NewStore(db)
	owner, other := Actor{ID: 1}, Actor{ID: 2}
	admin, otherAdmin := Actor{ID: 3, Admin: true}, Actor{ID: 4, Admin: true}
	attachment := &Image{ContentType: "image/png", Content: []byte{1, 2, 3}}
	id, err := store.Create(ctx, owner, other.ID, "Help", "First message", attachment)
	require.NoError(t, err)
	first, err := store.Get(ctx, admin, id, 0)
	require.NoError(t, err)
	require.Equal(t, owner.ID, first.Ticket.UserID)
	require.True(t, first.Ticket.Unread)
	require.Len(t, first.Messages, 1)
	require.True(t, first.Messages[0].HasImage)
	require.NoError(t, store.MarkRead(ctx, admin, id, first.Ticket.LatestEvent))
	count, err := store.UnreadCount(ctx, admin)
	require.NoError(t, err)
	require.Zero(t, count)
	count, err = store.UnreadCount(ctx, otherAdmin)
	require.NoError(t, err)
	require.EqualValues(t, 1, count)

	blocked, err := store.List(ctx, other, "", 1)
	require.NoError(t, err)
	require.Empty(t, blocked.Items)
	_, err = store.Get(ctx, other, id, 0)
	require.ErrorIs(t, err, ErrNotFound)
	require.ErrorIs(t, store.Reply(ctx, other, id, "blocked", nil), ErrNotFound)
	require.ErrorIs(t, store.SetStatus(ctx, other, id, Closed), ErrNotFound)
	require.ErrorIs(t, store.MarkRead(ctx, other, id, first.Ticket.LatestEvent), ErrNotFound)
	_, err = store.GetImage(ctx, other, id, first.Messages[0].ID)
	require.ErrorIs(t, err, ErrNotFound)
	image, err := store.GetImage(ctx, owner, id, first.Messages[0].ID)
	require.NoError(t, err)
	require.Equal(t, *attachment, image)

	require.NoError(t, store.Reply(ctx, admin, id, "Support reply", nil))
	reply, err := store.Get(ctx, owner, id, 0)
	require.NoError(t, err)
	require.True(t, reply.Ticket.Unread)
	require.NoError(t, store.SetStatus(ctx, admin, id, Closed))
	require.NoError(t, store.SetStatus(ctx, admin, id, Closed))
	require.NoError(t, store.MarkRead(ctx, owner, id, reply.Ticket.LatestEvent))
	closed, err := store.List(ctx, owner, Closed, 1)
	require.NoError(t, err)
	require.Len(t, closed.Items, 1)
	require.True(t, closed.Items[0].Unread)
	require.ErrorIs(t, store.Reply(ctx, owner, id, "still closed", nil), ErrClosed)
	require.NoError(t, store.SetStatus(ctx, owner, id, Open))
	current, err := store.Get(ctx, owner, id, 0)
	require.NoError(t, err)
	require.Len(t, current.Messages, 4)
	require.Equal(t, "reopened", current.Messages[3].Kind)
	require.NoError(t, store.MarkRead(ctx, owner, id, current.Ticket.LatestEvent))
	count, err = store.UnreadCount(ctx, owner)
	require.NoError(t, err)
	require.Zero(t, count)

	adminCreated, err := store.Create(ctx, admin, other.ID, "Admin started", "Hello", nil)
	require.NoError(t, err)
	created, err := store.Get(ctx, other, adminCreated, 0)
	require.NoError(t, err)
	require.True(t, created.Ticket.Unread)
	_, err = store.GetImage(ctx, admin, adminCreated, first.Messages[0].ID)
	require.ErrorIs(t, err, ErrNotFound)
}
