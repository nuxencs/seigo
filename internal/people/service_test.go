package people_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/nuxencs/seigo/internal/connections"
	"github.com/nuxencs/seigo/internal/people"
	"github.com/nuxencs/seigo/internal/providers"
	"github.com/nuxencs/seigo/internal/storage"
)

func TestAccountLinkSuggestionCanBeDismissedRestoredAndApproved(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store, err := storage.Open(ctx, "sqlite://"+filepath.Join(t.TempDir(), "seigo.db"))
	if err != nil {
		t.Fatalf("storage.Open() error = %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	now := time.Unix(1_700_000_000, 0).UTC()
	for index, name := range []string{"Jellyfin", "Plex"} {
		connectionID := "connection-" + string(rune('1'+index))
		accountID := "account-" + string(rune('1'+index))
		kind := providers.Jellyfin
		if index == 1 {
			kind = providers.Plex
		}
		if err := store.SaveConnectionSnapshot(ctx, connections.Connection{
			ID: connectionID, Kind: kind, Name: name, BaseURL: "http://media.invalid", ServerID: "server-" + connectionID,
			ServerName: name, Status: "available", EncryptedToken: []byte("sealed"), LastCheckedAt: now,
			CreatedAt: now, UpdatedAt: now, Accounts: []connections.RemoteAccount{{
				ID: accountID, ConnectionID: connectionID, RemoteID: "alex", Name: " Alex ",
				CredentialState: providers.CredentialConnection, LastSeenAt: now,
			}}, Libraries: []connections.Library{},
		}); err != nil {
			t.Fatalf("SaveConnectionSnapshot(%s) error = %v", name, err)
		}
	}
	service := people.NewService(store)
	suggestions, err := service.AccountLinkSuggestions(ctx, false)
	if err != nil || len(suggestions) != 1 || len(suggestions[0].Accounts) != 2 {
		t.Fatalf("AccountLinkSuggestions() = %#v, %v", suggestions, err)
	}
	fingerprint := suggestions[0].Fingerprint
	if err := service.DismissAccountLinkSuggestion(ctx, fingerprint, true); err != nil {
		t.Fatalf("DismissAccountLinkSuggestion() error = %v", err)
	}
	visible, err := service.AccountLinkSuggestions(ctx, false)
	if err != nil || len(visible) != 0 {
		t.Fatalf("visible dismissed suggestions = %#v, %v", visible, err)
	}
	dismissed, err := service.AccountLinkSuggestions(ctx, true)
	if err != nil || len(dismissed) != 1 || !dismissed[0].Dismissed {
		t.Fatalf("dismissed suggestions = %#v, %v", dismissed, err)
	}
	if err := service.DismissAccountLinkSuggestion(ctx, fingerprint, false); err != nil {
		t.Fatalf("restore suggestion error = %v", err)
	}
	person, err := service.ApproveAccountLinkSuggestion(ctx, fingerprint, "Alex Home")
	if err != nil || person.Name != "Alex Home" {
		t.Fatalf("ApproveAccountLinkSuggestion() = %#v, %v", person, err)
	}
	peopleList, err := service.List(ctx)
	if err != nil || len(peopleList) != 1 || len(peopleList[0].Mappings) != 2 {
		t.Fatalf("List() after approval = %#v, %v", peopleList, err)
	}
}

func TestDismissalDoesNotBlockManualMapping(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store, err := storage.Open(ctx, "sqlite://"+filepath.Join(t.TempDir(), "seigo.db"))
	if err != nil {
		t.Fatalf("storage.Open() error = %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	now := time.Unix(1_700_000_000, 0).UTC()
	for index := range 2 {
		connectionID := "connection-" + string(rune('1'+index))
		accountID := "account-" + string(rune('1'+index))
		if err := store.SaveConnectionSnapshot(ctx, connections.Connection{
			ID: connectionID, Kind: providers.Jellyfin, Name: connectionID, BaseURL: "http://media.invalid",
			ServerID: connectionID, ServerName: connectionID, Status: "available", EncryptedToken: []byte("sealed"),
			LastCheckedAt: now, CreatedAt: now, UpdatedAt: now, Accounts: []connections.RemoteAccount{{
				ID: accountID, ConnectionID: connectionID, RemoteID: "alex", Name: "Alex",
				CredentialState: providers.CredentialConnection, LastSeenAt: now,
			}}, Libraries: []connections.Library{},
		}); err != nil {
			t.Fatalf("SaveConnectionSnapshot() error = %v", err)
		}
	}
	service := people.NewService(store)
	suggestions, err := service.AccountLinkSuggestions(ctx, false)
	if err != nil || len(suggestions) != 1 {
		t.Fatalf("AccountLinkSuggestions() = %#v, %v", suggestions, err)
	}
	if err := service.DismissAccountLinkSuggestion(ctx, suggestions[0].Fingerprint, true); err != nil {
		t.Fatalf("dismiss suggestion error = %v", err)
	}
	person, err := service.Create(ctx, "Manual Alex")
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if _, err := service.MapAccount(ctx, person.ID, "account-1"); err != nil {
		t.Fatalf("manual MapAccount() after dismissal error = %v", err)
	}
	linkSuggestions, err := service.AccountLinkSuggestions(ctx, true)
	if err != nil || len(linkSuggestions) != 1 || linkSuggestions[0].PersonID != person.ID {
		t.Fatalf("existing Person suggestions = %#v, %v", linkSuggestions, err)
	}
	if _, err := service.ApproveAccountLinkSuggestion(ctx, linkSuggestions[0].Fingerprint, ""); err != nil {
		t.Fatalf("approve existing Person suggestion error = %v", err)
	}
	peopleList, err := service.List(ctx)
	if err != nil || len(peopleList) != 1 || len(peopleList[0].Mappings) != 2 {
		t.Fatalf("existing Person mappings = %#v, %v", peopleList, err)
	}
}
