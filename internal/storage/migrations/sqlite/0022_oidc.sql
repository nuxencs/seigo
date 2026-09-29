CREATE TABLE authentication_settings (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    password_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    encrypted_oidc BLOB,
    effective_policy TEXT NOT NULL DEFAULT 'local'
);
INSERT INTO authentication_settings (id) VALUES (1);

ALTER TABLE operator_sessions ADD COLUMN auth_method TEXT NOT NULL DEFAULT 'password'
    CHECK (auth_method IN ('password', 'oidc'));
