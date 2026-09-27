package storage

import (
	"cmp"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/nuxencs/seigo/internal/connections"
	"github.com/nuxencs/seigo/internal/id"
	"github.com/nuxencs/seigo/internal/inventory"
	"github.com/nuxencs/seigo/internal/providers"
	"github.com/rs/zerolog"
)

func matchReviewFixture(t *testing.T, databaseURL string) (*Store, *inventory.Service) {
	t.Helper()
	ctx := t.Context()
	store, err := Open(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	now := time.Unix(1_700_000_000, 0).UTC()
	for index, kind := range []providers.Kind{providers.Plex, providers.Plex, providers.Jellyfin, providers.Emby} {
		name := string(rune('a' + index))
		connection := connections.Connection{
			ID: name, Kind: kind, Name: name, BaseURL: "http://example.invalid", ServerID: name,
			ServerName: name, Status: "available", EncryptedToken: []byte("fixture"), CreatedAt: now, UpdatedAt: now, LastCheckedAt: now,
			Accounts:  []connections.RemoteAccount{{ID: "account-" + name, ConnectionID: name, RemoteID: "alex", Name: "Alex", CredentialState: providers.CredentialConnection, LastSeenAt: now}},
			Libraries: []connections.Library{{ID: "library-" + name, ConnectionID: name, RemoteID: "movies", Name: "Movies", Supported: true, Enabled: true}},
		}
		if err := store.SaveConnectionSnapshot(ctx, connection); err != nil {
			t.Fatal(err)
		}
		var items []inventory.AccountItem
		for _, title := range []string{"arrival", "unrelated match", "unrelated suggestion"} {
			item := inventory.AccountItem{
				ID: title + "-account-" + name, ServerItemID: title + "-" + name,
				RemoteAccountID: "account-" + name, LibraryID: "library-" + name, ConnectionID: name,
				ProviderKind: kind, RemoteID: title, MediaType: providers.MediaMovie,
				Title: title, NormalizedTitle: title, Year: 2016, ScannedAt: now,
			}
			if title != "unrelated suggestion" {
				item.DirectIDs = []providers.ProviderID{{Namespace: "tmdb", Value: title}}
			}
			// The third server connects conflicting copies through a shared TMDB ID.
			if title == "arrival" && name != "c" {
				item.DirectIDs = append(item.DirectIDs, providers.ProviderID{Namespace: "imdb", Value: name})
			}
			items = append(items, item)
		}
		if err := store.ReplaceInventory(ctx, "account-"+name, "library-"+name, items); err != nil {
			t.Fatal(err)
		}
	}
	service := inventory.NewService(store, nil, nil, nil, zerolog.Nop())
	if err := service.RebuildMatches(ctx); err != nil {
		t.Fatal(err)
	}
	return store, service
}

func TestMatchReviewAcrossFourServersMatchesFullRebuild(t *testing.T) {
	for _, manual := range []bool{false, true} {
		name := "automatic bridge"
		if manual {
			name = "manual bridge"
		}
		t.Run(name, func(t *testing.T) {
			testDatabases(t, func(t *testing.T, databaseURL string) {
				store, service := matchReviewFixture(t, databaseURL)
				ctx := t.Context()
				if manual {
					if err := store.CreateManualMatch(ctx, "arrival-c", "arrival-d", time.Now()); err != nil {
						t.Fatal(err)
					}
					if err := service.RebuildMatches(ctx); err != nil {
						t.Fatal(err)
					}
				}
				candidateID := id.Derive("match-candidate", "arrival-a", "arrival-b")
				for _, dismissed := range []bool{true, false, true, false} {
					if err := service.SetDismissed(ctx, candidateID, dismissed); err != nil {
						t.Fatal(err)
					}
					partial := storedMatchState(t, store)
					groups := make(map[string]string)
					for _, decision := range partial.Decisions {
						groups[decision.ServerItemID] = decision.CanonicalID
					}
					if (groups["arrival-a"] == groups["arrival-b"]) == dismissed {
						t.Fatalf("dismissed=%t: indirect match did not respect the decision", dismissed)
					}
					if err := service.RebuildMatches(ctx); err != nil {
						t.Fatal(err)
					}
					full := storedMatchState(t, store)
					if !reflect.DeepEqual(partial, full) {
						t.Fatalf("dismissed=%t: scoped result differs from full rebuild\npartial: %+v\nfull: %+v", dismissed, partial, full)
					}
				}
			})
		})
	}
}

func TestMatchReviewRestoresDismissedManualLink(t *testing.T) {
	testDatabases(t, testMatchReviewRestoresDismissedManualLink)
}

func testMatchReviewRestoresDismissedManualLink(t *testing.T, databaseURL string) {
	store, service := matchReviewFixture(t, databaseURL)
	ctx := t.Context()
	if err := store.CreateManualMatch(ctx, "arrival-a", "arrival-b", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := store.SetMatchDismissed(ctx, "arrival-a", "arrival-b", true, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := service.RebuildMatches(ctx); err != nil {
		t.Fatal(err)
	}
	if err := service.SetDismissed(ctx, id.Derive("match-candidate", "arrival-a", "arrival-b"), false); err != nil {
		t.Fatal(err)
	}
	partial := storedMatchState(t, store)
	if err := service.RebuildMatches(ctx); err != nil {
		t.Fatal(err)
	}
	if full := storedMatchState(t, store); !reflect.DeepEqual(partial, full) {
		t.Fatalf("restored manual link differs from full rebuild\npartial: %+v\nfull: %+v", partial, full)
	}
}

func TestSaveMatchDismissalRollsBackWhenResultsFail(t *testing.T) {
	testDatabases(t, testSaveMatchDismissalRollsBackWhenResultsFail)
}

func TestMatchReviewRebuildsAfterInterruptedScan(t *testing.T) {
	testDatabases(t, func(t *testing.T, databaseURL string) {
		store, service := matchReviewFixture(t, databaseURL)
		ctx := t.Context()
		items, err := store.ListAccountItems(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var restored []inventory.AccountItem
		for _, item := range items {
			if item.RemoteAccountID == "account-c" {
				restored = append(restored, item)
			}
		}
		if err := store.ReplaceInventory(ctx, "account-c", "library-c", nil); err != nil {
			t.Fatal(err)
		}
		if err := service.RebuildMatches(ctx); err != nil {
			t.Fatal(err)
		}
		if err := store.ReplaceInventory(ctx, "account-c", "library-c", restored); err != nil {
			t.Fatal(err)
		}
		// Restart after a snapshot was saved without its final match rebuild.
		service = inventory.NewService(store, nil, nil, nil, zerolog.Nop())
		if err := service.SetDismissed(ctx, id.Derive("match-candidate", "arrival-a", "arrival-b"), true); err != nil {
			t.Fatal(err)
		}
		partial := storedMatchState(t, store)
		if err := service.RebuildMatches(ctx); err != nil {
			t.Fatal(err)
		}
		if full := storedMatchState(t, store); !reflect.DeepEqual(partial, full) {
			t.Fatal("review after restart missed inventory saved by the interrupted scan")
		}
	})
}

func testSaveMatchDismissalRollsBackWhenResultsFail(t *testing.T, databaseURL string) {
	store, _ := matchReviewFixture(t, databaseURL)
	before := storedMatchState(t, store)
	result := inventory.MatchResult{Decisions: []inventory.Decision{{ServerItemID: "missing", CanonicalID: "missing", Status: inventory.MatchUnmatched}}}
	err := store.SaveMatchDismissal(t.Context(), inventory.ManualLink{LeftID: "arrival-a", RightID: "arrival-b"}, true, time.Now(), result)
	if err == nil {
		t.Fatal("saving a result for a missing item must fail")
	}
	dismissed, err := store.ListMatchDismissals(t.Context())
	if err != nil || len(dismissed) != 0 {
		t.Fatalf("failed update retained dismissal: %+v %v", dismissed, err)
	}
	if after := storedMatchState(t, store); !reflect.DeepEqual(before, after) {
		t.Fatal("failed update changed match results")
	}
}

func storedMatchState(t *testing.T, store *Store) inventory.MatchResult {
	t.Helper()
	items, err := store.ListServerItems(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var result inventory.MatchResult
	for _, item := range items {
		result.Decisions = append(result.Decisions, inventory.Decision{ServerItemID: item.ID, CanonicalID: item.CanonicalID, Status: item.MatchStatus, Reason: item.MatchReason})
	}
	for _, status := range []inventory.MatchStatus{"", inventory.MatchDismissed} {
		candidates, err := store.inventoryCandidates(t.Context(), status, "", "", 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		result.Candidates = append(result.Candidates, candidates...)
	}
	slices.SortFunc(result.Candidates, func(a, b inventory.Candidate) int { return cmp.Compare(a.ID, b.ID) })
	return result
}
