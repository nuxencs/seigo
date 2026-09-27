package sync_test

import (
	"testing"
	"time"

	"github.com/nuxencs/seigo/internal/providers"
	syncdomain "github.com/nuxencs/seigo/internal/sync"
)

func TestConflictResolutionUsesCurrentSelectedAccountPlayback(t *testing.T) {
	for _, scanned := range []bool{false, true} {
		t.Run(map[bool]string{false: "provider advanced", true: "scan advanced"}[scanned], func(t *testing.T) {
			fixture, conflict, selected, at := newPlaybackConflict(t)
			ctx := t.Context()
			fixture.adapter.setState(fixture.baseline.BaseURL, providers.Playback{Status: providers.PlaybackWatched, DurationMS: 6_960_000, LastPlayedAt: at.Add(time.Minute)})
			if scanned {
				if report, err := fixture.service.Reconcile(ctx); err != nil || report.ResolvedConflicts != 1 {
					t.Fatalf("advance did not clear conflict: %+v, %v", report, err)
				}
			}
			if !scanned {
				if _, err := fixture.service.ResolveConflict(ctx, conflict.ID, selected.ID); err != nil {
					t.Fatal(err)
				}
			}
			fixture.adapter.mu.Lock()
			got := fixture.adapter.states[fixture.destination.BaseURL]
			fixture.adapter.mu.Unlock()
			if got.Status != providers.PlaybackWatched {
				t.Fatalf("resolved destination = %+v, want current watched state, not stale conflict progress", got)
			}
			report, err := fixture.service.ReconcileWebhook(ctx, syncdomain.PlaybackRefreshHint{ConnectionID: fixture.baseline.ID, AccountRemoteID: "alex", RemoteItemID: "arrival"})
			if err != nil || report.Conflicts != 0 {
				t.Fatalf("reconcile after resolution: %+v, %v", report, err)
			}
		})
	}
}

func TestWebhookThenPollDoesNotTreatOutboundProgressAsNewAction(t *testing.T) {
	fixture := newAccountDirectionFixture(t)
	ctx := t.Context()
	plan, err := fixture.service.Preview(ctx, fixture.person.ID, fixture.baseline.Accounts[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.service.Apply(ctx, plan.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.service.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	at := time.Now().UTC().Add(-10 * time.Minute)
	for index, step := range []struct {
		connectionID, endpoint string
		position               int64
		at                     time.Time
	}{
		{fixture.baseline.ID, fixture.baseline.BaseURL, 300_000, at},
		{fixture.destination.ID, fixture.destination.BaseURL, 600_000, at.Add(3 * time.Minute)},
		{fixture.destination.ID, fixture.destination.BaseURL, 900_000, at.Add(4 * time.Minute)},
	} {
		fixture.adapter.setState(step.endpoint, providers.Playback{Status: providers.PlaybackInProgress, PositionMS: step.position, DurationMS: 6_960_000, LastPlayedAt: step.at})
		report, err := fixture.service.ReconcileWebhook(ctx, syncdomain.PlaybackRefreshHint{ConnectionID: step.connectionID, AccountRemoteID: "alex", RemoteItemID: "arrival"})
		if err != nil || report.Conflicts != 0 || report.Writes != 1 {
			t.Fatalf("progress webhook %d: %+v, %v; want one write and no false conflict", index, report, err)
		}
		report, err = fixture.service.Reconcile(ctx)
		if err != nil || report.Conflicts != 0 || report.Writes != 0 {
			t.Fatalf("poll after webhook %d: %+v, %v", index, report, err)
		}
	}
}

func TestDelayedPollRecognizesOutboundEchoAfterTenMinutes(t *testing.T) {
	fixture := newAccountDirectionFixture(t)
	ctx := t.Context()
	at := time.Now().UTC().Add(-20 * time.Minute)
	if err := fixture.store.MarkPersonInitialized(ctx, fixture.person.ID, at); err != nil {
		t.Fatal(err)
	}
	view, err := fixture.inventory.PlaybackView(ctx, fixture.person.ID)
	if err != nil {
		t.Fatal(err)
	}
	progress := providers.Playback{Status: providers.PlaybackInProgress, PositionMS: 300_000, LastPlayedAt: at}
	for _, item := range view.Items {
		observation := syncdomain.Observation{
			ID: "prior-" + item.ID, Fingerprint: "prior-" + item.ID, PersonID: item.PersonID, CanonicalID: item.CanonicalID,
			AccountItemID: item.ID, RemoteAccountID: item.RemoteAccountID, ProviderKind: item.ProviderKind, EventKind: "observed", Playback: item.Playback, ObservedAt: at, ActionAt: at,
		}
		if item.RemoteAccountID == fixture.baseline.Accounts[0].ID {
			observation.Playback = progress
			observation.ExplicitAction = true
		}
		if _, err := fixture.store.RecordObservation(ctx, observation); err != nil {
			t.Fatal(err)
		}
		if item.RemoteAccountID == fixture.destination.Accounts[0].ID {
			observation.ID, observation.Fingerprint, observation.EventKind = "outbound", "outbound", "outbound"
			observation.Playback, observation.ObservedAt = progress, at.Add(time.Minute)
			if _, err := fixture.store.RecordObservation(ctx, observation); err != nil {
				t.Fatal(err)
			}
		}
	}
	fixture.adapter.setState(fixture.baseline.BaseURL, progress)
	fixture.adapter.setState(fixture.destination.BaseURL, progress)
	report, err := fixture.service.Reconcile(ctx)
	if err != nil || report.Conflicts != 0 || report.Writes != 0 {
		t.Fatalf("delayed poll: %+v, %v", report, err)
	}
	latest, err := fixture.store.LatestObservedBySource(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, observation := range latest {
		if observation.RemoteAccountID == fixture.destination.Accounts[0].ID && (observation.ExplicitAction || observation.Provenance != "confirmed outbound echo") {
			t.Fatalf("delayed sync write became a user action: %+v", observation)
		}
	}
}

func TestAutoConflictResolutionChecksLivePeerBeforeWriting(t *testing.T) {
	fixture, conflict, _, at := newPlaybackConflict(t)
	fixture.adapter.setState(fixture.baseline.BaseURL, providers.Playback{Status: providers.PlaybackWatched, LastPlayedAt: at.Add(time.Minute)})
	// Only the source webhook has arrived, while the peer has independently changed.
	fixture.adapter.setState(fixture.destination.BaseURL, providers.Playback{Status: providers.PlaybackInProgress, PositionMS: 600_000, LastPlayedAt: at.Add(time.Minute)})
	writes := fixture.adapter.writes.Load()
	report, err := fixture.service.ReconcileWebhook(t.Context(), syncdomain.PlaybackRefreshHint{ConnectionID: fixture.baseline.ID, AccountRemoteID: "alex", RemoteItemID: "arrival"})
	if err != nil || report.Conflicts != 1 || report.ResolvedConflicts != 0 || fixture.adapter.writes.Load() != writes {
		t.Fatalf("new competing peer state was overwritten: %+v, %v", report, err)
	}
	stored, err := fixture.store.PlaybackConflict(t.Context(), conflict.ID)
	if err != nil || stored.Status != "open" {
		t.Fatalf("conflict = %+v, %v", stored, err)
	}
}

func TestTargetedBatchAvoidsFullScanAndReportsFallback(t *testing.T) {
	fixture := newAccountDirectionFixture(t)
	hints := []syncdomain.PlaybackRefreshHint{
		{ConnectionID: fixture.baseline.ID, AccountRemoteID: "alex", RemoteItemID: "arrival"},
		{ConnectionID: fixture.destination.ID, AccountRemoteID: "alex", RemoteItemID: "arrival"},
	}
	reads := fixture.adapter.reads.Load()
	report, err := fixture.service.ReconcileWebhooks(t.Context(), hints)
	if err != nil || report.ScanMode != "targeted" || fixture.adapter.reads.Load() != reads {
		t.Fatalf("batch caused a full inventory scan: %+v, %v", report, err)
	}
	hints[1].AccountRemoteID = "unknown"
	report, err = fixture.service.ReconcileWebhooks(t.Context(), hints)
	if err != nil || report.ScanMode != "full" || report.FallbackReason != "account_not_found" || fixture.adapter.reads.Load() == reads {
		t.Fatalf("missing account fallback: %+v, %v", report, err)
	}
}

func newPlaybackConflict(t *testing.T) (accountDirectionFixture, syncdomain.Conflict, syncdomain.Observation, time.Time) {
	t.Helper()
	fixture := newAccountDirectionFixture(t)
	ctx := t.Context()
	plan, err := fixture.service.Preview(ctx, fixture.person.ID, fixture.baseline.Accounts[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.service.Apply(ctx, plan.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.service.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	at := time.Now().UTC().Add(time.Minute)
	fixture.adapter.setState(fixture.baseline.BaseURL, providers.Playback{Status: providers.PlaybackInProgress, PositionMS: 300_000, DurationMS: 6_960_000, LastPlayedAt: at})
	fixture.adapter.setState(fixture.destination.BaseURL, providers.Playback{Status: providers.PlaybackUnwatched, DurationMS: 6_960_000, LastPlayedAt: at})
	report, err := fixture.service.Reconcile(ctx)
	if err != nil || report.Conflicts != 1 {
		t.Fatalf("create conflict: %+v, %v", report, err)
	}
	view, err := fixture.service.View(ctx)
	if err != nil || len(view.Conflicts) != 1 {
		t.Fatalf("conflict view: %+v, %v", view, err)
	}
	conflict := view.Conflicts[0]
	selected := conflict.Left
	if selected.RemoteAccountID != fixture.baseline.Accounts[0].ID {
		selected = conflict.Right
	}
	return fixture, conflict, selected, at
}
