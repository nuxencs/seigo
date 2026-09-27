package sync

import (
	"time"

	"github.com/nuxencs/seigo/internal/inventory"
	"github.com/nuxencs/seigo/internal/providers"
)

type PlanStatus string

const (
	PlanPreview  PlanStatus = "preview"
	PlanApplying PlanStatus = "applying"
	PlanApplied  PlanStatus = "applied"
	PlanFailed   PlanStatus = "failed"
)

type MutationState string

const (
	MutationPending   MutationState = "pending"
	MutationSucceeded MutationState = "succeeded"
	MutationFailed    MutationState = "failed"
)

type Plan struct {
	ID                string     `json:"id"`
	PersonID          string     `json:"person_id"`
	PersonName        string     `json:"person_name,omitempty"`
	BaselineAccountID string     `json:"baseline_account_id"`
	BaselineName      string     `json:"baseline_name,omitempty"`
	Status            PlanStatus `json:"status"`
	CreatedAt         time.Time  `json:"created_at"`
	AppliedAt         *time.Time `json:"applied_at,omitempty"`
	MutationCount     int        `json:"mutation_count"`
	Mutations         []Mutation `json:"mutations,omitempty"`
}

type Mutation struct {
	ID             string                `json:"id"`
	PlanID         string                `json:"plan_id"`
	IdempotencyKey string                `json:"idempotency_key"`
	CanonicalID    string                `json:"canonical_id"`
	Destination    inventory.AccountItem `json:"destination"`
	From           providers.Playback    `json:"from"`
	To             providers.Playback    `json:"to"`
	State          MutationState         `json:"state"`
	ErrorMessage   string                `json:"error_message,omitempty"`
	AppliedAt      *time.Time            `json:"applied_at,omitempty"`
}

const (
	DefaultMutationPageSize = 50
	MaximumMutationPageSize = 100
)

type MutationPageRequest struct {
	Offset int
	Limit  int
}

func (request MutationPageRequest) Normalize() MutationPageRequest {
	request.Offset = max(0, request.Offset)
	if request.Limit <= 0 {
		request.Limit = DefaultMutationPageSize
	}
	request.Limit = min(request.Limit, MaximumMutationPageSize)
	return request
}

type MutationPage struct {
	Mutations  []Mutation           `json:"mutations"`
	Pagination inventory.Pagination `json:"pagination"`
}

type Observation struct {
	ID              string             `json:"id"`
	PersonID        string             `json:"person_id"`
	CanonicalID     string             `json:"canonical_id"`
	AccountItemID   string             `json:"account_item_id,omitempty"`
	RemoteAccountID string             `json:"remote_account_id"`
	ProviderKind    providers.Kind     `json:"provider_kind"`
	EventKind       string             `json:"event_kind"`
	Playback        providers.Playback `json:"playback"`
	ObservedAt      time.Time          `json:"observed_at"`
	ActionAt        time.Time          `json:"action_at"`
	TimeQuality     string             `json:"time_quality"`
	ExplicitAction  bool               `json:"explicit_action"`
	Provenance      string             `json:"provenance"`
	Fingerprint     string             `json:"-"`
}

type Conflict struct {
	ID                    string      `json:"id"`
	PersonID              string      `json:"person_id"`
	CanonicalID           string      `json:"canonical_id"`
	Left                  Observation `json:"left"`
	Right                 Observation `json:"right"`
	Reason                string      `json:"reason"`
	Status                string      `json:"status"`
	CreatedAt             time.Time   `json:"created_at"`
	ResolvedAt            *time.Time  `json:"resolved_at,omitempty"`
	SelectedObservationID string      `json:"selected_observation_id,omitempty"`
}

type ReconcileReport struct {
	CheckedItems      int                   `json:"checked_items"`
	NewConflicts      int                   `json:"new_conflicts"`
	ExistingConflicts int                   `json:"existing_conflicts"`
	ResolvedConflicts int                   `json:"resolved_conflicts"`
	ScanMode          string                `json:"scan_mode,omitempty"`
	FallbackReason    string                `json:"fallback_reason,omitempty"`
	Observed          int                   `json:"observed"`
	Writes            int                   `json:"writes"`
	Active            int                   `json:"active"`
	Failed            int                   `json:"failed"`
	Conflicts         int                   `json:"conflicts"`
	Issues            []inventory.ScanIssue `json:"issues,omitempty"`
}

type PlaybackRefreshHint struct {
	ConnectionID    string
	AccountRemoteID string
	AccountName     string
	RemoteItemID    string
}

type View struct {
	Plans        []Plan        `json:"plans"`
	Observations []Observation `json:"observations"`
	Conflicts    []Conflict    `json:"conflicts"`
}
