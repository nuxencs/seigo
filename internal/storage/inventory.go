package storage

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"time"

	sq "github.com/Masterminds/squirrel"

	"github.com/nuxencs/seigo/internal/inventory"
	"github.com/nuxencs/seigo/internal/providers"
)

func (store *Store) finalizeInventoryOwnership(ctx context.Context) error {
	var legacyCount int
	if err := store.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM legacy_person_media").Scan(&legacyCount); err != nil {
		return fmt.Errorf("count legacy Person media: %w", err)
	}
	if legacyCount == 0 {
		return nil
	}
	items, err := store.ListServerItems(ctx)
	if err != nil {
		return fmt.Errorf("list server items for ownership migration: %w", err)
	}
	manual, err := store.ListManualMatches(ctx)
	if err != nil {
		return fmt.Errorf("list manual matches for ownership migration: %w", err)
	}
	result := inventory.Match(items, manual, true)
	sort.Slice(result.Decisions, func(left, right int) bool {
		return result.Decisions[left].ServerItemID < result.Decisions[right].ServerItemID
	})
	if err := store.ReplaceMatchResults(ctx, result); err != nil {
		return fmt.Errorf("rebuild global matches for ownership migration: %w", err)
	}

	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin canonical identity migration: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	for _, table := range []string{"playback_projections", "playback_conflicts"} {
		query := fmt.Sprintf(`DELETE FROM %s WHERE EXISTS (
			SELECT 1 FROM legacy_person_media AS legacy
			WHERE legacy.person_id = %s.person_id AND legacy.canonical_id = %s.canonical_id
		)`, table, table, table)
		if _, err := tx.ExecContext(ctx, query); err != nil {
			return fmt.Errorf("clear migrated %s: %w", table, err)
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE playback_observations SET canonical_id = (
		SELECT MIN(matches.canonical_id)
		FROM legacy_person_media AS legacy
		JOIN source_matches AS matches ON matches.server_item_id = legacy.server_item_id
		WHERE legacy.person_id = playback_observations.person_id
		  AND legacy.canonical_id = playback_observations.canonical_id
	) WHERE EXISTS (
		SELECT 1 FROM legacy_person_media AS legacy
		WHERE legacy.person_id = playback_observations.person_id
		  AND legacy.canonical_id = playback_observations.canonical_id
	)`); err != nil {
		return fmt.Errorf("migrate playback observation identities: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE sync_mutations SET canonical_id = (
		SELECT MIN(matches.canonical_id)
		FROM sync_plans AS plans
		JOIN legacy_person_media AS legacy ON legacy.person_id = plans.person_id
		JOIN source_matches AS matches ON matches.server_item_id = legacy.server_item_id
		WHERE plans.id = sync_mutations.plan_id
		  AND legacy.canonical_id = sync_mutations.canonical_id
	) WHERE EXISTS (
		SELECT 1
		FROM sync_plans AS plans
		JOIN legacy_person_media AS legacy ON legacy.person_id = plans.person_id
		WHERE plans.id = sync_mutations.plan_id
		  AND legacy.canonical_id = sync_mutations.canonical_id
	)`); err != nil {
		return fmt.Errorf("migrate sync mutation identities: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM legacy_person_media"); err != nil {
		return fmt.Errorf("clear legacy Person media: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit canonical identity migration: %w", err)
	}
	return nil
}

const inventoryWriteBatchRows = 50

func (store *Store) ReplaceInventory(ctx context.Context, accountID, libraryID string, items []inventory.AccountItem) error {
	return store.ReplaceInventorySnapshots(ctx, []inventory.AccountSnapshot{{AccountID: accountID, LibraryID: libraryID, Items: items}})
}

func (store *Store) ReplaceInventorySnapshots(ctx context.Context, snapshots []inventory.AccountSnapshot) error {
	if len(snapshots) == 0 {
		return nil
	}
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin inventory snapshot: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	existingServerIDs, err := store.existingServerIDs(ctx, tx, snapshots)
	if err != nil {
		return err
	}
	serverItems := make(map[string]inventory.AccountItem)
	accountItems := make([]inventory.AccountItem, 0)
	staleAccountIDs := make([]string, 0)
	affectedLibraries := make(map[string]struct{})
	for snapshotIndex := range snapshots {
		snapshot := &snapshots[snapshotIndex]
		affectedLibraries[snapshot.LibraryID] = struct{}{}
		existingQuery, existingArgs, err := store.builder.Select("account_items.id", "account_items.server_item_id").From("account_items").
			Join("server_items ON server_items.id = account_items.server_item_id").
			Where(sq.Eq{"account_items.remote_account_id": snapshot.AccountID, "server_items.library_id": snapshot.LibraryID}).ToSql()
		if err != nil {
			return fmt.Errorf("build existing inventory query: %w", err)
		}
		rows, err := tx.QueryContext(ctx, existingQuery, existingArgs...)
		if err != nil {
			return fmt.Errorf("query existing inventory: %w", err)
		}
		existingByID := make(map[string]struct{})
		existingByServerID := make(map[string]string)
		for rows.Next() {
			var itemID, serverItemID string
			if err := rows.Scan(&itemID, &serverItemID); err != nil {
				_ = rows.Close()
				return fmt.Errorf("scan existing inventory: %w", err)
			}
			existingByID[itemID] = struct{}{}
			existingByServerID[serverItemID] = itemID
		}
		if err := rows.Close(); err != nil {
			return fmt.Errorf("close existing inventory: %w", err)
		}
		for itemIndex := range snapshot.Items {
			item := snapshot.Items[itemIndex]
			if item.Playback.Status == "" {
				item.Playback.Status = providers.PlaybackUnwatched
			}
			if item.ServerItemID == "" {
				item.ServerItemID = item.ID
			}
			if existingID := existingServerIDs[item.ConnectionID+"\x00"+item.RemoteID]; existingID != "" {
				item.ServerItemID = existingID
			}
			if existingID := existingByServerID[item.ServerItemID]; existingID != "" {
				item.ID = existingID
			}
			delete(existingByID, item.ID)
			accountItems = append(accountItems, item)
			if current, exists := serverItems[item.ServerItemID]; exists {
				current.DirectIDs = mergeProviderIDs(current.DirectIDs, item.DirectIDs)
				current.SeriesIDs = mergeProviderIDs(current.SeriesIDs, item.SeriesIDs)
				serverItems[item.ServerItemID] = current
			} else {
				serverItems[item.ServerItemID] = item
			}
		}
		for staleID := range existingByID {
			staleAccountIDs = append(staleAccountIDs, staleID)
		}
	}

	orderedServerItems := make([]inventory.AccountItem, 0, len(serverItems))
	for _, item := range serverItems {
		orderedServerItems = append(orderedServerItems, item)
	}
	sort.Slice(orderedServerItems, func(left, right int) bool {
		return orderedServerItems[left].ServerItemID < orderedServerItems[right].ServerItemID
	})
	if err := store.upsertServerItems(ctx, tx, orderedServerItems); err != nil {
		return err
	}
	if err := store.syncServerProviderIDs(ctx, tx, orderedServerItems); err != nil {
		return err
	}
	if err := store.upsertAccountItems(ctx, tx, accountItems); err != nil {
		return err
	}
	if err := store.deleteRowsByIDs(ctx, tx, "account_items", "id", staleAccountIDs); err != nil {
		return fmt.Errorf("delete stale account items: %w", err)
	}
	libraryIDs := make([]string, 0, len(affectedLibraries))
	for libraryID := range affectedLibraries {
		libraryIDs = append(libraryIDs, libraryID)
	}
	pruneQuery, pruneArgs, err := store.builder.Delete("server_items").Where(sq.Eq{"library_id": libraryIDs}).
		Where("NOT EXISTS (SELECT 1 FROM account_items WHERE account_items.server_item_id = server_items.id)").ToSql()
	if err != nil {
		return fmt.Errorf("build unreferenced server item cleanup: %w", err)
	}
	if _, err := tx.ExecContext(ctx, pruneQuery, pruneArgs...); err != nil {
		return fmt.Errorf("clean unreferenced server items: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit inventory snapshot: %w", err)
	}
	return nil
}

func (store *Store) existingServerIDs(ctx context.Context, tx *sql.Tx, snapshots []inventory.AccountSnapshot) (map[string]string, error) {
	remoteIDsByConnection := make(map[string]map[string]struct{})
	for _, snapshot := range snapshots {
		for _, item := range snapshot.Items {
			if item.ConnectionID == "" || item.RemoteID == "" {
				continue
			}
			if remoteIDsByConnection[item.ConnectionID] == nil {
				remoteIDsByConnection[item.ConnectionID] = make(map[string]struct{})
			}
			remoteIDsByConnection[item.ConnectionID][item.RemoteID] = struct{}{}
		}
	}
	result := make(map[string]string)
	for connectionID, remoteIDSet := range remoteIDsByConnection {
		remoteIDs := make([]string, 0, len(remoteIDSet))
		for remoteID := range remoteIDSet {
			remoteIDs = append(remoteIDs, remoteID)
		}
		for start := 0; start < len(remoteIDs); start += 500 {
			end := min(start+500, len(remoteIDs))
			query, args, err := store.builder.Select("id", "remote_id").From("server_items").
				Where(sq.Eq{"connection_id": connectionID, "remote_id": remoteIDs[start:end]}).ToSql()
			if err != nil {
				return nil, fmt.Errorf("build existing server item IDs query: %w", err)
			}
			rows, err := tx.QueryContext(ctx, query, args...)
			if err != nil {
				return nil, fmt.Errorf("query existing server item IDs: %w", err)
			}
			for rows.Next() {
				var serverItemID, remoteID string
				if err := rows.Scan(&serverItemID, &remoteID); err != nil {
					_ = rows.Close()
					return nil, fmt.Errorf("scan existing server item ID: %w", err)
				}
				result[connectionID+"\x00"+remoteID] = serverItemID
			}
			if err := rows.Close(); err != nil {
				return nil, fmt.Errorf("close existing server item IDs: %w", err)
			}
		}
	}
	return result, nil
}

func (store *Store) upsertServerItems(ctx context.Context, tx *sql.Tx, items []inventory.AccountItem) error {
	for start := 0; start < len(items); start += inventoryWriteBatchRows {
		end := min(start+inventoryWriteBatchRows, len(items))
		builder := store.builder.Insert("server_items").Columns(
			"id", "library_id", "connection_id", "provider_kind", "remote_id", "media_type", "title", "normalized_title",
			"release_year", "series_title", "season_number", "episode_number", "duration_ms", "media_path", "normalized_path", "scanned_at_unix",
		)
		for _, item := range items[start:end] {
			builder = builder.Values(
				item.ServerItemID, item.LibraryID, item.ConnectionID, item.ProviderKind, item.RemoteID, item.MediaType,
				item.Title, item.NormalizedTitle, item.Year, item.SeriesTitle, item.SeasonNumber, item.EpisodeNumber,
				item.DurationMS, item.Path, item.NormalizedPath, item.ScannedAt.Unix(),
			)
		}
		query, args, err := builder.Suffix(`ON CONFLICT (connection_id, remote_id) DO UPDATE SET
			library_id = excluded.library_id, provider_kind = excluded.provider_kind, media_type = excluded.media_type,
			title = excluded.title, normalized_title = excluded.normalized_title, release_year = excluded.release_year,
			series_title = excluded.series_title, season_number = excluded.season_number,
			episode_number = excluded.episode_number, duration_ms = excluded.duration_ms,
			media_path = excluded.media_path, normalized_path = excluded.normalized_path,
			scanned_at_unix = excluded.scanned_at_unix`).ToSql()
		if err != nil {
			return fmt.Errorf("build server item batch: %w", err)
		}
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return fmt.Errorf("upsert server item batch: %w", err)
		}
	}
	return nil
}

type providerIDRow struct {
	serverItemID string
	scope        string
	namespace    string
	value        string
}

func (row providerIDRow) key() string {
	return strings.Join([]string{row.serverItemID, row.scope, row.namespace, row.value}, "\x00")
}

func (store *Store) syncServerProviderIDs(ctx context.Context, tx *sql.Tx, items []inventory.AccountItem) error {
	desired := make(map[string]providerIDRow)
	serverItemIDs := make([]string, 0, len(items))
	for _, item := range items {
		serverItemIDs = append(serverItemIDs, item.ServerItemID)
		for _, scoped := range []struct {
			scope string
			ids   []providers.ProviderID
		}{{"direct", item.DirectIDs}, {"series", item.SeriesIDs}} {
			for _, providerID := range scoped.ids {
				row := providerIDRow{serverItemID: item.ServerItemID, scope: scoped.scope, namespace: providerID.Namespace, value: providerID.Value}
				desired[row.key()] = row
			}
		}
	}
	existing := make(map[string]providerIDRow)
	for start := 0; start < len(serverItemIDs); start += 500 {
		end := min(start+500, len(serverItemIDs))
		query, args, err := store.builder.Select("server_item_id", "identity_scope", "namespace", "value").
			From("server_provider_ids").Where(sq.Eq{"server_item_id": serverItemIDs[start:end]}).ToSql()
		if err != nil {
			return fmt.Errorf("build existing server IDs query: %w", err)
		}
		rows, err := tx.QueryContext(ctx, query, args...)
		if err != nil {
			return fmt.Errorf("query existing server IDs: %w", err)
		}
		for rows.Next() {
			var row providerIDRow
			if err := rows.Scan(&row.serverItemID, &row.scope, &row.namespace, &row.value); err != nil {
				_ = rows.Close()
				return fmt.Errorf("scan existing server ID: %w", err)
			}
			existing[row.key()] = row
		}
		if err := rows.Close(); err != nil {
			return fmt.Errorf("close existing server IDs: %w", err)
		}
	}
	toInsert := make([]providerIDRow, 0)
	for key, row := range desired {
		if _, exists := existing[key]; !exists {
			toInsert = append(toInsert, row)
		}
	}
	toDelete := make([]providerIDRow, 0)
	for key, row := range existing {
		if _, wanted := desired[key]; !wanted {
			toDelete = append(toDelete, row)
		}
	}
	for start := 0; start < len(toInsert); start += 200 {
		end := min(start+200, len(toInsert))
		builder := store.builder.Insert("server_provider_ids").Columns("server_item_id", "identity_scope", "namespace", "value")
		for _, row := range toInsert[start:end] {
			builder = builder.Values(row.serverItemID, row.scope, row.namespace, row.value)
		}
		query, args, err := builder.Suffix("ON CONFLICT (server_item_id, identity_scope, namespace, value) DO NOTHING").ToSql()
		if err != nil {
			return fmt.Errorf("build server IDs batch: %w", err)
		}
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return fmt.Errorf("insert server IDs batch: %w", err)
		}
	}
	for start := 0; start < len(toDelete); start += 100 {
		end := min(start+100, len(toDelete))
		conditions := make(sq.Or, 0, end-start)
		for _, row := range toDelete[start:end] {
			conditions = append(conditions, sq.Eq{
				"server_item_id": row.serverItemID, "identity_scope": row.scope, "namespace": row.namespace, "value": row.value,
			})
		}
		query, args, err := store.builder.Delete("server_provider_ids").Where(conditions).ToSql()
		if err != nil {
			return fmt.Errorf("build stale server IDs delete: %w", err)
		}
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return fmt.Errorf("delete stale server IDs: %w", err)
		}
	}
	return nil
}

func (store *Store) upsertAccountItems(ctx context.Context, tx *sql.Tx, items []inventory.AccountItem) error {
	for start := 0; start < len(items); start += 100 {
		end := min(start+100, len(items))
		builder := store.builder.Insert("account_items").Columns(
			"id", "server_item_id", "remote_account_id", "scanned_at_unix", "playback_status", "playback_position_ms", "last_played_at_unix",
		)
		for _, item := range items[start:end] {
			builder = builder.Values(
				item.ID, item.ServerItemID, item.RemoteAccountID, item.ScannedAt.Unix(),
				item.Playback.Status, item.Playback.PositionMS, nullableTimeUnix(item.Playback.LastPlayedAt),
			)
		}
		query, args, err := builder.Suffix(`ON CONFLICT (remote_account_id, server_item_id) DO UPDATE SET
			scanned_at_unix = excluded.scanned_at_unix, playback_status = excluded.playback_status,
			playback_position_ms = excluded.playback_position_ms, last_played_at_unix = excluded.last_played_at_unix`).ToSql()
		if err != nil {
			return fmt.Errorf("build account item batch: %w", err)
		}
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return fmt.Errorf("upsert account item batch: %w", err)
		}
	}
	return nil
}

func (store *Store) deleteRowsByIDs(ctx context.Context, tx *sql.Tx, table, column string, ids []string) error {
	for start := 0; start < len(ids); start += 500 {
		end := min(start+500, len(ids))
		query, args, err := store.builder.Delete(table).Where(sq.Eq{column: ids[start:end]}).ToSql()
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return err
		}
	}
	return nil
}

func mergeProviderIDs(left, right []providers.ProviderID) []providers.ProviderID {
	seen := make(map[string]struct{}, len(left)+len(right))
	merged := make([]providers.ProviderID, 0, len(left)+len(right))
	for _, values := range [][]providers.ProviderID{left, right} {
		for _, value := range values {
			key := value.Namespace + "\x00" + value.Value
			if _, exists := seen[key]; exists {
				continue
			}
			seen[key] = struct{}{}
			merged = append(merged, value)
		}
	}
	return merged
}

func (store *Store) ListAccountItems(ctx context.Context) ([]inventory.AccountItem, error) {
	return store.listAccountItems(ctx, store.accountItemSelect().OrderBy("account_mappings.person_id ASC", "account_items.id ASC"))
}

// PlaybackInventory reads playback state for one person, or all people when personID is empty.
func (store *Store) PlaybackInventory(ctx context.Context, personID string) (inventory.PlaybackView, error) {
	builder := store.builder.Select(
		"account_items.id", "account_mappings.person_id", "account_items.remote_account_id", "remote_accounts.name",
		"server_items.library_id", "server_items.connection_id", "connections.name", "server_items.provider_kind",
		"server_items.remote_id", "account_items.playback_status", "account_items.playback_position_ms",
		"server_items.duration_ms", "account_items.last_played_at_unix",
		"COALESCE(source_matches.canonical_id, '')", "COALESCE(source_matches.status, '')",
	).From("account_items").
		Join("server_items ON server_items.id = account_items.server_item_id").
		Join("account_mappings ON account_mappings.remote_account_id = account_items.remote_account_id").
		Join("remote_accounts ON remote_accounts.id = account_items.remote_account_id").
		Join("connections ON connections.id = server_items.connection_id").
		LeftJoin("source_matches ON source_matches.server_item_id = server_items.id").
		OrderBy("account_mappings.person_id ASC", "account_items.id ASC")
	if personID != "" {
		builder = builder.Where(sq.Eq{"account_mappings.person_id": personID})
	}
	query, args, err := builder.ToSql()
	if err != nil {
		return inventory.PlaybackView{}, fmt.Errorf("build playback inventory query: %w", err)
	}
	rows, err := store.db.QueryContext(ctx, query, args...)
	if err != nil {
		return inventory.PlaybackView{}, fmt.Errorf("query playback inventory: %w", err)
	}
	defer rows.Close()
	items := make([]inventory.PlaybackItem, 0)
	for rows.Next() {
		var item inventory.PlaybackItem
		var providerKind, playbackStatus string
		var lastPlayedAt sql.NullInt64
		if err := rows.Scan(
			&item.ID, &item.PersonID, &item.RemoteAccountID, &item.AccountName,
			&item.LibraryID, &item.ConnectionID, &item.ConnectionName, &providerKind,
			&item.RemoteID, &playbackStatus, &item.Playback.PositionMS,
			&item.Playback.DurationMS, &lastPlayedAt, &item.CanonicalID, &item.MatchStatus,
		); err != nil {
			return inventory.PlaybackView{}, fmt.Errorf("scan playback inventory: %w", err)
		}
		item.ProviderKind = providers.Kind(providerKind)
		item.Playback.Status = providers.PlaybackStatus(playbackStatus)
		if lastPlayedAt.Valid {
			item.Playback.LastPlayedAt = time.Unix(lastPlayedAt.Int64, 0).UTC()
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return inventory.PlaybackView{}, fmt.Errorf("iterate playback inventory: %w", err)
	}
	return inventory.PlaybackView{Items: items}, nil
}

func (store *Store) accountItemSelect() sq.SelectBuilder {
	return store.builder.Select(
		"account_items.id", "server_items.id", "account_mappings.person_id", "people.name", "account_items.remote_account_id", "remote_accounts.name",
		"server_items.library_id", "server_items.connection_id", "connections.name", "server_items.provider_kind",
		"server_items.remote_id", "server_items.media_type", "server_items.title", "server_items.normalized_title",
		"server_items.release_year", "server_items.series_title", "server_items.season_number", "server_items.episode_number",
		"server_items.duration_ms", "server_items.media_path", "server_items.normalized_path", "account_items.scanned_at_unix",
		"account_items.playback_status", "account_items.playback_position_ms", "account_items.last_played_at_unix",
		"COALESCE(source_matches.canonical_id, '')", "COALESCE(source_matches.status, '')", "COALESCE(source_matches.reason, '')",
	).From("account_items").
		Join("server_items ON server_items.id = account_items.server_item_id").
		Join("account_mappings ON account_mappings.remote_account_id = account_items.remote_account_id").
		Join("people ON people.id = account_mappings.person_id").
		Join("remote_accounts ON remote_accounts.id = account_items.remote_account_id").
		Join("connections ON connections.id = server_items.connection_id").
		LeftJoin("source_matches ON source_matches.server_item_id = server_items.id")
}

func (store *Store) listAccountItems(ctx context.Context, builder sq.SelectBuilder) ([]inventory.AccountItem, error) {
	query, args, err := builder.ToSql()
	if err != nil {
		return nil, fmt.Errorf("build account items query: %w", err)
	}
	rows, err := store.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query account items: %w", err)
	}
	defer rows.Close()
	items := make([]inventory.AccountItem, 0)
	for rows.Next() {
		var item inventory.AccountItem
		var kind, mediaType string
		var scannedAt int64
		var playbackStatus string
		var lastPlayedAt sql.NullInt64
		if err := rows.Scan(
			&item.ID, &item.ServerItemID, &item.PersonID, &item.PersonName, &item.RemoteAccountID, &item.AccountName,
			&item.LibraryID, &item.ConnectionID, &item.ConnectionName, &kind, &item.RemoteID, &mediaType,
			&item.Title, &item.NormalizedTitle, &item.Year, &item.SeriesTitle, &item.SeasonNumber,
			&item.EpisodeNumber, &item.DurationMS, &item.Path, &item.NormalizedPath, &scannedAt,
			&playbackStatus, &item.Playback.PositionMS, &lastPlayedAt,
			&item.CanonicalID, &item.MatchStatus, &item.MatchReason,
		); err != nil {
			return nil, fmt.Errorf("scan account item: %w", err)
		}
		item.ProviderKind = providers.Kind(kind)
		item.MediaType = providers.MediaType(mediaType)
		item.ScannedAt = time.Unix(scannedAt, 0).UTC()
		item.Playback.Status = providers.PlaybackStatus(playbackStatus)
		item.Playback.DurationMS = item.DurationMS
		if lastPlayedAt.Valid {
			item.Playback.LastPlayedAt = time.Unix(lastPlayedAt.Int64, 0).UTC()
		}
		item.DirectIDs = []providers.ProviderID{}
		item.SeriesIDs = []providers.ProviderID{}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate account items: %w", err)
	}
	if len(items) == 0 {
		return items, nil
	}
	byServerID := make(map[string][]*inventory.AccountItem, len(items))
	for index := range items {
		byServerID[items[index].ServerItemID] = append(byServerID[items[index].ServerItemID], &items[index])
	}
	itemIDs := make([]string, 0, len(byServerID))
	for serverItemID := range byServerID {
		itemIDs = append(itemIDs, serverItemID)
	}
	idBuilder := store.builder.Select("server_item_id", "identity_scope", "namespace", "value").
		From("server_provider_ids").OrderBy("server_item_id", "identity_scope", "namespace", "value")
	if len(itemIDs) <= 1_000 {
		idBuilder = idBuilder.Where(sq.Eq{"server_item_id": itemIDs})
	}
	idQuery, idArgs, err := idBuilder.ToSql()
	if err != nil {
		return nil, fmt.Errorf("build source provider IDs query: %w", err)
	}
	idRows, err := store.db.QueryContext(ctx, idQuery, idArgs...)
	if err != nil {
		return nil, fmt.Errorf("query source provider IDs: %w", err)
	}
	defer idRows.Close()
	for idRows.Next() {
		var itemID, scope string
		var providerID providers.ProviderID
		if err := idRows.Scan(&itemID, &scope, &providerID.Namespace, &providerID.Value); err != nil {
			return nil, fmt.Errorf("scan source provider ID: %w", err)
		}
		linkedItems := byServerID[itemID]
		if len(linkedItems) == 0 {
			continue
		}
		for _, item := range linkedItems {
			if scope == "series" {
				item.SeriesIDs = append(item.SeriesIDs, providerID)
			} else {
				item.DirectIDs = append(item.DirectIDs, providerID)
			}
		}
	}
	return items, idRows.Err()
}

func (store *Store) ListServerItems(ctx context.Context) ([]inventory.ServerItem, error) {
	return store.listServerItems(ctx, store.serverItemSelect().OrderBy("server_items.id ASC"))
}

func (store *Store) serverItemSelect() sq.SelectBuilder {
	return store.builder.Select(
		"server_items.id", "server_items.library_id", "server_items.connection_id", "connections.name", "connections.storage_group", "server_items.provider_kind",
		"server_items.remote_id", "server_items.media_type", "server_items.title", "server_items.normalized_title",
		"server_items.release_year", "server_items.series_title", "server_items.season_number", "server_items.episode_number",
		"server_items.duration_ms", "server_items.media_path", "server_items.normalized_path", "server_items.scanned_at_unix",
		"COALESCE(source_matches.canonical_id, '')", "COALESCE(source_matches.status, '')", "COALESCE(source_matches.reason, '')",
	).From("server_items").
		Join("connections ON connections.id = server_items.connection_id").
		LeftJoin("source_matches ON source_matches.server_item_id = server_items.id")
}

func (store *Store) listServerItems(ctx context.Context, builder sq.SelectBuilder) ([]inventory.ServerItem, error) {
	query, args, err := builder.ToSql()
	if err != nil {
		return nil, fmt.Errorf("build server items query: %w", err)
	}
	rows, err := store.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query server items: %w", err)
	}
	defer rows.Close()
	items := make([]inventory.ServerItem, 0)
	for rows.Next() {
		var item inventory.ServerItem
		var kind, mediaType string
		var scannedAt int64
		if err := rows.Scan(
			&item.ID, &item.LibraryID, &item.ConnectionID, &item.ConnectionName, &item.StorageGroup, &kind,
			&item.RemoteID, &mediaType, &item.Title, &item.NormalizedTitle, &item.Year,
			&item.SeriesTitle, &item.SeasonNumber, &item.EpisodeNumber, &item.DurationMS,
			&item.Path, &item.NormalizedPath, &scannedAt, &item.CanonicalID, &item.MatchStatus, &item.MatchReason,
		); err != nil {
			return nil, fmt.Errorf("scan server item: %w", err)
		}
		item.ProviderKind = providers.Kind(kind)
		item.MediaType = providers.MediaType(mediaType)
		item.ScannedAt = time.Unix(scannedAt, 0).UTC()
		item.DirectIDs = []providers.ProviderID{}
		item.SeriesIDs = []providers.ProviderID{}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate server items: %w", err)
	}
	if len(items) == 0 {
		return items, nil
	}
	byID := make(map[string]*inventory.ServerItem, len(items))
	ids := make([]string, 0, len(items))
	for index := range items {
		byID[items[index].ID] = &items[index]
		ids = append(ids, items[index].ID)
	}
	idBuilder := store.builder.Select("server_item_id", "identity_scope", "namespace", "value").
		From("server_provider_ids").OrderBy("server_item_id", "identity_scope", "namespace", "value")
	if len(ids) <= 1_000 {
		idBuilder = idBuilder.Where(sq.Eq{"server_item_id": ids})
	}
	idQuery, idArgs, err := idBuilder.ToSql()
	if err != nil {
		return nil, fmt.Errorf("build server provider IDs query: %w", err)
	}
	idRows, err := store.db.QueryContext(ctx, idQuery, idArgs...)
	if err != nil {
		return nil, fmt.Errorf("query server provider IDs: %w", err)
	}
	defer idRows.Close()
	for idRows.Next() {
		var itemID, scope string
		var providerID providers.ProviderID
		if err := idRows.Scan(&itemID, &scope, &providerID.Namespace, &providerID.Value); err != nil {
			return nil, fmt.Errorf("scan server provider ID: %w", err)
		}
		item := byID[itemID]
		if item == nil {
			continue
		}
		if scope == "series" {
			item.SeriesIDs = append(item.SeriesIDs, providerID)
		} else {
			item.DirectIDs = append(item.DirectIDs, providerID)
		}
	}
	return items, idRows.Err()
}

func (store *Store) InventoryPage(ctx context.Context, request inventory.PageRequest) (inventory.Page, error) {
	request = request.Normalize()
	summary := inventory.Summary{}
	var err error
	if !request.SkipSummary {
		summary, err = store.inventorySummary(ctx, request.MediaType)
		if err != nil {
			return inventory.Page{}, err
		}
	}
	items := []inventory.ServerItem{}
	groups := []inventory.MediaGroup{}
	candidates := []inventory.Candidate{}
	total := 0
	if request.View == inventory.PageViewReview || request.View == inventory.PageViewConflict || request.View == inventory.PageViewSuggested || request.View == inventory.PageViewDismissed {
		status := inventory.MatchStatus("")
		if request.View == inventory.PageViewConflict {
			status = inventory.MatchConflict
		} else if request.View == inventory.PageViewDismissed {
			status = inventory.MatchDismissed
		} else if request.View == inventory.PageViewSuggested {
			status = inventory.MatchSuggested
		}
		candidates, err = store.inventoryCandidates(ctx, status, request.MediaType, request.Query, uint64(request.Limit), uint64(request.Offset))
		if err != nil {
			return inventory.Page{}, err
		}
		total, err = store.inventoryCandidateCount(ctx, status, request.MediaType, request.Query)
	} else if request.View == inventory.PageViewAll || request.View == inventory.PageViewMatched {
		groups, total, err = store.inventoryGroups(ctx, request)
	} else {
		itemBuilder := store.applyInventoryItemFilters(store.serverItemSelect(), request).
			OrderBy("server_items.title ASC", "server_items.release_year ASC", "server_items.id ASC").
			Limit(uint64(request.Limit)).Offset(uint64(request.Offset))
		items, err = store.listServerItems(ctx, itemBuilder)
		if err == nil {
			total, err = store.inventoryItemCount(ctx, request)
		}
	}
	if err != nil {
		return inventory.Page{}, err
	}
	return inventory.Page{
		Summary: summary, Items: items, Groups: groups, Candidates: candidates,
		Pagination: inventory.Pagination{Offset: request.Offset, Limit: request.Limit, Total: total},
	}, nil
}

func (store *Store) inventoryGroups(ctx context.Context, request inventory.PageRequest) ([]inventory.MediaGroup, int, error) {
	base := store.builder.Select("source_matches.canonical_id").From("server_items").
		Join("source_matches ON source_matches.server_item_id = server_items.id")
	base = store.applyInventoryItemFilters(base, request)
	count := store.builder.Select("COUNT(DISTINCT source_matches.canonical_id)").From("source_matches")
	if request.MediaType != "" || request.Query != "" {
		count = count.Join("server_items ON server_items.id = source_matches.server_item_id")
	}
	countQuery, countArgs, err := store.applyInventoryItemFilters(count, request).ToSql()
	if err != nil {
		return nil, 0, fmt.Errorf("build media group count query: %w", err)
	}
	var total int
	if err := store.db.QueryRowContext(ctx, countQuery, countArgs...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("query media group count: %w", err)
	}
	groupQuery, groupArgs, err := base.
		Columns("MIN(server_items.title) AS group_title", "MIN(server_items.release_year) AS group_year").
		GroupBy("source_matches.canonical_id").
		OrderBy("group_title ASC", "group_year ASC", "source_matches.canonical_id ASC").
		Limit(uint64(request.Limit)).Offset(uint64(request.Offset)).ToSql()
	if err != nil {
		return nil, 0, fmt.Errorf("build media groups query: %w", err)
	}
	rows, err := store.db.QueryContext(ctx, groupQuery, groupArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("query media groups: %w", err)
	}
	canonicalIDs := make([]string, 0, request.Limit)
	for rows.Next() {
		var canonicalID, title string
		var year int
		if err := rows.Scan(&canonicalID, &title, &year); err != nil {
			_ = rows.Close()
			return nil, 0, fmt.Errorf("scan media group: %w", err)
		}
		canonicalIDs = append(canonicalIDs, canonicalID)
	}
	if err := rows.Close(); err != nil {
		return nil, 0, fmt.Errorf("close media groups: %w", err)
	}
	if len(canonicalIDs) == 0 {
		return []inventory.MediaGroup{}, total, nil
	}
	items, err := store.listServerItems(ctx, store.serverItemSelect().
		Where(sq.Eq{"source_matches.canonical_id": canonicalIDs}).
		OrderBy("connections.name ASC", "server_items.id ASC"))
	if err != nil {
		return nil, 0, err
	}
	byCanonicalID := make(map[string][]inventory.ServerItem, len(canonicalIDs))
	for _, item := range items {
		byCanonicalID[item.CanonicalID] = append(byCanonicalID[item.CanonicalID], item)
	}
	groups := make([]inventory.MediaGroup, 0, len(canonicalIDs))
	for _, canonicalID := range canonicalIDs {
		copies := byCanonicalID[canonicalID]
		if len(copies) == 0 {
			continue
		}
		representative := copies[0]
		groups = append(groups, inventory.MediaGroup{
			CanonicalID: canonicalID, MediaType: representative.MediaType, Title: representative.Title, Year: representative.Year,
			SeriesTitle: representative.SeriesTitle, SeasonNumber: representative.SeasonNumber,
			EpisodeNumber: representative.EpisodeNumber, Status: representative.MatchStatus, Copies: copies,
		})
	}
	return groups, total, nil
}

func (store *Store) applyInventoryItemFilters(builder sq.SelectBuilder, request inventory.PageRequest) sq.SelectBuilder {
	switch request.View {
	case inventory.PageViewMatched:
		builder = builder.Where(sq.Eq{"source_matches.status": []string{string(inventory.MatchAutomatic), string(inventory.MatchManual)}})
	case inventory.PageViewUnmatched:
		builder = builder.Where(sq.Eq{"source_matches.status": inventory.MatchUnmatched})
	}
	if request.MediaType != "" {
		builder = builder.Where(sq.Eq{"server_items.media_type": request.MediaType})
	}
	if request.Query != "" {
		pattern := "%" + strings.ToLower(request.Query) + "%"
		builder = builder.Where(sq.Or{
			sq.Expr("LOWER(server_items.title) LIKE ?", pattern),
			sq.Expr("LOWER(server_items.series_title) LIKE ?", pattern),
		})
	}
	return builder
}

func (store *Store) inventoryItemCount(ctx context.Context, request inventory.PageRequest) (int, error) {
	builder := store.builder.Select("COUNT(*)").From("server_items").
		LeftJoin("source_matches ON source_matches.server_item_id = server_items.id")
	builder = store.applyInventoryItemFilters(builder, request)
	query, args, err := builder.ToSql()
	if err != nil {
		return 0, fmt.Errorf("build inventory item count query: %w", err)
	}
	var total int
	if err := store.db.QueryRowContext(ctx, query, args...).Scan(&total); err != nil {
		return 0, fmt.Errorf("query inventory item count: %w", err)
	}
	return total, nil
}

func (store *Store) LookupAccountItems(ctx context.Context, request inventory.LookupRequest) ([]inventory.AccountItem, error) {
	if len(request.SourceIDs) == 0 && len(request.CanonicalIDs) == 0 {
		return []inventory.AccountItem{}, nil
	}
	const batchSize = 500
	itemsByID := make(map[string]inventory.AccountItem)
	lookups := []struct {
		column string
		values []string
	}{
		{column: "account_items.id", values: uniqueStrings(request.SourceIDs)},
		{column: "source_matches.canonical_id", values: uniqueStrings(request.CanonicalIDs)},
	}
	for _, lookup := range lookups {
		for start := 0; start < len(lookup.values); start += batchSize {
			end := min(start+batchSize, len(lookup.values))
			items, err := store.listAccountItems(ctx, store.accountItemSelect().Where(sq.Eq{lookup.column: lookup.values[start:end]}))
			if err != nil {
				return nil, err
			}
			for _, item := range items {
				itemsByID[item.ID] = item
			}
		}
	}
	items := make([]inventory.AccountItem, 0, len(itemsByID))
	for _, item := range itemsByID {
		items = append(items, item)
	}
	sort.Slice(items, func(left, right int) bool { return items[left].ID < items[right].ID })
	return items, nil
}

func (store *Store) UpdateAccountPlayback(
	ctx context.Context,
	accountID string,
	connectionID string,
	remoteItemID string,
	playback providers.Playback,
) (bool, error) {
	serverQuery, serverArgs, err := store.builder.Select("id").From("server_items").
		Where(sq.Eq{"connection_id": connectionID, "remote_id": remoteItemID}).
		// The outer update must number the nested query's PostgreSQL parameters.
		PlaceholderFormat(sq.Question).ToSql()
	if err != nil {
		return false, fmt.Errorf("build playback server item query: %w", err)
	}
	query, args, err := store.builder.Update("account_items").
		Set("playback_status", playback.Status).
		Set("playback_position_ms", playback.PositionMS).
		Set("last_played_at_unix", nullableTimeUnix(playback.LastPlayedAt)).
		Where(sq.Eq{"remote_account_id": accountID}).
		Where(sq.Expr("server_item_id IN ("+serverQuery+")", serverArgs...)).ToSql()
	if err != nil {
		return false, fmt.Errorf("build account playback update: %w", err)
	}
	result, err := store.db.ExecContext(ctx, query, args...)
	if err != nil {
		return false, fmt.Errorf("update account playback: %w", err)
	}
	updated, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("count updated account playback rows: %w", err)
	}
	return updated > 0, nil
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

func (store *Store) inventorySummary(ctx context.Context, mediaType providers.MediaType) (inventory.Summary, error) {
	summaryBuilder := store.builder.Select(
		"COUNT(DISTINCT source_matches.canonical_id)",
		"COUNT(source_matches.server_item_id)",
		"COUNT(DISTINCT CASE WHEN source_matches.status IN ('automatic', 'manual') THEN source_matches.canonical_id END)",
		"COALESCE(SUM(CASE WHEN source_matches.status IN ('automatic', 'manual') THEN 1 ELSE 0 END), 0)",
		"COALESCE(SUM(CASE WHEN source_matches.status = 'unmatched' THEN 1 ELSE 0 END), 0)",
		"COALESCE((SELECT MAX(scanned_at_unix) FROM account_items), 0)",
	).From("source_matches")
	if mediaType != "" {
		summaryBuilder = summaryBuilder.Join("server_items ON server_items.id = source_matches.server_item_id").
			Where(sq.Eq{"server_items.media_type": mediaType})
	}
	query, args, err := summaryBuilder.ToSql()
	if err != nil {
		return inventory.Summary{}, fmt.Errorf("build inventory summary query: %w", err)
	}
	var items, copies, matched, matchedCopies, unmatched, lastScanAt int64
	if err := store.db.QueryRowContext(ctx, query, args...).Scan(&items, &copies, &matched, &matchedCopies, &unmatched, &lastScanAt); err != nil {
		return inventory.Summary{}, fmt.Errorf("query inventory summary: %w", err)
	}
	candidateBuilder := store.builder.Select(
		"COALESCE(SUM(CASE WHEN status = 'suggested' AND NOT "+matchDismissalExists+" THEN 1 ELSE 0 END), 0)",
		"COALESCE(SUM(CASE WHEN status = 'conflict' AND NOT "+matchDismissalExists+" THEN 1 ELSE 0 END), 0)",
		"COALESCE(SUM(CASE WHEN "+matchDismissalExists+" THEN 1 ELSE 0 END), 0)",
	).From("match_candidates")
	if mediaType != "" {
		candidateBuilder = candidateBuilder.
			Join("server_items AS candidate_items ON candidate_items.id = match_candidates.left_server_item_id").
			Where(sq.Eq{"candidate_items.media_type": mediaType})
	}
	candidateQuery, candidateArgs, err := candidateBuilder.ToSql()
	if err != nil {
		return inventory.Summary{}, fmt.Errorf("build candidate summary query: %w", err)
	}
	var suggested, conflicts, dismissed int64
	if err := store.db.QueryRowContext(ctx, candidateQuery, candidateArgs...).Scan(&suggested, &conflicts, &dismissed); err != nil {
		return inventory.Summary{}, fmt.Errorf("query candidate summary: %w", err)
	}
	summary := inventory.Summary{
		Items: int(items), Copies: int(copies), Matched: int(matched), MatchedCopies: int(matchedCopies), Suggested: int(suggested),
		Conflicts: int(conflicts), Dismissed: int(dismissed), Unmatched: int(unmatched),
	}
	if lastScanAt > 0 {
		summary.LastScanAt = time.Unix(lastScanAt, 0).UTC()
	}
	return summary, nil
}

func (store *Store) InventorySummary(ctx context.Context, mediaType providers.MediaType) (inventory.Summary, error) {
	return store.inventorySummary(ctx, mediaType)
}

func (store *Store) ListMatchConflicts(ctx context.Context, limit int) ([]inventory.Candidate, error) {
	if limit <= 0 {
		return []inventory.Candidate{}, nil
	}
	return store.inventoryCandidates(ctx, inventory.MatchConflict, "", "", uint64(limit), 0)
}

func (store *Store) MatchCandidate(ctx context.Context, candidateID string) (inventory.Candidate, bool, error) {
	queryBuilder := store.candidateSelect().Where(sq.Eq{"match_candidates.id": candidateID}).Limit(1)
	candidates, err := store.loadInventoryCandidates(ctx, queryBuilder)
	if err != nil {
		return inventory.Candidate{}, false, err
	}
	if len(candidates) == 0 {
		return inventory.Candidate{}, false, nil
	}
	return candidates[0], true, nil
}

func (store *Store) inventoryCandidates(ctx context.Context, status inventory.MatchStatus, mediaType providers.MediaType, searchQuery string, limit, offset uint64) ([]inventory.Candidate, error) {
	queryBuilder := store.inventoryCandidateSelect(status, mediaType, searchQuery).
		OrderBy("match_candidates.status ASC", "match_candidates.id ASC")
	if limit > 0 {
		queryBuilder = queryBuilder.Limit(limit).Offset(offset)
	}
	return store.loadInventoryCandidates(ctx, queryBuilder)
}

const matchDismissalExists = `EXISTS (SELECT 1 FROM match_dismissals AS dismissal
    WHERE dismissal.left_server_item_id = match_candidates.left_server_item_id
    AND dismissal.right_server_item_id = match_candidates.right_server_item_id)`

func (store *Store) candidateSelect() sq.SelectBuilder {
	return store.builder.Select("match_candidates.id", "match_candidates.left_server_item_id",
		"match_candidates.right_server_item_id", "match_candidates.status", "match_candidates.reason", "match_candidates.evidence", matchDismissalExists).From("match_candidates")
}

func (store *Store) inventoryCandidateSelect(status inventory.MatchStatus, mediaType providers.MediaType, searchQuery string) sq.SelectBuilder {
	return store.applyInventoryCandidateFilters(store.candidateSelect(), status, mediaType, searchQuery)
}

func (store *Store) applyInventoryCandidateFilters(queryBuilder sq.SelectBuilder, status inventory.MatchStatus, mediaType providers.MediaType, searchQuery string) sq.SelectBuilder {
	if status == inventory.MatchDismissed {
		queryBuilder = queryBuilder.Where(matchDismissalExists)
	} else {
		queryBuilder = queryBuilder.Where("NOT " + matchDismissalExists)
		if status != "" {
			queryBuilder = queryBuilder.Where(sq.Eq{"match_candidates.status": status})
		}
	}
	if mediaType != "" || searchQuery != "" {
		queryBuilder = queryBuilder.Join("server_items AS candidate_left ON candidate_left.id = match_candidates.left_server_item_id")
	}
	if mediaType != "" {
		queryBuilder = queryBuilder.Where(sq.Eq{"candidate_left.media_type": mediaType})
	}
	if searchQuery != "" {
		pattern := "%" + strings.ToLower(searchQuery) + "%"
		queryBuilder = queryBuilder.
			Join("server_items AS candidate_right ON candidate_right.id = match_candidates.right_server_item_id").
			Where(sq.Or{
				sq.Expr("LOWER(candidate_left.title) LIKE ?", pattern),
				sq.Expr("LOWER(candidate_left.series_title) LIKE ?", pattern),
				sq.Expr("LOWER(candidate_right.title) LIKE ?", pattern),
				sq.Expr("LOWER(candidate_right.series_title) LIKE ?", pattern),
			})
	}
	return queryBuilder
}

func (store *Store) inventoryCandidateCount(ctx context.Context, status inventory.MatchStatus, mediaType providers.MediaType, searchQuery string) (int, error) {
	builder := store.applyInventoryCandidateFilters(
		store.builder.Select("COUNT(*)").From("match_candidates"), status, mediaType, searchQuery,
	)
	query, args, err := builder.ToSql()
	if err != nil {
		return 0, fmt.Errorf("build inventory candidate count query: %w", err)
	}
	var total int
	if err := store.db.QueryRowContext(ctx, query, args...).Scan(&total); err != nil {
		return 0, fmt.Errorf("query inventory candidate count: %w", err)
	}
	return total, nil
}

func (store *Store) loadInventoryCandidates(ctx context.Context, queryBuilder sq.SelectBuilder) ([]inventory.Candidate, error) {
	query, args, err := queryBuilder.ToSql()
	if err != nil {
		return nil, fmt.Errorf("build inventory candidates query: %w", err)
	}
	rows, err := store.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query inventory candidates: %w", err)
	}
	defer rows.Close()
	candidates := make([]inventory.Candidate, 0)
	itemIDs := make([]string, 0)
	for rows.Next() {
		var candidate inventory.Candidate
		if err := rows.Scan(
			&candidate.ID, &candidate.LeftID, &candidate.RightID,
			&candidate.Status, &candidate.Reason, &candidate.Evidence, &candidate.Dismissed,
		); err != nil {
			return nil, fmt.Errorf("scan inventory candidate: %w", err)
		}
		candidates = append(candidates, candidate)
		itemIDs = append(itemIDs, candidate.LeftID, candidate.RightID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate inventory candidates: %w", err)
	}
	if len(itemIDs) == 0 {
		return candidates, nil
	}
	items, err := store.listServerItems(ctx, store.serverItemSelect().Where(sq.Eq{"server_items.id": itemIDs}))
	if err != nil {
		return nil, err
	}
	byID := make(map[string]*inventory.ServerItem, len(items))
	for index := range items {
		byID[items[index].ID] = &items[index]
	}
	for index := range candidates {
		candidates[index].Left = byID[candidates[index].LeftID]
		candidates[index].Right = byID[candidates[index].RightID]
	}
	return candidates, nil
}

func nullableTimeUnix(value time.Time) any {
	if value.IsZero() {
		return nil
	}
	return value.Unix()
}

func (store *Store) ListManualMatches(ctx context.Context) ([]inventory.ManualLink, error) {
	query, args, err := store.builder.Select("left_server_item_id", "right_server_item_id").From("manual_matches").
		OrderBy("left_server_item_id", "right_server_item_id").ToSql()
	if err != nil {
		return nil, fmt.Errorf("build manual matches query: %w", err)
	}
	rows, err := store.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query manual matches: %w", err)
	}
	defer rows.Close()
	result := make([]inventory.ManualLink, 0)
	for rows.Next() {
		var link inventory.ManualLink
		if err := rows.Scan(&link.LeftID, &link.RightID); err != nil {
			return nil, fmt.Errorf("scan manual match: %w", err)
		}
		result = append(result, link)
	}
	return result, rows.Err()
}

func (store *Store) ReplaceMatchResults(ctx context.Context, result inventory.MatchResult) error {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin match results: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := store.replaceMatchResults(ctx, tx, result, true); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit match results: %w", err)
	}
	return nil
}

func (store *Store) replaceMatchResults(ctx context.Context, tx *sql.Tx, result inventory.MatchResult, full bool) error {
	existingDecisionIDs := make(map[string]struct{})
	if full {
		var err error
		existingDecisionIDs, err = queryStringSet(ctx, tx, "SELECT server_item_id FROM source_matches")
		if err != nil {
			return fmt.Errorf("query existing source matches: %w", err)
		}
	}
	for start := 0; start < len(result.Decisions); start += 200 {
		end := min(start+200, len(result.Decisions))
		builder := store.builder.Insert("source_matches").Columns("server_item_id", "canonical_id", "status", "reason")
		for _, decision := range result.Decisions[start:end] {
			builder = builder.Values(decision.ServerItemID, decision.CanonicalID, decision.Status, decision.Reason)
			delete(existingDecisionIDs, decision.ServerItemID)
		}
		query, args, err := builder.Suffix(`ON CONFLICT (server_item_id) DO UPDATE SET
			canonical_id = excluded.canonical_id, status = excluded.status, reason = excluded.reason
			WHERE source_matches.canonical_id <> excluded.canonical_id
			   OR source_matches.status <> excluded.status
			   OR source_matches.reason <> excluded.reason`).ToSql()
		if err != nil {
			return fmt.Errorf("build source match batch: %w", err)
		}
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return fmt.Errorf("upsert source match batch: %w", err)
		}
	}
	staleDecisionIDs := setStrings(existingDecisionIDs)
	if err := store.deleteRowsByIDs(ctx, tx, "source_matches", "server_item_id", staleDecisionIDs); err != nil {
		return fmt.Errorf("delete stale source matches: %w", err)
	}

	existingCandidateIDs, err := store.matchResultCandidateIDs(ctx, tx, result, full)
	if err != nil {
		return fmt.Errorf("query existing match candidates: %w", err)
	}
	for start := 0; start < len(result.Candidates); start += 100 {
		end := min(start+100, len(result.Candidates))
		builder := store.builder.Insert("match_candidates").Columns(
			"id", "left_server_item_id", "right_server_item_id", "status", "reason", "evidence",
		)
		for _, candidate := range result.Candidates[start:end] {
			builder = builder.Values(candidate.ID, candidate.LeftID, candidate.RightID, candidate.Status, candidate.Reason, candidate.Evidence)
			delete(existingCandidateIDs, candidate.ID)
		}
		query, args, err := builder.Suffix(`ON CONFLICT (id) DO UPDATE SET
			left_server_item_id = excluded.left_server_item_id,
			right_server_item_id = excluded.right_server_item_id,
			status = excluded.status, reason = excluded.reason, evidence = excluded.evidence
			WHERE match_candidates.left_server_item_id <> excluded.left_server_item_id
			   OR match_candidates.right_server_item_id <> excluded.right_server_item_id
			   OR match_candidates.status <> excluded.status
			   OR match_candidates.reason <> excluded.reason
			   OR match_candidates.evidence <> excluded.evidence`).ToSql()
		if err != nil {
			return fmt.Errorf("build match candidate batch: %w", err)
		}
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return fmt.Errorf("upsert match candidate batch: %w", err)
		}
	}
	staleCandidateIDs := setStrings(existingCandidateIDs)
	if err := store.deleteRowsByIDs(ctx, tx, "match_candidates", "id", staleCandidateIDs); err != nil {
		return fmt.Errorf("delete stale match candidates: %w", err)
	}
	return nil
}

func (store *Store) matchResultCandidateIDs(ctx context.Context, tx *sql.Tx, result inventory.MatchResult, full bool) (map[string]struct{}, error) {
	if full {
		return queryStringSet(ctx, tx, "SELECT id FROM match_candidates")
	}
	ids := make(map[string]struct{})
	for offset := 0; offset < len(result.Decisions); offset += 200 {
		items := make([]string, 0, 200)
		for _, decision := range result.Decisions[offset:min(offset+200, len(result.Decisions))] {
			items = append(items, decision.ServerItemID)
		}
		query, args, err := store.builder.Select("id").From("match_candidates").Where(matchItemsFilter(items)).ToSql()
		if err != nil {
			return nil, err
		}
		batch, err := queryStringSet(ctx, tx, query, args...)
		if err != nil {
			return nil, err
		}
		for id := range batch {
			ids[id] = struct{}{}
		}
	}
	return ids, nil
}

func queryStringSet(ctx context.Context, tx *sql.Tx, query string, args ...any) (map[string]struct{}, error) {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[string]struct{})
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		result[value] = struct{}{}
	}
	return result, rows.Err()
}

func setStrings(values map[string]struct{}) []string {
	result := make([]string, 0, len(values))
	for value := range values {
		result = append(result, value)
	}
	return result
}

func (store *Store) CreateManualMatch(ctx context.Context, leftID, rightID string, createdAt time.Time) error {
	query, args, err := store.builder.Insert("manual_matches").
		Columns("left_server_item_id", "right_server_item_id", "created_at_unix").
		Values(leftID, rightID, createdAt.Unix()).Suffix("ON CONFLICT (left_server_item_id, right_server_item_id) DO NOTHING").ToSql()
	if err != nil {
		return fmt.Errorf("build manual match insert: %w", err)
	}
	if _, err := store.db.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("insert manual match: %w", err)
	}
	return nil
}

func (store *Store) InventoryView(ctx context.Context) (inventory.View, error) {
	items, err := store.ListAccountItems(ctx)
	if err != nil {
		return inventory.View{}, err
	}
	candidates, err := store.inventoryCandidates(ctx, "", "", "", 0, 0)
	if err != nil {
		return inventory.View{}, err
	}
	summary, err := store.inventorySummary(ctx, "")
	if err != nil {
		return inventory.View{}, err
	}
	return inventory.View{Summary: summary, Items: items, Candidates: candidates}, nil
}
