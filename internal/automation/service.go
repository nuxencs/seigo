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
	"mime"
	"mime/multipart"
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
	"github.com/rs/zerolog"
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

type webhookReconciler interface {
	ReconcileWebhook(context.Context, syncdomain.PlaybackRefreshHint) (syncdomain.ReconcileReport, error)
}

type reconcileRequest struct {
	trigger Trigger
	hint    *syncdomain.PlaybackRefreshHint
}

type Service struct {
	repository       Repository
	reconciler       Reconciler
	connections      *connections.Service
	secrets          *secrets.Manager
	logger           zerolog.Logger
	now              func() time.Time
	runGate          chan struct{}
	pendingMu        sync.Mutex
	pendingRequest   *reconcileRequest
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
	logger zerolog.Logger,
) *Service {
	logger = logger.With().Str("component", "automation").Logger()
	return &Service{
		repository: repository, reconciler: reconciler, connections: connectionService, secrets: secretManager,
		logger: logger, now: time.Now, runGate: make(chan struct{}, 1), settingsChanged: make(chan struct{}, 1),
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
	service.logger.Info().
		Int64("poll_interval_seconds", int64(settings.PollInterval/time.Second)).
		Int64("reconcile_interval_seconds", int64(settings.ReconcileInterval/time.Second)).
		Msg("automation settings updated")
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
	service.logger.Info().
		Bool("enabled", settings.Enabled).
		Int("failure_threshold", settings.FailureThreshold).
		Bool("webhook_configured", len(settings.EncryptedWebhookURL) > 0).
		Msg("notification settings updated")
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
	service.logger.Info().
		Str("connection_id", connectionID).
		Bool("rotated", rotate).
		Msg("provider webhook credential created")
	return Webhook{ConnectionID: connectionID, Path: "/api/v1/webhooks/" + connectionID + "/" + secret, CreatedAt: credential.CreatedAt}, nil
}

func (service *Service) AcceptWebhook(ctx context.Context, connectionID, candidate, contentType string, payload []byte) error {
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
	request := reconcileRequest{trigger: TriggerWebhook}
	if hint, ok := parsePlaybackRefreshHint(connectionID, contentType, payload); ok {
		request.hint = &hint
	}
	service.trigger(request)
	return nil
}

func (service *Service) Trigger(trigger Trigger) bool {
	return service.trigger(reconcileRequest{trigger: trigger})
}

func (service *Service) trigger(request reconcileRequest) bool {
	if service.startTriggered(request) {
		return true
	}
	service.pendingMu.Lock()
	defer service.pendingMu.Unlock()
	if service.pendingRequest == nil {
		service.pendingRequest = &request
		return true
	}
	// Two item-specific webhooks can refer to different items. Promote the
	// pending run to a full reconciliation so coalescing cannot lose an update.
	if request.hint != nil && service.pendingRequest.hint != nil && !samePlaybackRefreshHint(*request.hint, *service.pendingRequest.hint) {
		service.pendingRequest.hint = nil
	}
	return false
}

func (service *Service) startTriggered(request reconcileRequest) bool {
	select {
	case service.runGate <- struct{}{}:
		ctx := service.runtimeContext()
		go func() {
			defer service.finishTriggered()
			_, _ = service.runAcquired(ctx, request)
		}()
		return true
	default:
		return false
	}
}

func (service *Service) finishTriggered() {
	<-service.runGate
	service.pendingMu.Lock()
	pending := service.pendingRequest
	service.pendingRequest = nil
	service.pendingMu.Unlock()
	if pending == nil {
		return
	}
	if !service.startTriggered(*pending) {
		service.pendingMu.Lock()
		if service.pendingRequest == nil {
			service.pendingRequest = pending
		} else if pending.hint != nil && service.pendingRequest.hint != nil && !samePlaybackRefreshHint(*pending.hint, *service.pendingRequest.hint) {
			service.pendingRequest.hint = nil
		}
		service.pendingMu.Unlock()
	}
}

func (service *Service) Run(ctx context.Context, trigger Trigger) (Run, error) {
	select {
	case service.runGate <- struct{}{}:
		defer service.finishTriggered()
		return service.runAcquired(ctx, reconcileRequest{trigger: trigger})
	default:
		return Run{}, ErrRunInProgress
	}
}

func (service *Service) runAcquired(ctx context.Context, request reconcileRequest) (result Run, runErr error) {
	startedAt := time.Now()
	defer func() {
		event := service.logger.Info()
		message := "automated synchronization completed"
		if runErr != nil {
			event = service.logger.Error().Err(runErr)
			message = "automated synchronization failed"
		} else if result.State == "degraded" {
			event = service.logger.Warn()
		}
		if result.ErrorMessage != "" {
			event.Str("error_message", result.ErrorMessage)
		}
		event.
			Str("trigger", string(request.trigger)).
			Str("run_id", result.ID).
			Str("state", result.State).
			Int("observed", result.Observed).
			Int("writes", result.Writes).
			Int("active", result.Active).
			Int("failed", result.Failed).
			Int("conflicts", result.Conflicts).
			Int64("duration_ms", time.Since(startedAt).Milliseconds()).
			Msg(message)
	}()
	previousRuns, err := service.repository.ListAutomationRuns(ctx, 20)
	if err != nil {
		return Run{}, err
	}
	runID, err := id.New()
	if err != nil {
		return Run{}, err
	}
	run := Run{ID: runID, Trigger: request.trigger, State: "running", StartedAt: service.now().UTC()}
	if err := service.repository.CreateAutomationRun(ctx, run); err != nil {
		return Run{}, err
	}
	service.logger.Info().
		Str("trigger", string(request.trigger)).
		Str("run_id", run.ID).
		Bool("targeted", request.hint != nil).
		Msg("automated synchronization started")
	report := syncdomain.ReconcileReport{}
	if request.trigger == TriggerStartup || request.trigger == TriggerReconcile {
		refreshIssues := service.refreshConnections(ctx)
		report.Failed += len(refreshIssues)
		report.Issues = append(report.Issues, refreshIssues...)
	}
	reconciled, reconcileErr := service.reconcileWithRetry(ctx, request)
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
		service.logger.Warn().Err(notificationErr).Str("run_id", run.ID).Msg("send synchronization notification")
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

func (service *Service) reconcileWithRetry(ctx context.Context, request reconcileRequest) (syncdomain.ReconcileReport, error) {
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
		if request.hint != nil {
			if targeted, ok := service.reconciler.(webhookReconciler); ok {
				report, err = targeted.ReconcileWebhook(ctx, *request.hint)
			} else {
				report, err = service.reconciler.Reconcile(ctx)
			}
		} else {
			report, err = service.reconciler.Reconcile(ctx)
		}
		if err == nil {
			return report, nil
		}
		service.logger.Warn().Err(err).Int("attempt", attempt+1).Str("trigger", string(request.trigger)).Msg("synchronization attempt failed")
	}
	return report, err
}

func parsePlaybackRefreshHint(connectionID, contentType string, payload []byte) (syncdomain.PlaybackRefreshHint, bool) {
	jsonPayload := payload
	mediaType, parameters, err := mime.ParseMediaType(contentType)
	if err == nil && mediaType == "multipart/form-data" {
		boundary := parameters["boundary"]
		if boundary == "" {
			return syncdomain.PlaybackRefreshHint{}, false
		}
		parts := multipart.NewReader(bytes.NewReader(payload), boundary)
		jsonPayload = nil
		for {
			part, partErr := parts.NextPart()
			if errors.Is(partErr, io.EOF) {
				break
			}
			if partErr != nil {
				return syncdomain.PlaybackRefreshHint{}, false
			}
			if part.FormName() == "payload" {
				jsonPayload, err = io.ReadAll(part)
				_ = part.Close()
				if err != nil {
					return syncdomain.PlaybackRefreshHint{}, false
				}
				break
			}
			_ = part.Close()
		}
	}
	if len(jsonPayload) == 0 {
		return syncdomain.PlaybackRefreshHint{}, false
	}
	var event struct {
		Event            string `json:"event"`
		NotificationType string `json:"NotificationType"`
		UserID           string `json:"UserId"`
		Username         string `json:"Username"`
		NotificationUser string `json:"NotificationUsername"`
		ItemID           string `json:"ItemId"`
		ItemType         string `json:"ItemType"`
		Account          struct {
			Title string `json:"title"`
		} `json:"Account"`
		Metadata struct {
			RatingKey string `json:"ratingKey"`
			Type      string `json:"type"`
		} `json:"Metadata"`
		User struct {
			ID   string `json:"Id"`
			Name string `json:"Name"`
		} `json:"User"`
		Item struct {
			ID   string `json:"Id"`
			Type string `json:"Type"`
		} `json:"Item"`
	}
	if err := json.Unmarshal(jsonPayload, &event); err != nil {
		return syncdomain.PlaybackRefreshHint{}, false
	}
	eventName := strings.ToLower(firstWebhookValue(event.Event, event.NotificationType))
	if !playbackWebhookEvent(eventName) {
		return syncdomain.PlaybackRefreshHint{}, false
	}
	itemType := strings.ToLower(firstWebhookValue(event.Metadata.Type, event.ItemType, event.Item.Type))
	if itemType != "" && itemType != "movie" && itemType != "episode" {
		return syncdomain.PlaybackRefreshHint{}, false
	}
	hint := syncdomain.PlaybackRefreshHint{
		ConnectionID: connectionID, AccountRemoteID: firstWebhookValue(event.UserID, event.User.ID),
		AccountName:  firstWebhookValue(event.Account.Title, event.NotificationUser, event.Username, event.User.Name),
		RemoteItemID: firstWebhookValue(event.Metadata.RatingKey, event.ItemID, event.Item.ID),
	}
	return hint, hint.ConnectionID != "" && hint.RemoteItemID != "" && (hint.AccountRemoteID != "" || hint.AccountName != "")
}

func firstWebhookValue(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func samePlaybackRefreshHint(left, right syncdomain.PlaybackRefreshHint) bool {
	return left.ConnectionID == right.ConnectionID && left.RemoteItemID == right.RemoteItemID &&
		left.AccountRemoteID == right.AccountRemoteID && left.AccountName == right.AccountName
}

func playbackWebhookEvent(event string) bool {
	switch event {
	case "media.pause", "media.play", "media.resume", "media.scrobble", "media.stop", "playback.started":
		return true
	default:
		return strings.Contains(event, "playback") || strings.Contains(event, "userdata")
	}
}

func (service *Service) schedule(ctx context.Context) {
	settings, err := service.repository.AutomationSettings(ctx)
	if err != nil {
		service.logger.Error().Err(err).Msg("load automation settings")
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
				service.logger.Error().Err(err).Msg("reload automation settings")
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
