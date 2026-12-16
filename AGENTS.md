# Repository Guidelines

Seigo synchronizes watch progress across Plex, Jellyfin, and Emby (Go backend with an embedded React/TypeScript frontend).

## Where to look first

- **Domain behavior or terminology**: read `GLOSSARY.md` and `docs/adr/`.
- **UI or interaction changes**: read `DESIGN.md`.
- **Build, test, and dev commands**: run `make help` or read `docs/development.md`.

## Invariants

- **Dual database migrations**: keep both `internal/storage/migrations/sqlite/` and `internal/storage/migrations/postgres/` in sync when changing schemas.
- **Embedded frontend**: in a fresh checkout, run `make build-frontend` before backend checks so `internal/webui/dist/` exists for `go:embed`.
- **Full backend verification**: always run both SQLite and PostgreSQL tests with `SEIGO_TEST_POSTGRES_URL` set to a dedicated test database. Verification is incomplete if PostgreSQL tests are skipped. Use `testDatabases` in `internal/storage` for shared storage tests.

## Conventions

- Format Go with `gofumpt` (`make format`).
- Use PascalCase for React component filenames and kebab-case for utility and CSS filenames. Inspect interface changes in the browser.
- Use Conventional Commits (`feat:`, `fix:`, `refactor:`, `perf:`, `docs:`) and update affected docs.
