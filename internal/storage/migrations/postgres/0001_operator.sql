CREATE TABLE operator_accounts (
    id BIGINT PRIMARY KEY CHECK (id = 1),
    username TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    created_at_unix BIGINT NOT NULL
);

CREATE TABLE operator_sessions (
    token_hash BYTEA PRIMARY KEY,
    operator_id BIGINT NOT NULL REFERENCES operator_accounts(id) ON DELETE CASCADE,
    created_at_unix BIGINT NOT NULL,
    expires_at_unix BIGINT NOT NULL
);

CREATE INDEX operator_sessions_expiry_idx ON operator_sessions (expires_at_unix);
