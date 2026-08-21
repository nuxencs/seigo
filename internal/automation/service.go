package automation

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/nuxencs/seigo/internal/connections"
	"github.com/nuxencs/seigo/internal/id"
	"github.com/nuxencs/seigo/internal/secrets"
	syncdomain "github.com/nuxencs/seigo/internal/sync"
)

type Repository interface {
	AutomationSettings(context.Context) (Settings, error)
	SaveAutomationSettings(context.Context, Settings) error
	CreateAutomationRun(context.Context, Run) error
	CompleteAutomationRun(context.Context, Run) error
	ListAutomationRuns(context.Context, int) ([]Run, error)
	RecoverAutomationRuns(context.Context, time.Time) error
	WebhookCredential(context.Context, string) (WebhookCredential, error)
	SaveWebhookCredential(context.Context, WebhookCredential) error
	ListWebhookCredentials(context.Context) ([]WebhookCredential, error)
}

type Reconciler interface {
	Reconcile(context.Context) (syncdomain.ReconcileReport, error)
}

type Service struct {
	repository      Repository
	reconciler      Reconciler
	connections     *connections.Service
	secrets         *secrets.Manager
	logger          *slog.Logger
	now             func() time.Time
	runGate         chan struct{}
	settingsChanged chan struct{}
	startOnce       sync.Once
	lifecycleMu     sync.RWMutex
	lifecycleCtx    context.Context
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
	return View{Settings: settings.Response(), Runs: runs, Webhooks: webhooks}, nil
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
	select {
	case service.runGate <- struct{}{}:
		ctx := service.runtimeContext()
		go func() {
			defer func() { <-service.runGate }()
			if _, err := service.runAcquired(ctx, trigger); err != nil {
				service.logger.Warn("automated synchronization failed", "trigger", trigger, "error", err)
			}
		}()
		return true
	default:
		return false
	}
}

func (service *Service) Run(ctx context.Context, trigger Trigger) (Run, error) {
	select {
	case service.runGate <- struct{}{}:
		defer func() { <-service.runGate }()
		return service.runAcquired(ctx, trigger)
	default:
		return Run{}, ErrRunInProgress
	}
}

func (service *Service) runAcquired(ctx context.Context, trigger Trigger) (Run, error) {
	runID, err := id.New()
	if err != nil {
		return Run{}, err
	}
	run := Run{ID: runID, Trigger: trigger, State: "running", StartedAt: service.now().UTC()}
	if err := service.repository.CreateAutomationRun(ctx, run); err != nil {
		return Run{}, err
	}
	report, reconcileErr := service.reconcileWithRetry(ctx)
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
	}
	if err := service.repository.CompleteAutomationRun(ctx, run); err != nil {
		return run, err
	}
	return run, reconcileErr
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
