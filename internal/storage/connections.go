package storage

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	sq "github.com/Masterminds/squirrel"

	"github.com/nuxencs/seigo/internal/connections"
	"github.com/nuxencs/seigo/internal/providers"
)

func (store *Store) SaveConnectionSnapshot(ctx context.Context, connection connections.Connection) error {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin connection snapshot: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	query, args, err := store.builder.Insert("connections").
		Columns(
			"id", "kind", "name", "base_url", "server_id", "server_name", "server_version", "status",
			"storage_group", "encrypted_token", "last_checked_at_unix", "created_at_unix", "updated_at_unix", "sync_direction",
		).
		Values(
			connection.ID, connection.Kind, connection.Name, connection.BaseURL, connection.ServerID,
			connection.ServerName, connection.ServerVersion, connection.Status, connection.StorageGroup, connection.EncryptedToken,
			connection.LastCheckedAt.Unix(), connection.CreatedAt.Unix(), connection.UpdatedAt.Unix(), cmp.Or(connection.SyncDirection, connections.SendAndReceive),
		).
		Suffix(`ON CONFLICT (id) DO UPDATE SET
			name = excluded.name,
			base_url = excluded.base_url,
			server_id = excluded.server_id,
			server_name = excluded.server_name,
			server_version = excluded.server_version,
			status = excluded.status,
			storage_group = excluded.storage_group,
			encrypted_token = excluded.encrypted_token,
			last_checked_at_unix = excluded.last_checked_at_unix,
			updated_at_unix = excluded.updated_at_unix`).
		ToSql()
	if err != nil {
		return fmt.Errorf("build connection snapshot: %w", err)
	}
	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("upsert connection: %w", err)
	}

	// Discovery preserves server defaults and account overrides; new accounts inherit the default.
	for _, account := range connection.Accounts {
		query, args, err = store.builder.Insert("remote_accounts").
			Columns(
				"id", "connection_id", "remote_id", "name", "is_administrator", "is_disabled",
				"credential_state", "encrypted_token", "last_seen_at_unix", "sync_direction_override",
			).
			Values(
				account.ID, account.ConnectionID, account.RemoteID, account.Name, account.IsAdministrator,
				account.IsDisabled, account.CredentialState, nullableBytes(account.EncryptedToken), account.LastSeenAt.Unix(), account.SyncDirectionOverride,
			).
			Suffix(`ON CONFLICT (id) DO UPDATE SET
				name = excluded.name,
				is_administrator = excluded.is_administrator,
				is_disabled = excluded.is_disabled,
				credential_state = CASE
					WHEN remote_accounts.credential_state = 'account' AND excluded.encrypted_token IS NULL
					THEN remote_accounts.credential_state
					ELSE excluded.credential_state
				END,
				encrypted_token = COALESCE(excluded.encrypted_token, remote_accounts.encrypted_token),
				last_seen_at_unix = excluded.last_seen_at_unix`).
			ToSql()
		if err != nil {
			return fmt.Errorf("build remote account snapshot: %w", err)
		}
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return fmt.Errorf("upsert remote account: %w", err)
		}
	}

	for _, library := range connection.Libraries {
		query, args, err = store.builder.Insert("libraries").
			Columns("id", "connection_id", "remote_id", "name", "collection_type", "supported", "enabled").
			Values(
				library.ID, library.ConnectionID, library.RemoteID, library.Name,
				library.CollectionType, library.Supported, library.Enabled,
			).
			Suffix(`ON CONFLICT (id) DO UPDATE SET
				name = excluded.name,
				collection_type = excluded.collection_type,
				supported = excluded.supported`).
			ToSql()
		if err != nil {
			return fmt.Errorf("build library snapshot: %w", err)
		}
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return fmt.Errorf("upsert library: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit connection snapshot: %w", err)
	}
	return nil
}

func (store *Store) Connection(ctx context.Context, connectionID string) (connections.Connection, error) {
	query, args, err := store.connectionSelect().Where(sq.Eq{"id": connectionID}).ToSql()
	if err != nil {
		return connections.Connection{}, fmt.Errorf("build connection query: %w", err)
	}
	connection, err := scanConnection(store.db.QueryRowContext(ctx, query, args...))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return connections.Connection{}, connections.ErrNotFound
		}
		return connections.Connection{}, fmt.Errorf("query connection: %w", err)
	}
	if err := store.attachDiscovery(ctx, []*connections.Connection{&connection}); err != nil {
		return connections.Connection{}, err
	}
	return connection, nil
}

func (store *Store) ListConnections(ctx context.Context) ([]connections.Connection, error) {
	query, args, err := store.connectionSelect().OrderBy("name ASC", "id ASC").ToSql()
	if err != nil {
		return nil, fmt.Errorf("build connections query: %w", err)
	}
	rows, err := store.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query connections: %w", err)
	}
	defer rows.Close()

	result := make([]connections.Connection, 0)
	pointers := make([]*connections.Connection, 0)
	for rows.Next() {
		connection, err := scanConnection(rows)
		if err != nil {
			return nil, fmt.Errorf("scan connection: %w", err)
		}
		result = append(result, connection)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate connections: %w", err)
	}
	for index := range result {
		pointers = append(pointers, &result[index])
	}
	if err := store.attachDiscovery(ctx, pointers); err != nil {
		return nil, err
	}
	return result, nil
}

func (store *Store) DeleteConnection(ctx context.Context, connectionID string) error {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin connection delete: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	query, args, err := store.builder.Delete("connections").Where(sq.Eq{"id": connectionID}).ToSql()
	if err != nil {
		return fmt.Errorf("build connection delete: %w", err)
	}
	result, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("delete connection: %w", err)
	}
	affected, err := result.RowsAffected()
	if err == nil && affected == 0 {
		return connections.ErrNotFound
	}
	if err := store.rebuildAllMediaGroups(ctx, tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit connection delete: %w", err)
	}
	return nil
}

func (store *Store) UpdateRemoteAccountCredential(
	ctx context.Context,
	accountID string,
	state providers.CredentialState,
	encryptedToken []byte,
) error {
	query, args, err := store.builder.Update("remote_accounts").
		Set("credential_state", state).
		Set("encrypted_token", encryptedToken).
		Where(sq.Eq{"id": accountID}).
		ToSql()
	if err != nil {
		return fmt.Errorf("build remote account credential update: %w", err)
	}
	result, err := store.db.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("update remote account credential: %w", err)
	}
	affected, err := result.RowsAffected()
	if err == nil && affected == 0 {
		return ErrNotFound
	}
	return nil
}

func (store *Store) UpdateLibraryEnabled(ctx context.Context, connectionID, libraryID string, enabled bool) error {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin library update: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	query, args, err := store.builder.Update("libraries").
		Set("enabled", enabled).
		Where(sq.Eq{"id": libraryID, "connection_id": connectionID}).
		ToSql()
	if err != nil {
		return fmt.Errorf("build library update: %w", err)
	}
	result, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("update library: %w", err)
	}
	affected, err := result.RowsAffected()
	if err == nil && affected == 0 {
		return ErrNotFound
	}
	if !enabled {
		deleteQuery, deleteArgs, err := store.builder.Delete("server_items").Where(sq.Eq{"library_id": libraryID}).ToSql()
		if err != nil {
			return fmt.Errorf("build excluded library cleanup: %w", err)
		}
		deleteResult, err := tx.ExecContext(ctx, deleteQuery, deleteArgs...)
		if err != nil {
			return fmt.Errorf("clean excluded library inventory: %w", err)
		}
		if deleted, deletedErr := deleteResult.RowsAffected(); deletedErr != nil || deleted > 0 {
			if err := store.rebuildAllMediaGroups(ctx, tx); err != nil {
				return err
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit library update: %w", err)
	}
	return nil
}

func (store *Store) UpdateRemoteAccountSyncDirection(ctx context.Context, accountID string, direction *connections.SyncDirection) error {
	if direction != nil && !direction.Valid() {
		return connections.ErrSyncDirectionInvalid
	}
	query, args, err := store.builder.Update("remote_accounts").Set("sync_direction_override", direction).Where(sq.Eq{"id": accountID}).ToSql()
	if err != nil {
		return fmt.Errorf("build remote account sync direction update: %w", err)
	}
	result, err := store.db.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("update remote account sync direction: %w", err)
	}
	if affected, err := result.RowsAffected(); err == nil && affected == 0 {
		return ErrNotFound
	}
	return nil
}

func (store *Store) UpdateConnectionSyncDirection(ctx context.Context, connectionID string, direction connections.SyncDirection) error {
	if !direction.Valid() {
		return connections.ErrSyncDirectionInvalid
	}
	query, args, err := store.builder.Update("connections").Set("sync_direction", direction).Where(sq.Eq{"id": connectionID}).ToSql()
	if err != nil {
		return fmt.Errorf("build connection sync direction update: %w", err)
	}
	result, err := store.db.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("update connection sync direction: %w", err)
	}
	if affected, err := result.RowsAffected(); err == nil && affected == 0 {
		return connections.ErrNotFound
	}
	return nil
}

func (store *Store) connectionSelect() sq.SelectBuilder {
	return store.builder.Select(
		"id", "kind", "name", "base_url", "server_id", "server_name", "server_version", "status",
		"storage_group", "encrypted_token", "last_checked_at_unix", "created_at_unix", "updated_at_unix", "sync_direction",
	).From("connections")
}

type scanner interface {
	Scan(...any) error
}

func scanConnection(row scanner) (connections.Connection, error) {
	var connection connections.Connection
	var kind string
	var lastCheckedAt, createdAt, updatedAt int64
	err := row.Scan(
		&connection.ID, &kind, &connection.Name, &connection.BaseURL, &connection.ServerID,
		&connection.ServerName, &connection.ServerVersion, &connection.Status, &connection.StorageGroup, &connection.EncryptedToken,
		&lastCheckedAt, &createdAt, &updatedAt, &connection.SyncDirection,
	)
	if err != nil {
		return connections.Connection{}, err
	}
	connection.Kind = providers.Kind(kind)
	connection.LastCheckedAt = time.Unix(lastCheckedAt, 0).UTC()
	connection.CreatedAt = time.Unix(createdAt, 0).UTC()
	connection.UpdatedAt = time.Unix(updatedAt, 0).UTC()
	connection.Accounts = []connections.RemoteAccount{}
	connection.Libraries = []connections.Library{}
	return connection, nil
}

func (store *Store) attachDiscovery(ctx context.Context, targets []*connections.Connection) error {
	byID := make(map[string]*connections.Connection, len(targets))
	ids := make([]string, 0, len(targets))
	for _, target := range targets {
		byID[target.ID] = target
		ids = append(ids, target.ID)
	}
	if len(ids) == 0 {
		return nil
	}

	accountQuery, accountArgs, err := store.builder.Select(
		"remote_accounts.id", "remote_accounts.connection_id", "remote_accounts.remote_id", "remote_accounts.name", "remote_accounts.is_administrator", "remote_accounts.is_disabled",
		"remote_accounts.credential_state", "remote_accounts.encrypted_token", "remote_accounts.last_seen_at_unix",
		"COALESCE(remote_accounts.sync_direction_override, connections.sync_direction)", "remote_accounts.sync_direction_override",
	).From("remote_accounts").Join("connections ON connections.id = remote_accounts.connection_id").
		Where(sq.Eq{"remote_accounts.connection_id": ids}).OrderBy("remote_accounts.name ASC", "remote_accounts.id ASC").ToSql()
	if err != nil {
		return fmt.Errorf("build remote accounts query: %w", err)
	}
	accountRows, err := store.db.QueryContext(ctx, accountQuery, accountArgs...)
	if err != nil {
		return fmt.Errorf("query remote accounts: %w", err)
	}
	for accountRows.Next() {
		var account connections.RemoteAccount
		var credentialState string
		var encryptedToken []byte
		var lastSeenAt int64
		if err := accountRows.Scan(
			&account.ID, &account.ConnectionID, &account.RemoteID, &account.Name, &account.IsAdministrator,
			&account.IsDisabled, &credentialState, &encryptedToken, &lastSeenAt, &account.SyncDirection, &account.SyncDirectionOverride,
		); err != nil {
			_ = accountRows.Close()
			return fmt.Errorf("scan remote account: %w", err)
		}
		account.CredentialState = providers.CredentialState(credentialState)
		account.EncryptedToken = encryptedToken
		account.LastSeenAt = time.Unix(lastSeenAt, 0).UTC()
		if connection := byID[account.ConnectionID]; connection != nil {
			connection.Accounts = append(connection.Accounts, account)
		}
	}
	if err := accountRows.Close(); err != nil {
		return fmt.Errorf("close remote accounts: %w", err)
	}

	libraryQuery, libraryArgs, err := store.builder.Select(
		"id", "connection_id", "remote_id", "name", "collection_type", "supported", "enabled",
	).From("libraries").Where(sq.Eq{"connection_id": ids}).OrderBy("name ASC", "id ASC").ToSql()
	if err != nil {
		return fmt.Errorf("build libraries query: %w", err)
	}
	libraryRows, err := store.db.QueryContext(ctx, libraryQuery, libraryArgs...)
	if err != nil {
		return fmt.Errorf("query libraries: %w", err)
	}
	defer libraryRows.Close()
	for libraryRows.Next() {
		var library connections.Library
		if err := libraryRows.Scan(
			&library.ID, &library.ConnectionID, &library.RemoteID, &library.Name,
			&library.CollectionType, &library.Supported, &library.Enabled,
		); err != nil {
			return fmt.Errorf("scan library: %w", err)
		}
		if connection := byID[library.ConnectionID]; connection != nil {
			connection.Libraries = append(connection.Libraries, library)
		}
	}
	return libraryRows.Err()
}

func nullableBytes(value []byte) any {
	if len(value) == 0 {
		return nil
	}
	return value
}
