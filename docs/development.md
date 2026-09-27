# Development

## Local setup

Use Go 1.27 and Bun 1.4.0, as specified in `go.mod` and `package.json`. Bun manages
the frontend workspace and lockfile.

```sh
make install
make dev
```

The frontend runs at `http://127.0.0.1:5173` and proxies API requests to the backend
at `http://127.0.0.1:7346`. Copy `.env.example` values into your shell environment
if you need different backend settings; the application does not load `.env` files
itself.

## Checks and builds

Run `make help` to list the available commands.

| Task | Command |
| --- | --- |
| Frontend dependency check | `make deps-check` |
| Frontend lint, tests, and build | `make lint-frontend test-frontend build-frontend` |
| Backend lint and tests | `make lint-backend test-backend` |
| Backend race checks | `make test-race` |
| Embedded application | `make build` |
| Complete local checks | `make check` |

Build the frontend before running backend checks in a fresh checkout. Go embeds
the files generated in `internal/webui/dist`.

The backend uses Go and Chi. The frontend uses React, TanStack Router, Query, Form,
and Table, Tailwind CSS, and Motion. Domain terms and design decisions are recorded
in [CONTEXT.md](../CONTEXT.md) and the [ADRs](adr).

## CI and releases

The repository contains two GitHub Actions workflows:

- **CI** runs on pull requests and pushes to `main`. It installs dependencies,
  checks the frontend, runs backend tests and static analysis, and builds the
  Docker image without publishing it.
- **Release** runs when a `v*` tag is pushed. GoReleaser publishes archives and
  checksums for Linux, macOS, and Windows on AMD64 and ARM64. A separate job publishes
  the Docker image to GHCR for Linux AMD64 and ARM64.

Release binaries and images include their version and commit in startup logs.
Local Go builds use the embedded Git revision when available. For local Docker
builds, pass `VERSION` and `COMMIT` as shown in the
[installation guide](installation.md#build-the-docker-image), because the Docker
context excludes Git metadata.

The release jobs use the repository's `GITHUB_TOKEN` with release and package write
permissions. No GoReleaser Pro license is needed. Create the GitHub repository and
push the source before these workflows can run. A tagged release is also required
before the documented prebuilt downloads exist.

Validate the release configuration and create local archives without publishing:

```sh
goreleaser check
goreleaser release --snapshot --skip=publish
```

GoReleaser builds the frontend before it builds the binaries. Generated archives
and checksums go under `dist/`. Snapshot mode can run before the first release tag.

Stable tags produce Docker tags for the full version, major/minor version, major
version, and `latest`. Prerelease tags remain prereleases and do not replace
`latest`. The image runs as UID/GID `65532` and keeps application data in `/data`.

Check the GHCR package visibility before announcing a public release so users can
pull the image without a login. Use [Upgrade and rollback](upgrade.md) for release
testing with existing installations.
