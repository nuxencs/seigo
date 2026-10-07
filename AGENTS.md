# Repository Guidelines

## Project Structure & Module Organization

Seigo synchronizes watch progress across Plex, Jellyfin, and Emby.

- `cmd/seigo/`: application entry point.
- `internal/`: Go API, provider clients, domain services, and storage. Go tests sit beside source files.
- `internal/storage/migrations/{sqlite,postgres}/`: numbered SQL migrations. Keep both databases supported when changing schemas.
- `web/src/`: React pages, shared components, client logic in `lib/`, and styles. Frontend tests live in `web/tests/`.
- `internal/webui/dist/`: generated frontend assets embedded in the Go binary.
- `docs/`: user guides, architecture decisions, and screenshots in `docs/assets/`.

Read `GLOSSARY.md` and `docs/adr/` before changing domain behavior; consult `DESIGN.md` for interface changes.

## Build, Test, and Development Commands

Use Go 1.27 and Bun 1.4.0, as pinned in `go.mod` and `package.json`.

- `make install`: download Go modules and install Bun dependencies from the lockfile.
- `make dev`: build frontend assets, then start the API on port 7346 and Vite on port 5173.
- `make build`: build the frontend and embedded `seigo` binary.
- `make lint-backend test-backend`: run Go static analysis and tests.
- `make lint-frontend test-frontend build-frontend`: run ESLint, Bun tests, TypeScript checks, and the frontend build.
- `make test-race`: run Go tests with race detection.
- `make check`: run the complete local verification gate.

In a fresh checkout, run `make build-frontend` before backend checks. Use the narrowest checks for the affected code. See `docs/development.md` for details.

## Coding Style & Naming Conventions

Format Go with `gofumpt` (`make format`); use tabs and standard Go naming. Match existing TypeScript style: two-space indentation, double quotes, and semicolons. Use PascalCase component filenames and kebab-case utility and CSS filenames. TypeScript uses strict checking; ESLint permits zero warnings.

## Testing Guidelines

Use Go's `testing` package with `*_test.go` files and `TestXxx` functions. Frontend tests use `bun:test` in `*.test.ts` or `*.test.tsx`. Add regression tests for fixes when practical. No numeric coverage threshold is configured. Inspect interface changes in the browser.

Always run both SQLite and PostgreSQL tests for backend verification. Set `SEIGO_TEST_POSTGRES_URL` to a dedicated test database. Verification is incomplete if PostgreSQL tests are skipped. Test shared database behavior against both databases; use `testDatabases` in the storage package for new regression tests. Keep CI configured to run both.

## Commit & Pull Request Guidelines

Follow the existing Conventional Commits style: `feat:`, `fix:`, `refactor:`, `perf:`, or `docs:`. PRs should describe behavior changes, link relevant issues, list verification results, and include screenshots for visible changes. Update affected documentation.

## Agent skills

### Issue tracker

Issues use local Markdown under `.scratch/<feature>/`. Before issue work, read `docs/agents/issue-tracker.md`.

### Triage labels

Use the five default triage roles. Before triage, read `docs/agents/triage-labels.md`.

### Domain docs

Use the single-context layout: root `GLOSSARY.md` and `docs/adr/`. Before codebase exploration, read `docs/agents/domain.md`.
