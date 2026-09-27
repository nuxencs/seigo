package automation

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/nuxencs/seigo/internal/secrets"
	syncdomain "github.com/nuxencs/seigo/internal/sync"
	"github.com/rs/zerolog"
)

type webhookRepository struct {
	*testRepository
	credential WebhookCredential
}

func (repository webhookRepository) WebhookCredential(context.Context, string) (WebhookCredential, error) {
	return repository.credential, nil
}

type filteredReconciler struct{ resultReconciler }

func (filteredReconciler) WebhookEligible(context.Context, syncdomain.PlaybackRefreshHint) (bool, error) {
	return false, nil
}

func TestIneligibleWebhookDoesNotQueueOrCreateRun(t *testing.T) {
	manager, err := secrets.LoadOrCreate(filepath.Join(t.TempDir(), "key"))
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := manager.Seal("test-credential", webhookPurpose("server"))
	if err != nil {
		t.Fatal(err)
	}
	repository := webhookRepository{newTestRepository(), WebhookCredential{EncryptedSecret: sealed}}
	service := NewService(repository, filteredReconciler{}, nil, manager, zerolog.Nop())
	service.runGate <- struct{}{}
	t.Cleanup(service.cancelProgress)
	for _, payload := range []string{
		`{"event":"media.stop","Account":{"title":"Alex"},"Metadata":{"ratingKey":"1","type":"movie"}}`,
		`{"NotificationType":"PlaybackProgress","UserId":"alex","ItemId":"1"}`,
		`{"NotificationType":"PlaybackStop","UserId":"alex"}`,
	} {
		if err := service.AcceptWebhook(t.Context(), "server", "test-credential", "application/json", []byte(payload)); err != nil {
			t.Fatal(err)
		}
	}
	if service.pendingRequest != nil || len(service.progress) != 0 {
		t.Fatal("ineligible account queued a synchronization check")
	}
	runs, _ := repository.ListAutomationRuns(t.Context(), 10)
	if len(runs) != 0 {
		t.Fatal("ineligible account created activity")
	}
}

func TestRunRetainsContext(t *testing.T) {
	repository := newTestRepository()
	service := NewService(repository, resultReconciler{report: syncdomain.ReconcileReport{ScanMode: "full", FallbackReason: "item_not_in_inventory", NewConflicts: 1}}, nil, nil, zerolog.Nop())
	run, err := service.runAcquired(t.Context(), reconcileRequest{trigger: TriggerWebhook, connectionID: "server", eventName: "media.stop", events: 2})
	if err != nil {
		t.Fatal(err)
	}
	if run.Context.Event != "media.stop" || run.Context.WebhookEvents != 2 || run.Context.ScanMode != "full" || run.Context.FallbackReason != "item_not_in_inventory" || run.Context.NewConflicts != 1 {
		t.Fatalf("lost run context: %+v", run.Context)
	}
}

func TestWebhookTitleSurvivesBatching(t *testing.T) {
	event := parseWebhook("server", "application/json", []byte(`{"event":"media.stop","Account":{"title":"Alex"},"Metadata":{"ratingKey":"1","type":"episode","title":"Pilot","grandparentTitle":"Example series","parentIndex":1,"index":2}}`))
	pending := reconcileRequest{trigger: TriggerWebhook}
	mergeRequests(&pending, event.request)
	if pending.itemTitles[event.request.hints[0]] != "Example series S01E02 - Pilot" {
		t.Fatalf("lost title: %+v", pending.itemTitles)
	}
}
