-- pigeonbox:foreign-keys-off
-- Invite-only users: a user is created before their first login, so the OIDC
-- identity is unknown ("pending") until then. SQLite cannot drop NOT NULL, so
-- the table is rebuilt.

CREATE TABLE users_new (
    id            TEXT    PRIMARY KEY,
    oidc_issuer   TEXT,
    oidc_subject  TEXT,
    email         TEXT    NOT NULL COLLATE NOCASE,
    name          TEXT    NOT NULL DEFAULT '',
    role          TEXT    NOT NULL DEFAULT 'member' CHECK (role IN ('admin', 'member')),
    active        INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0, 1)),
    created_at    INTEGER NOT NULL,
    last_login_at INTEGER,
    CHECK ((oidc_issuer IS NULL) = (oidc_subject IS NULL))
) STRICT;

INSERT INTO users_new SELECT id, oidc_issuer, oidc_subject, email, name, role, active, created_at, last_login_at FROM users;
DROP TABLE users;
ALTER TABLE users_new RENAME TO users;

CREATE UNIQUE INDEX users_email ON users (email);
CREATE UNIQUE INDEX users_oidc ON users (oidc_issuer, oidc_subject) WHERE oidc_subject IS NOT NULL;
