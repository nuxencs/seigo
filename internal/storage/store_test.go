package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/nuxencs/seigo/internal/auth"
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
	testOperatorAndSessionStore(t, testDatabaseURL(t, DialectPostgres))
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
	if err := store.CreateSession(context.Background(), auth.SessionRecord{Digest: digest, OperatorID: operator.ID, CreatedAt: now, ExpiresAt: now.Add(time.Hour), Method: "password"}); err != nil {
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
		StorageGroup:   "Primary media",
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
	if len(storedConnections) != 1 || storedConnections[0].StorageGroup != "Primary media" || len(storedConnections[0].Accounts) != 2 || len(storedConnections[0].Libraries) != 1 {
		t.Fatalf("ListConnections() = %#v", storedConnections)
	}
	if err := store.UpdateRemoteAccountCredential(context.Background(), "account-2", providers.CredentialAccount, []byte("account-sealed")); err != nil {
		t.Fatalf("UpdateRemoteAccountCredential() error = %v", err)
	}
	credentialAccount, err := store.RemoteAccount(context.Background(), "account-2")
	if err != nil || credentialAccount.CredentialState != providers.CredentialAccount || string(credentialAccount.EncryptedToken) != "account-sealed" {
		t.Fatalf("RemoteAccount() after credential update = %#v, %v", credentialAccount, err)
	}
	connection.Accounts[1].CredentialState = providers.CredentialConnection
	connection.Accounts[1].EncryptedToken = nil
	if err := store.SaveConnectionSnapshot(context.Background(), connection); err != nil {
		t.Fatalf("SaveConnectionSnapshot(refresh) error = %v", err)
	}
	credentialAccount, err = store.RemoteAccount(context.Background(), "account-2")
	if err != nil || credentialAccount.CredentialState != providers.CredentialAccount || string(credentialAccount.EncryptedToken) != "account-sealed" {
		t.Fatalf("RemoteAccount() after refresh = %#v, %v", credentialAccount, err)
	}
	settings, err := store.AutomationSettings(context.Background())
	if err != nil || settings.PollInterval != automation.DefaultPollInterval || settings.ReconcileInterval != automation.DefaultReconcileInterval {
		t.Fatalf("AutomationSettings() = %#v, %v", settings, err)
	}
	settings = automation.Settings{PollInterval: 30 * time.Minute, ReconcileInterval: 15 * time.Minute, UpdatedAt: now}
	if err := store.SaveAutomationSettings(context.Background(), settings); err != nil {
		t.Fatalf("SaveAutomationSettings() error = %v", err)
	}
	notifications, err := store.NotificationSettings(context.Background())
	if err != nil || notifications.Enabled || notifications.FailureThreshold != 3 {
		t.Fatalf("NotificationSettings() = %#v, %v", notifications, err)
	}
	notifications.Enabled = true
	notifications.EncryptedWebhookURL = []byte("sealed-webhook")
	notifications.FailureThreshold = 2
	notifications.UpdatedAt = now
	if err := store.SaveNotificationSettings(context.Background(), notifications); err != nil {
		t.Fatalf("SaveNotificationSettings() error = %v", err)
	}
	notifications, err = store.NotificationSettings(context.Background())
	if err != nil || !notifications.Enabled || notifications.FailureThreshold != 2 || string(notifications.EncryptedWebhookURL) != "sealed-webhook" {
		t.Fatalf("NotificationSettings(saved) = %#v, %v", notifications, err)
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
	problemRuns, err := store.ListAutomationRunsByState(context.Background(), []string{"degraded", "failed"}, 10)
	if err != nil || len(problemRuns) != 1 || problemRuns[0].ID != run.ID {
		t.Fatalf("ListAutomationRunsByState() = %#v, %v", problemRuns, err)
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

	items := []inventory.AccountItem{
		{
			ID: "source-1", PersonID: personOne.ID, RemoteAccountID: accountOne.ID, LibraryID: "library-1",
			ConnectionID: connection.ID, ProviderKind: providers.Jellyfin, RemoteID: "movie-1",
			MediaType: providers.MediaMovie, Title: "Arrival", NormalizedTitle: "arrival", Year: 2016,
			DirectIDs: []providers.ProviderID{{Namespace: "tmdb", Value: "329865"}}, ScannedAt: now,
		},
		{
			ID: "source-2", PersonID: personOne.ID, RemoteAccountID: accountOne.ID, LibraryID: "library-1",
			ConnectionID: connection.ID, ProviderKind: providers.Jellyfin, RemoteID: "movie-2",
			MediaType: providers.MediaMovie, Title: "Contact", NormalizedTitle: "contact", Year: 1997,
			DirectIDs: []providers.ProviderID{{Namespace: "tmdb", Value: "686"}}, ScannedAt: now,
		},
	}
	if err := store.ReplaceInventory(context.Background(), accountOne.ID, "library-1", items); err != nil {
		t.Fatalf("ReplaceInventory() error = %v", err)
	}
	storedItems, err := store.ListAccountItems(context.Background())
	if err != nil || len(storedItems) != 2 || len(storedItems[0].DirectIDs) != 1 {
		t.Fatalf("ListAccountItems() = %#v, %v", storedItems, err)
	}
	updated, err := store.UpdateAccountPlayback(context.Background(), accountOne.ID, connection.ID, "movie-1", providers.Playback{
		Status: providers.PlaybackInProgress, PositionMS: 45_000, DurationMS: 300_000, LastPlayedAt: now,
	})
	if err != nil || !updated {
		t.Fatalf("UpdateAccountPlayback() = %t, %v", updated, err)
	}
	updatedItems, err := store.LookupAccountItems(context.Background(), inventory.LookupRequest{SourceIDs: []string{"source-1"}})
	if err != nil || len(updatedItems) != 1 || updatedItems[0].Playback.Status != providers.PlaybackInProgress || updatedItems[0].Playback.PositionMS != 45_000 {
		t.Fatalf("updated account playback = %#v, %v", updatedItems, err)
	}
	playbackView, err := store.PlaybackInventory(t.Context(), "")
	if err != nil || len(playbackView.Items) != 2 {
		t.Fatalf("PlaybackInventory() = %#v, %v", playbackView, err)
	}
	if playbackView.Items[0].ID != "source-1" || playbackView.Items[0].PersonID != personOne.ID ||
		playbackView.Items[0].Playback.Status != providers.PlaybackInProgress || playbackView.Items[0].Playback.PositionMS != 45_000 {
		t.Fatalf("PlaybackInventory() first item = %#v", playbackView.Items[0])
	}
	updated, err = store.UpdateAccountPlayback(context.Background(), accountOne.ID, connection.ID, "missing", providers.Playback{})
	if err != nil || updated {
		t.Fatalf("UpdateAccountPlayback(missing) = %t, %v", updated, err)
	}
	serverItems, err := store.ListServerItems(context.Background())
	if err != nil {
		t.Fatalf("ListServerItems() error = %v", err)
	}
	if len(serverItems) != 2 || serverItems[0].StorageGroup != "Primary media" {
		t.Fatalf("ListServerItems() storage group = %#v", serverItems)
	}
	result := inventory.Match(serverItems, nil, true)
	result.Candidates = append(result.Candidates, inventory.Candidate{
		ID: "candidate-1", LeftID: "source-1", RightID: "source-2",
		Status: inventory.MatchSuggested, Reason: "test suggestion", Evidence: "fixture",
	})
	if err := store.ReplaceMatchResults(context.Background(), result); err != nil {
		t.Fatalf("ReplaceMatchResults() error = %v", err)
	}
	view, err := store.InventoryView(context.Background())
	if err != nil || view.Summary.Unmatched != 2 {
		t.Fatalf("InventoryView() = %#v, %v", view, err)
	}
	page, err := store.InventoryPage(context.Background(), inventory.PageRequest{Limit: 1})
	if err != nil || len(page.Groups) != 1 || len(page.Items) != 0 || page.Pagination.Total != 2 || page.Pagination.Limit != 1 {
		t.Fatalf("InventoryPage() = %#v, %v", page, err)
	}
	pageWithoutSummary, err := store.InventoryPage(context.Background(), inventory.PageRequest{Limit: 1, SkipSummary: true})
	if err != nil || len(pageWithoutSummary.Groups) != 1 || pageWithoutSummary.Pagination.Total != 2 || pageWithoutSummary.Summary != (inventory.Summary{}) {
		t.Fatalf("InventoryPage(skip summary) = %#v, %v", pageWithoutSummary, err)
	}
	reviewPage, err := store.InventoryPage(context.Background(), inventory.PageRequest{View: inventory.PageViewReview})
	if err != nil || len(reviewPage.Candidates) != 1 || len(reviewPage.Items) != 0 || reviewPage.Pagination.Total != 1 {
		t.Fatalf("InventoryPage(review) = %#v, %v", reviewPage, err)
	}
	allActivityCount, err := store.ActivityCount(context.Background(), "all")
	if err != nil || allActivityCount != 1 {
		t.Fatalf("ActivityCount(all) = %d, %v, want 1", allActivityCount, err)
	}
	problemActivityCount, err := store.ActivityCount(context.Background(), "conflict")
	if err != nil || problemActivityCount != 1 {
		t.Fatalf("ActivityCount(conflict) = %d, %v, want 1", problemActivityCount, err)
	}
	checkActivityCount, err := store.ActivityCount(context.Background(), "run")
	if err != nil || checkActivityCount != 1 {
		t.Fatalf("ActivityCount(run) = %d, %v, want 1", checkActivityCount, err)
	}
	playbackActivityCount, err := store.ActivityCount(context.Background(), "playback")
	if err != nil || playbackActivityCount != 0 {
		t.Fatalf("ActivityCount(playback) = %d, %v, want 0", playbackActivityCount, err)
	}
	activityPage, activityTotal, err := store.ActivityPage(context.Background(), "all", 0, 1)
	if err != nil || activityTotal != 1 || len(activityPage) != 1 || activityPage[0].Source != "run" || activityPage[0].ID != run.ID {
		t.Fatalf("ActivityPage(all) = %#v, %d, %v", activityPage, activityTotal, err)
	}
	emptyActivityPage, activityTotal, err := store.ActivityPage(context.Background(), "all", 1, 1)
	if err != nil || activityTotal != 1 || len(emptyActivityPage) != 0 {
		t.Fatalf("ActivityPage(all, past end) = %#v, %d, %v", emptyActivityPage, activityTotal, err)
	}
	searchedReviewPage, err := store.InventoryPage(context.Background(), inventory.PageRequest{View: inventory.PageViewReview, Query: "contact"})
	if err != nil || len(searchedReviewPage.Candidates) != 1 || searchedReviewPage.Pagination.Total != 1 {
		t.Fatalf("InventoryPage(review search) = %#v, %v", searchedReviewPage, err)
	}
	emptyReviewPage, err := store.InventoryPage(context.Background(), inventory.PageRequest{View: inventory.PageViewReview, Query: "missing"})
	if err != nil || len(emptyReviewPage.Candidates) != 0 || emptyReviewPage.Pagination.Total != 0 {
		t.Fatalf("InventoryPage(empty review search) = %#v, %v", emptyReviewPage, err)
	}
	unmatchedPage, err := store.InventoryPage(context.Background(), inventory.PageRequest{
		View: inventory.PageViewUnmatched, MediaType: providers.MediaMovie,
	})
	if err != nil || len(unmatchedPage.Items) != 2 || unmatchedPage.Pagination.Total != 2 || unmatchedPage.Summary.Items != 2 || unmatchedPage.Summary.Suggested != 1 {
		t.Fatalf("InventoryPage(unmatched movies) = %#v, %v", unmatchedPage, err)
	}
	searchedUnmatchedPage, err := store.InventoryPage(context.Background(), inventory.PageRequest{
		View: inventory.PageViewUnmatched, MediaType: providers.MediaMovie, Query: "ARR",
	})
	if err != nil || len(searchedUnmatchedPage.Items) != 1 || searchedUnmatchedPage.Items[0].Title != "Arrival" || searchedUnmatchedPage.Pagination.Total != 1 {
		t.Fatalf("InventoryPage(unmatched search) = %#v, %v", searchedUnmatchedPage, err)
	}
	episodePage, err := store.InventoryPage(context.Background(), inventory.PageRequest{
		View: inventory.PageViewUnmatched, MediaType: providers.MediaEpisode,
	})
	if err != nil || len(episodePage.Items) != 0 || episodePage.Pagination.Total != 0 || episodePage.Summary.Items != 0 || episodePage.Summary.Suggested != 0 || episodePage.Summary.LastScanAt.IsZero() {
		t.Fatalf("InventoryPage(unmatched episodes) = %#v, %v", episodePage, err)
	}
	groupedResult := inventory.MatchResult{Decisions: []inventory.Decision{
		{ServerItemID: "source-1", CanonicalID: "canonical-arrival", Status: inventory.MatchAutomatic, Reason: "test"},
		{ServerItemID: "source-2", CanonicalID: "canonical-arrival", Status: inventory.MatchAutomatic, Reason: "test"},
	}}
	if err := store.ReplaceMatchResults(context.Background(), groupedResult); err != nil {
		t.Fatalf("ReplaceMatchResults(grouped) error = %v", err)
	}
	matchedPage, err := store.InventoryPage(context.Background(), inventory.PageRequest{View: inventory.PageViewMatched})
	if err != nil || len(matchedPage.Groups) != 1 || len(matchedPage.Groups[0].Copies) != 2 || matchedPage.Pagination.Total != 1 || matchedPage.Summary.Matched != 1 || matchedPage.Summary.MatchedCopies != 2 {
		t.Fatalf("InventoryPage(matched groups) = %#v, %v", matchedPage, err)
	}
	searchedMatchedPage, err := store.InventoryPage(context.Background(), inventory.PageRequest{View: inventory.PageViewMatched, Query: "contact"})
	if err != nil || len(searchedMatchedPage.Groups) != 1 || len(searchedMatchedPage.Groups[0].Copies) != 2 || searchedMatchedPage.Pagination.Total != 1 {
		t.Fatalf("InventoryPage(matched search) = %#v, %v", searchedMatchedPage, err)
	}
	if err := store.ReplaceMatchResults(context.Background(), result); err != nil {
		t.Fatalf("ReplaceMatchResults(restore) error = %v", err)
	}
	pendingItems := append(append([]inventory.AccountItem{}, items...), inventory.AccountItem{
		ID: "source-pending", PersonID: personOne.ID, RemoteAccountID: accountOne.ID, LibraryID: "library-1",
		ConnectionID: connection.ID, ProviderKind: providers.Jellyfin, RemoteID: "movie-pending",
		MediaType: providers.MediaMovie, Title: "Pending scan item", NormalizedTitle: "pending scan item", ScannedAt: now,
	})
	if err := store.ReplaceInventory(context.Background(), accountOne.ID, "library-1", pendingItems); err != nil {
		t.Fatalf("ReplaceInventory(pending match) error = %v", err)
	}
	pendingPage, err := store.InventoryPage(context.Background(), inventory.PageRequest{View: inventory.PageViewAll})
	if err != nil || pendingPage.Summary.Items != pendingPage.Pagination.Total || pendingPage.Summary.Copies != 2 {
		t.Fatalf("InventoryPage(pending match) = %#v, %v", pendingPage, err)
	}
	if err := store.ReplaceInventory(context.Background(), accountOne.ID, "library-1", items); err != nil {
		t.Fatalf("ReplaceInventory(restore) error = %v", err)
	}
	candidate, found, err := store.MatchCandidate(context.Background(), "candidate-1")
	if err != nil || !found || candidate.Left == nil || candidate.Right == nil {
		t.Fatalf("MatchCandidate() = %#v, %t, %v", candidate, found, err)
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
		AccountItemID: storedItems[0].ID, RemoteAccountID: accountOne.ID, ProviderKind: providers.Jellyfin,
		EventKind: "observed", Playback: providers.Playback{Status: providers.PlaybackUnwatched},
		ObservedAt: now, Provenance: "test", Fingerprint: "fingerprint-1",
	}
	t.Run("preview rolls back earlier batches", func(t *testing.T) {
		observations := make([]syncdomain.Observation, 51)
		for index := range observations {
			observations[index] = observation
			observations[index].ID = fmt.Sprintf("rollback-observation-%d", index)
			observations[index].Fingerprint = fmt.Sprintf("rollback-fingerprint-%d", index)
		}
		observations[50].RemoteAccountID = "missing-account"
		if err := store.SaveSyncPreview(t.Context(), personOne.ID, accountOne.ID, plan, observations); err == nil {
			t.Fatal("preview with an invalid observation must fail")
		}
		for _, table := range []string{"sync_plans", "sync_mutations", "playback_observations"} {
			var count int
			if err := store.db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM "+table).Scan(&count); err != nil || count != 0 {
				t.Fatalf("failed preview left %d rows in %s: %v", count, table, err)
			}
		}
		var baseline sql.NullString
		query, args, err := store.builder.Select("baseline_account_id").From("people").Where("id = ?", personOne.ID).ToSql()
		if err != nil {
			t.Fatal(err)
		}
		if err := store.db.QueryRowContext(t.Context(), query, args...).Scan(&baseline); err != nil || baseline.Valid {
			t.Fatalf("failed preview changed the baseline: %v", err)
		}
	})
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
	if err != nil || len(syncView.Plans) != 1 || syncView.Plans[0].Status != syncdomain.PlanApplied ||
		syncView.Plans[0].MutationCount != 1 || len(syncView.Plans[0].Mutations) != 0 || len(syncView.Observations) != 1 {
		t.Fatalf("SyncView() = %#v, %v", syncView, err)
	}
	t.Run("playback ordering and conflict lookup", func(t *testing.T) {
		action := observation
		action.ID, action.Fingerprint = "precise-action", "precise-action"
		action.ExplicitAction = true
		action.ObservedAt = now.Add(100 * time.Nanosecond)
		if _, err := store.RecordObservation(t.Context(), action); err != nil {
			t.Fatal(err)
		}
		outbound := action
		outbound.ID, outbound.Fingerprint, outbound.EventKind = "precise-outbound", "precise-outbound", "outbound"
		outbound.ExplicitAction = false
		outbound.Playback.Status = providers.PlaybackWatched
		outbound.ObservedAt = now.Add(200 * time.Nanosecond)
		if _, err := store.RecordObservation(t.Context(), outbound); err != nil {
			t.Fatal(err)
		}
		latest, err := store.LatestObservedBySource(t.Context())
		if err != nil || !latest[action.AccountItemID].ObservedAt.Equal(action.ObservedAt) {
			t.Fatalf("observation precision lost: %+v, %v", latest, err)
		}
		for _, test := range []struct {
			since time.Time
			want  bool
		}{{action.ObservedAt, true}, {now.Add(300 * time.Nanosecond), false}} {
			matched, err := store.RecentOutboundMatch(t.Context(), action.AccountItemID, outbound.Playback, test.since)
			if err != nil || matched != test.want {
				t.Fatalf("echo since %s = %t, %v", test.since, matched, err)
			}
		}
		explicit, err := store.LatestExplicitObservations(t.Context(), action.PersonID, action.CanonicalID, 12)
		if err != nil || len(explicit) != 0 {
			t.Fatalf("superseded action still competes: %+v, %v", explicit, err)
		}
		action.ID, action.Fingerprint, action.ObservedAt = "new-action", "new-action", now.Add(300*time.Nanosecond)
		if _, err := store.RecordObservation(t.Context(), action); err != nil {
			t.Fatal(err)
		}
		explicit, err = store.LatestExplicitObservations(t.Context(), action.PersonID, action.CanonicalID, 12)
		if err != nil || len(explicit) != 1 || explicit[0].ID != action.ID {
			t.Fatalf("new action missing: %+v, %v", explicit, err)
		}
		conflict := syncdomain.Conflict{ID: "lookup-conflict", PersonID: action.PersonID, CanonicalID: action.CanonicalID, Left: observation, Right: action, CreatedAt: now}
		if err := store.CreatePlaybackConflict(t.Context(), conflict); err != nil {
			t.Fatal(err)
		}
		open, err := store.OpenPlaybackConflict(t.Context(), action.PersonID, action.CanonicalID)
		if err != nil || open.ID != conflict.ID {
			t.Fatalf("open conflict lookup = %+v, %v", open, err)
		}
	})
	if err := store.UpdateLibraryEnabled(context.Background(), connection.ID, "library-1", false); err != nil {
		t.Fatalf("UpdateLibraryEnabled() error = %v", err)
	}
	storedConnections, err = store.ListConnections(context.Background())
	if err != nil || storedConnections[0].Libraries[0].Enabled {
		t.Fatalf("ListConnections() after library exclusion = %#v, %v", storedConnections, err)
	}
	storedItems, err = store.ListAccountItems(context.Background())
	if err != nil || len(storedItems) != 0 {
		t.Fatalf("ListAccountItems() after library exclusion = %#v, %v", storedItems, err)
	}
}
