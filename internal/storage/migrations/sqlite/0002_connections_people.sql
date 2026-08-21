CREATE TABLE connections (
    id TEXT PRIMARY KEY,
    kind TEXT NOT NULL CHECK (kind IN ('plex', 'jellyfin', 'emby')),
    name TEXT NOT NULL,
    base_url TEXT NOT NULL,
    server_id TEXT NOT NULL,
    server_name TEXT NOT NULL,
    server_version TEXT NOT NULL,
    status TEXT NOT NULL,
    encrypted_token BLOB NOT NULL,
    last_checked_at_unix INTEGER NOT NULL,
    created_at_unix INTEGER NOT NULL,
    updated_at_unix INTEGER NOT NULL,
    UNIQUE (kind, server_id)
);

CREATE TABLE remote_accounts (
    id TEXT PRIMARY KEY,
    connection_id TEXT NOT NULL REFERENCES connections(id) ON DELETE CASCADE,
    remote_id TEXT NOT NULL,
    name TEXT NOT NULL,
    is_administrator INTEGER NOT NULL,
    is_disabled INTEGER NOT NULL,
    credential_state TEXT NOT NULL,
    encrypted_token BLOB,
    last_seen_at_unix INTEGER NOT NULL,
    UNIQUE (connection_id, remote_id),
    UNIQUE (id, connection_id)
);

CREATE INDEX remote_accounts_connection_idx ON remote_accounts (connection_id);

CREATE TABLE libraries (
    id TEXT PRIMARY KEY,
    connection_id TEXT NOT NULL REFERENCES connections(id) ON DELETE CASCADE,
    remote_id TEXT NOT NULL,
    name TEXT NOT NULL,
    collection_type TEXT NOT NULL,
    supported INTEGER NOT NULL,
    enabled INTEGER NOT NULL,
    UNIQUE (connection_id, remote_id)
);

CREATE INDEX libraries_connection_idx ON libraries (connection_id);

CREATE TABLE people (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL UNIQUE COLLATE NOCASE,
    created_at_unix INTEGER NOT NULL,
    updated_at_unix INTEGER NOT NULL
);

CREATE TABLE account_mappings (
    id TEXT PRIMARY KEY,
    person_id TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
    remote_account_id TEXT NOT NULL,
    connection_id TEXT NOT NULL,
    created_at_unix INTEGER NOT NULL,
    FOREIGN KEY (remote_account_id, connection_id) REFERENCES remote_accounts(id, connection_id) ON DELETE CASCADE,
    UNIQUE (remote_account_id),
    UNIQUE (person_id, connection_id)
);

CREATE INDEX account_mappings_person_idx ON account_mappings (person_id);
