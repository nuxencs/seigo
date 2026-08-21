CREATE TABLE operator_accounts (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    username TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    created_at_unix INTEGER NOT NULL
);

CREATE TABLE operator_sessions (
    token_hash BLOB PRIMARY KEY,
    operator_id INTEGER NOT NULL REFERENCES operator_accounts(id) ON DELETE CASCADE,
    created_at_unix INTEGER NOT NULL,
    expires_at_unix INTEGER NOT NULL
);

CREATE INDEX operator_sessions_expiry_idx ON operator_sessions (expires_at_unix);
