package storage

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"sort"
	"strings"
	"time"

	sq "github.com/Masterminds/squirrel"
	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"

	"github.com/nuxencs/seigo/internal/auth"
)

type Dialect string

const (
	DialectSQLite   Dialect = "sqlite"
	DialectPostgres Dialect = "postgres"
)

var (
	ErrNotFound = errors.New("record not found")

	//go:embed migrations/sqlite/*.sql migrations/postgres/*.sql
	migrationFiles embed.FS
)

type Store struct {
	db      *sql.DB
	dialect Dialect
	builder sq.StatementBuilderType
}

func Open(ctx context.Context, databaseURL string) (*Store, error) {
	dialect, driverName, dataSource, err := parseDatabaseURL(databaseURL)
	if err != nil {
		return nil, err
	}

	db, err := sql.Open(driverName, dataSource)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	if dialect == DialectSQLite {
		db.SetMaxOpenConns(1)
		db.SetMaxIdleConns(1)
	} else {
		db.SetMaxOpenConns(10)
		db.SetMaxIdleConns(5)
		db.SetConnMaxIdleTime(5 * time.Minute)
	}

	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("connect database: %w", err)
	}

	builder := sq.StatementBuilder.PlaceholderFormat(sq.Question)
	if dialect == DialectPostgres {
		builder = sq.StatementBuilder.PlaceholderFormat(sq.Dollar)
	}
	store := &Store{db: db, dialect: dialect, builder: builder}
	if err := store.migrate(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := store.finalizeInventoryOwnership(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return store, nil
}

func (store *Store) Close() error {
	return store.db.Close()
}

func (store *Store) Dialect() Dialect {
	return store.dialect
}

func (store *Store) Ping(ctx context.Context) error {
	return store.db.PingContext(ctx)
}

func (store *Store) HasOperator(ctx context.Context) (bool, error) {
	query, args, err := store.builder.Select("COUNT(*)").From("operator_accounts").ToSql()
	if err != nil {
		return false, fmt.Errorf("build operator count query: %w", err)
	}
	var count int
	if err := store.db.QueryRowContext(ctx, query, args...).Scan(&count); err != nil {
		return false, fmt.Errorf("count operators: %w", err)
	}
	return count > 0, nil
}

func (store *Store) CreateOperator(ctx context.Context, username, passwordHash string, createdAt time.Time) (auth.Operator, error) {
	query := store.builder.Insert("operator_accounts").
		Columns("id", "username", "password_hash", "created_at_unix").
		Values(1, username, passwordHash, createdAt.Unix())
	sqlText, args, err := query.ToSql()
	if err != nil {
		return auth.Operator{}, fmt.Errorf("build operator insert: %w", err)
	}
	if _, err := store.db.ExecContext(ctx, sqlText, args...); err != nil {
		return auth.Operator{}, fmt.Errorf("insert operator: %w", err)
	}
	return auth.Operator{ID: 1, Username: username, PasswordHash: passwordHash, CreatedAt: createdAt}, nil
}

func (store *Store) OperatorByUsername(ctx context.Context, username string) (auth.Operator, error) {
	query, args, err := store.builder.
		Select("id", "username", "password_hash", "created_at_unix").
		From("operator_accounts").
		Where(sq.Eq{"username": username}).
		ToSql()
	if err != nil {
		return auth.Operator{}, fmt.Errorf("build operator query: %w", err)
	}

	var operator auth.Operator
	var createdAtUnix int64
	if err := store.db.QueryRowContext(ctx, query, args...).Scan(
		&operator.ID,
		&operator.Username,
		&operator.PasswordHash,
		&createdAtUnix,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return auth.Operator{}, ErrNotFound
		}
		return auth.Operator{}, fmt.Errorf("query operator: %w", err)
	}
	operator.CreatedAt = time.Unix(createdAtUnix, 0).UTC()
	return operator, nil
}

func (store *Store) CreateSession(ctx context.Context, session auth.SessionRecord) error {
	query, args, err := store.sessionInsert(session)
	if err != nil {
		return fmt.Errorf("build session insert: %w", err)
	}
	if _, err := store.db.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("insert session: %w", err)
	}
	return nil
}

func (store *Store) sessionInsert(session auth.SessionRecord) (string, []any, error) {
	return store.builder.Insert("operator_sessions").
		Columns("token_hash", "operator_id", "created_at_unix", "expires_at_unix", "auth_method").
		Values(session.Digest, session.OperatorID, session.CreatedAt.Unix(), session.ExpiresAt.Unix(), session.Method).
		ToSql()
}

func (store *Store) SessionByDigest(ctx context.Context, digest []byte, now time.Time) (auth.Session, error) {
	query, args, err := store.builder.
		Select("operator_sessions.operator_id", "operator_accounts.username", "operator_sessions.expires_at_unix", "operator_sessions.auth_method").
		From("operator_sessions").
		Join("operator_accounts ON operator_accounts.id = operator_sessions.operator_id").
		Where(sq.Eq{"operator_sessions.token_hash": digest}).
		Where(sq.Gt{"operator_sessions.expires_at_unix": now.Unix()}).
		ToSql()
	if err != nil {
		return auth.Session{}, fmt.Errorf("build session query: %w", err)
	}

	var session auth.Session
	var expiresAtUnix int64
	if err := store.db.QueryRowContext(ctx, query, args...).Scan(&session.OperatorID, &session.Username, &expiresAtUnix, &session.Method); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return auth.Session{}, ErrNotFound
		}
		return auth.Session{}, fmt.Errorf("query session: %w", err)
	}
	session.ExpiresAt = time.Unix(expiresAtUnix, 0).UTC()
	return session, nil
}

func (store *Store) DeleteSession(ctx context.Context, digest []byte) error {
	query, args, err := store.builder.Delete("operator_sessions").Where(sq.Eq{"token_hash": digest}).ToSql()
	if err != nil {
		return fmt.Errorf("build session delete: %w", err)
	}
	if _, err := store.db.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

func (store *Store) migrate(ctx context.Context) error {
	if store.dialect == DialectPostgres {
		if _, err := store.db.ExecContext(ctx, "SELECT pg_advisory_lock(hashtext('seigo:migrations'))"); err != nil {
			return fmt.Errorf("lock PostgreSQL migrations: %w", err)
		}
		defer func() {
			_, _ = store.db.ExecContext(context.Background(), "SELECT pg_advisory_unlock(hashtext('seigo:migrations'))")
		}()
	}

	if _, err := store.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version TEXT PRIMARY KEY,
		applied_at_unix BIGINT NOT NULL
	)`); err != nil {
		return fmt.Errorf("create migrations table: %w", err)
	}

	directory := "migrations/" + string(store.dialect)
	entries, err := fs.ReadDir(migrationFiles, directory)
	if err != nil {
		return fmt.Errorf("read %s migrations: %w", store.dialect, err)
	}
	sort.Slice(entries, func(left, right int) bool { return entries[left].Name() < entries[right].Name() })

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		applied, err := store.migrationApplied(ctx, entry.Name())
		if err != nil {
			return err
		}
		if applied {
			continue
		}
		body, err := migrationFiles.ReadFile(directory + "/" + entry.Name())
		if err != nil {
			return fmt.Errorf("read migration %s: %w", entry.Name(), err)
		}
		if err := store.applyMigration(ctx, entry.Name(), string(body)); err != nil {
			return err
		}
	}
	return nil
}

func (store *Store) migrationApplied(ctx context.Context, version string) (bool, error) {
	query, args, err := store.builder.Select("COUNT(*)").From("schema_migrations").Where(sq.Eq{"version": version}).ToSql()
	if err != nil {
		return false, fmt.Errorf("build migration query: %w", err)
	}
	var count int
	if err := store.db.QueryRowContext(ctx, query, args...).Scan(&count); err != nil {
		return false, fmt.Errorf("query migration %s: %w", version, err)
	}
	return count > 0, nil
}

func (store *Store) applyMigration(ctx context.Context, version, body string) error {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin migration %s: %w", version, err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, body); err != nil {
		return fmt.Errorf("apply migration %s: %w", version, err)
	}
	query, args, err := store.builder.Insert("schema_migrations").
		Columns("version", "applied_at_unix").
		Values(version, time.Now().UTC().Unix()).
		ToSql()
	if err != nil {
		return fmt.Errorf("build migration record %s: %w", version, err)
	}
	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("record migration %s: %w", version, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit migration %s: %w", version, err)
	}
	return nil
}

func parseDatabaseURL(databaseURL string) (Dialect, string, string, error) {
	parsed, err := url.Parse(databaseURL)
	if err != nil {
		return "", "", "", fmt.Errorf("parse database URL: %w", err)
	}
	switch parsed.Scheme {
	case "sqlite":
		path := strings.TrimPrefix(databaseURL, "sqlite://")
		if path == "" {
			return "", "", "", errors.New("SQLite database path is empty")
		}
		separator := "?"
		if strings.Contains(path, "?") {
			separator = "&"
		}
		dataSource := path + separator +
			"_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)" +
			"&_pragma=synchronous(NORMAL)&_pragma=cache_size(-65536)&_pragma=temp_store(MEMORY)&_pragma=mmap_size(268435456)"
		return DialectSQLite, "sqlite", dataSource, nil
	case "postgres", "postgresql":
		return DialectPostgres, "pgx", databaseURL, nil
	default:
		return "", "", "", fmt.Errorf("unsupported database scheme %q", parsed.Scheme)
	}
}
