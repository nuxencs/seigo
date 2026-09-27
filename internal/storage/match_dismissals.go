package storage

import (
	"context"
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
	if left > right {
		left, right = right, left
	}
	var query string
	var args []any
	var err error
	if dismissed {
		query, args, err = store.builder.Insert("match_dismissals").Columns("left_server_item_id", "right_server_item_id", "created_at_unix").Values(left, right, at.Unix()).Suffix("ON CONFLICT (left_server_item_id, right_server_item_id) DO NOTHING").ToSql()
	} else {
		query, args, err = store.builder.Delete("match_dismissals").Where(sq.Eq{"left_server_item_id": left, "right_server_item_id": right}).ToSql()
	}
	if err != nil {
		return err
	}
	_, err = store.db.ExecContext(ctx, query, args...)
	return err
}
