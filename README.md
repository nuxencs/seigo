# seigo

`seigo` keeps current watch state aligned across Plex, Jellyfin, and Emby. It is designed for one self-hosting administrator who maps several media-server accounts to People.

The administrator controls the initial sync. For each Person, select one server account as the starting point, review a fixed preview, and apply it once. After that, the newest explicit playback action wins. Uncertain identity or timing creates a visible conflict instead of an automatic write.

## V1 capabilities

- Plex, Jellyfin, and Emby movies and episodes
- Watched, unwatched, in-progress, resume position, duration, and best-effort last-played time
- Series-ID and episode-coordinate matching, opt-in shared-storage path trust, title/year suggestions, and manual approval
- One local administrator account with Argon2id password storage and server-side sessions
- Encrypted provider and webhook credentials
- Provider webhooks, polling, full scans, and manual synchronization paths
- Automatic startup checks, isolated server failures, queued checks, and retry with backoff
- Optional problem and recovery notifications through a generic webhook
- SQLite by default and PostgreSQL as an alternative
- One Go process with an embedded React application

## Docker

Create a persistent data directory, then run:

```sh
docker run -d \
  --name seigo \
  -p 7346:7346 \
  -v "$PWD/seigo-data:/data" \
  ghcr.io/nuxencs/seigo:latest
```

Open `http://localhost:7346`. Create the administrator account, connect servers, create a Person, review matches, and approve the initial sync preview.

For HTTPS behind a reverse proxy, set `SEIGO_COOKIE_SECURE=true`. Preserve both `/data/seigo.db` and `/data/seigo.key`. The database cannot decrypt provider credentials without the key.

## Bare-metal binary

Download the archive for the host from Releases. Extract it with `LICENSE`, `README.md`, and `docs/`, then run:

```sh
SEIGO_ADDR=0.0.0.0:7346 \
SEIGO_DATABASE_URL=sqlite:///var/lib/seigo/seigo.db \
SEIGO_SECRET_KEY_FILE=/var/lib/seigo/seigo.key \
./seigo
```

Run the process as a dedicated unprivileged user. Give that user read and write access only to its data directory.

## Build from source

Requirements: Go 1.27 and Bun 1.4.0.

The backend uses Chi and Go's `encoding/json/v2` package. The frontend uses React with TanStack Router, Query, Form, and Table, plus Tailwind CSS and Motion.

For local development:

```sh
make install
make dev
```

The frontend runs at `http://127.0.0.1:5173` and proxies API requests to the backend at `http://127.0.0.1:7346`. Run `make help` to list the build, test, lint, formatting, and verification targets.

```sh
bun install --frozen-lockfile
bun run deps:check
bun run lint
bun run test
bun run build
go test ./...
go build -o seigo ./cmd/seigo
```

Bun is the repository package manager. Do not replace it with npm, pnpm, or Yarn.

## Configuration

| Variable | Default | Purpose |
| --- | --- | --- |
| `SEIGO_ADDR` | `127.0.0.1:7346` | HTTP listen address |
| `SEIGO_DATABASE_URL` | `sqlite://./seigo.db` | SQLite file URL or PostgreSQL URL |
| `SEIGO_SECRET_KEY_FILE` | `./seigo.key` | AES-256 credential key file |
| `SEIGO_SESSION_TTL` | `168h` | Administrator session life, from 1 hour to 30 days |
| `SEIGO_COOKIE_SECURE` | `false` | Require HTTPS for the session cookie |
| `SEIGO_LOG_LEVEL` | `info` | Minimum structured log level: `trace`, `debug`, `info`, `warn`, `error`, `fatal`, `panic`, or `disabled` |

Check and full-scan intervals are runtime settings in the UI. Defaults are 30 minutes and 24 hours. The UI enforces safe minimum and maximum values. Problem notifications are off by default and can be sent after 1 to 10 failed checks.

`seigo` writes JSON logs to standard output. Set `SEIGO_LOG_LEVEL=debug` to include successful HTTP request logs. Client and server error requests are logged at `warn` and `error`. Webhook credentials are redacted from logged paths.

The unauthenticated `GET /api/v1/health/live` endpoint reports process health. `GET /api/v1/health` and `GET /api/v1/health/ready` report database and automatic-sync readiness. Provider webhook endpoints use a separate high-entropy credential generated in each server dialog.

SQLite keeps freed pages for later writes. To return that unused space to the file system, stop `seigo`, make a backup, then run `seigo database compact`. Source builds can use `make database-compact`. This maintenance is optional and is not part of normal startup.

## Administrator guides

- [First setup](docs/first-setup.md)
- [Backup and restore](docs/backup-restore.md)
- [Upgrade and rollback](docs/upgrade.md)
- [Provider notes](docs/providers.md)
- [Security policy](SECURITY.md)

## License

MIT. See [LICENSE](LICENSE).
