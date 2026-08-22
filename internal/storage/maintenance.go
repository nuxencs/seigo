package storage

import (
	"context"
	"errors"
	"fmt"
)

var ErrMaintenanceUnsupported = errors.New("database maintenance operation is not supported")

type CompactResult struct {
	BeforeBytes int64
	AfterBytes  int64
	FreedBytes  int64
}

// Compact rebuilds a stopped SQLite database and refreshes query planner data.
// It can need temporary disk space close to the current database size.
func (store *Store) Compact(ctx context.Context) (CompactResult, error) {
	if store.dialect != DialectSQLite {
		return CompactResult{}, fmt.Errorf("%w for %s", ErrMaintenanceUnsupported, store.dialect)
	}
	before, err := store.sqliteAllocatedBytes(ctx)
	if err != nil {
		return CompactResult{}, err
	}
	if _, err := store.db.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		return CompactResult{}, fmt.Errorf("checkpoint SQLite database: %w", err)
	}
	if _, err := store.db.ExecContext(ctx, "VACUUM"); err != nil {
		return CompactResult{}, fmt.Errorf("compact SQLite database: %w", err)
	}
	if _, err := store.db.ExecContext(ctx, "PRAGMA optimize"); err != nil {
		return CompactResult{}, fmt.Errorf("optimize SQLite planner data: %w", err)
	}
	after, err := store.sqliteAllocatedBytes(ctx)
	if err != nil {
		return CompactResult{}, err
	}
	return CompactResult{BeforeBytes: before, AfterBytes: after, FreedBytes: max(before-after, 0)}, nil
}

func (store *Store) sqliteAllocatedBytes(ctx context.Context) (int64, error) {
	var pageCount, pageSize int64
	if err := store.db.QueryRowContext(ctx, "PRAGMA page_count").Scan(&pageCount); err != nil {
		return 0, fmt.Errorf("query SQLite page count: %w", err)
	}
	if err := store.db.QueryRowContext(ctx, "PRAGMA page_size").Scan(&pageSize); err != nil {
		return 0, fmt.Errorf("query SQLite page size: %w", err)
	}
	return pageCount * pageSize, nil
}
