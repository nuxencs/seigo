package storage

import (
	"context"
	"fmt"
	"strings"
)

// ActivityCount returns the exact number of records in one activity view.
// Each source uses a count-only query, so pagination does not materialize the
// full activity feed.
func (store *Store) ActivityCount(ctx context.Context, kind string) (int, error) {
	queries := make([]string, 0, 4)
	if kind == "all" || kind == "playback" {
		queries = append(queries, "SELECT COUNT(*) AS total FROM playback_observations")
	}
	if kind == "all" || kind == "conflict" {
		queries = append(queries,
			"SELECT COUNT(*) AS total FROM match_candidates WHERE status = 'conflict'",
			"SELECT COUNT(*) AS total FROM playback_conflicts WHERE status = 'open'",
		)
	}
	if kind == "all" || kind == "run" {
		queries = append(queries, "SELECT COUNT(*) AS total FROM sync_runs")
	} else if kind == "conflict" {
		queries = append(queries, "SELECT COUNT(*) AS total FROM sync_runs WHERE state IN ('degraded', 'failed')")
	}
	if len(queries) == 0 {
		return 0, fmt.Errorf("unsupported activity kind %q", kind)
	}
	query := "SELECT COALESCE(SUM(total), 0) FROM (" + strings.Join(queries, " UNION ALL ") + ") AS activity_counts"
	var total int
	if err := store.db.QueryRowContext(ctx, query).Scan(&total); err != nil {
		return 0, fmt.Errorf("count activity: %w", err)
	}
	return total, nil
}
