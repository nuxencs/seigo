<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/logo-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/logo-light.svg">
    <img alt="seigo" src="docs/assets/logo-light.svg" width="240">
  </picture>
</h1>

<p align="center">
  <sub><em>say-go</em> · /ˈseɪ.ɡoʊ/</sub><br>
  Keep your watch progress in sync across Plex, Jellyfin, and Emby.
</p>

<div align="center">
  <img src="docs/assets/overview-framed.webp" alt="seigo Overview with connected media servers, linked people, and recent sync activity using example data" width="100%">
</div>

## Documentation

- [Installation](docs/installation.md): run with Docker, use a release binary, or build from source.
- [First setup](docs/first-setup.md): connect servers, link accounts, and review your first sync.
- [Provider notes](docs/providers.md): credentials, Plex Home users, library selection, and webhooks.
- [OIDC login](docs/oidc.md): identity providers, local TSIDP testing, and administrator recovery.
- [Configuration](docs/configuration.md): listen address, database, HTTPS, and logging.
- [Backup and restore](docs/backup-restore.md) and [upgrades](docs/upgrade.md): keep your data and credentials recoverable.
- [Development](docs/development.md): local setup, checks, and release builds.

## Features

- **Watch-state sync**: share watched, unwatched, and in-progress states for movies and episodes, including resume positions.
- **Accounts grouped by person**: link someone's accounts across servers while keeping each person's progress separate.
- **Review before the first sync**: choose a starting account, inspect the proposed changes, and apply them when you are ready.
- **Flexible sync directions**: let accounts send changes only or send and receive. Set a server default and override individual accounts when needed.
- **Media matching**: match movies and episodes across libraries. Review uncertain matches and link media manually.
- **Playback protection**: skip items that are currently playing. Review contradictory changes instead of silently overwriting them.
- **Automatic updates**: use scheduled checks, provider webhooks, or **Sync now**. Inspect results and failures in Activity.
- **Administrator login**: use a local password or connect TSIDP, Authentik, Authelia, or Keycloak through OIDC.
- **Self-hosted**: run one application with a built-in web interface. Use SQLite by default or connect PostgreSQL.

## Quick start

Prebuilt images and binaries are not published yet. From a source checkout, build
and run the Docker image:

```sh
docker build -t seigo:local .
docker run -d \
  --name seigo \
  --restart unless-stopped \
  -p 7346:7346 \
  -v seigo-data:/data \
  seigo:local
```

Open [http://localhost:7346](http://localhost:7346). Create your administrator
account, add your servers, and link the accounts that belong to each person.
Follow [First setup](docs/first-setup.md) to review matching and apply the initial
sync. Automatic sync starts for a person after the initial sync succeeds.

The `seigo-data` volume keeps your database and credential key between container
updates. Back up both together. For release images, Docker Compose, or a standalone
binary, see [Installation](docs/installation.md).

## How syncing works

Your starting account seeds the first sync. After that, the newest explicit
playback change normally wins. If two accounts make contradictory changes within
two minutes, seigo asks you to resolve the conflict.

**Send only** accounts supply changes but never receive them. **Send and receive**
accounts do both. A send-only account does not have permanent priority over other
sources. See [First setup](docs/first-setup.md) for the full behavior.

## Support

- [GitHub Issues](https://github.com/nuxencs/seigo/issues): bug reports and feature requests.
- [Security policy](SECURITY.md): report a vulnerability privately.

## License

MIT. See [LICENSE](LICENSE).
