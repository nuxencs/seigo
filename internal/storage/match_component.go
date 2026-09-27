package storage

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	sq "github.com/Masterminds/squirrel"
	"github.com/nuxencs/seigo/internal/inventory"
)

// MatchComponent follows saved groups and review links. Rebuild matches after
// inventory changes before using it.
func (store *Store) MatchComponent(ctx context.Context, leftID, rightID string) (inventory.MatchComponent, error) {
	var component inventory.MatchComponent
	seenItems, seenGroups := map[string]bool{}, map[string]bool{}
	queue := make([]string, 0)
	include := func(itemID string) {
		if !seenItems[itemID] {
			seenItems[itemID] = true
			queue = append(queue, itemID)
		}
	}
	include(leftID)
	include(rightID)
	manual, dismissed := map[inventory.ManualLink]bool{}, map[inventory.ManualLink]bool{}
	for offset := 0; offset < len(queue); {
		end := min(offset+200, len(queue))
		batch := queue[offset:end]
		offset = end
		groups, err := store.matchIDs(ctx, store.builder.Select("DISTINCT canonical_id").From("source_matches").Where(sq.Eq{"server_item_id": batch}))
		if err != nil {
			return component, err
		}
		newGroups := make([]string, 0, len(groups))
		for _, group := range groups {
			if !seenGroups[group] {
				seenGroups[group] = true
				newGroups = append(newGroups, group)
			}
		}
		if len(newGroups) > 0 {
			members, err := store.matchIDs(ctx, store.builder.Select("server_item_id").From("source_matches").Where(sq.Eq{"canonical_id": newGroups}))
			if err != nil {
				return component, err
			}
			for _, member := range members {
				include(member)
			}
		}
		// Rejected and manual links can connect groups that an earlier dismissal split.
		for _, table := range []string{"match_candidates", "manual_matches", "match_dismissals"} {
			links, err := store.matchLinks(ctx, table, batch)
			if err != nil {
				return component, err
			}
			for _, link := range links {
				include(link.LeftID)
				include(link.RightID)
				switch table {
				case "manual_matches":
					if !manual[link] {
						manual[link] = true
						component.Manual = append(component.Manual, link)
					}
				case "match_dismissals":
					if !dismissed[link] {
						dismissed[link] = true
						component.Dismissed = append(component.Dismissed, link)
					}
				}
			}
		}
	}
	for offset := 0; offset < len(queue); offset += 200 {
		items, err := store.listServerItems(ctx, store.serverItemSelect().Where(sq.Eq{"server_items.id": queue[offset:min(offset+200, len(queue))]}))
		if err != nil {
			return component, err
		}
		component.Items = append(component.Items, items...)
	}
	// Manual links must have the same precedence as a full rebuild.
	slices.SortFunc(component.Manual, func(a, b inventory.ManualLink) int {
		return cmp.Or(cmp.Compare(a.LeftID, b.LeftID), cmp.Compare(a.RightID, b.RightID))
	})
	return component, nil
}

func (store *Store) matchIDs(ctx context.Context, builder sq.SelectBuilder) ([]string, error) {
	query, args, err := builder.ToSql()
	if err != nil {
		return nil, fmt.Errorf("build match component query: %w", err)
	}
	rows, err := store.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query match component: %w", err)
	}
	defer rows.Close()
	var result []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		result = append(result, id)
	}
	return result, rows.Err()
}

func (store *Store) matchLinks(ctx context.Context, table string, items []string) ([]inventory.ManualLink, error) {
	query, args, err := store.builder.Select("left_server_item_id", "right_server_item_id").From(table).
		Where(matchItemsFilter(items)).ToSql()
	if err != nil {
		return nil, fmt.Errorf("build match links query: %w", err)
	}
	rows, err := store.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query match links: %w", err)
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

func matchItemsFilter(items []string) sq.Or {
	return sq.Or{sq.Eq{"left_server_item_id": items}, sq.Eq{"right_server_item_id": items}}
}
