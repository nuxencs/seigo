package storage

import (
	"context"
	"fmt"
	"time"

	"github.com/nuxencs/seigo/internal/auth"
)

func (store *Store) AuthenticationSettings(ctx context.Context) (auth.StoredSettings, error) {
	var settings auth.StoredSettings
	err := store.db.QueryRowContext(ctx, "SELECT password_enabled, encrypted_oidc FROM authentication_settings WHERE id = 1").Scan(&settings.PasswordEnabled, &settings.EncryptedOIDC)
	return settings, err
}

func (store *Store) CommitAuthentication(ctx context.Context, change auth.AuthenticationChange) error {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	query, args, err := store.builder.Update("authentication_settings").Set("password_enabled", change.Settings.PasswordEnabled).Set("encrypted_oidc", change.Settings.EncryptedOIDC).Set("effective_policy", change.Policy).Where("id = 1").ToSql()
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
		return err
	}
	revoke := store.builder.Delete("operator_sessions")
	if change.RevokeMethod != "" {
		revoke = revoke.Where("auth_method = ?", change.RevokeMethod)
	}
	query, args, err = revoke.ToSql()
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
		return err
	}
	if session := change.Session; session != nil {
		query, args, err := store.sessionInsert(*session)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (store *Store) Administrator(ctx context.Context) (auth.Operator, error) {
	var operator auth.Operator
	var createdAt int64
	err := store.db.QueryRowContext(ctx, "SELECT id, username, password_hash, created_at_unix FROM operator_accounts WHERE id = 1").Scan(&operator.ID, &operator.Username, &operator.PasswordHash, &createdAt)
	operator.CreatedAt = time.Unix(createdAt, 0).UTC()
	return operator, err
}

// ApplyAuthenticationPolicy revokes sessions when deployment changes alter access.
func (store *Store) ApplyAuthenticationPolicy(ctx context.Context, policy string, initializeOIDC bool) error {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var previous string
	if err := tx.QueryRowContext(ctx, "SELECT effective_policy FROM authentication_settings WHERE id = 1").Scan(&previous); err != nil {
		return err
	}
	if previous != policy {
		if _, err := tx.ExecContext(ctx, "DELETE FROM operator_sessions"); err != nil {
			return err
		}
	}
	query, args, err := store.builder.Update("authentication_settings").Set("effective_policy", policy).Where("id = 1").ToSql()
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
		return err
	}
	if initializeOIDC {
		// An empty hash means that no local password exists; it can never verify.
		query, args, err := store.builder.Insert("operator_accounts").Columns("id", "username", "password_hash", "created_at_unix").Values(1, "administrator", "", time.Now().Unix()).Suffix("ON CONFLICT (id) DO NOTHING").ToSql()
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// RecoverAdministrator requires a stopped server so cached policy is reloaded.
func (store *Store) RecoverAdministrator(ctx context.Context, passwordHash string, enablePassword bool) (auth.Operator, error) {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return auth.Operator{}, err
	}
	defer func() { _ = tx.Rollback() }()
	query, args, err := store.builder.Insert("operator_accounts").
		Columns("id", "username", "password_hash", "created_at_unix").
		Values(1, "administrator", passwordHash, time.Now().Unix()).
		Suffix("ON CONFLICT (id) DO UPDATE SET password_hash = EXCLUDED.password_hash").ToSql()
	if err != nil {
		return auth.Operator{}, err
	}
	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
		return auth.Operator{}, fmt.Errorf("reset administrator password: %w", err)
	}
	if enablePassword {
		if _, err := tx.ExecContext(ctx, "UPDATE authentication_settings SET password_enabled = TRUE WHERE id = 1"); err != nil {
			return auth.Operator{}, err
		}
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM operator_sessions"); err != nil {
		return auth.Operator{}, err
	}
	var operator auth.Operator
	var createdAt int64
	if err := tx.QueryRowContext(ctx, "SELECT id, username, password_hash, created_at_unix FROM operator_accounts WHERE id = 1").Scan(&operator.ID, &operator.Username, &operator.PasswordHash, &createdAt); err != nil {
		return auth.Operator{}, err
	}
	operator.CreatedAt = time.Unix(createdAt, 0).UTC()
	if err := tx.Commit(); err != nil {
		return auth.Operator{}, err
	}
	return operator, nil
}
