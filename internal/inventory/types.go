package inventory

import (
	"strings"
	"time"

	"github.com/nuxencs/seigo/internal/providers"
)

type MatchStatus string

const (
	MatchAutomatic MatchStatus = "automatic"
	MatchManual    MatchStatus = "manual"
	MatchSuggested MatchStatus = "suggested"
	MatchConflict  MatchStatus = "conflict"
	MatchUnmatched MatchStatus = "unmatched"
)

type SourceItem struct {
	ID              string                 `json:"id"`
	PersonID        string                 `json:"person_id"`
	PersonName      string                 `json:"person_name,omitempty"`
	RemoteAccountID string                 `json:"remote_account_id"`
	AccountName     string                 `json:"account_name,omitempty"`
	LibraryID       string                 `json:"library_id"`
	ConnectionID    string                 `json:"connection_id"`
	ConnectionName  string                 `json:"connection_name,omitempty"`
	ProviderKind    providers.Kind         `json:"provider_kind"`
	RemoteID        string                 `json:"remote_id"`
	MediaType       providers.MediaType    `json:"media_type"`
	Title           string                 `json:"title"`
	NormalizedTitle string                 `json:"-"`
	Year            int                    `json:"year,omitempty"`
	SeriesTitle     string                 `json:"series_title,omitempty"`
	SeasonNumber    int                    `json:"season_number,omitempty"`
	EpisodeNumber   int                    `json:"episode_number,omitempty"`
	DurationMS      int64                  `json:"duration_ms,omitempty"`
	Path            string                 `json:"path,omitempty"`
	NormalizedPath  string                 `json:"-"`
	DirectIDs       []providers.ProviderID `json:"direct_ids"`
	SeriesIDs       []providers.ProviderID `json:"series_ids"`
	Playback        providers.Playback     `json:"playback"`
	ScannedAt       time.Time              `json:"scanned_at"`
	CanonicalID     string                 `json:"canonical_id,omitempty"`
	MatchStatus     MatchStatus            `json:"match_status"`
	MatchReason     string                 `json:"match_reason"`
}

type ManualLink struct {
	LeftID  string
	RightID string
}

type Decision struct {
	SourceItemID string
	CanonicalID  string
	Status       MatchStatus
	Reason       string
}

type Candidate struct {
	ID       string      `json:"id"`
	PersonID string      `json:"person_id"`
	LeftID   string      `json:"left_source_item_id"`
	RightID  string      `json:"right_source_item_id"`
	Status   MatchStatus `json:"status"`
	Reason   string      `json:"reason"`
	Evidence string      `json:"evidence"`
	Left     *SourceItem `json:"left,omitempty"`
	Right    *SourceItem `json:"right,omitempty"`
}

type MatchResult struct {
	Decisions  []Decision
	Candidates []Candidate
}

type Summary struct {
	Items      int       `json:"items"`
	Matched    int       `json:"matched"`
	Suggested  int       `json:"suggested"`
	Conflicts  int       `json:"conflicts"`
	Unmatched  int       `json:"unmatched"`
	LastScanAt time.Time `json:"last_scan_at,omitempty"`
}

type View struct {
	Summary    Summary      `json:"summary"`
	Items      []SourceItem `json:"items"`
	Candidates []Candidate  `json:"candidates"`
}

func orderedPair(left, right string) (string, string) {
	if strings.Compare(left, right) <= 0 {
		return left, right
	}
	return right, left
}
