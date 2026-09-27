package automation

import (
	"errors"
	"time"
)

const (
	DefaultPollInterval      = 30 * time.Minute
	MinimumPollInterval      = 30 * time.Minute
	MaximumPollInterval      = 24 * time.Hour
	DefaultReconcileInterval = 24 * time.Hour
	MinimumReconcileInterval = 15 * time.Minute
	MaximumReconcileInterval = 7 * 24 * time.Hour
)

var (
	ErrRunInProgress  = errors.New("a synchronization run is already in progress")
	ErrInvalidWebhook = errors.New("webhook credential is invalid")
)

type Trigger string

const (
	TriggerManual    Trigger = "manual"
	TriggerWebhook   Trigger = "webhook"
	TriggerPoll      Trigger = "poll"
	TriggerReconcile Trigger = "reconcile"
	TriggerStartup   Trigger = "startup"
	TriggerRetry     Trigger = "retry"
)

type Settings struct {
	PollInterval      time.Duration `json:"-"`
	ReconcileInterval time.Duration `json:"-"`
	UpdatedAt         time.Time     `json:"updated_at"`
}

type SettingsResponse struct {
	PollIntervalSeconds      int64     `json:"poll_interval_seconds"`
	ReconcileIntervalSeconds int64     `json:"reconcile_interval_seconds"`
	UpdatedAt                time.Time `json:"updated_at"`
}

func (settings Settings) Response() SettingsResponse {
	return SettingsResponse{
		PollIntervalSeconds:      int64(settings.PollInterval / time.Second),
		ReconcileIntervalSeconds: int64(settings.ReconcileInterval / time.Second),
		UpdatedAt:                settings.UpdatedAt,
	}
}

func ValidateSettings(settings Settings) error {
	if settings.PollInterval < MinimumPollInterval || settings.PollInterval > MaximumPollInterval {
		return errors.New("poll interval must be between 30 minutes and 24 hours")
	}
	if settings.ReconcileInterval < MinimumReconcileInterval || settings.ReconcileInterval > MaximumReconcileInterval {
		return errors.New("reconciliation interval must be between 15 minutes and 7 days")
	}
	return nil
}

type RunContext struct {
	ConnectionName    string      `json:"connection_name,omitempty"`
	Event             string      `json:"event,omitempty"`
	WebhookEvents     int         `json:"webhook_events,omitzero"`
	TargetedItems     int         `json:"targeted_items,omitzero"`
	Targets           []RunTarget `json:"targets,omitempty"`
	ScanMode          string      `json:"scan_mode,omitempty"`
	FallbackReason    string      `json:"fallback_reason,omitempty"`
	CheckedItems      int         `json:"checked_items"`
	NewConflicts      int         `json:"new_conflicts"`
	ExistingConflicts int         `json:"existing_conflicts"`
	ResolvedConflicts int         `json:"resolved_conflicts"`
	DurationMS        int64       `json:"duration_ms"`
}

type RunTarget struct {
	Title   string `json:"title,omitempty"`
	Server  string `json:"server"`
	Account string `json:"account"`
	ItemID  string `json:"item_id"`
}

type Run struct {
	Context      RunContext `json:"context"`
	ID           string     `json:"id"`
	Trigger      Trigger    `json:"trigger"`
	State        string     `json:"state"`
	StartedAt    time.Time  `json:"started_at"`
	CompletedAt  *time.Time `json:"completed_at,omitempty"`
	Observed     int        `json:"observed"`
	Writes       int        `json:"writes"`
	Active       int        `json:"active"`
	Failed       int        `json:"failed"`
	Conflicts    int        `json:"conflicts"`
	ErrorMessage string     `json:"error_message,omitempty"`
}

type WebhookCredential struct {
	ConnectionID    string    `json:"connection_id"`
	EncryptedSecret []byte    `json:"-"`
	CreatedAt       time.Time `json:"created_at"`
}

type Webhook struct {
	ConnectionID string    `json:"connection_id"`
	Path         string    `json:"path"`
	CreatedAt    time.Time `json:"created_at"`
}

type View struct {
	Settings      SettingsResponse             `json:"settings"`
	Status        Status                       `json:"status"`
	Notifications NotificationSettingsResponse `json:"notifications"`
	Runs          []Run                        `json:"runs"`
	Webhooks      []Webhook                    `json:"webhooks"`
}

type Status struct {
	State         string     `json:"state"`
	Message       string     `json:"message"`
	LastCheckAt   *time.Time `json:"last_check_at,omitempty"`
	LastSuccessAt *time.Time `json:"last_success_at,omitempty"`
	NextCheckAt   *time.Time `json:"next_check_at,omitempty"`
	Failed        int        `json:"failed"`
	Conflicts     int        `json:"conflicts"`
}

type NotificationSettings struct {
	Enabled             bool      `json:"enabled"`
	EncryptedWebhookURL []byte    `json:"-"`
	FailureThreshold    int       `json:"failure_threshold"`
	UpdatedAt           time.Time `json:"updated_at"`
}

type NotificationSettingsInput struct {
	Enabled          bool   `json:"enabled"`
	WebhookURL       string `json:"webhook_url"`
	ClearWebhookURL  bool   `json:"clear_webhook_url"`
	FailureThreshold int    `json:"failure_threshold"`
}

type NotificationSettingsResponse struct {
	Enabled          bool      `json:"enabled"`
	Configured       bool      `json:"configured"`
	FailureThreshold int       `json:"failure_threshold"`
	UpdatedAt        time.Time `json:"updated_at"`
}

type Notification struct {
	Event     string    `json:"event"`
	State     string    `json:"state"`
	Message   string    `json:"message"`
	Failed    int       `json:"failed"`
	Conflicts int       `json:"conflicts"`
	At        time.Time `json:"at"`
}
