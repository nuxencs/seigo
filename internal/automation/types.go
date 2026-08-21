package automation

import (
	"errors"
	"time"
)

const (
	DefaultPollInterval      = 5 * time.Minute
	MinimumPollInterval      = 30 * time.Second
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
		return errors.New("poll interval must be between 30 seconds and 24 hours")
	}
	if settings.ReconcileInterval < MinimumReconcileInterval || settings.ReconcileInterval > MaximumReconcileInterval {
		return errors.New("reconciliation interval must be between 15 minutes and 7 days")
	}
	return nil
}

type Run struct {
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
	Settings SettingsResponse `json:"settings"`
	Runs     []Run            `json:"runs"`
	Webhooks []Webhook        `json:"webhooks"`
}
