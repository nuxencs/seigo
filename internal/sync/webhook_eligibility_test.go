package sync_test

import (
	"testing"
	"time"

	syncdomain "github.com/nuxencs/seigo/internal/sync"
)

func TestWebhookEligibilityFollowsAccountSyncSetup(t *testing.T) {
	fixture := newAccountDirectionFixture(t)
	ctx := t.Context()
	byID := syncdomain.PlaybackRefreshHint{ConnectionID: fixture.baseline.ID, AccountRemoteID: "alex", RemoteItemID: "arrival"}
	byName := syncdomain.PlaybackRefreshHint{ConnectionID: fixture.baseline.ID, AccountName: fixture.baseline.Accounts[0].Name, RemoteItemID: "arrival"}
	check := func(hint syncdomain.PlaybackRefreshHint, want bool) {
		t.Helper()
		got, err := fixture.service.WebhookEligible(ctx, hint)
		if err != nil || got != want {
			t.Fatalf("eligible %+v = %v, %v; want %v", hint, got, err, want)
		}
	}
	check(byID, false)
	check(byName, false)
	if err := fixture.store.MarkPersonInitialized(ctx, fixture.person.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	check(byID, true)
	check(byName, true)
	check(syncdomain.PlaybackRefreshHint{ConnectionID: fixture.baseline.ID, AccountRemoteID: "unknown"}, true)
	check(syncdomain.PlaybackRefreshHint{ConnectionID: fixture.baseline.ID}, true)
	people, err := fixture.store.ListPeople(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var mappingID string
	for _, mapping := range people[0].Mappings {
		if mapping.Account.ID == fixture.baseline.Accounts[0].ID {
			mappingID = mapping.ID
		}
	}
	if err := fixture.store.DeleteMapping(ctx, fixture.person.ID, mappingID, time.Now()); err != nil {
		t.Fatal(err)
	}
	check(byID, false)
	check(byName, false)
}
