package storage

import (
	"context"
	"fmt"
	"strings"
	"time"

	sq "github.com/Masterminds/squirrel"

	"github.com/nuxencs/seigo/internal/automation"
	"github.com/nuxencs/seigo/internal/inventory"
	syncdomain "github.com/nuxencs/seigo/internal/sync"
)

type ActivityReference struct {
	Source string
	Kind   string
	ID     string
	At     time.Time
}

// ActivityPage returns only the source records needed for one page. The
// database merges and orders the activity sources before it applies OFFSET.
func (store *Store) ActivityPage(ctx context.Context, kind string, offset, limit int) ([]ActivityReference, int, error) {
	if offset < 0 || limit <= 0 {
		return []ActivityReference{}, 0, nil
	}
	queries, err := activityQueries(kind)
	if err != nil {
		return nil, 0, err
	}
	total, err := store.ActivityCount(ctx, kind)
	if err != nil || total == 0 || offset >= total {
		return []ActivityReference{}, total, err
	}
	query := fmt.Sprintf(
		"SELECT source_kind, display_kind, source_id, at_unix FROM (%s) AS activity ORDER BY at_unix DESC, display_kind || source_id DESC LIMIT %d OFFSET %d",
		strings.Join(queries, " UNION ALL "), limit, offset,
	)
	rows, err := store.db.QueryContext(ctx, query)
	if err != nil {
		return nil, 0, fmt.Errorf("query activity page: %w", err)
	}
	defer rows.Close()
	result := make([]ActivityReference, 0, min(limit, total-offset))
	for rows.Next() {
		var item ActivityReference
		var at int64
		if err := rows.Scan(&item.Source, &item.Kind, &item.ID, &at); err != nil {
			return nil, 0, fmt.Errorf("scan activity page: %w", err)
		}
		item.At = time.Unix(at, 0).UTC()
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate activity page: %w", err)
	}
	return result, total, nil
}

// ActivityCount returns the exact number of records in one activity view.
// Each source uses a count-only query, so pagination does not materialize the
// full activity feed.
func (store *Store) ActivityCount(ctx context.Context, kind string) (int, error) {
	queries, err := activityQueries(kind)
	if err != nil {
		return 0, err
	}
	for index := range queries {
		queries[index] = "SELECT COUNT(*) AS total FROM (" + queries[index] + ") AS activity_source"
	}
	query := "SELECT COALESCE(SUM(total), 0) FROM (" + strings.Join(queries, " UNION ALL ") + ") AS activity_counts"
	var total int
	if err := store.db.QueryRowContext(ctx, query).Scan(&total); err != nil {
		return 0, fmt.Errorf("count activity: %w", err)
	}
	return total, nil
}

func activityQueries(kind string) ([]string, error) {
	queries := make([]string, 0, 4)
	if kind == "all" || kind == "playback" {
		queries = append(queries, "SELECT 'observation' AS source_kind, 'playback' AS display_kind, id AS source_id, observed_at_unix AS at_unix FROM playback_observations")
	}
	if kind == "all" || kind == "conflict" {
		queries = append(queries,
			`SELECT 'match_conflict' AS source_kind, 'conflict' AS display_kind, match_candidates.id AS source_id,
				CASE WHEN candidate_left.scanned_at_unix > candidate_right.scanned_at_unix THEN candidate_left.scanned_at_unix ELSE candidate_right.scanned_at_unix END AS at_unix
				FROM match_candidates
				JOIN server_items AS candidate_left ON candidate_left.id = match_candidates.left_server_item_id
				JOIN server_items AS candidate_right ON candidate_right.id = match_candidates.right_server_item_id
				WHERE match_candidates.status = 'conflict'`,
			"SELECT 'playback_conflict' AS source_kind, 'conflict' AS display_kind, id AS source_id, created_at_unix AS at_unix FROM playback_conflicts WHERE status = 'open'",
		)
	}
	if kind == "all" || kind == "run" {
		queries = append(queries, "SELECT 'run' AS source_kind, 'run' AS display_kind, id AS source_id, started_at_unix AS at_unix FROM sync_runs")
	} else if kind == "conflict" {
		queries = append(queries, "SELECT 'run' AS source_kind, 'run' AS display_kind, id AS source_id, started_at_unix AS at_unix FROM sync_runs WHERE state IN ('degraded', 'failed')")
	}
	if len(queries) == 0 {
		return nil, fmt.Errorf("unsupported activity kind %q", kind)
	}
	return queries, nil
}

func (store *Store) ActivityMatchCandidates(ctx context.Context, ids []string) ([]inventory.Candidate, error) {
	if len(ids) == 0 {
		return []inventory.Candidate{}, nil
	}
	return store.loadInventoryCandidates(ctx, store.inventoryCandidateSelect("", "", "").Where(sq.Eq{"match_candidates.id": ids}))
}

func (store *Store) ActivityObservations(ctx context.Context, ids []string) (map[string]syncdomain.Observation, error) {
	return store.observationsByIDs(ctx, ids)
}

func (store *Store) ActivityPlaybackConflicts(ctx context.Context, ids []string) ([]syncdomain.Conflict, error) {
	if len(ids) == 0 {
		return []syncdomain.Conflict{}, nil
	}
	return store.listPlaybackConflicts(ctx, sq.Eq{"playback_conflicts.id": ids}, uint64(len(ids)))
}

func (store *Store) ActivityRuns(ctx context.Context, ids []string) ([]automation.Run, error) {
	if len(ids) == 0 {
		return []automation.Run{}, nil
	}
	return store.listAutomationRuns(ctx, store.automationRunSelect().Where(sq.Eq{"id": ids}))
}
