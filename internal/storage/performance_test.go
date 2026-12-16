package storage

import (
	"testing"
	"time"

	"github.com/nuxencs/seigo/internal/automation"
	"github.com/nuxencs/seigo/internal/connections"
	"github.com/nuxencs/seigo/internal/id"
	"github.com/nuxencs/seigo/internal/inventory"
	"github.com/nuxencs/seigo/internal/people"
	"github.com/nuxencs/seigo/internal/providers"
	syncdomain "github.com/nuxencs/seigo/internal/sync"
)

func TestMediaGroupsAndPollStorageStayConsistentAcrossDatabases(t *testing.T) {
	testDatabases(t, func(t *testing.T, databaseURL string) {
		ctx := t.Context()
		store, err := Open(ctx, databaseURL)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = store.Close() })

		now := time.Unix(1_700_000_000, 0).UTC()
		person := people.Person{ID: "person-1", Name: "Alex", CreatedAt: now, UpdatedAt: now}
		if err := store.CreatePerson(ctx, person); err != nil {
			t.Fatal(err)
		}
		for _, spec := range []struct {
			connID, acctID, libID string
			kind                  providers.Kind
		}{
			{"conn-a", "acct-a", "lib-a", providers.Plex},
			{"conn-b", "acct-b", "lib-b", providers.Jellyfin},
		} {
			err := store.SaveConnectionSnapshot(ctx, connections.Connection{
				ID: spec.connID, Kind: spec.kind, Name: spec.connID, BaseURL: "http://" + spec.connID + ".test",
				ServerID: spec.connID, ServerName: spec.connID, Status: "available", SyncDirection: connections.SendAndReceive,
				EncryptedToken: []byte("tok"), CreatedAt: now, UpdatedAt: now, LastCheckedAt: now,
				Accounts:  []connections.RemoteAccount{{ID: spec.acctID, ConnectionID: spec.connID, RemoteID: "alex", Name: "Alex", CredentialState: providers.CredentialConnection, SyncDirection: connections.SendAndReceive, LastSeenAt: now}},
				Libraries: []connections.Library{{ID: spec.libID, ConnectionID: spec.connID, RemoteID: "movies", Name: "Movies", CollectionType: "movies", Supported: true, Enabled: true}},
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := store.CreateMapping(ctx, people.Mapping{
				ID: "map-" + spec.acctID, PersonID: person.ID,
				Account: connections.RemoteAccount{ID: spec.acctID, ConnectionID: spec.connID}, CreatedAt: now,
			}); err != nil {
				t.Fatal(err)
			}
		}

		// Save two movies across two servers; Arrival matches by TMDB, Dune is suggested by title+year.
		snapshots := []inventory.AccountSnapshot{
			{
				AccountID: "acct-a", LibraryID: "lib-a",
				Items: []inventory.AccountItem{
					{
						ID: "src-a-1", ServerItemID: "srv-a-1", PersonID: person.ID, RemoteAccountID: "acct-a", LibraryID: "lib-a",
						ConnectionID: "conn-a", ProviderKind: providers.Plex, RemoteID: "m1", MediaType: providers.MediaMovie,
						Title: "Arrival", NormalizedTitle: "arrival", Year: 2016, DurationMS: 6_900_000,
						DirectIDs: []providers.ProviderID{{Namespace: "tmdb", Value: "329865"}},
						Playback:  providers.Playback{Status: providers.PlaybackWatched, DurationMS: 6_900_000, LastPlayedAt: now},
						ScannedAt: now,
					},
					{
						ID: "src-a-2", ServerItemID: "srv-a-2", PersonID: person.ID, RemoteAccountID: "acct-a", LibraryID: "lib-a",
						ConnectionID: "conn-a", ProviderKind: providers.Plex, RemoteID: "m2", MediaType: providers.MediaMovie,
						Title: "Dune", NormalizedTitle: "dune", Year: 2021, DurationMS: 9_300_000,
						Playback:  providers.Playback{Status: providers.PlaybackUnwatched, DurationMS: 9_300_000},
						ScannedAt: now,
					},
				},
			},
			{
				AccountID: "acct-b", LibraryID: "lib-b",
				Items: []inventory.AccountItem{
					{
						ID: "src-b-1", ServerItemID: "srv-b-1", PersonID: person.ID, RemoteAccountID: "acct-b", LibraryID: "lib-b",
						ConnectionID: "conn-b", ProviderKind: providers.Jellyfin, RemoteID: "m1", MediaType: providers.MediaMovie,
						Title: "Arrival", NormalizedTitle: "arrival", Year: 2016, DurationMS: 6_900_000,
						DirectIDs: []providers.ProviderID{{Namespace: "tmdb", Value: "329865"}},
						Playback:  providers.Playback{Status: providers.PlaybackUnwatched, DurationMS: 6_900_000},
						ScannedAt: now,
					},
					{
						ID: "src-b-2", ServerItemID: "srv-b-2", PersonID: person.ID, RemoteAccountID: "acct-b", LibraryID: "lib-b",
						ConnectionID: "conn-b", ProviderKind: providers.Jellyfin, RemoteID: "m2", MediaType: providers.MediaMovie,
						Title: "Dune", NormalizedTitle: "dune", Year: 2021, DurationMS: 9_300_000,
						Playback:  providers.Playback{Status: providers.PlaybackUnwatched, DurationMS: 9_300_000},
						ScannedAt: now,
					},
				},
			},
		}

		changed, err := store.ReplaceInventorySnapshotsChecked(ctx, snapshots)
		if err != nil || !changed {
			t.Fatalf("first ReplaceInventorySnapshotsChecked() = %t, %v", changed, err)
		}
		// Re-saving unchanged snapshots reports serverChanged=false while updating library last_scanned_at_unix.
		later := now.Add(time.Minute)
		for sIdx := range snapshots {
			for iIdx := range snapshots[sIdx].Items {
				snapshots[sIdx].Items[iIdx].ScannedAt = later
			}
		}
		changed, err = store.ReplaceInventorySnapshotsChecked(ctx, snapshots)
		if err != nil || changed {
			t.Fatalf("unchanged ReplaceInventorySnapshotsChecked() = %t, %v", changed, err)
		}

		serverItems, err := store.ListServerItems(ctx)
		if err != nil {
			t.Fatal(err)
		}
		matchResult := inventory.MatchWithDismissals(serverItems, nil, nil, true)
		if err := store.ReplaceMatchResults(ctx, matchResult); err != nil {
			t.Fatal(err)
		}

		// Summary and paged groups read from media_groups consistently.
		summary, err := store.InventorySummary(ctx, "")
		if err != nil {
			t.Fatal(err)
		}
		if summary.Items != 3 || summary.Copies != 4 || summary.Matched != 1 || summary.MatchedCopies != 2 || summary.Suggested != 1 {
			t.Fatalf("InventorySummary() = %+v", summary)
		}
		if !summary.LastScanAt.Equal(later) {
			t.Fatalf("LastScanAt = %v, want %v", summary.LastScanAt, later)
		}
		matchedPage, err := store.InventoryPage(ctx, inventory.PageRequest{View: inventory.PageViewMatched, Limit: 10})
		if err != nil || len(matchedPage.Groups) != 1 || matchedPage.Pagination.Total != 1 {
			t.Fatalf("matched page = %+v, err=%v", matchedPage, err)
		}

		// Scoped SaveMatchApproval merges Dune and updates media_groups in place.
		component, err := store.MatchComponent(ctx, "srv-a-2", "srv-b-2")
		if err != nil {
			t.Fatal(err)
		}
		pair := inventory.ManualLink{LeftID: "srv-a-2", RightID: "srv-b-2"}
		approvedResult := inventory.MatchWithDismissals(component.Items, []inventory.ManualLink{pair}, nil, true)
		if err := store.SaveMatchApproval(ctx, pair, later, approvedResult); err != nil {
			t.Fatal(err)
		}
		summary, err = store.InventorySummary(ctx, "")
		if err != nil {
			t.Fatal(err)
		}
		if summary.Items != 2 || summary.Matched != 2 || summary.MatchedCopies != 4 || summary.Suggested != 0 {
			t.Fatalf("InventorySummary(after approve) = %+v", summary)
		}

		// Poll storage helpers: ConnectionPollState, CanonicalIDsForServerItems, LookupAccountItemsByRemoteIDs, ApplyPlaybackPollUpdates.
		pollState, err := store.ConnectionPollState(ctx, "conn-a", []string{"acct-a"})
		if err != nil {
			t.Fatal(err)
		}
		if pollState.LibraryLastScanned["lib-a"].IsZero() {
			t.Fatalf("ConnectionPollState() last scanned = %+v", pollState.LibraryLastScanned)
		}
		activeLibA := pollState.ActiveByLibAccount["lib-a"]["acct-a"]
		if len(activeLibA) != 1 || activeLibA["m1"].Playback.Status != providers.PlaybackWatched {
			t.Fatalf("ConnectionPollState() active = %+v", activeLibA)
		}
		canonicalMap, err := store.CanonicalIDsForServerItems(ctx, []string{activeLibA["m1"].ServerItemID})
		if err != nil || canonicalMap[activeLibA["m1"].ServerItemID] == "" {
			t.Fatalf("CanonicalIDsForServerItems() = %+v, err=%v", canonicalMap, err)
		}
		lookedUp, err := store.LookupAccountItemsByRemoteIDs(ctx, "conn-a", "acct-a", "lib-a", []string{"m2", "missing"})
		if err != nil || len(lookedUp) != 1 || lookedUp["m2"].AccountItemID != "src-a-2" {
			t.Fatalf("LookupAccountItemsByRemoteIDs() = %+v, err=%v", lookedUp, err)
		}
		pollTime := later.Add(5 * time.Minute)
		if err := store.ApplyPlaybackPollUpdates(ctx, "lib-a", pollTime, []inventory.PlaybackUpdate{{
			AccountItemID: "src-a-2",
			Playback:      providers.Playback{Status: providers.PlaybackInProgress, PositionMS: 45_000, DurationMS: 9_300_000, LastPlayedAt: pollTime},
		}}); err != nil {
			t.Fatal(err)
		}
		pollState, err = store.ConnectionPollState(ctx, "conn-a", []string{"acct-a"})
		if err != nil || !pollState.LibraryLastScanned["lib-a"].Equal(pollTime) || len(pollState.ActiveByLibAccount["lib-a"]["acct-a"]) != 2 {
			t.Fatalf("ConnectionPollState(after update) = %+v, err=%v", pollState, err)
		}

		// Scoped PlaybackInventoryForGroups, LatestObservedForSources, PendingPropagationGroups, SyncPlanForApply.
		canonicalArrival := canonicalMap[activeLibA["m1"].ServerItemID]
		groupKey := inventory.PlaybackGroupKey{PersonID: person.ID, CanonicalID: canonicalArrival}
		scopedView, err := store.PlaybackInventoryForGroups(ctx, []inventory.PlaybackGroupKey{groupKey})
		if err != nil || len(scopedView.Items) != 2 {
			t.Fatalf("PlaybackInventoryForGroups() = %d items, err=%v", len(scopedView.Items), err)
		}
		obs := syncdomain.Observation{
			ID: "obs-1", PersonID: person.ID, CanonicalID: canonicalArrival, AccountItemID: "src-a-1",
			RemoteAccountID: "acct-a", ProviderKind: providers.Plex, EventKind: "observed",
			Playback:   providers.Playback{Status: providers.PlaybackWatched, DurationMS: 6_900_000},
			ObservedAt: pollTime, ActionAt: pollTime, TimeQuality: "provider", ExplicitAction: true,
			Provenance: "test", Fingerprint: id.Derive("fp", "obs-1"),
		}
		if _, err := store.RecordObservation(ctx, obs); err != nil {
			t.Fatal(err)
		}
		latest, err := store.LatestObservedForSources(ctx, []string{"src-a-1", "src-b-1"})
		if err != nil || len(latest) != 1 || latest["src-a-1"].ID != "obs-1" {
			t.Fatalf("LatestObservedForSources() = %+v, err=%v", latest, err)
		}
		if err := store.SavePropagation(ctx, "prop-1", obs, "src-b-1", "active", "active playback", pollTime, nil); err != nil {
			t.Fatal(err)
		}
		pending, err := store.PendingPropagationGroups(ctx)
		if err != nil || len(pending) != 1 || pending[0] != groupKey {
			t.Fatalf("PendingPropagationGroups() = %+v, err=%v", pending, err)
		}

		// SyncPlanForApply returns mutations with minimal destination routing fields.
		plan := syncdomain.Plan{
			ID: "plan-1", PersonID: person.ID, PersonName: person.Name, BaselineAccountID: "acct-a",
			Status: syncdomain.PlanPreview, CreatedAt: pollTime,
			Mutations: []syncdomain.Mutation{{
				ID: "mut-1", PlanID: "plan-1", IdempotencyKey: "idem-1", CanonicalID: canonicalArrival,
				Destination: inventory.AccountItem{ID: "src-b-1", RemoteAccountID: "acct-b", ConnectionID: "conn-b", RemoteID: "m1"},
				From:        providers.Playback{Status: providers.PlaybackUnwatched, DurationMS: 6_900_000},
				To:          providers.Playback{Status: providers.PlaybackWatched, DurationMS: 6_900_000},
				State:       syncdomain.MutationPending,
			}},
		}
		if err := store.SaveSyncPreview(ctx, person.ID, "acct-a", plan, nil); err != nil {
			t.Fatal(err)
		}
		applyPlan, err := store.SyncPlanForApply(ctx, plan.ID)
		if err != nil || len(applyPlan.Mutations) != 1 || applyPlan.Mutations[0].Destination.RemoteAccountID != "acct-b" || applyPlan.Mutations[0].Destination.RemoteID != "m1" {
			t.Fatalf("SyncPlanForApply() = %+v, err=%v", applyPlan, err)
		}

		// ActivityRecent vs ActivityPage parity.
		if err := store.CreateAutomationRun(ctx, automation.Run{ID: "run-1", Trigger: automation.TriggerPoll, State: "completed", StartedAt: pollTime}); err != nil {
			t.Fatal(err)
		}
		refs, total, err := store.ActivityPage(ctx, "all", 0, 10)
		if err != nil || len(refs) == 0 || total < len(refs) {
			t.Fatalf("ActivityPage() = %+v, total=%d, err=%v", refs, total, err)
		}
		recent, err := store.ActivityRecent(ctx, "all", 0, 10)
		if err != nil || len(recent) != len(refs) {
			t.Fatalf("ActivityRecent() = %d entries, want %d, err=%v", len(recent), len(refs), err)
		}

		// Disabling a library and deleting a connection keep media_groups in sync.
		if err := store.UpdateLibraryEnabled(ctx, "conn-b", "lib-b", false); err != nil {
			t.Fatal(err)
		}
		summary, err = store.InventorySummary(ctx, "")
		if err != nil || summary.Copies != 2 {
			t.Fatalf("InventorySummary(after disable lib-b) = %+v, err=%v", summary, err)
		}
		if err := store.DeleteConnection(ctx, "conn-a"); err != nil {
			t.Fatal(err)
		}
		summary, err = store.InventorySummary(ctx, "")
		if err != nil || summary.Items != 0 || summary.Copies != 0 {
			t.Fatalf("InventorySummary(after delete conn-a) = %+v, err=%v", summary, err)
		}
	})
}
