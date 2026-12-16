package automation

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nuxencs/seigo/internal/inventory"
	"github.com/nuxencs/seigo/internal/secrets"
	syncdomain "github.com/nuxencs/seigo/internal/sync"
	"github.com/rs/zerolog"
)

type testRepository struct {
	mu            sync.Mutex
	settings      Settings
	notifications NotificationSettings
	runs          []Run
}

func newTestRepository() *testRepository {
	return &testRepository{
		settings:      Settings{PollInterval: DefaultPollInterval, ReconcileInterval: DefaultReconcileInterval},
		notifications: NotificationSettings{FailureThreshold: 3},
	}
}

func (repository *testRepository) AutomationSettings(context.Context) (Settings, error) {
	return repository.settings, nil
}

func (repository *testRepository) SaveAutomationSettings(_ context.Context, settings Settings) error {
	repository.settings = settings
	return nil
}

func (repository *testRepository) CreateAutomationRun(_ context.Context, run Run) error {
	repository.mu.Lock()
	defer repository.mu.Unlock()
	repository.runs = append([]Run{run}, repository.runs...)
	return nil
}

func (repository *testRepository) CompleteAutomationRun(_ context.Context, run Run) error {
	repository.mu.Lock()
	defer repository.mu.Unlock()
	for index := range repository.runs {
		if repository.runs[index].ID == run.ID {
			repository.runs[index] = run
			return nil
		}
	}
	return errors.New("run not found")
}

func (repository *testRepository) ListAutomationRuns(context.Context, int) ([]Run, error) {
	repository.mu.Lock()
	defer repository.mu.Unlock()
	return append([]Run(nil), repository.runs...), nil
}

func (repository *testRepository) ListAutomationRunsByState(_ context.Context, states []string, limit int) ([]Run, error) {
	repository.mu.Lock()
	defer repository.mu.Unlock()
	allowed := make(map[string]bool, len(states))
	for _, state := range states {
		allowed[state] = true
	}
	result := make([]Run, 0, min(limit, len(repository.runs)))
	for _, run := range repository.runs {
		if allowed[run.State] {
			result = append(result, run)
		}
		if len(result) == limit {
			break
		}
	}
	return result, nil
}

func (*testRepository) RecoverAutomationRuns(context.Context, time.Time) error { return nil }
func (*testRepository) WebhookCredential(context.Context, string) (WebhookCredential, error) {
	return WebhookCredential{}, errors.New("not found")
}
func (*testRepository) SaveWebhookCredential(context.Context, WebhookCredential) error { return nil }
func (*testRepository) ListWebhookCredentials(context.Context) ([]WebhookCredential, error) {
	return nil, nil
}

func (repository *testRepository) NotificationSettings(context.Context) (NotificationSettings, error) {
	return repository.notifications, nil
}

func (repository *testRepository) SaveNotificationSettings(_ context.Context, settings NotificationSettings) error {
	repository.notifications = settings
	return nil
}

type blockingReconciler struct {
	started chan struct{}
	release chan struct{}
}

func (reconciler *blockingReconciler) Reconcile(ctx context.Context) (syncdomain.ReconcileReport, error) {
	reconciler.started <- struct{}{}
	select {
	case <-ctx.Done():
		return syncdomain.ReconcileReport{}, ctx.Err()
	case <-reconciler.release:
		return syncdomain.ReconcileReport{}, nil
	}
}

type resultReconciler struct {
	report syncdomain.ReconcileReport
}

func (reconciler resultReconciler) Reconcile(context.Context) (syncdomain.ReconcileReport, error) {
	return reconciler.report, nil
}

func TestStartChecksImmediatelyAndKeepsOnePendingTrigger(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	repository := newTestRepository()
	reconciler := &blockingReconciler{started: make(chan struct{}, 2), release: make(chan struct{}, 2)}
	service := NewService(repository, reconciler, nil, nil, zerolog.Nop())

	if err := service.Start(ctx); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	select {
	case <-reconciler.started:
	case <-time.After(time.Second):
		t.Fatal("startup check did not start")
	}
	if !service.Trigger(TriggerWebhook) {
		t.Fatal("first trigger while running was not queued")
	}
	if service.Trigger(TriggerPoll) {
		t.Fatal("second trigger while one was pending was not coalesced")
	}
	reconciler.release <- struct{}{}
	select {
	case <-reconciler.started:
	case <-time.After(time.Second):
		t.Fatal("queued check did not start")
	}
	reconciler.release <- struct{}{}

	deadline := time.Now().Add(time.Second)
	for {
		runs, _ := repository.ListAutomationRuns(ctx, 10)
		if len(runs) == 2 && runs[0].State == "completed" && runs[1].State == "completed" {
			if runs[0].Trigger != TriggerWebhook || runs[1].Trigger != TriggerStartup {
				t.Fatalf("run order = %#v", runs)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("runs did not complete: %#v", runs)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestParsePlexPlaybackRefreshHint(t *testing.T) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormField("payload")
	if err != nil {
		t.Fatalf("CreateFormField() error = %v", err)
	}
	_, _ = part.Write([]byte(`{"event":"media.scrobble","Account":{"title":"Alex"},"Metadata":{"ratingKey":"episode-1","type":"episode"}}`))
	if err := writer.Close(); err != nil {
		t.Fatalf("multipart Close() error = %v", err)
	}
	event := parseWebhook("connection-1", writer.FormDataContentType(), body.Bytes())
	hint := event.request.hints[0]
	if hint.ConnectionID != "connection-1" || hint.AccountName != "Alex" || hint.RemoteItemID != "episode-1" {
		t.Fatalf("Plex hint = %#v", hint)
	}
}

func TestParseMediaBrowserPlaybackRefreshHint(t *testing.T) {
	payload := []byte(`{"NotificationType":"PlaybackProgress","UserId":"user-1","ItemId":"movie-1","ItemType":"Movie"}`)
	event := parseWebhook("connection-1", "application/json", payload)
	hint := event.request.hints[0]
	if hint.AccountRemoteID != "user-1" || hint.RemoteItemID != "movie-1" {
		t.Fatalf("MediaBrowser hint = %#v", hint)
	}
	if event := parseWebhook("connection-1", "application/json", []byte(`{"event":"library.new","Account":{"title":"Alex"},"Metadata":{"ratingKey":"movie-2","type":"movie"}}`)); len(event.request.hints) > 0 {
		t.Fatal("library event was treated as a playback refresh")
	}
}

func TestPendingWebhookHintsCoalesceByItem(t *testing.T) {
	service := &Service{runGate: make(chan struct{}, 1)}
	service.runGate <- struct{}{}
	first := syncdomain.PlaybackRefreshHint{ConnectionID: "connection-1", AccountRemoteID: "user-1", RemoteItemID: "movie-1"}
	if !service.trigger(reconcileRequest{trigger: TriggerWebhook, hints: []syncdomain.PlaybackRefreshHint{first}}) {
		t.Fatal("first pending hint was not accepted")
	}
	duplicate := first
	if service.trigger(reconcileRequest{trigger: TriggerWebhook, hints: []syncdomain.PlaybackRefreshHint{duplicate}}) {
		t.Fatal("duplicate pending hint was reported as a second queued run")
	}
	if service.pendingRequest == nil || len(service.pendingRequest.hints) != 1 {
		t.Fatal("duplicate item hints did not retain targeted reconciliation")
	}
	different := first
	different.RemoteItemID = "movie-2"
	if service.trigger(reconcileRequest{trigger: TriggerWebhook, hints: []syncdomain.PlaybackRefreshHint{different}}) {
		t.Fatal("different pending hint was reported as a second queued run")
	}
	if service.pendingRequest == nil || len(service.pendingRequest.hints) != 2 {
		t.Fatal("different item hints did not stay in a targeted batch")
	}
}

func TestPartialFailureProducesDegradedStatus(t *testing.T) {
	repository := newTestRepository()
	var logs bytes.Buffer
	service := NewService(repository, resultReconciler{report: syncdomain.ReconcileReport{
		Failed: 1,
		Issues: []inventory.ScanIssue{{ConnectionName: "Jellyfin", Message: "server is offline"}},
	}}, nil, nil, zerolog.New(&logs))

	run, err := service.Run(context.Background(), TriggerManual)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if run.State != "degraded" || run.ErrorMessage != "Jellyfin: server is offline" {
		t.Fatalf("Run() = %#v", run)
	}
	status, err := service.Status(context.Background())
	if err != nil {
		t.Fatalf("Status() error = %v", err)
	}
	if status.State != "degraded" || status.Failed != 1 || status.LastSuccessAt == nil {
		t.Fatalf("Status() = %#v", status)
	}
	if output := logs.String(); !strings.Contains(output, `"message":"automated synchronization started"`) ||
		!strings.Contains(output, `"message":"automated synchronization completed"`) ||
		!strings.Contains(output, `"state":"degraded"`) ||
		!strings.Contains(output, `"error_message":"Jellyfin: server is offline"`) {
		t.Fatalf("automation lifecycle logs = %q", output)
	}
}

func TestProblemNotificationUsesConfiguredThreshold(t *testing.T) {
	deliveries := make(chan Notification, 1)
	webhook := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var notification Notification
		if err := json.UnmarshalRead(request.Body, &notification); err != nil {
			http.Error(writer, err.Error(), http.StatusBadRequest)
			return
		}
		deliveries <- notification
		writer.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(webhook.Close)

	secretManager, err := secrets.New(bytes.Repeat([]byte{0x42}, 32))
	if err != nil {
		t.Fatalf("secrets.New() error = %v", err)
	}
	encryptedURL, err := secretManager.Seal(webhook.URL, notificationPurpose)
	if err != nil {
		t.Fatalf("Seal() error = %v", err)
	}
	repository := newTestRepository()
	repository.notifications = NotificationSettings{
		Enabled: true, EncryptedWebhookURL: encryptedURL, FailureThreshold: 1,
	}
	service := NewService(repository, resultReconciler{report: syncdomain.ReconcileReport{
		Failed: 1, Issues: []inventory.ScanIssue{{ConnectionName: "Plex", Message: "server is offline"}},
	}}, nil, secretManager, zerolog.Nop())
	ctx, cancel := context.WithCancel(context.Background())
	service.lifecycleCtx = ctx
	t.Cleanup(cancel)

	if _, err := service.Run(ctx, TriggerManual); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	select {
	case notification := <-deliveries:
		if notification.Event != "sync_problem" || notification.Failed != 1 {
			t.Fatalf("notification = %#v", notification)
		}
	case <-time.After(time.Second):
		t.Fatal("problem notification was not delivered")
	}
}

type pollTrackingReconciler struct {
	fullCalls int
	pollCalls int
}

func (reconciler *pollTrackingReconciler) Reconcile(context.Context) (syncdomain.ReconcileReport, error) {
	reconciler.fullCalls++
	return syncdomain.ReconcileReport{ScanMode: "full"}, nil
}

func (reconciler *pollTrackingReconciler) ReconcilePoll(context.Context) (syncdomain.ReconcileReport, error) {
	reconciler.pollCalls++
	return syncdomain.ReconcileReport{ScanMode: "poll"}, nil
}

func TestTriggerPollUsesPollReconcilerAndUpgradesWhenMergedWithReconcile(t *testing.T) {
	repository := newTestRepository()
	reconciler := &pollTrackingReconciler{}
	service := NewService(repository, reconciler, nil, nil, zerolog.Nop())

	pollRun, err := service.Run(context.Background(), TriggerPoll)
	if err != nil || pollRun.Context.ScanMode != "poll" || reconciler.pollCalls != 1 || reconciler.fullCalls != 0 {
		t.Fatalf("Run(TriggerPoll) = %+v, err=%v, calls=(poll:%d full:%d)", pollRun, err, reconciler.pollCalls, reconciler.fullCalls)
	}

	reconcileRun, err := service.Run(context.Background(), TriggerReconcile)
	if err != nil || reconcileRun.Context.ScanMode != "full" || reconciler.fullCalls != 1 {
		t.Fatalf("Run(TriggerReconcile) = %+v, err=%v, calls=(poll:%d full:%d)", reconcileRun, err, reconciler.pollCalls, reconciler.fullCalls)
	}

	// Merging a full reconcile into a pending poll must upgrade to TriggerReconcile.
	pending := &reconcileRequest{trigger: TriggerPoll}
	mergeRequests(pending, reconcileRequest{trigger: TriggerReconcile})
	if pending.trigger != TriggerReconcile {
		t.Fatalf("merged trigger = %q, want %q", pending.trigger, TriggerReconcile)
	}
}
