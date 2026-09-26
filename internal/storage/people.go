package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	sq "github.com/Masterminds/squirrel"

	"github.com/nuxencs/seigo/internal/connections"
	"github.com/nuxencs/seigo/internal/people"
	"github.com/nuxencs/seigo/internal/providers"
)

func (store *Store) CreatePerson(ctx context.Context, person people.Person) error {
	query, args, err := store.builder.Insert("people").
		Columns("id", "name", "created_at_unix", "updated_at_unix").
		Values(person.ID, person.Name, person.CreatedAt.Unix(), person.UpdatedAt.Unix()).
		ToSql()
	if err != nil {
		return fmt.Errorf("build person insert: %w", err)
	}
	if _, err := store.db.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("insert person: %w", err)
	}
	return nil
}

func (store *Store) ListPeople(ctx context.Context) ([]people.Person, error) {
	query, args, err := store.builder.Select("id", "name", "created_at_unix", "updated_at_unix", "baseline_account_id", "initialized_at_unix").
		From("people").OrderBy("name ASC", "id ASC").ToSql()
	if err != nil {
		return nil, fmt.Errorf("build people query: %w", err)
	}
	rows, err := store.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query people: %w", err)
	}
	defer rows.Close()
	result := make([]people.Person, 0)
	for rows.Next() {
		var person people.Person
		var createdAt, updatedAt int64
		var baselineAccountID sql.NullString
		var initializedAt sql.NullInt64
		if err := rows.Scan(&person.ID, &person.Name, &createdAt, &updatedAt, &baselineAccountID, &initializedAt); err != nil {
			return nil, fmt.Errorf("scan person: %w", err)
		}
		person.CreatedAt = time.Unix(createdAt, 0).UTC()
		person.UpdatedAt = time.Unix(updatedAt, 0).UTC()
		if baselineAccountID.Valid {
			person.BaselineAccountID = baselineAccountID.String
		}
		if initializedAt.Valid {
			value := time.Unix(initializedAt.Int64, 0).UTC()
			person.InitializedAt = &value
		}
		person.Mappings = []people.Mapping{}
		result = append(result, person)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate people: %w", err)
	}
	if len(result) == 0 {
		return result, nil
	}
	byID := make(map[string]*people.Person, len(result))
	for index := range result {
		byID[result[index].ID] = &result[index]
	}

	mappingQuery, mappingArgs, err := store.builder.Select(
		"account_mappings.id", "account_mappings.person_id", "account_mappings.created_at_unix",
		"remote_accounts.id", "remote_accounts.connection_id", "connections.name", "connections.kind",
		"remote_accounts.remote_id", "remote_accounts.name", "remote_accounts.is_administrator",
		"remote_accounts.is_disabled", "remote_accounts.credential_state", "remote_accounts.last_seen_at_unix",
		"COALESCE(remote_accounts.sync_direction_override, connections.sync_direction)", "remote_accounts.sync_direction_override",
	).From("account_mappings").
		Join("remote_accounts ON remote_accounts.id = account_mappings.remote_account_id").
		Join("connections ON connections.id = remote_accounts.connection_id").
		OrderBy("connections.name ASC", "remote_accounts.name ASC").ToSql()
	if err != nil {
		return nil, fmt.Errorf("build mappings query: %w", err)
	}
	mappingRows, err := store.db.QueryContext(ctx, mappingQuery, mappingArgs...)
	if err != nil {
		return nil, fmt.Errorf("query mappings: %w", err)
	}
	defer mappingRows.Close()
	for mappingRows.Next() {
		var mapping people.Mapping
		var kind, credentialState string
		var mappingCreatedAt, lastSeenAt int64
		if err := mappingRows.Scan(
			&mapping.ID, &mapping.PersonID, &mappingCreatedAt,
			&mapping.Account.ID, &mapping.Account.ConnectionID, &mapping.Account.ConnectionName, &kind,
			&mapping.Account.RemoteID, &mapping.Account.Name, &mapping.Account.IsAdministrator,
			&mapping.Account.IsDisabled, &credentialState, &lastSeenAt, &mapping.Account.SyncDirection, &mapping.Account.SyncDirectionOverride,
		); err != nil {
			return nil, fmt.Errorf("scan mapping: %w", err)
		}
		mapping.CreatedAt = time.Unix(mappingCreatedAt, 0).UTC()
		mapping.Account.ProviderKind = providers.Kind(kind)
		mapping.Account.CredentialState = providers.CredentialState(credentialState)
		mapping.Account.LastSeenAt = time.Unix(lastSeenAt, 0).UTC()
		if person := byID[mapping.PersonID]; person != nil {
			person.Mappings = append(person.Mappings, mapping)
		}
	}
	return result, mappingRows.Err()
}

func (store *Store) DeletePerson(ctx context.Context, personID string) error {
	query, args, err := store.builder.Delete("people").Where(sq.Eq{"id": personID}).ToSql()
	if err != nil {
		return fmt.Errorf("build person delete: %w", err)
	}
	result, err := store.db.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("delete person: %w", err)
	}
	affected, err := result.RowsAffected()
	if err == nil && affected == 0 {
		return people.ErrNotFound
	}
	return nil
}

func (store *Store) RemoteAccount(ctx context.Context, accountID string) (connections.RemoteAccount, error) {
	query, args, err := store.remoteAccountSelect().Where(sq.Eq{"remote_accounts.id": accountID}).ToSql()
	if err != nil {
		return connections.RemoteAccount{}, fmt.Errorf("build remote account query: %w", err)
	}
	account, err := scanRemoteAccount(store.db.QueryRowContext(ctx, query, args...))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return connections.RemoteAccount{}, ErrNotFound
		}
		return connections.RemoteAccount{}, fmt.Errorf("query remote account: %w", err)
	}
	return account, nil
}

func (store *Store) ListRemoteAccounts(ctx context.Context) ([]connections.RemoteAccount, error) {
	query, args, err := store.remoteAccountSelect().
		LeftJoin("account_mappings ON account_mappings.remote_account_id = remote_accounts.id").
		Where("account_mappings.id IS NULL").
		OrderBy("connections.name ASC", "remote_accounts.name ASC").
		ToSql()
	if err != nil {
		return nil, fmt.Errorf("build available accounts query: %w", err)
	}
	rows, err := store.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query available accounts: %w", err)
	}
	defer rows.Close()
	result := make([]connections.RemoteAccount, 0)
	for rows.Next() {
		account, err := scanRemoteAccount(rows)
		if err != nil {
			return nil, fmt.Errorf("scan available account: %w", err)
		}
		result = append(result, account)
	}
	return result, rows.Err()
}

func (store *Store) ListAccountLinkStates(ctx context.Context) ([]people.AccountLinkState, error) {
	query, args, err := store.remoteAccountSelect().Columns(
		"COALESCE(account_mappings.person_id, '')", "COALESCE(people.name, '')",
	).LeftJoin("account_mappings ON account_mappings.remote_account_id = remote_accounts.id").
		LeftJoin("people ON people.id = account_mappings.person_id").
		OrderBy("LOWER(remote_accounts.name) ASC", "connections.name ASC", "remote_accounts.id ASC").ToSql()
	if err != nil {
		return nil, fmt.Errorf("build account link states query: %w", err)
	}
	rows, err := store.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query account link states: %w", err)
	}
	defer rows.Close()
	states := make([]people.AccountLinkState, 0)
	for rows.Next() {
		var state people.AccountLinkState
		var kind, credentialState string
		var encryptedToken []byte
		var lastSeenAt int64
		if err := rows.Scan(
			&state.Account.ID, &state.Account.ConnectionID, &state.Account.ConnectionName, &kind,
			&state.Account.RemoteID, &state.Account.Name, &state.Account.IsAdministrator,
			&state.Account.IsDisabled, &credentialState, &encryptedToken, &lastSeenAt, &state.Account.SyncDirection, &state.Account.SyncDirectionOverride,
			&state.PersonID, &state.PersonName,
		); err != nil {
			return nil, fmt.Errorf("scan account link state: %w", err)
		}
		state.Account.ProviderKind = providers.Kind(kind)
		state.Account.CredentialState = providers.CredentialState(credentialState)
		state.Account.EncryptedToken = encryptedToken
		state.Account.LastSeenAt = time.Unix(lastSeenAt, 0).UTC()
		states = append(states, state)
	}
	return states, rows.Err()
}

func (store *Store) SaveApprovedAccountLink(ctx context.Context, person *people.Person, mappings []people.Mapping, fingerprint string) error {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin account link approval: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if person != nil {
		query, args, err := store.builder.Insert("people").Columns("id", "name", "created_at_unix", "updated_at_unix").
			Values(person.ID, person.Name, person.CreatedAt.Unix(), person.UpdatedAt.Unix()).ToSql()
		if err != nil {
			return fmt.Errorf("build suggested person insert: %w", err)
		}
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return fmt.Errorf("insert suggested person: %w", err)
		}
	}
	for _, mapping := range mappings {
		query, args, err := store.builder.Insert("account_mappings").
			Columns("id", "person_id", "remote_account_id", "connection_id", "created_at_unix").
			Values(mapping.ID, mapping.PersonID, mapping.Account.ID, mapping.Account.ConnectionID, mapping.CreatedAt.Unix()).ToSql()
		if err != nil {
			return fmt.Errorf("build suggested mapping insert: %w", err)
		}
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return fmt.Errorf("insert suggested mapping: %w", err)
		}
	}
	deleteQuery, deleteArgs, err := store.builder.Delete("account_link_suggestion_dismissals").Where(sq.Eq{"fingerprint": fingerprint}).ToSql()
	if err != nil {
		return fmt.Errorf("build approved suggestion dismissal delete: %w", err)
	}
	if _, err := tx.ExecContext(ctx, deleteQuery, deleteArgs...); err != nil {
		return fmt.Errorf("delete approved suggestion dismissal: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit account link approval: %w", err)
	}
	return nil
}

func (store *Store) ListAccountLinkSuggestionDismissals(ctx context.Context) (map[string]bool, error) {
	query, args, err := store.builder.Select("fingerprint").From("account_link_suggestion_dismissals").ToSql()
	if err != nil {
		return nil, fmt.Errorf("build suggestion dismissals query: %w", err)
	}
	rows, err := store.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query suggestion dismissals: %w", err)
	}
	defer rows.Close()
	result := make(map[string]bool)
	for rows.Next() {
		var fingerprint string
		if err := rows.Scan(&fingerprint); err != nil {
			return nil, fmt.Errorf("scan suggestion dismissal: %w", err)
		}
		result[fingerprint] = true
	}
	return result, rows.Err()
}

func (store *Store) SetAccountLinkSuggestionDismissed(ctx context.Context, fingerprint string, dismissed bool, at time.Time) error {
	if !dismissed {
		query, args, err := store.builder.Delete("account_link_suggestion_dismissals").Where(sq.Eq{"fingerprint": fingerprint}).ToSql()
		if err != nil {
			return fmt.Errorf("build suggestion restore: %w", err)
		}
		_, err = store.db.ExecContext(ctx, query, args...)
		return err
	}
	query, args, err := store.builder.Insert("account_link_suggestion_dismissals").
		Columns("fingerprint", "dismissed_at_unix").Values(fingerprint, at.Unix()).
		Suffix("ON CONFLICT (fingerprint) DO UPDATE SET dismissed_at_unix = excluded.dismissed_at_unix").ToSql()
	if err != nil {
		return fmt.Errorf("build suggestion dismissal: %w", err)
	}
	if _, err := store.db.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("save suggestion dismissal: %w", err)
	}
	return nil
}

func (store *Store) CreateMapping(ctx context.Context, mapping people.Mapping) error {
	var count int
	query, args, err := store.builder.Select("COUNT(*)").From("account_mappings").
		Where(sq.Eq{"remote_account_id": mapping.Account.ID}).ToSql()
	if err != nil {
		return fmt.Errorf("build account mapping check: %w", err)
	}
	if err := store.db.QueryRowContext(ctx, query, args...).Scan(&count); err != nil {
		return fmt.Errorf("check account mapping: %w", err)
	}
	if count > 0 {
		return people.ErrAccountMapped
	}

	query, args, err = store.builder.Select("COUNT(*)").From("account_mappings").
		Where(sq.Eq{"person_id": mapping.PersonID, "connection_id": mapping.Account.ConnectionID}).ToSql()
	if err != nil {
		return fmt.Errorf("build connection mapping check: %w", err)
	}
	if err := store.db.QueryRowContext(ctx, query, args...).Scan(&count); err != nil {
		return fmt.Errorf("check connection mapping: %w", err)
	}
	if count > 0 {
		return people.ErrDuplicateProvider
	}

	query, args, err = store.builder.Insert("account_mappings").
		Columns("id", "person_id", "remote_account_id", "connection_id", "created_at_unix").
		Values(mapping.ID, mapping.PersonID, mapping.Account.ID, mapping.Account.ConnectionID, mapping.CreatedAt.Unix()).
		ToSql()
	if err != nil {
		return fmt.Errorf("build mapping insert: %w", err)
	}
	if _, err := store.db.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("insert mapping: %w", err)
	}
	return nil
}

func (store *Store) DeleteMapping(ctx context.Context, personID, mappingID string, deletedAt time.Time) error {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin mapping delete: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	accountQuery, accountArgs, err := store.builder.Select("remote_account_id").From("account_mappings").
		Where(sq.Eq{"id": mappingID, "person_id": personID}).ToSql()
	if err != nil {
		return fmt.Errorf("build mapping account query: %w", err)
	}
	var accountID string
	if err := tx.QueryRowContext(ctx, accountQuery, accountArgs...).Scan(&accountID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return people.ErrNotFound
		}
		return fmt.Errorf("query mapping account: %w", err)
	}

	projectionQuery, projectionArgs, err := store.builder.Delete("playback_projections").Where(sq.Expr(
		"source_observation_id IN (SELECT id FROM playback_observations WHERE remote_account_id = ?)", accountID,
	)).ToSql()
	if err != nil {
		return fmt.Errorf("build linked account projection delete: %w", err)
	}
	if _, err := tx.ExecContext(ctx, projectionQuery, projectionArgs...); err != nil {
		return fmt.Errorf("delete linked account projections: %w", err)
	}
	for _, target := range []struct {
		table  string
		column string
	}{
		{table: "playback_observations", column: "remote_account_id"},
	} {
		query, args, err := store.builder.Delete(target.table).Where(sq.Eq{target.column: accountID}).ToSql()
		if err != nil {
			return fmt.Errorf("build linked account %s delete: %w", target.table, err)
		}
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return fmt.Errorf("delete linked account %s: %w", target.table, err)
		}
	}
	planQuery, planArgs, err := store.builder.Delete("sync_plans").Where(sq.Eq{
		"person_id": personID, "baseline_account_id": accountID,
	}).ToSql()
	if err != nil {
		return fmt.Errorf("build linked account sync plan delete: %w", err)
	}
	if _, err := tx.ExecContext(ctx, planQuery, planArgs...); err != nil {
		return fmt.Errorf("delete linked account sync plans: %w", err)
	}
	personQuery, personArgs, err := store.builder.Update("people").Set("baseline_account_id", nil).
		Set("initialized_at_unix", nil).Set("updated_at_unix", deletedAt.Unix()).
		Where(sq.Eq{"id": personID, "baseline_account_id": accountID}).ToSql()
	if err != nil {
		return fmt.Errorf("build linked account baseline reset: %w", err)
	}
	if _, err := tx.ExecContext(ctx, personQuery, personArgs...); err != nil {
		return fmt.Errorf("reset linked account baseline: %w", err)
	}

	query, args, err := store.builder.Delete("account_mappings").Where(sq.Eq{"id": mappingID, "person_id": personID}).ToSql()
	if err != nil {
		return fmt.Errorf("build mapping delete: %w", err)
	}
	result, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("delete mapping: %w", err)
	}
	if affected, affectedErr := result.RowsAffected(); affectedErr == nil && affected == 0 {
		return people.ErrNotFound
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit mapping delete: %w", err)
	}
	return nil
}

func (store *Store) remoteAccountSelect() sq.SelectBuilder {
	return store.builder.Select(
		"remote_accounts.id", "remote_accounts.connection_id", "connections.name", "connections.kind",
		"remote_accounts.remote_id", "remote_accounts.name", "remote_accounts.is_administrator",
		"remote_accounts.is_disabled", "remote_accounts.credential_state", "remote_accounts.encrypted_token",
		"remote_accounts.last_seen_at_unix", "COALESCE(remote_accounts.sync_direction_override, connections.sync_direction)", "remote_accounts.sync_direction_override",
	).From("remote_accounts").Join("connections ON connections.id = remote_accounts.connection_id")
}

func scanRemoteAccount(row scanner) (connections.RemoteAccount, error) {
	var account connections.RemoteAccount
	var kind, credentialState string
	var encryptedToken []byte
	var lastSeenAt int64
	err := row.Scan(
		&account.ID, &account.ConnectionID, &account.ConnectionName, &kind,
		&account.RemoteID, &account.Name, &account.IsAdministrator,
		&account.IsDisabled, &credentialState, &encryptedToken, &lastSeenAt, &account.SyncDirection, &account.SyncDirectionOverride,
	)
	if err != nil {
		return connections.RemoteAccount{}, err
	}
	account.ProviderKind = providers.Kind(kind)
	account.CredentialState = providers.CredentialState(credentialState)
	account.EncryptedToken = encryptedToken
	account.LastSeenAt = time.Unix(lastSeenAt, 0).UTC()
	return account, nil
}
