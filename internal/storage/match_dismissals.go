package storage

import (
	"context"
	"fmt"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/nuxencs/seigo/internal/inventory"
)

func (store *Store) ListMatchDismissals(ctx context.Context) ([]inventory.ManualLink, error) {
	rows, err := store.db.QueryContext(ctx, "SELECT left_server_item_id, right_server_item_id FROM match_dismissals")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []inventory.ManualLink
	for rows.Next() {
		var pair inventory.ManualLink
		if err := rows.Scan(&pair.LeftID, &pair.RightID); err != nil {
			return nil, err
		}
		result = append(result, pair)
	}
	return result, rows.Err()
}

func (store *Store) SetMatchDismissed(ctx context.Context, left, right string, dismissed bool, at time.Time) error {
	query, args, err := store.matchDismissalQuery(left, right, dismissed, at)
	if err != nil {
		return err
	}
	_, err = store.db.ExecContext(ctx, query, args...)
	return err
}

// SaveMatchDismissal atomically saves the review and its complete connected match
// result. Decisions and candidates outside that component remain unchanged.
func (store *Store) SaveMatchDismissal(ctx context.Context, pair inventory.ManualLink, dismissed bool, at time.Time, result inventory.MatchResult) error {
	query, args, err := store.matchDismissalQuery(pair.LeftID, pair.RightID, dismissed, at)
	if err != nil {
		return err
	}
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("save match dismissal: %w", err)
	}
	if err := store.replaceMatchResults(ctx, tx, result, false); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit match dismissal: %w", err)
	}
	return nil
}

// SaveMatchApproval atomically records a manual match, clears any dismissal for
// the pair, and saves the connected component's match results.
func (store *Store) SaveMatchApproval(ctx context.Context, pair inventory.ManualLink, at time.Time, result inventory.MatchResult) error {
	dismissSQL, dismissArgs, err := store.matchDismissalQuery(pair.LeftID, pair.RightID, false, at)
	if err != nil {
		return err
	}
	left, right := pair.LeftID, pair.RightID
	if left > right {
		left, right = right, left
	}
	manualSQL, manualArgs, err := store.builder.Insert("manual_matches").
		Columns("left_server_item_id", "right_server_item_id", "created_at_unix").
		Values(left, right, at.Unix()).
		Suffix("ON CONFLICT (left_server_item_id, right_server_item_id) DO NOTHING").ToSql()
	if err != nil {
		return fmt.Errorf("build manual match insert: %w", err)
	}
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, dismissSQL, dismissArgs...); err != nil {
		return fmt.Errorf("clear match dismissal: %w", err)
	}
	if _, err := tx.ExecContext(ctx, manualSQL, manualArgs...); err != nil {
		return fmt.Errorf("save manual match: %w", err)
	}
	if err := store.replaceMatchResults(ctx, tx, result, false); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit match approval: %w", err)
	}
	return nil
}

func (store *Store) matchDismissalQuery(left, right string, dismissed bool, at time.Time) (string, []any, error) {
	if left > right {
		left, right = right, left
	}
	if dismissed {
		return store.builder.Insert("match_dismissals").Columns("left_server_item_id", "right_server_item_id", "created_at_unix").Values(left, right, at.Unix()).Suffix("ON CONFLICT (left_server_item_id, right_server_item_id) DO NOTHING").ToSql()
	}
	return store.builder.Delete("match_dismissals").Where(sq.Eq{"left_server_item_id": left, "right_server_item_id": right}).ToSql()
}
