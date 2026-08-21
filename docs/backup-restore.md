# Backup and restore

The secret key and database are one backup unit. A database backup without the matching key cannot decrypt provider or webhook credentials.

## SQLite backup

1. Stop `seigo`. This closes the database and checkpoints its write-ahead log.
2. Copy `seigo.db` and `seigo.key` from the configured data directory to protected backup storage.
3. Record the running `seigo` version with the backup.
4. Start `seigo` again.

Restore into an empty data directory:

1. Stop `seigo`.
2. Place the saved database and key at the configured paths.
3. Set file ownership for the unprivileged service user. Restrict the key to that user.
4. Start the same `seigo` version or a newer version. Startup applies forward migrations.
5. Sign in, open Connections, and refresh one server to verify credential decryption.

Do not copy a live SQLite database without also copying its `-wal` and `-shm` files. A stopped-service copy is the preferred direct path.

## PostgreSQL backup

Stop `seigo` or prevent configuration changes during the backup. Save the database and key:

```sh
pg_dump --format=custom --file=seigo.dump "$SEIGO_DATABASE_URL"
cp /var/lib/seigo/seigo.key ./seigo.key
```

Restore into an empty database:

```sh
pg_restore --clean --if-exists --no-owner --dbname="$SEIGO_DATABASE_URL" seigo.dump
cp ./seigo.key /var/lib/seigo/seigo.key
```

Set secure ownership on the key, then start `seigo` and verify one Connection refresh.

## Recovery test

Test a backup on an isolated host or database. Successful startup is not enough. Sign in, list Connections, refresh one provider, inspect the latest Activity entry, and run a reconciliation that produces no unexpected writes.
