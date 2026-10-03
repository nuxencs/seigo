# Configuration

Set environment variables before starting seigo. Changes require a restart.
Server connections, linked accounts, sync directions, schedules, and notifications
are configured in the web interface. Administrator OIDC login can use Settings
or a complete environment configuration. See [OIDC login](oidc.md).

## Environment variables

| Variable | Standalone default | Purpose |
| --- | --- | --- |
| `SEIGO_ADDR` | `127.0.0.1:7346` | HTTP listen address |
| `SEIGO_DATABASE_URL` | `sqlite://./seigo.db` | SQLite file URL or PostgreSQL connection URL |
| `SEIGO_DATABASE_URL_FILE` | None | Path of a file that contains the database URL; use instead of `SEIGO_DATABASE_URL` |
| `SEIGO_SECRET_KEY_FILE` | `./seigo.key` | Credential encryption key file |
| `SEIGO_SESSION_TTL` | `168h` | Administrator session lifetime, from `1h` to `720h` |
| `SEIGO_COOKIE_SECURE` | `false` | Require HTTPS for the session cookie |
| `SEIGO_LOG_LEVEL` | `info` | Log level: `trace`, `debug`, `info`, `warn`, `error`, `fatal`, `panic`, or `disabled` |

The Docker image listens on `0.0.0.0:7346` and stores its database and key under
`/data`. Mount a persistent volume there.

## Data storage

SQLite needs no separate database service. Keep the database file and the key file
together in your backups. Without the matching key, seigo cannot read the saved
provider and webhook credentials.

To use PostgreSQL, set `SEIGO_DATABASE_URL` to a `postgres://` or `postgresql://`
connection URL. Because this URL contains the database password, you can put it
in a file, such as a Docker Compose secret, and set `SEIGO_DATABASE_URL_FILE` to its
path. Set the variable or its `_FILE` form, not both. The database must already
exist and the database user must be able to create and update its schema. The key file remains local to seigo and still
needs persistent storage. Use one active seigo instance per database.

See [Backup and restore](backup-restore.md) for backup procedures and optional
SQLite compaction.

## Automatic sync

Under **Settings**, the default check interval is 30 minutes and the default full
scan interval is 24 hours. Provider webhooks can trigger earlier checks. See
[Provider notes](providers.md#webhooks) to configure them.

Problem notifications are off by default. You can send them to a generic webhook
after 1 to 10 failed checks. The default threshold is three checks. A recovery
message follows when synchronization works again.

## HTTPS and sessions

Use a reverse proxy for HTTPS and set `SEIGO_COOKIE_SECURE=true`. Keep this setting
`false` while accessing seigo directly over HTTP; otherwise the browser cannot send
the session cookie.

When OIDC uses an HTTPS Seigo URL, session cookies require HTTPS automatically.
OIDC settings and variables are described in [OIDC login](oidc.md).

There is one administrator account per installation. Media-server accounts linked
under **People** do not receive a seigo login.

## Logs and health checks

seigo writes JSON logs to standard output. With Docker, use `docker logs seigo`.
Set `SEIGO_LOG_LEVEL=debug` to include successful HTTP requests. Failed client and
server requests use `warn` and `error`. Webhook credentials are redacted from paths.

Startup logs include the version and commit. Builds with Git metadata also report
whether the source checkout had local changes. Automation, inventory, and playback-write logs share a `run_id`.
The completed run records the actual `scan_mode` and any `fallback_reason`.
Webhook runs include the event name and number of combined events. Progress batch
logs include the observed batch duration. Provider refresh logs identify the
connection and provider without including webhook payloads or credentials.

Partial inventory scans use `warn` and `state=degraded`. Repeated connection
failures are grouped, and error summaries omit request paths and query strings.
Conflict counters separate `new_conflicts`, `existing_conflicts` encountered in
the run, and `resolved_conflicts`. Creation and automatic resolution entries
include the conflict ID and reason.

These endpoints do not require a login:

- `GET /api/v1/health/live`: process health.
- `GET /api/v1/health` and `GET /api/v1/health/ready`: database and automatic-sync readiness.

For upgrades and failed migrations, see [Upgrade and rollback](upgrade.md).
