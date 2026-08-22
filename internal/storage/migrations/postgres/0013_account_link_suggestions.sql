CREATE TABLE account_link_suggestion_dismissals (
    fingerprint TEXT PRIMARY KEY,
    dismissed_at_unix BIGINT NOT NULL
);
