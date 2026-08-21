package storage

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	sq "github.com/Masterminds/squirrel"

	"github.com/nuxencs/seigo/internal/inventory"
	"github.com/nuxencs/seigo/internal/providers"
)

func (store *Store) ReplaceInventory(ctx context.Context, accountID, libraryID string, items []inventory.SourceItem) error {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin inventory snapshot: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	existingQuery, existingArgs, err := store.builder.Select("id").From("source_items").
		Where(sq.Eq{"remote_account_id": accountID, "library_id": libraryID}).ToSql()
	if err != nil {
		return fmt.Errorf("build existing inventory query: %w", err)
	}
	rows, err := tx.QueryContext(ctx, existingQuery, existingArgs...)
	if err != nil {
		return fmt.Errorf("query existing inventory: %w", err)
	}
	existing := make(map[string]bool)
	for rows.Next() {
		var itemID string
		if err := rows.Scan(&itemID); err != nil {
			_ = rows.Close()
			return fmt.Errorf("scan existing inventory: %w", err)
		}
		existing[itemID] = true
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("close existing inventory: %w", err)
	}

	for _, item := range items {
		if item.Playback.Status == "" {
			item.Playback.Status = providers.PlaybackUnwatched
		}
		delete(existing, item.ID)
		query, args, err := store.builder.Insert("source_items").Columns(
			"id", "person_id", "remote_account_id", "library_id", "connection_id", "provider_kind", "remote_id",
			"media_type", "title", "normalized_title", "release_year", "series_title", "season_number", "episode_number",
			"duration_ms", "media_path", "normalized_path", "scanned_at_unix",
			"playback_status", "playback_position_ms", "last_played_at_unix",
		).Values(
			item.ID, item.PersonID, item.RemoteAccountID, item.LibraryID, item.ConnectionID, item.ProviderKind, item.RemoteID,
			item.MediaType, item.Title, item.NormalizedTitle, item.Year, item.SeriesTitle, item.SeasonNumber, item.EpisodeNumber,
			item.DurationMS, item.Path, item.NormalizedPath, item.ScannedAt.Unix(),
			item.Playback.Status, item.Playback.PositionMS, nullableTimeUnix(item.Playback.LastPlayedAt),
		).Suffix(`ON CONFLICT (id) DO UPDATE SET
			person_id = excluded.person_id, library_id = excluded.library_id, connection_id = excluded.connection_id,
			provider_kind = excluded.provider_kind, media_type = excluded.media_type, title = excluded.title,
			normalized_title = excluded.normalized_title, release_year = excluded.release_year,
			series_title = excluded.series_title, season_number = excluded.season_number,
			episode_number = excluded.episode_number, duration_ms = excluded.duration_ms,
			media_path = excluded.media_path, normalized_path = excluded.normalized_path,
			scanned_at_unix = excluded.scanned_at_unix, playback_status = excluded.playback_status,
			playback_position_ms = excluded.playback_position_ms, last_played_at_unix = excluded.last_played_at_unix`).ToSql()
		if err != nil {
			return fmt.Errorf("build source item upsert: %w", err)
		}
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return fmt.Errorf("upsert source item: %w", err)
		}
		deleteQuery, deleteArgs, err := store.builder.Delete("source_provider_ids").Where(sq.Eq{"source_item_id": item.ID}).ToSql()
		if err != nil {
			return fmt.Errorf("build source IDs delete: %w", err)
		}
		if _, err := tx.ExecContext(ctx, deleteQuery, deleteArgs...); err != nil {
			return fmt.Errorf("delete source IDs: %w", err)
		}
		for _, scoped := range []struct {
			scope string
			ids   []providers.ProviderID
		}{{"direct", item.DirectIDs}, {"series", item.SeriesIDs}} {
			for _, providerID := range scoped.ids {
				idQuery, idArgs, err := store.builder.Insert("source_provider_ids").
					Columns("source_item_id", "identity_scope", "namespace", "value").
					Values(item.ID, scoped.scope, providerID.Namespace, providerID.Value).ToSql()
				if err != nil {
					return fmt.Errorf("build source ID insert: %w", err)
				}
				if _, err := tx.ExecContext(ctx, idQuery, idArgs...); err != nil {
					return fmt.Errorf("insert source ID: %w", err)
				}
			}
		}
	}
	for staleID := range existing {
		query, args, err := store.builder.Delete("source_items").Where(sq.Eq{"id": staleID}).ToSql()
		if err != nil {
			return fmt.Errorf("build stale source item delete: %w", err)
		}
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return fmt.Errorf("delete stale source item: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit inventory snapshot: %w", err)
	}
	return nil
}

func (store *Store) ListSourceItems(ctx context.Context) ([]inventory.SourceItem, error) {
	query, args, err := store.builder.Select(
		"source_items.id", "source_items.person_id", "people.name", "source_items.remote_account_id", "remote_accounts.name",
		"source_items.library_id", "source_items.connection_id", "connections.name", "source_items.provider_kind",
		"source_items.remote_id", "source_items.media_type", "source_items.title", "source_items.normalized_title",
		"source_items.release_year", "source_items.series_title", "source_items.season_number", "source_items.episode_number",
		"source_items.duration_ms", "source_items.media_path", "source_items.normalized_path", "source_items.scanned_at_unix",
		"source_items.playback_status", "source_items.playback_position_ms", "source_items.last_played_at_unix",
	).From("source_items").
		Join("people ON people.id = source_items.person_id").
		Join("remote_accounts ON remote_accounts.id = source_items.remote_account_id").
		Join("connections ON connections.id = source_items.connection_id").
		OrderBy("source_items.person_id ASC", "source_items.id ASC").ToSql()
	if err != nil {
		return nil, fmt.Errorf("build source items query: %w", err)
	}
	rows, err := store.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query source items: %w", err)
	}
	defer rows.Close()
	items := make([]inventory.SourceItem, 0)
	for rows.Next() {
		var item inventory.SourceItem
		var kind, mediaType string
		var scannedAt int64
		var playbackStatus string
		var lastPlayedAt sql.NullInt64
		if err := rows.Scan(
			&item.ID, &item.PersonID, &item.PersonName, &item.RemoteAccountID, &item.AccountName,
			&item.LibraryID, &item.ConnectionID, &item.ConnectionName, &kind, &item.RemoteID, &mediaType,
			&item.Title, &item.NormalizedTitle, &item.Year, &item.SeriesTitle, &item.SeasonNumber,
			&item.EpisodeNumber, &item.DurationMS, &item.Path, &item.NormalizedPath, &scannedAt,
			&playbackStatus, &item.Playback.PositionMS, &lastPlayedAt,
		); err != nil {
			return nil, fmt.Errorf("scan source item: %w", err)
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
		return nil, fmt.Errorf("iterate source items: %w", err)
	}
	if len(items) == 0 {
		return items, nil
	}
	byID := make(map[string]*inventory.SourceItem, len(items))
	for index := range items {
		byID[items[index].ID] = &items[index]
	}
	idQuery, idArgs, err := store.builder.Select("source_item_id", "identity_scope", "namespace", "value").
		From("source_provider_ids").OrderBy("source_item_id", "identity_scope", "namespace", "value").ToSql()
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

func nullableTimeUnix(value time.Time) any {
	if value.IsZero() {
		return nil
	}
	return value.Unix()
}

func (store *Store) ListManualMatches(ctx context.Context) ([]inventory.ManualLink, error) {
	query, args, err := store.builder.Select("left_source_item_id", "right_source_item_id").From("manual_matches").
		OrderBy("left_source_item_id", "right_source_item_id").ToSql()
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
	if _, err := tx.ExecContext(ctx, "DELETE FROM match_candidates"); err != nil {
		return fmt.Errorf("clear match candidates: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM source_matches"); err != nil {
		return fmt.Errorf("clear source matches: %w", err)
	}
	for _, decision := range result.Decisions {
		query, args, err := store.builder.Insert("source_matches").
			Columns("source_item_id", "canonical_id", "status", "reason").
			Values(decision.SourceItemID, decision.CanonicalID, decision.Status, decision.Reason).ToSql()
		if err != nil {
			return fmt.Errorf("build source match insert: %w", err)
		}
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return fmt.Errorf("insert source match: %w", err)
		}
	}
	for _, candidate := range result.Candidates {
		query, args, err := store.builder.Insert("match_candidates").Columns(
			"id", "person_id", "left_source_item_id", "right_source_item_id", "status", "reason", "evidence",
		).Values(candidate.ID, candidate.PersonID, candidate.LeftID, candidate.RightID, candidate.Status, candidate.Reason, candidate.Evidence).ToSql()
		if err != nil {
			return fmt.Errorf("build match candidate insert: %w", err)
		}
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return fmt.Errorf("insert match candidate: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit match results: %w", err)
	}
	return nil
}

func (store *Store) CreateManualMatch(ctx context.Context, leftID, rightID string, createdAt time.Time) error {
	query, args, err := store.builder.Insert("manual_matches").
		Columns("left_source_item_id", "right_source_item_id", "created_at_unix").
		Values(leftID, rightID, createdAt.Unix()).Suffix("ON CONFLICT (left_source_item_id, right_source_item_id) DO NOTHING").ToSql()
	if err != nil {
		return fmt.Errorf("build manual match insert: %w", err)
	}
	if _, err := store.db.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("insert manual match: %w", err)
	}
	return nil
}

func (store *Store) InventoryView(ctx context.Context) (inventory.View, error) {
	items, err := store.ListSourceItems(ctx)
	if err != nil {
		return inventory.View{}, err
	}
	byID := make(map[string]*inventory.SourceItem, len(items))
	for index := range items {
		byID[items[index].ID] = &items[index]
	}
	matchQuery, matchArgs, err := store.builder.Select("source_item_id", "canonical_id", "status", "reason").From("source_matches").ToSql()
	if err != nil {
		return inventory.View{}, fmt.Errorf("build source matches query: %w", err)
	}
	matchRows, err := store.db.QueryContext(ctx, matchQuery, matchArgs...)
	if err != nil {
		return inventory.View{}, fmt.Errorf("query source matches: %w", err)
	}
	for matchRows.Next() {
		var itemID, status string
		var canonicalID, reason string
		if err := matchRows.Scan(&itemID, &canonicalID, &status, &reason); err != nil {
			_ = matchRows.Close()
			return inventory.View{}, fmt.Errorf("scan source match: %w", err)
		}
		if item := byID[itemID]; item != nil {
			item.CanonicalID = canonicalID
			item.MatchStatus = inventory.MatchStatus(status)
			item.MatchReason = reason
		}
	}
	if err := matchRows.Close(); err != nil {
		return inventory.View{}, fmt.Errorf("close source matches: %w", err)
	}

	candidateQuery, candidateArgs, err := store.builder.Select(
		"id", "person_id", "left_source_item_id", "right_source_item_id", "status", "reason", "evidence",
	).From("match_candidates").OrderBy("status ASC", "id ASC").ToSql()
	if err != nil {
		return inventory.View{}, fmt.Errorf("build candidates query: %w", err)
	}
	candidateRows, err := store.db.QueryContext(ctx, candidateQuery, candidateArgs...)
	if err != nil {
		return inventory.View{}, fmt.Errorf("query candidates: %w", err)
	}
	defer candidateRows.Close()
	candidates := make([]inventory.Candidate, 0)
	for candidateRows.Next() {
		var candidate inventory.Candidate
		var status string
		if err := candidateRows.Scan(&candidate.ID, &candidate.PersonID, &candidate.LeftID, &candidate.RightID, &status, &candidate.Reason, &candidate.Evidence); err != nil {
			return inventory.View{}, fmt.Errorf("scan candidate: %w", err)
		}
		candidate.Status = inventory.MatchStatus(status)
		candidate.Left = byID[candidate.LeftID]
		candidate.Right = byID[candidate.RightID]
		candidates = append(candidates, candidate)
	}

	summary := inventory.Summary{Items: len(items)}
	for _, item := range items {
		if item.ScannedAt.After(summary.LastScanAt) {
			summary.LastScanAt = item.ScannedAt
		}
		switch item.MatchStatus {
		case inventory.MatchAutomatic, inventory.MatchManual:
			summary.Matched++
		case inventory.MatchUnmatched:
			summary.Unmatched++
		}
	}
	for _, candidate := range candidates {
		if candidate.Status == inventory.MatchConflict {
			summary.Conflicts++
		} else {
			summary.Suggested++
		}
	}
	return inventory.View{Summary: summary, Items: items, Candidates: candidates}, candidateRows.Err()
}
