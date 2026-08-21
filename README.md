# seigo

`seigo` keeps current watch state aligned across Plex, Jellyfin, and Emby. It is designed for one self-hosting Operator who maps several media-server accounts into canonical Persons.

The Operator controls the first alignment. Each Person selects one baseline account, reviews a frozen write preview, and applies it once. After initialization, the newest explicit playback action wins. Uncertain identity or timing creates a visible conflict instead of an automatic write.

## V1 capabilities

- Plex, Jellyfin, and Emby movies and episodes
- Watched, unwatched, in-progress, resume position, duration, and best-effort last-played time
- Exact provider-ID and episode matching, normalized-path fallback, title/year suggestions, and manual approval
- One local Operator account with Argon2id password storage and server-side sessions
- Encrypted provider and webhook credentials
- Webhook, polling, full reconciliation, and manual synchronization paths
- SQLite by default and PostgreSQL as an alternative
- One Go process with an embedded React application

## Docker

Create a persistent data directory, then run:

```sh
docker run -d \
  --name seigo \
  -p 8787:8787 \
  -v "$PWD/seigo-data:/data" \
  ghcr.io/nuxencs/seigo:latest
```

Open `http://localhost:8787`. Create the Operator account, connect servers, create a Person, review matches, and approve the first synchronization preview.

For HTTPS behind a reverse proxy, set `SEIGO_COOKIE_SECURE=true`. Preserve both `/data/seigo.db` and `/data/seigo.key`. The database cannot decrypt provider credentials without the key.

## Bare-metal binary

Download the archive for the host from Releases. Extract it with `LICENSE`, `README.md`, and `docs/`, then run:

```sh
SEIGO_ADDR=0.0.0.0:8787 \
SEIGO_DATABASE_URL=sqlite:///var/lib/seigo/seigo.db \
SEIGO_SECRET_KEY_FILE=/var/lib/seigo/seigo.key \
./seigo
```

Run the process as a dedicated unprivileged user. Give that user read and write access only to its data directory.

## Build from source

Requirements: Go 1.25 and Bun 1.4.0.

```sh
bun install --frozen-lockfile
bun run typecheck
bun run lint
bun run build
go test ./...
go build -o seigo ./cmd/seigo
```

Bun is the repository package manager. Do not replace it with npm, pnpm, or Yarn.

## Configuration

| Variable | Default | Purpose |
| --- | --- | --- |
| `SEIGO_ADDR` | `127.0.0.1:8787` | HTTP listen address |
| `SEIGO_DATABASE_URL` | `sqlite://./seigo.db` | SQLite file URL or PostgreSQL URL |
| `SEIGO_SECRET_KEY_FILE` | `./seigo.key` | AES-256 credential key file |
| `SEIGO_SESSION_TTL` | `168h` | Operator session life, from 1 hour to 30 days |
| `SEIGO_COOKIE_SECURE` | `false` | Require HTTPS for the session cookie |

Polling and full-reconciliation intervals are runtime settings in the UI. Defaults are 5 minutes and 24 hours. The UI enforces safe minimum and maximum values.

The unauthenticated `GET /api/v1/health` endpoint reports process and database health. Provider webhook endpoints use a separate high-entropy credential generated in Settings.

## Operator guides

- [First setup](docs/first-setup.md)
- [Backup and restore](docs/backup-restore.md)
- [Upgrade and rollback](docs/upgrade.md)
- [Provider notes](docs/providers.md)
- [Security policy](SECURITY.md)

## License

MIT. See [LICENSE](LICENSE).
