CREATE TABLE IF NOT EXISTS support_tickets (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    subject TEXT NOT NULL CHECK (char_length(subject) BETWEEN 1 AND 120),
    status TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'closed')),
    last_owner_event BIGINT NOT NULL DEFAULT 0,
    last_admin_event BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS support_tickets_owner_updated_idx
    ON support_tickets (user_id, updated_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS support_tickets_updated_idx
    ON support_tickets (updated_at DESC, id DESC);

CREATE TABLE IF NOT EXISTS support_ticket_messages (
    id BIGSERIAL PRIMARY KEY,
    ticket_id BIGINT NOT NULL REFERENCES support_tickets(id) ON DELETE CASCADE,
    staff BOOLEAN NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('message', 'closed', 'reopened')),
    body TEXT NOT NULL CHECK (char_length(body) <= 4000),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS support_ticket_messages_ticket_id_idx
    ON support_ticket_messages (ticket_id, id DESC);

CREATE TABLE IF NOT EXISTS support_ticket_images (
    message_id BIGINT PRIMARY KEY REFERENCES support_ticket_messages(id) ON DELETE CASCADE,
    content_type TEXT NOT NULL CHECK (content_type IN ('image/png', 'image/jpeg')),
    content BYTEA NOT NULL CHECK (octet_length(content) BETWEEN 1 AND 3145728)
);

CREATE TABLE IF NOT EXISTS support_ticket_reads (
    ticket_id BIGINT NOT NULL REFERENCES support_tickets(id) ON DELETE CASCADE,
    viewer_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    staff_view BOOLEAN NOT NULL,
    seen_event BIGINT NOT NULL,
    PRIMARY KEY (ticket_id, viewer_id, staff_view)
);
