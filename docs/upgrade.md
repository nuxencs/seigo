# Upgrade and rollback

## Upgrade

1. Read the release notes.
2. Back up the database and secret key as one unit.
3. Stop the current process or container.
4. Replace the binary or image with the target version.
5. Start `seigo`. Database migrations run before the HTTP listener starts.
6. Check `/api/v1/health`, sign in, and inspect Servers, Activity, and the latest check.

The first start after an inventory schema change can use CPU for several seconds on a large database. The startup log reports `preparing database`, followed by `database ready` with the elapsed time. Each migration is transactional, so an interrupted migration rolls back and runs again on the next start.

Do not run two `seigo` versions against the same SQLite file. For PostgreSQL, use one active application instance per database.

## Rollback

Database migrations are forward-only. To roll back:

1. Stop the failed version.
2. Restore the database and secret key backup made before the upgrade.
3. Restore the earlier binary or image.
4. Start it and verify provider credential access.

Never pair an old database backup with a newer key or a new database with an older key.
