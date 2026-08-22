package storage

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/nuxencs/seigo/internal/connections"
	"github.com/nuxencs/seigo/internal/inventory"
	"github.com/nuxencs/seigo/internal/people"
	"github.com/nuxencs/seigo/internal/providers"
)

func TestGlobalMatchingUsesEachServerItemOnceAcrossPeople(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store, err := Open(ctx, "sqlite://"+filepath.Join(t.TempDir(), "seigo.db"))
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	now := time.Unix(1_700_000_000, 0).UTC()

	for serverIndex := 1; serverIndex <= 2; serverIndex++ {
		connectionID := fmt.Sprintf("connection-%d", serverIndex)
		connection := connections.Connection{
			ID: connectionID, Kind: providers.Jellyfin, Name: fmt.Sprintf("Server %d", serverIndex),
			BaseURL: fmt.Sprintf("http://server-%d.invalid", serverIndex), ServerID: fmt.Sprintf("server-%d", serverIndex),
			ServerName: fmt.Sprintf("Server %d", serverIndex), Status: "available", EncryptedToken: []byte("sealed"),
			LastCheckedAt: now, CreatedAt: now, UpdatedAt: now,
			Libraries: []connections.Library{{
				ID: fmt.Sprintf("library-%d", serverIndex), ConnectionID: connectionID, RemoteID: "movies",
				Name: "Movies", CollectionType: "movie", Supported: true, Enabled: true,
			}},
		}
		for personIndex, name := range []string{"Alex", "Taylor"} {
			connection.Accounts = append(connection.Accounts, connections.RemoteAccount{
				ID: fmt.Sprintf("account-%d-%d", serverIndex, personIndex+1), ConnectionID: connectionID,
				RemoteID: fmt.Sprintf("user-%d", personIndex+1), Name: name,
				CredentialState: providers.CredentialConnection, LastSeenAt: now,
			})
		}
		if err := store.SaveConnectionSnapshot(ctx, connection); err != nil {
			t.Fatalf("SaveConnectionSnapshot(server %d) error = %v", serverIndex, err)
		}
	}

	for personIndex, name := range []string{"Alex", "Taylor"} {
		person := people.Person{ID: fmt.Sprintf("person-%d", personIndex+1), Name: name, CreatedAt: now, UpdatedAt: now}
		if err := store.CreatePerson(ctx, person); err != nil {
			t.Fatalf("CreatePerson(%s) error = %v", name, err)
		}
		for serverIndex := 1; serverIndex <= 2; serverIndex++ {
			accountID := fmt.Sprintf("account-%d-%d", serverIndex, personIndex+1)
			account, err := store.RemoteAccount(ctx, accountID)
			if err != nil {
				t.Fatalf("RemoteAccount(%s) error = %v", accountID, err)
			}
			if err := store.CreateMapping(ctx, people.Mapping{
				ID: fmt.Sprintf("mapping-%d-%d", serverIndex, personIndex+1), PersonID: person.ID,
				Account: account, CreatedAt: now,
			}); err != nil {
				t.Fatalf("CreateMapping(%s) error = %v", accountID, err)
			}
			if err := store.ReplaceInventory(ctx, accountID, fmt.Sprintf("library-%d", serverIndex), []inventory.AccountItem{{
				ID:           fmt.Sprintf("account-item-%d-%d", serverIndex, personIndex+1),
				ServerItemID: fmt.Sprintf("server-item-%d", serverIndex), PersonID: person.ID,
				RemoteAccountID: accountID, LibraryID: fmt.Sprintf("library-%d", serverIndex),
				ConnectionID: fmt.Sprintf("connection-%d", serverIndex), ProviderKind: providers.Jellyfin,
				RemoteID: fmt.Sprintf("arrival-%d", serverIndex), MediaType: providers.MediaMovie,
				Title: "Arrival", NormalizedTitle: "arrival", Year: 2016,
				DirectIDs: []providers.ProviderID{{Namespace: "tmdb", Value: "329865"}}, ScannedAt: now,
			}}); err != nil {
				t.Fatalf("ReplaceInventory(%s) error = %v", accountID, err)
			}
		}
	}

	serverItems, err := store.ListServerItems(ctx)
	if err != nil || len(serverItems) != 2 {
		t.Fatalf("ListServerItems() = %#v, %v", serverItems, err)
	}
	result := inventory.Match(serverItems, nil, true)
	if len(result.Decisions) != 2 || result.Decisions[0].CanonicalID != result.Decisions[1].CanonicalID {
		t.Fatalf("Match() decisions = %#v", result.Decisions)
	}
	if err := store.ReplaceMatchResults(ctx, result); err != nil {
		t.Fatalf("ReplaceMatchResults() error = %v", err)
	}
	page, err := store.InventoryPage(ctx, inventory.PageRequest{View: inventory.PageViewAll})
	if err != nil {
		t.Fatalf("InventoryPage() error = %v", err)
	}
	if page.Summary.Items != 1 || page.Summary.Copies != 2 || len(page.Groups) != 1 || len(page.Groups[0].Copies) != 2 {
		t.Fatalf("global inventory page = %#v", page)
	}
	accountItems, err := store.ListAccountItems(ctx)
	if err != nil || len(accountItems) != 4 {
		t.Fatalf("ListAccountItems() = %#v, %v", accountItems, err)
	}
	for _, item := range accountItems {
		if item.CanonicalID != page.Groups[0].CanonicalID {
			t.Fatalf("account item canonical ID = %q, want %q", item.CanonicalID, page.Groups[0].CanonicalID)
		}
	}
}
