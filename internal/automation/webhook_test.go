package automation

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/nuxencs/seigo/internal/logging"
	syncdomain "github.com/nuxencs/seigo/internal/sync"
	"github.com/rs/zerolog"
)

func TestProgressBatchFollowsCadenceAndStopFlushesLatestItem(t *testing.T) {
	service := NewService(newTestRepository(), nil, nil, nil, zerolog.Nop())
	service.runGate <- struct{}{}
	t.Cleanup(service.cancelProgress)
	now := time.Now()
	service.now = func() time.Time { return now }
	progress := parseWebhook("plex", "application/json", []byte(`{"event":"media.resume","Account":{"title":"Alex"},"Metadata":{"ratingKey":"episode","type":"episode"}}`))
	service.queueWebhook(progress)
	key := progress.request.hints[0]
	batch := service.progress[key]
	if batch == nil || service.pendingRequest != nil || progressDelay(batch) != time.Minute {
		t.Fatal("first progress event should wait for a batch")
	}
	now = now.Add(23 * time.Second)
	service.queueWebhook(progress)
	if delay := progressDelay(batch); delay != 46*time.Second {
		t.Fatalf("batch delay = %s, want twice the observed 23-second cadence", delay)
	}
	stop := parseWebhook("plex", "application/json", []byte(`{"event":"media.stop","Account":{"title":"Alex"},"Metadata":{"ratingKey":"episode","type":"episode"}}`))
	service.queueWebhook(stop)
	if len(service.progress) != 0 || service.pendingRequest == nil || service.pendingRequest.events != 3 || len(service.pendingRequest.hints) != 1 {
		t.Fatalf("stop did not flush the three events as one targeted request: %+v", service.pendingRequest)
	}
	service.flushProgress(key, batch)
	if service.pendingRequest.events != 3 {
		t.Fatal("a cancelled timer duplicated the stop request")
	}
}

func TestProgressBatchDelayIsBounded(t *testing.T) {
	for _, test := range []struct{ gap, want time.Duration }{
		{time.Second, 30 * time.Second}, {23 * time.Second, 46 * time.Second}, {time.Minute, 2 * time.Minute}, {10 * time.Minute, 2 * time.Minute},
	} {
		batch := &progressBatch{first: time.Unix(1000, 0), last: time.Unix(1000, 0).Add(test.gap), request: reconcileRequest{events: 2}}
		if got := progressDelay(batch); got != test.want {
			t.Errorf("gap %s: %s, want %s", test.gap, got, test.want)
		}
	}
}

func TestProgressTimerStartsRunAndCancellationDropsQueuedEvents(t *testing.T) {
	reconciler := &blockingReconciler{started: make(chan struct{}, 1), release: make(chan struct{})}
	service := NewService(newTestRepository(), reconciler, nil, nil, zerolog.Nop())
	service.lifecycleCtx = t.Context()
	t.Cleanup(service.cancelProgress)
	progress := parseWebhook("jellyfin", "application/json", []byte(`{"NotificationType":"PlaybackProgress","UserId":"alex","ItemId":"episode","ItemType":"Episode"}`))
	service.queueWebhook(progress)
	service.progressMu.Lock()
	service.progress[progress.request.hints[0]].timer.Reset(time.Millisecond)
	service.progressMu.Unlock()
	select {
	case <-reconciler.started:
	case <-time.After(time.Second):
		t.Fatal("progress timer did not start reconciliation")
	}
	service.queueWebhook(progress)
	service.cancelProgress()
	service.progressMu.Lock()
	defer service.progressMu.Unlock()
	if len(service.progress) != 0 {
		t.Fatal("cancel retained progress timers")
	}
}

func TestWebhookEventRouting(t *testing.T) {
	for _, test := range []struct {
		payload           string
		progress, ignored bool
	}{
		{`{"event":"media.play"}`, true, false},
		{`{"event":"media.resume"}`, true, false},
		{`{"event":"media.pause"}`, false, false},
		{`{"event":"media.stop"}`, false, false},
		{`{"event":"media.scrobble"}`, false, false},
		{`{"event":"media.rate"}`, false, true},
		{`{"NotificationType":"PlaybackProgress"}`, true, false},
		{`{"NotificationType":"PlaybackStop"}`, false, false},
		{`{"NotificationType":"UserDataSaved","SaveReason":"PlaybackProgress"}`, true, false},
		{`{"NotificationType":"UserDataSaved","SaveReason":"TogglePlayed"}`, false, false},
		{`{"event":"library.new"}`, false, false},
	} {
		event := parseWebhook("connection", "application/json", []byte(test.payload))
		if event.progress != test.progress || event.ignored != test.ignored {
			t.Errorf("%s: %+v", test.payload, event)
		}
	}
}

type loggingReconciler struct{ logger zerolog.Logger }

func (reconciler loggingReconciler) Reconcile(ctx context.Context) (syncdomain.ReconcileReport, error) {
	logger := logging.FromContext(ctx, reconciler.logger)
	logger.Info().Msg("nested reconciliation")
	return syncdomain.ReconcileReport{ScanMode: "full", NewConflicts: 1, ExistingConflicts: 2, ResolvedConflicts: 3, Conflicts: 3}, nil
}

func TestAutomationLogsRunContextAndSeparateConflictCounts(t *testing.T) {
	var output bytes.Buffer
	logger := zerolog.New(&output)
	service := NewService(newTestRepository(), loggingReconciler{logger: logger}, nil, nil, logger)
	run, err := service.Run(t.Context(), TriggerPoll)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSpace(output.String()), "\n") {
		if !strings.Contains(line, `"run_id":"`+run.ID+`"`) {
			t.Fatalf("missing correlation: %s", line)
		}
	}
	for _, field := range []string{`"scan_mode":"full"`, `"new_conflicts":1`, `"existing_conflicts":2`, `"resolved_conflicts":3`} {
		if !strings.Contains(output.String(), field) {
			t.Fatalf("missing %s: %s", field, output.String())
		}
	}
}
