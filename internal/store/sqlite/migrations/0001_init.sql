-- pigeonbox initial schema.
-- IDs are UUIDv7 strings. Timestamps are Unix milliseconds (INTEGER).

CREATE TABLE settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
) STRICT;

-- Users come from OIDC (just-in-time provisioning).
CREATE TABLE users (
    id            TEXT    PRIMARY KEY,
    oidc_issuer   TEXT    NOT NULL,
    oidc_subject  TEXT    NOT NULL,
    email         TEXT    NOT NULL COLLATE NOCASE,
    name          TEXT    NOT NULL DEFAULT '',
    role          TEXT    NOT NULL DEFAULT 'member' CHECK (role IN ('admin', 'member')),
    active        INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0, 1)),
    created_at    INTEGER NOT NULL,
    last_login_at INTEGER,
    UNIQUE (oidc_issuer, oidc_subject)
) STRICT;

CREATE UNIQUE INDEX users_email ON users (email);

-- id is the SHA-256 of the session cookie value, never the value itself.
CREATE TABLE sessions (
    id           BLOB    PRIMARY KEY,
    user_id      TEXT    NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at   INTEGER NOT NULL,
    last_seen_at INTEGER NOT NULL,
    expires_at   INTEGER NOT NULL
) STRICT;

CREATE INDEX sessions_user ON sessions (user_id);
CREATE INDEX sessions_expires ON sessions (expires_at);

-- Limit columns are NULL when the inbox uses the global default.
CREATE TABLE inboxes (
    id                 TEXT    PRIMARY KEY,
    name               TEXT    NOT NULL,
    smtp_username      TEXT    NOT NULL UNIQUE,
    smtp_password_enc  BLOB    NOT NULL,
    max_messages       INTEGER CHECK (max_messages > 0),
    ttl_seconds        INTEGER CHECK (ttl_seconds > 0),
    max_message_bytes  INTEGER CHECK (max_message_bytes > 0),
    created_at         INTEGER NOT NULL,
    updated_at         INTEGER NOT NULL
) STRICT;

CREATE TABLE inbox_grants (
    inbox_id   TEXT    NOT NULL REFERENCES inboxes (id) ON DELETE CASCADE,
    user_id    TEXT    NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role       TEXT    NOT NULL CHECK (role IN ('viewer', 'manager')),
    granted_by TEXT    REFERENCES users (id) ON DELETE SET NULL,
    created_at INTEGER NOT NULL,
    PRIMARY KEY (inbox_id, user_id)
) STRICT;

CREATE INDEX inbox_grants_user ON inbox_grants (user_id);

-- token_hash is the SHA-256 of the full token; the token is shown once.
CREATE TABLE api_tokens (
    id           TEXT    PRIMARY KEY,
    user_id      TEXT    NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name         TEXT    NOT NULL,
    token_hash   BLOB    NOT NULL UNIQUE,
    read_only    INTEGER NOT NULL DEFAULT 0 CHECK (read_only IN (0, 1)),
    created_at   INTEGER NOT NULL,
    last_used_at INTEGER,
    expires_at   INTEGER
) STRICT;

CREATE INDEX api_tokens_user ON api_tokens (user_id);

-- Optional inbox scoping: no rows means the token covers all of the owner's inboxes.
CREATE TABLE api_token_inboxes (
    token_id TEXT NOT NULL REFERENCES api_tokens (id) ON DELETE CASCADE,
    inbox_id TEXT NOT NULL REFERENCES inboxes (id) ON DELETE CASCADE,
    PRIMARY KEY (token_id, inbox_id)
) STRICT;

-- Raw source lives in the BlobStore under blob_key (no FK: storage may be external).
-- Address lists are JSON arrays of {"name","address"}.
-- search_text is lowercased subject + from + to/cc for substring search.
CREATE TABLE messages (
    id              TEXT    PRIMARY KEY,
    inbox_id        TEXT    NOT NULL REFERENCES inboxes (id) ON DELETE CASCADE,
    blob_key        TEXT    NOT NULL,
    message_id      TEXT    NOT NULL DEFAULT '',
    subject         TEXT    NOT NULL DEFAULT '',
    from_json       TEXT    NOT NULL DEFAULT '[]',
    to_json         TEXT    NOT NULL DEFAULT '[]',
    cc_json         TEXT    NOT NULL DEFAULT '[]',
    bcc_json        TEXT    NOT NULL DEFAULT '[]',
    envelope_from   TEXT    NOT NULL DEFAULT '',
    envelope_rcpt   TEXT    NOT NULL DEFAULT '[]',
    search_text     TEXT    NOT NULL DEFAULT '',
    size            INTEGER NOT NULL,
    has_attachments INTEGER NOT NULL DEFAULT 0 CHECK (has_attachments IN (0, 1)),
    is_read         INTEGER NOT NULL DEFAULT 0 CHECK (is_read IN (0, 1)),
    sent_at         INTEGER,
    received_at     INTEGER NOT NULL
) STRICT;

-- Listing newest first per inbox; id breaks ties for stable cursors.
CREATE INDEX messages_inbox_received ON messages (inbox_id, received_at DESC, id DESC);
-- TTL cleanup scans by age.
CREATE INDEX messages_received ON messages (received_at);
CREATE INDEX messages_inbox_unread ON messages (inbox_id) WHERE is_read = 0;

-- Attachment metadata; content is re-extracted from the raw message on download.
CREATE TABLE attachments (
    id           TEXT    PRIMARY KEY,
    message_id   TEXT    NOT NULL REFERENCES messages (id) ON DELETE CASCADE,
    part_index   INTEGER NOT NULL,
    filename     TEXT    NOT NULL DEFAULT '',
    content_type TEXT    NOT NULL DEFAULT 'application/octet-stream',
    content_id   TEXT    NOT NULL DEFAULT '',
    inline       INTEGER NOT NULL DEFAULT 0 CHECK (inline IN (0, 1)),
    size         INTEGER NOT NULL,
    UNIQUE (message_id, part_index)
) STRICT;

-- Content-addressed or random keys; used by the SQLite BlobStore.
CREATE TABLE blobs (
    key        TEXT    PRIMARY KEY,
    data       BLOB    NOT NULL,
    size       INTEGER NOT NULL,
    created_at INTEGER NOT NULL
) STRICT;
