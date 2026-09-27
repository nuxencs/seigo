# Installation

seigo runs as one application with its web interface included. It does not need
access to your media files. It connects to Plex, Jellyfin, and Emby through their
APIs.

Prebuilt images and binaries are not published yet. Use a source checkout with
the [local Docker build](#build-the-docker-image) or [source build](#build-from-source)
until the first release is available.

## Docker

### Build the Docker image

Install Docker and open a terminal in the seigo source directory. Build the image:

```sh
docker build -t seigo:local \
  --build-arg VERSION="$(git describe --tags --always --dirty)" \
  --build-arg COMMIT="$(git rev-parse HEAD)" .
```

Run it with a persistent named volume:

```sh
docker run -d \
  --name seigo \
  --restart unless-stopped \
  -p 7346:7346 \
  -v seigo-data:/data \
  seigo:local
```

Open [http://localhost:7346](http://localhost:7346), or use your Docker host's address
from another computer. Continue with [First setup](first-setup.md).

### Release images

Tagged releases publish `ghcr.io/nuxencs/seigo` for Linux AMD64 and ARM64. Once a
release is available, use `ghcr.io/nuxencs/seigo:latest` in place of `seigo:local`.
For a fixed version, use its number without the leading `v`, such as
`ghcr.io/nuxencs/seigo:0.1.0` when that version is published.

### Docker Compose

From the source checkout, create `compose.yaml`:

```yaml
services:
  seigo:
    build: .
    image: seigo:local
    container_name: seigo
    restart: unless-stopped
    ports:
      - "7346:7346"
    volumes:
      - seigo-data:/data

volumes:
  seigo-data:
```

Start it with `docker compose up -d --build`. For a published image, remove
`build: .` and change `image` to the release image you want to use.

The container runs as an unprivileged user. The named volume receives the correct
ownership on first use. If you use a host directory instead, it must be writable
by UID and GID `65532`.

The data volume stores `/data/seigo.db` and `/data/seigo.key`. Keep both when you
replace the container. See [Backup and restore](backup-restore.md).

## Release binary

Once releases are available, download the archive for your system from
[GitHub Releases](https://github.com/nuxencs/seigo/releases).

| System | Architectures | Archive |
| --- | --- | --- |
| Linux | AMD64, ARM64 | `.tar.gz` |
| macOS | AMD64 (Intel), ARM64 (Apple silicon) | `.tar.gz` |
| Windows | AMD64, ARM64 | `.zip` |

Extract the archive into a directory that your user can write to. Open a terminal
in that directory and run `./seigo` on Linux or macOS, or `.\seigo.exe` on Windows.
The app creates `seigo.db` and `seigo.key` in the current directory.

Open [http://localhost:7346](http://localhost:7346) and continue with
[First setup](first-setup.md). Go and Bun are not needed to run a release binary.

For a long-running installation, use your operating system's service manager and
an unprivileged service account. Keep its data in a persistent directory. Set the
database and key paths with the [configuration variables](configuration.md).

## Build from source

Install Go 1.27 and Bun 1.4.0. In the source checkout, run:

```sh
make install
make build
./seigo
```

`make build` includes the web interface in the executable. Open
[http://localhost:7346](http://localhost:7346). For Windows, use a shell with Make
available and run `go build -o seigo.exe ./cmd/seigo` after `make build-frontend`.
Start the executable with `.\seigo.exe`.

For frontend development and tests, see [Development](development.md).

## Network and HTTPS

Standalone binaries listen on `127.0.0.1:7346` by default. To allow access from
other computers, set `SEIGO_ADDR=0.0.0.0:7346`. The Docker image already uses this
address inside the container.

seigo must be able to reach each media server from its own host or container.
Inside Docker, `localhost` refers to the seigo container. Use a reachable server
address or the service name on a shared Docker network.

When a reverse proxy serves the app over HTTPS, set `SEIGO_COOKIE_SECURE=true`.
See [Configuration](configuration.md) and the [security guidance](../SECURITY.md).
