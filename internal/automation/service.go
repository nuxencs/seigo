package automation

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/nuxencs/seigo/internal/connections"
	"github.com/nuxencs/seigo/internal/id"
	"github.com/nuxencs/seigo/internal/inventory"
	"github.com/nuxencs/seigo/internal/secrets"
	syncdomain "github.com/nuxencs/seigo/internal/sync"
)

type Repository interface {
	AutomationSettings(context.Context) (Settings, error)
	SaveAutomationSettings(context.Context, Settings) error
	CreateAutomationRun(context.Context, Run) error
	CompleteAutomationRun(context.Context, Run) error
	ListAutomationRuns(context.Context, int) ([]Run, error)
	ListAutomationRunsByState(context.Context, []string, int) ([]Run, error)
	RecoverAutomationRuns(context.Context, time.Time) error
	WebhookCredential(context.Context, string) (WebhookCredential, error)
	SaveWebhookCredential(context.Context, WebhookCredential) error
	ListWebhookCredentials(context.Context) ([]WebhookCredential, error)
	NotificationSettings(context.Context) (NotificationSettings, error)
	SaveNotificationSettings(context.Context, NotificationSettings) error
}

type Reconciler interface {
	Reconcile(context.Context) (syncdomain.ReconcileReport, error)
}

type Service struct {
	repository       Repository
	reconciler       Reconciler
	connections      *connections.Service
	secrets          *secrets.Manager
	logger           *slog.Logger
	now              func() time.Time
	runGate          chan struct{}
	pendingTriggers  chan Trigger
	settingsChanged  chan struct{}
	startOnce        sync.Once
	lifecycleMu      sync.RWMutex
	lifecycleCtx     context.Context
	retryMu          sync.Mutex
	retryScheduled   bool
	failureCount     int
	notificationHTTP *http.Client
}

func NewService(
	repository Repository,
	reconciler Reconciler,
	connectionService *connections.Service,
	secretManager *secrets.Manager,
	logger *slog.Logger,
) *Service {
	return &Service{
		repository: repository, reconciler: reconciler, connections: connectionService, secrets: secretManager,
		logger: logger, now: time.Now, runGate: make(chan struct{}, 1), settingsChanged: make(chan struct{}, 1),
		pendingTriggers:  make(chan Trigger, 1),
		notificationHTTP: &http.Client{Timeout: 10 * time.Second},
	}
}

func (service *Service) Start(ctx context.Context) error {
	var startErr error
	service.startOnce.Do(func() {
		startErr = service.repository.RecoverAutomationRuns(ctx, service.now().UTC())
		if startErr == nil {
			service.lifecycleMu.Lock()
			service.lifecycleCtx = ctx
			service.lifecycleMu.Unlock()
			go service.schedule(ctx)
			service.Trigger(TriggerStartup)
		}
	})
	return startErr
}

func (service *Service) View(ctx context.Context) (View, error) {
	settings, err := service.repository.AutomationSettings(ctx)
	if err != nil {
		return View{}, err
	}
	runs, err := service.repository.ListAutomationRuns(ctx, 50)
	if err != nil {
		return View{}, err
	}
	credentials, err := service.repository.ListWebhookCredentials(ctx)
	if err != nil {
		return View{}, err
	}
	notifications, err := service.repository.NotificationSettings(ctx)
	if err != nil {
		return View{}, err
	}
	webhooks := make([]Webhook, 0, len(credentials))
	for _, credential := range credentials {
		secret, err := service.secrets.Open(credential.EncryptedSecret, webhookPurpose(credential.ConnectionID))
		if err != nil {
			return View{}, fmt.Errorf("open webhook credential: %w", err)
		}
		webhooks = append(webhooks, Webhook{
			ConnectionID: credential.ConnectionID,
			Path:         "/api/v1/webhooks/" + credential.ConnectionID + "/" + secret,
			CreatedAt:    credential.CreatedAt,
		})
	}
	return View{
		Settings: settings.Response(), Status: service.status(settings, runs),
		Notifications: notificationResponse(notifications), Runs: runs, Webhooks: webhooks,
	}, nil
}

func (service *Service) Status(ctx context.Context) (Status, error) {
	settings, err := service.repository.AutomationSettings(ctx)
	if err != nil {
		return Status{}, err
	}
	runs, err := service.repository.ListAutomationRuns(ctx, 50)
	if err != nil {
		return Status{}, err
	}
	return service.status(settings, runs), nil
}

func (service *Service) RecentRuns(ctx context.Context, limit int) ([]Run, error) {
	if limit <= 0 {
		return []Run{}, nil
	}
	return service.repository.ListAutomationRuns(ctx, limit)
}

func (service *Service) RecentProblemRuns(ctx context.Context, limit int) ([]Run, error) {
	if limit <= 0 {
		return []Run{}, nil
	}
	return service.repository.ListAutomationRunsByState(ctx, []string{"degraded", "failed"}, limit)
}

func (service *Service) UpdateSettings(ctx context.Context, settings Settings) (SettingsResponse, error) {
	if err := ValidateSettings(settings); err != nil {
		return SettingsResponse{}, err
	}
	settings.UpdatedAt = service.now().UTC()
	if err := service.repository.SaveAutomationSettings(ctx, settings); err != nil {
		return SettingsResponse{}, err
	}
	select {
	case service.settingsChanged <- struct{}{}:
	default:
	}
	return settings.Response(), nil
}

func (service *Service) UpdateNotifications(ctx context.Context, input NotificationSettingsInput) (NotificationSettingsResponse, error) {
	if input.FailureThreshold < 1 || input.FailureThreshold > 10 {
		return NotificationSettingsResponse{}, errors.New("notification threshold must be between 1 and 10 failed checks")
	}
	settings, err := service.repository.NotificationSettings(ctx)
	if err != nil {
		return NotificationSettingsResponse{}, err
	}
	webhookURL := strings.TrimSpace(input.WebhookURL)
	if webhookURL != "" {
		parsed, err := url.ParseRequestURI(webhookURL)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return NotificationSettingsResponse{}, errors.New("notification webhook must be a valid HTTP or HTTPS URL")
		}
		settings.EncryptedWebhookURL, err = service.secrets.Seal(webhookURL, notificationPurpose)
		if err != nil {
			return NotificationSettingsResponse{}, fmt.Errorf("seal notification webhook: %w", err)
		}
	} else if input.ClearWebhookURL {
		settings.EncryptedWebhookURL = nil
	}
	if input.Enabled && len(settings.EncryptedWebhookURL) == 0 {
		return NotificationSettingsResponse{}, errors.New("notification webhook is required when notifications are enabled")
	}
	settings.Enabled = input.Enabled
	settings.FailureThreshold = input.FailureThreshold
	settings.UpdatedAt = service.now().UTC()
	if err := service.repository.SaveNotificationSettings(ctx, settings); err != nil {
		return NotificationSettingsResponse{}, err
	}
	return notificationResponse(settings), nil
}

func (service *Service) EnsureWebhook(ctx context.Context, connectionID string, rotate bool) (Webhook, error) {
	items, err := service.connections.List(ctx)
	if err != nil {
		return Webhook{}, err
	}
	found := false
	for _, connection := range items {
		if connection.ID == connectionID {
			found = true
			break
		}
	}
	if !found {
		return Webhook{}, connections.ErrNotFound
	}
	if !rotate {
		if credential, credentialErr := service.repository.WebhookCredential(ctx, connectionID); credentialErr == nil {
			secret, openErr := service.secrets.Open(credential.EncryptedSecret, webhookPurpose(connectionID))
			if openErr != nil {
				return Webhook{}, openErr
			}
			return Webhook{ConnectionID: connectionID, Path: "/api/v1/webhooks/" + connectionID + "/" + secret, CreatedAt: credential.CreatedAt}, nil
		}
	}
	random := make([]byte, 24)
	if _, err := rand.Read(random); err != nil {
		return Webhook{}, fmt.Errorf("generate webhook credential: %w", err)
	}
	secret := base64.RawURLEncoding.EncodeToString(random)
	encrypted, err := service.secrets.Seal(secret, webhookPurpose(connectionID))
	if err != nil {
		return Webhook{}, err
	}
	credential := WebhookCredential{ConnectionID: connectionID, EncryptedSecret: encrypted, CreatedAt: service.now().UTC()}
	if err := service.repository.SaveWebhookCredential(ctx, credential); err != nil {
		return Webhook{}, err
	}
	return Webhook{ConnectionID: connectionID, Path: "/api/v1/webhooks/" + connectionID + "/" + secret, CreatedAt: credential.CreatedAt}, nil
}

func (service *Service) AcceptWebhook(ctx context.Context, connectionID, candidate string) error {
	credential, err := service.repository.WebhookCredential(ctx, connectionID)
	if err != nil {
		return ErrInvalidWebhook
	}
	expected, err := service.secrets.Open(credential.EncryptedSecret, webhookPurpose(connectionID))
	if err != nil {
		return ErrInvalidWebhook
	}
	if len(candidate) != len(expected) || subtle.ConstantTimeCompare([]byte(candidate), []byte(expected)) != 1 {
		return ErrInvalidWebhook
	}
	service.Trigger(TriggerWebhook)
	return nil
}

func (service *Service) Trigger(trigger Trigger) bool {
	if service.startTriggered(trigger) {
		return true
	}
	select {
	case service.pendingTriggers <- trigger:
		return true
	default:
		return false
	}
}

func (service *Service) startTriggered(trigger Trigger) bool {
	select {
	case service.runGate <- struct{}{}:
		ctx := service.runtimeContext()
		go func() {
			defer service.finishTriggered()
			if _, err := service.runAcquired(ctx, trigger); err != nil {
				service.logger.Warn("automated synchronization failed", "trigger", trigger, "error", err)
			}
		}()
		return true
	default:
		return false
	}
}

func (service *Service) finishTriggered() {
	<-service.runGate
	select {
	case trigger := <-service.pendingTriggers:
		if !service.startTriggered(trigger) {
			select {
			case service.pendingTriggers <- trigger:
			default:
			}
		}
	default:
	}
}

func (service *Service) Run(ctx context.Context, trigger Trigger) (Run, error) {
	select {
	case service.runGate <- struct{}{}:
		defer service.finishTriggered()
		return service.runAcquired(ctx, trigger)
	default:
		return Run{}, ErrRunInProgress
	}
}

func (service *Service) runAcquired(ctx context.Context, trigger Trigger) (Run, error) {
	previousRuns, err := service.repository.ListAutomationRuns(ctx, 20)
	if err != nil {
		return Run{}, err
	}
	runID, err := id.New()
	if err != nil {
		return Run{}, err
	}
	run := Run{ID: runID, Trigger: trigger, State: "running", StartedAt: service.now().UTC()}
	if err := service.repository.CreateAutomationRun(ctx, run); err != nil {
		return Run{}, err
	}
	report := syncdomain.ReconcileReport{}
	if trigger == TriggerStartup || trigger == TriggerReconcile {
		refreshIssues := service.refreshConnections(ctx)
		report.Failed += len(refreshIssues)
		report.Issues = append(report.Issues, refreshIssues...)
	}
	reconciled, reconcileErr := service.reconcileWithRetry(ctx)
	report.Observed += reconciled.Observed
	report.Writes += reconciled.Writes
	report.Active += reconciled.Active
	report.Failed += reconciled.Failed
	report.Conflicts += reconciled.Conflicts
	report.Issues = append(report.Issues, reconciled.Issues...)
	run.Observed = report.Observed
	run.Writes = report.Writes
	run.Active = report.Active
	run.Failed = report.Failed
	run.Conflicts = report.Conflicts
	completedAt := service.now().UTC()
	run.CompletedAt = &completedAt
	run.State = "completed"
	if reconcileErr != nil {
		run.State = "failed"
		run.ErrorMessage = reconcileErr.Error()
	} else if report.Failed > 0 {
		run.State = "degraded"
		run.ErrorMessage = summarizeIssues(report.Issues)
	}
	if err := service.repository.CompleteAutomationRun(ctx, run); err != nil {
		return run, err
	}
	notificationErr := service.notifyAfterRun(ctx, run, previousRuns)
	if notificationErr != nil {
		service.logger.Warn("send synchronization notification", "error", notificationErr)
		run.State = "degraded"
		if run.ErrorMessage != "" {
			run.ErrorMessage += "; "
		}
		run.ErrorMessage += "send notification: " + notificationErr.Error()
		if err := service.repository.CompleteAutomationRun(ctx, run); err != nil {
			return run, err
		}
	}
	service.updateRetry(reconcileErr != nil || report.Failed > 0 || notificationErr != nil)
	return run, reconcileErr
}

func (service *Service) refreshConnections(ctx context.Context) []inventory.ScanIssue {
	if service.connections == nil {
		return nil
	}
	items, err := service.connections.List(ctx)
	if err != nil {
		return []inventory.ScanIssue{{Message: fmt.Sprintf("list servers: %v", err)}}
	}
	issues := make([]inventory.ScanIssue, 0)
	for _, connection := range items {
		if _, err := service.connections.Refresh(ctx, connection.ID); err != nil {
			issues = append(issues, inventory.ScanIssue{
				ConnectionID: connection.ID, ConnectionName: connection.Name,
				Message: fmt.Sprintf("refresh %s server: %v", connection.Kind, err),
			})
		}
	}
	return issues
}

func summarizeIssues(issues []inventory.ScanIssue) string {
	if len(issues) == 0 {
		return "Synchronization completed with problems."
	}
	seen := make(map[string]bool, len(issues))
	messages := make([]string, 0, 3)
	for _, issue := range issues {
		message := issue.Message
		if issue.ConnectionName != "" {
			message = issue.ConnectionName + ": " + message
		}
		if seen[message] {
			continue
		}
		seen[message] = true
		messages = append(messages, message)
		if len(messages) == 3 {
			break
		}
	}
	if remaining := len(issues) - len(messages); remaining > 0 {
		messages = append(messages, fmt.Sprintf("%d more problems", remaining))
	}
	return strings.Join(messages, "; ")
}

func (service *Service) updateRetry(failed bool) {
	service.retryMu.Lock()
	if !failed {
		service.failureCount = 0
		service.retryMu.Unlock()
		return
	}
	service.failureCount++
	if service.retryScheduled {
		service.retryMu.Unlock()
		return
	}
	service.retryScheduled = true
	attempt := service.failureCount
	service.retryMu.Unlock()

	delays := []time.Duration{30 * time.Second, 2 * time.Minute, 10 * time.Minute, 30 * time.Minute}
	delay := delays[min(attempt-1, len(delays)-1)]
	ctx := service.runtimeContext()
	go func() {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			service.retryMu.Lock()
			service.retryScheduled = false
			service.retryMu.Unlock()
			service.Trigger(TriggerRetry)
		}
	}()
}

func (service *Service) notifyAfterRun(ctx context.Context, run Run, previous []Run) error {
	settings, err := service.repository.NotificationSettings(ctx)
	if err != nil {
		return err
	}
	if !settings.Enabled {
		return nil
	}
	event := ""
	message := ""
	problem := run.State == "failed" || run.State == "degraded"
	if problem {
		consecutive := 1
		for _, prior := range previous {
			if prior.State != "failed" && prior.State != "degraded" {
				break
			}
			consecutive++
		}
		if consecutive != settings.FailureThreshold {
			return nil
		}
		event = "sync_problem"
		message = run.ErrorMessage
		if message == "" {
			message = "Some servers could not be synchronized."
		}
	} else if run.Conflicts > 0 && (len(previous) == 0 || previous[0].Conflicts == 0) {
		event = "attention_needed"
		message = fmt.Sprintf("%d items need attention.", run.Conflicts)
	} else if len(previous) > 0 && (previous[0].State == "failed" || previous[0].State == "degraded") {
		event = "sync_recovered"
		message = "Automatic synchronization recovered."
	}
	if event == "" {
		return nil
	}
	webhookURL, err := service.secrets.Open(settings.EncryptedWebhookURL, notificationPurpose)
	if err != nil {
		return fmt.Errorf("open webhook URL: %w", err)
	}
	payload, err := json.Marshal(Notification{
		Event: event, State: run.State, Message: message, Failed: run.Failed,
		Conflicts: run.Conflicts, At: service.now().UTC(),
	})
	if err != nil {
		return fmt.Errorf("encode webhook payload: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, webhookURL, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("create webhook request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("User-Agent", "seigo/0.1")
	response, err := service.notificationHTTP.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 64<<10))
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("webhook returned HTTP %d", response.StatusCode)
	}
	return nil
}

func notificationResponse(settings NotificationSettings) NotificationSettingsResponse {
	return NotificationSettingsResponse{
		Enabled: settings.Enabled, Configured: len(settings.EncryptedWebhookURL) > 0,
		FailureThreshold: settings.FailureThreshold, UpdatedAt: settings.UpdatedAt,
	}
}

func (service *Service) status(settings Settings, runs []Run) Status {
	status := Status{State: "starting", Message: "Waiting for the first check."}
	if len(runs) == 0 {
		return status
	}
	latest := runs[0]
	lastCheck := latest.StartedAt
	nextCheck := latest.StartedAt.Add(settings.PollInterval)
	status.LastCheckAt = &lastCheck
	status.NextCheckAt = &nextCheck
	status.Failed = latest.Failed
	status.Conflicts = latest.Conflicts
	for _, run := range runs {
		if run.State == "completed" || run.State == "degraded" {
			value := run.StartedAt
			status.LastSuccessAt = &value
			break
		}
	}
	switch {
	case latest.State == "running":
		status.State, status.Message = "checking", "Checking servers now."
	case latest.State == "failed" || latest.State == "degraded":
		status.State, status.Message = "degraded", "Some servers could not be synchronized. seigo will retry automatically."
	case latest.Conflicts > 0:
		status.State, status.Message = "attention", "Some items need a decision. Automatic sync continues for other items."
	default:
		staleAfter := max(3*settings.PollInterval, 2*time.Minute)
		if service.now().UTC().Sub(latest.StartedAt) > staleAfter {
			status.State, status.Message = "degraded", "Automatic checks are late."
		} else {
			status.State, status.Message = "healthy", "All configured servers were checked successfully."
		}
	}
	return status
}

func (service *Service) reconcileWithRetry(ctx context.Context) (syncdomain.ReconcileReport, error) {
	delays := []time.Duration{0, 500 * time.Millisecond, 2 * time.Second}
	var report syncdomain.ReconcileReport
	var err error
	for attempt, delay := range delays {
		if delay > 0 {
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return report, ctx.Err()
			case <-timer.C:
			}
		}
		report, err = service.reconciler.Reconcile(ctx)
		if err == nil {
			return report, nil
		}
		service.logger.Warn("synchronization attempt failed", "attempt", attempt+1, "error", err)
	}
	return report, err
}

func (service *Service) schedule(ctx context.Context) {
	settings, err := service.repository.AutomationSettings(ctx)
	if err != nil {
		service.logger.Error("load automation settings", "error", err)
		return
	}
	pollTimer := time.NewTimer(settings.PollInterval)
	reconcileTimer := time.NewTimer(settings.ReconcileInterval)
	defer pollTimer.Stop()
	defer reconcileTimer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-service.settingsChanged:
			settings, err = service.repository.AutomationSettings(ctx)
			if err != nil {
				service.logger.Error("reload automation settings", "error", err)
				continue
			}
			resetTimer(pollTimer, settings.PollInterval)
			resetTimer(reconcileTimer, settings.ReconcileInterval)
		case <-pollTimer.C:
			service.Trigger(TriggerPoll)
			pollTimer.Reset(settings.PollInterval)
		case <-reconcileTimer.C:
			service.Trigger(TriggerReconcile)
			reconcileTimer.Reset(settings.ReconcileInterval)
		}
	}
}

func (service *Service) runtimeContext() context.Context {
	service.lifecycleMu.RLock()
	ctx := service.lifecycleCtx
	service.lifecycleMu.RUnlock()
	if ctx == nil {
		return context.Background()
	}
	return ctx
}

func resetTimer(timer *time.Timer, duration time.Duration) {
	if !timer.Stop() {
		select {
		case <-timer.C:
		default:
		}
	}
	timer.Reset(duration)
}

func webhookPurpose(connectionID string) string {
	return "webhook:" + connectionID
}

const notificationPurpose = "notification:webhook"
