package supportticket

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const (
	Open            = "open"
	Closed          = "closed"
	MaxSubject      = 120
	MaxBody         = 4000
	pageSize        = 25
	messagePageSize = 40
)

var (
	ErrNotFound = infraerrors.NotFound("TICKET_NOT_FOUND", "Ticket or image not found")
	ErrClosed   = infraerrors.Conflict("TICKET_CLOSED", "Reopen the ticket before replying")
	ErrInput    = infraerrors.BadRequest("TICKET_INVALID_INPUT", "Invalid ticket details")
)

type Actor struct {
	ID    int64
	Admin bool
}

type Ticket struct {
	ID          int64     `json:"id"`
	UserID      int64     `json:"user_id"`
	Subject     string    `json:"subject"`
	Status      string    `json:"status"`
	Unread      bool      `json:"unread"`
	LatestEvent int64     `json:"latest_event"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type Message struct {
	ID        int64     `json:"id"`
	Staff     bool      `json:"staff"`
	Kind      string    `json:"kind"`
	Body      string    `json:"body"`
	HasImage  bool      `json:"has_image"`
	CreatedAt time.Time `json:"created_at"`
}

type Page struct {
	Items   []Ticket `json:"items"`
	HasMore bool     `json:"has_more"`
}

type Detail struct {
	Ticket     Ticket    `json:"ticket"`
	Messages   []Message `json:"messages"`
	NextBefore int64     `json:"next_before,omitempty"`
}

type Store struct {
	db *sql.DB
}

func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

const ticketColumns = `
	t.id, t.user_id, t.subject, t.status,
	(CASE WHEN $2 THEN t.last_admin_event ELSE t.last_owner_event END) > COALESCE(r.seen_event, 0),
	GREATEST(t.last_owner_event, t.last_admin_event), t.updated_at`

const readableTickets = `
	FROM support_tickets t
	LEFT JOIN support_ticket_reads r ON r.ticket_id = t.id AND r.viewer_id = $1 AND r.staff_view = $2
	WHERE ($2 OR t.user_id = $1)`

func scanTicket(row interface{ Scan(...any) error }) (Ticket, error) {
	var ticket Ticket
	err := row.Scan(&ticket.ID, &ticket.UserID, &ticket.Subject, &ticket.Status, &ticket.Unread, &ticket.LatestEvent, &ticket.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return ticket, ErrNotFound
	}
	return ticket, err
}

func (s *Store) List(ctx context.Context, actor Actor, status string, page int) (Page, error) {
	if page < 1 || page > 10000 || (status != "" && status != Open && status != Closed) {
		return Page{}, ErrInput
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+ticketColumns+readableTickets+`
		AND ($3 = '' OR t.status = $3) ORDER BY t.updated_at DESC, t.id DESC
		LIMIT $4 OFFSET $5`, actor.ID, actor.Admin, status, pageSize+1, (page-1)*pageSize)
	if err != nil {
		return Page{}, err
	}
	defer func() { _ = rows.Close() }()
	items := make([]Ticket, 0, pageSize+1)
	for rows.Next() {
		ticket, err := scanTicket(rows)
		if err != nil {
			return Page{}, err
		}
		items = append(items, ticket)
	}
	if err := rows.Err(); err != nil {
		return Page{}, err
	}
	more := len(items) > pageSize
	if more {
		items = items[:pageSize]
	}
	return Page{Items: items, HasMore: more}, nil
}

func (s *Store) UnreadCount(ctx context.Context, actor Actor) (int64, error) {
	var count int64
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*)`+readableTickets+`
		AND (CASE WHEN $2 THEN t.last_admin_event ELSE t.last_owner_event END) > COALESCE(r.seen_event, 0)`,
		actor.ID, actor.Admin).Scan(&count)
	return count, err
}

func (s *Store) Get(ctx context.Context, actor Actor, ticketID, before int64) (Detail, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return Detail{}, err
	}
	defer func() { _ = tx.Rollback() }()
	ticket, err := scanTicket(tx.QueryRowContext(ctx, `SELECT `+ticketColumns+readableTickets+
		` AND t.id = $3`, actor.ID, actor.Admin, ticketID))
	if err != nil {
		return Detail{}, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT m.id, m.staff, m.kind, m.body, i.message_id IS NOT NULL, m.created_at
		FROM support_ticket_messages m LEFT JOIN support_ticket_images i ON i.message_id = m.id
		WHERE m.ticket_id = $1 AND ($2 = 0 OR m.id < $2)
		ORDER BY m.id DESC LIMIT $3`, ticketID, before, messagePageSize+1)
	if err != nil {
		return Detail{}, err
	}
	defer func() { _ = rows.Close() }()
	detail := Detail{Ticket: ticket, Messages: make([]Message, 0, messagePageSize+1)}
	for rows.Next() {
		var message Message
		if err := rows.Scan(&message.ID, &message.Staff, &message.Kind, &message.Body, &message.HasImage, &message.CreatedAt); err != nil {
			return Detail{}, err
		}
		detail.Messages = append(detail.Messages, message)
	}
	if err := rows.Err(); err != nil {
		return Detail{}, err
	}
	if len(detail.Messages) > messagePageSize {
		detail.Messages = detail.Messages[:messagePageSize]
		detail.NextBefore = detail.Messages[messagePageSize-1].ID
	}
	slices.Reverse(detail.Messages)
	return detail, tx.Commit()
}

func (s *Store) MarkRead(ctx context.Context, actor Actor, ticketID, eventID int64) error {
	result, err := s.db.ExecContext(ctx, `INSERT INTO support_ticket_reads (ticket_id, viewer_id, staff_view, seen_event)
		SELECT id, $1, $2, $4::bigint FROM support_tickets
		WHERE id = $3 AND ($2 OR user_id = $1) AND $4::bigint BETWEEN 1 AND GREATEST(last_owner_event, last_admin_event)
		ON CONFLICT (ticket_id, viewer_id, staff_view) DO UPDATE
		SET seen_event = GREATEST(support_ticket_reads.seen_event, EXCLUDED.seen_event)`, actor.ID, actor.Admin, ticketID, eventID)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count == 0 {
		return ErrNotFound
	}
	return err
}

func (s *Store) Create(ctx context.Context, actor Actor, userID int64, subject, body string, image *Image) (int64, error) {
	if !actor.Admin {
		userID = actor.ID
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	var ticketID int64
	err = tx.QueryRowContext(ctx, `INSERT INTO support_tickets (user_id, subject)
		SELECT id, $2 FROM users WHERE id = $1 AND deleted_at IS NULL
		RETURNING id`, userID, subject).Scan(&ticketID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	if err := appendEvent(ctx, tx, actor, ticketID, "message", body, "", image); err != nil {
		return 0, err
	}
	return ticketID, tx.Commit()
}

func (s *Store) Reply(ctx context.Context, actor Actor, ticketID int64, body string, image *Image) error {
	return s.addEvent(ctx, actor, ticketID, body, "", image)
}

func (s *Store) SetStatus(ctx context.Context, actor Actor, ticketID int64, status string) error {
	if status != Open && status != Closed {
		return ErrInput
	}
	return s.addEvent(ctx, actor, ticketID, "", status, nil)
}

func (s *Store) addEvent(ctx context.Context, actor Actor, ticketID int64, body, status string, image *Image) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var current string
	err = tx.QueryRowContext(ctx, `SELECT status FROM support_tickets
		WHERE id = $1 AND ($2 OR user_id = $3) FOR UPDATE`, ticketID, actor.Admin, actor.ID).Scan(&current)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	kind := "message"
	switch {
	case status == "" && current == Closed:
		return ErrClosed
	case status == current:
		return nil
	case status == Closed:
		kind = "closed"
	case status == Open:
		kind = "reopened"
	}
	if err := appendEvent(ctx, tx, actor, ticketID, kind, body, status, image); err != nil {
		return err
	}
	return tx.Commit()
}

func appendEvent(ctx context.Context, tx *sql.Tx, actor Actor, ticketID int64, kind, body, status string, image *Image) error {
	var eventID int64
	err := tx.QueryRowContext(ctx, `INSERT INTO support_ticket_messages (ticket_id, staff, kind, body)
		VALUES ($1, $2, $3, $4) RETURNING id`, ticketID, actor.Admin, kind, body).Scan(&eventID)
	if err != nil {
		return err
	}
	if image != nil {
		if _, err := tx.ExecContext(ctx, `INSERT INTO support_ticket_images (message_id, content_type, content)
			VALUES ($1, $2, $3)`, eventID, image.ContentType, image.Content); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, `UPDATE support_tickets SET
		status = COALESCE(NULLIF($4, ''), status),
		last_owner_event = CASE WHEN $2 THEN $3 ELSE last_owner_event END,
		last_admin_event = CASE WHEN $2 THEN last_admin_event ELSE $3 END,
		updated_at = clock_timestamp()
		WHERE id = $1`, ticketID, actor.Admin, eventID, status)
	return err
}

func (s *Store) GetImage(ctx context.Context, actor Actor, ticketID, messageID int64) (Image, error) {
	var image Image
	err := s.db.QueryRowContext(ctx, `SELECT i.content_type, i.content FROM support_ticket_images i
		JOIN support_ticket_messages m ON m.id = i.message_id
		JOIN support_tickets t ON t.id = m.ticket_id
		WHERE t.id = $1 AND m.id = $2 AND ($3 OR t.user_id = $4)`,
		ticketID, messageID, actor.Admin, actor.ID).Scan(&image.ContentType, &image.Content)
	if errors.Is(err, sql.ErrNoRows) {
		return Image{}, ErrNotFound
	}
	return image, err
}
