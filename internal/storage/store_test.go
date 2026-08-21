package storage

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nuxencs/seigo/internal/automation"
	"github.com/nuxencs/seigo/internal/connections"
	"github.com/nuxencs/seigo/internal/inventory"
	"github.com/nuxencs/seigo/internal/people"
	"github.com/nuxencs/seigo/internal/providers"
	syncdomain "github.com/nuxencs/seigo/internal/sync"
)

func TestSQLiteOperatorAndSession(t *testing.T) {
	t.Parallel()

	databasePath := filepath.Join(t.TempDir(), "seigo.db")
	testOperatorAndSessionStore(t, "sqlite://"+databasePath)
}

func TestPostgresOperatorAndSession(t *testing.T) {
	databaseURL := os.Getenv("SEIGO_TEST_POSTGRES_URL")
	if databaseURL == "" {
		t.Skip("SEIGO_TEST_POSTGRES_URL is not set")
	}
	testOperatorAndSessionStore(t, databaseURL)
}

func testOperatorAndSessionStore(t *testing.T, databaseURL string) {
	t.Helper()

	store, err := Open(context.Background(), databaseURL)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	hasOperator, err := store.HasOperator(context.Background())
	if err != nil {
		t.Fatalf("HasOperator() error = %v", err)
	}
	if hasOperator {
		t.Fatal("HasOperator() = true, want false")
	}

	now := time.Unix(1_700_000_000, 0).UTC()
	operator, err := store.CreateOperator(context.Background(), "operator", "hash", now)
	if err != nil {
		t.Fatalf("CreateOperator() error = %v", err)
	}
	if operator.ID != 1 {
		t.Fatalf("CreateOperator() ID = %d, want 1", operator.ID)
	}

	digest := []byte("01234567890123456789012345678901")
	if err := store.CreateSession(context.Background(), digest, operator.ID, now, now.Add(time.Hour)); err != nil {
		t.Fatalf("CreateSession() error = %v", err)
	}
	session, err := store.SessionByDigest(context.Background(), digest, now)
	if err != nil {
		t.Fatalf("SessionByDigest() error = %v", err)
	}
	if session.Username != "operator" {
		t.Fatalf("SessionByDigest() username = %q, want operator", session.Username)
	}

	testConnectionAndPeopleStore(t, store, now)
}

func testConnectionAndPeopleStore(t *testing.T, store *Store, now time.Time) {
	t.Helper()

	connection := connections.Connection{
		ID: "connection-1", Kind: providers.Jellyfin, Name: "Jellyfin", BaseURL: "http://jellyfin:8096",
		ServerID: "server-1", ServerName: "Jellyfin", ServerVersion: "1.0", Status: "available",
		EncryptedToken: []byte("sealed"), LastCheckedAt: now, CreatedAt: now, UpdatedAt: now,
		Accounts: []connections.RemoteAccount{
			{ID: "account-1", ConnectionID: "connection-1", RemoteID: "user-1", Name: "Alex", CredentialState: providers.CredentialConnection, LastSeenAt: now},
			{ID: "account-2", ConnectionID: "connection-1", RemoteID: "user-2", Name: "Sam", CredentialState: providers.CredentialConnection, LastSeenAt: now},
		},
		Libraries: []connections.Library{
			{ID: "library-1", ConnectionID: "connection-1", RemoteID: "lib-1", Name: "Films", CollectionType: "movies", Supported: true, Enabled: true},
		},
	}
	if err := store.SaveConnectionSnapshot(context.Background(), connection); err != nil {
		t.Fatalf("SaveConnectionSnapshot() error = %v", err)
	}
	storedConnections, err := store.ListConnections(context.Background())
	if err != nil {
		t.Fatalf("ListConnections() error = %v", err)
	}
	if len(storedConnections) != 1 || len(storedConnections[0].Accounts) != 2 || len(storedConnections[0].Libraries) != 1 {
		t.Fatalf("ListConnections() = %#v", storedConnections)
	}
	if err := store.UpdateRemoteAccountCredential(context.Background(), "account-2", providers.CredentialAccount, []byte("account-sealed")); err != nil {
		t.Fatalf("UpdateRemoteAccountCredential() error = %v", err)
	}
	credentialAccount, err := store.RemoteAccount(context.Background(), "account-2")
	if err != nil || credentialAccount.CredentialState != providers.CredentialAccount || string(credentialAccount.EncryptedToken) != "account-sealed" {
		t.Fatalf("RemoteAccount() after credential update = %#v, %v", credentialAccount, err)
	}
	settings, err := store.AutomationSettings(context.Background())
	if err != nil || settings.PollInterval != automation.DefaultPollInterval || settings.ReconcileInterval != automation.DefaultReconcileInterval {
		t.Fatalf("AutomationSettings() = %#v, %v", settings, err)
	}
	settings = automation.Settings{PollInterval: 30 * time.Second, ReconcileInterval: 15 * time.Minute, UpdatedAt: now}
	if err := store.SaveAutomationSettings(context.Background(), settings); err != nil {
		t.Fatalf("SaveAutomationSettings() error = %v", err)
	}
	run := automation.Run{ID: "run-1", Trigger: automation.TriggerPoll, State: "running", StartedAt: now}
	if err := store.CreateAutomationRun(context.Background(), run); err != nil {
		t.Fatalf("CreateAutomationRun() error = %v", err)
	}
	if err := store.RecoverAutomationRuns(context.Background(), now.Add(time.Minute)); err != nil {
		t.Fatalf("RecoverAutomationRuns() error = %v", err)
	}
	runs, err := store.ListAutomationRuns(context.Background(), 10)
	if err != nil || len(runs) != 1 || runs[0].State != "failed" || runs[0].CompletedAt == nil {
		t.Fatalf("ListAutomationRuns() = %#v, %v", runs, err)
	}
	webhookCredential := automation.WebhookCredential{ConnectionID: connection.ID, EncryptedSecret: []byte("webhook-sealed"), CreatedAt: now}
	if err := store.SaveWebhookCredential(context.Background(), webhookCredential); err != nil {
		t.Fatalf("SaveWebhookCredential() error = %v", err)
	}
	storedWebhook, err := store.WebhookCredential(context.Background(), connection.ID)
	if err != nil || string(storedWebhook.EncryptedSecret) != "webhook-sealed" {
		t.Fatalf("WebhookCredential() = %#v, %v", storedWebhook, err)
	}

	personOne := people.Person{ID: "person-1", Name: "Alex", CreatedAt: now, UpdatedAt: now}
	personTwo := people.Person{ID: "person-2", Name: "Taylor", CreatedAt: now, UpdatedAt: now}
	if err := store.CreatePerson(context.Background(), personOne); err != nil {
		t.Fatalf("CreatePerson(person one) error = %v", err)
	}
	if err := store.CreatePerson(context.Background(), personTwo); err != nil {
		t.Fatalf("CreatePerson(person two) error = %v", err)
	}
	accountOne, err := store.RemoteAccount(context.Background(), "account-1")
	if err != nil {
		t.Fatalf("RemoteAccount() error = %v", err)
	}
	if err := store.CreateMapping(context.Background(), people.Mapping{
		ID: "mapping-1", PersonID: personOne.ID, Account: accountOne, CreatedAt: now,
	}); err != nil {
		t.Fatalf("CreateMapping() error = %v", err)
	}
	if err := store.CreateMapping(context.Background(), people.Mapping{
		ID: "mapping-2", PersonID: personTwo.ID, Account: accountOne, CreatedAt: now,
	}); !errors.Is(err, people.ErrAccountMapped) {
		t.Fatalf("CreateMapping() duplicate account error = %v, want ErrAccountMapped", err)
	}
	accountTwo, err := store.RemoteAccount(context.Background(), "account-2")
	if err != nil {
		t.Fatalf("RemoteAccount(account two) error = %v", err)
	}
	if err := store.CreateMapping(context.Background(), people.Mapping{
		ID: "mapping-3", PersonID: personOne.ID, Account: accountTwo, CreatedAt: now,
	}); !errors.Is(err, people.ErrDuplicateProvider) {
		t.Fatalf("CreateMapping() duplicate connection error = %v, want ErrDuplicateProvider", err)
	}

	storedPeople, err := store.ListPeople(context.Background())
	if err != nil {
		t.Fatalf("ListPeople() error = %v", err)
	}
	if len(storedPeople) != 2 || len(storedPeople[0].Mappings) != 1 {
		t.Fatalf("ListPeople() = %#v", storedPeople)
	}
	available, err := store.ListRemoteAccounts(context.Background())
	if err != nil {
		t.Fatalf("ListRemoteAccounts() error = %v", err)
	}
	if len(available) != 1 || available[0].ID != "account-2" {
		t.Fatalf("ListRemoteAccounts() = %#v", available)
	}

	items := []inventory.SourceItem{{
		ID: "source-1", PersonID: personOne.ID, RemoteAccountID: accountOne.ID, LibraryID: "library-1",
		ConnectionID: connection.ID, ProviderKind: providers.Jellyfin, RemoteID: "movie-1",
		MediaType: providers.MediaMovie, Title: "Arrival", NormalizedTitle: "arrival", Year: 2016,
		DirectIDs: []providers.ProviderID{{Namespace: "tmdb", Value: "329865"}}, ScannedAt: now,
	}}
	if err := store.ReplaceInventory(context.Background(), accountOne.ID, "library-1", items); err != nil {
		t.Fatalf("ReplaceInventory() error = %v", err)
	}
	storedItems, err := store.ListSourceItems(context.Background())
	if err != nil || len(storedItems) != 1 || len(storedItems[0].DirectIDs) != 1 {
		t.Fatalf("ListSourceItems() = %#v, %v", storedItems, err)
	}
	result := inventory.Match(storedItems, nil, true)
	if err := store.ReplaceMatchResults(context.Background(), result); err != nil {
		t.Fatalf("ReplaceMatchResults() error = %v", err)
	}
	view, err := store.InventoryView(context.Background())
	if err != nil || view.Summary.Unmatched != 1 {
		t.Fatalf("InventoryView() = %#v, %v", view, err)
	}

	plan := syncdomain.Plan{
		ID: "plan-1", PersonID: personOne.ID, BaselineAccountID: accountOne.ID,
		Status: syncdomain.PlanPreview, CreatedAt: now,
		Mutations: []syncdomain.Mutation{{
			ID: "mutation-1", IdempotencyKey: "key-1", CanonicalID: result.Decisions[0].CanonicalID,
			Destination: storedItems[0], From: providers.Playback{Status: providers.PlaybackUnwatched},
			To: providers.Playback{Status: providers.PlaybackWatched}, State: syncdomain.MutationPending,
		}},
	}
	observation := syncdomain.Observation{
		ID: "observation-1", PersonID: personOne.ID, CanonicalID: result.Decisions[0].CanonicalID,
		SourceItemID: storedItems[0].ID, RemoteAccountID: accountOne.ID, ProviderKind: providers.Jellyfin,
		EventKind: "observed", Playback: providers.Playback{Status: providers.PlaybackUnwatched},
		ObservedAt: now, Provenance: "test", Fingerprint: "fingerprint-1",
	}
	if err := store.SaveSyncPreview(context.Background(), personOne.ID, accountOne.ID, plan, []syncdomain.Observation{observation}); err != nil {
		t.Fatalf("SaveSyncPreview() error = %v", err)
	}
	storedPlan, err := store.SyncPlan(context.Background(), plan.ID)
	if err != nil || len(storedPlan.Mutations) != 1 || storedPlan.Mutations[0].Destination.Title != "Arrival" {
		t.Fatalf("SyncPlan() = %#v, %v", storedPlan, err)
	}
	if err := store.SetMutationResult(context.Background(), "mutation-1", syncdomain.MutationSucceeded, "", now, nil); err != nil {
		t.Fatalf("SetMutationResult() error = %v", err)
	}
	if err := store.SetPlanStatus(context.Background(), plan.ID, syncdomain.PlanApplied, now); err != nil {
		t.Fatalf("SetPlanStatus() error = %v", err)
	}
	if err := store.MarkPersonInitialized(context.Background(), personOne.ID, now); err != nil {
		t.Fatalf("MarkPersonInitialized() error = %v", err)
	}
	syncView, err := store.SyncView(context.Background())
	if err != nil || len(syncView.Plans) != 1 || syncView.Plans[0].Status != syncdomain.PlanApplied || len(syncView.Observations) != 1 {
		t.Fatalf("SyncView() = %#v, %v", syncView, err)
	}
}
