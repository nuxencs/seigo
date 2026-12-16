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
	MatchDismissed MatchStatus = "dismissed"
)

type AccountItem struct {
	ID              string                 `json:"id"`
	ServerItemID    string                 `json:"server_item_id"`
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
	Year            int                    `json:"year,omitempty,omitzero"`
	SeriesTitle     string                 `json:"series_title,omitempty"`
	SeasonNumber    int                    `json:"season_number,omitempty,omitzero"`
	EpisodeNumber   int                    `json:"episode_number,omitempty,omitzero"`
	DurationMS      int64                  `json:"duration_ms,omitempty,omitzero"`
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

// AccountSnapshot is one successful account-library read. Failed reads are
// omitted so storage keeps the last known snapshot for that scope.
type AccountSnapshot struct {
	AccountID string
	LibraryID string
	Items     []AccountItem
}

// ServerItem is one media copy stored by one server library. It owns media
// identity and match evidence. Account-specific access and playback state are
// projected through AccountItem.
type ServerItem struct {
	ID              string                 `json:"id"`
	LibraryID       string                 `json:"library_id"`
	ConnectionID    string                 `json:"connection_id"`
	ConnectionName  string                 `json:"connection_name,omitempty"`
	StorageGroup    string                 `json:"-"`
	ProviderKind    providers.Kind         `json:"provider_kind"`
	RemoteID        string                 `json:"remote_id"`
	MediaType       providers.MediaType    `json:"media_type"`
	Title           string                 `json:"title"`
	NormalizedTitle string                 `json:"-"`
	Year            int                    `json:"year,omitempty,omitzero"`
	SeriesTitle     string                 `json:"series_title,omitempty"`
	SeasonNumber    int                    `json:"season_number,omitempty,omitzero"`
	EpisodeNumber   int                    `json:"episode_number,omitempty,omitzero"`
	DurationMS      int64                  `json:"duration_ms,omitempty,omitzero"`
	Path            string                 `json:"path,omitempty"`
	NormalizedPath  string                 `json:"-"`
	DirectIDs       []providers.ProviderID `json:"direct_ids"`
	SeriesIDs       []providers.ProviderID `json:"series_ids"`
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
	ServerItemID string
	CanonicalID  string
	Status       MatchStatus
	Reason       string
}

type Candidate struct {
	Dismissed bool        `json:"dismissed"`
	ID        string      `json:"id"`
	LeftID    string      `json:"left_server_item_id"`
	RightID   string      `json:"right_server_item_id"`
	Status    MatchStatus `json:"status"`
	Reason    string      `json:"reason"`
	Evidence  string      `json:"evidence"`
	Left      *ServerItem `json:"left,omitempty"`
	Right     *ServerItem `json:"right,omitempty"`
}

type MatchResult struct {
	Decisions  []Decision
	Candidates []Candidate
}

// MatchComponent contains all items and decisions connected to a reviewed pair.
type MatchComponent struct {
	Items     []ServerItem
	Manual    []ManualLink
	Dismissed []ManualLink
}

type Summary struct {
	Items         int       `json:"items"`
	Copies        int       `json:"copies"`
	Matched       int       `json:"matched"`
	MatchedCopies int       `json:"matched_copies"`
	Suggested     int       `json:"suggested"`
	Conflicts     int       `json:"conflicts"`
	Dismissed     int       `json:"dismissed"`
	Unmatched     int       `json:"unmatched"`
	LastScanAt    time.Time `json:"last_scan_at"`
}

type MediaGroup struct {
	CanonicalID   string              `json:"canonical_id"`
	MediaType     providers.MediaType `json:"media_type"`
	Title         string              `json:"title"`
	Year          int                 `json:"year,omitempty,omitzero"`
	SeriesTitle   string              `json:"series_title,omitempty"`
	SeasonNumber  int                 `json:"season_number,omitempty,omitzero"`
	EpisodeNumber int                 `json:"episode_number,omitempty,omitzero"`
	Status        MatchStatus         `json:"status"`
	Copies        []ServerItem        `json:"copies"`
}

type ScanIssue struct {
	ConnectionID   string `json:"connection_id"`
	ConnectionName string `json:"connection_name"`
	AccountID      string `json:"account_id"`
	AccountName    string `json:"account_name"`
	LibraryID      string `json:"library_id,omitempty"`
	LibraryName    string `json:"library_name,omitempty"`
	Message        string `json:"message"`
}

type View struct {
	Summary    Summary       `json:"summary"`
	Items      []AccountItem `json:"items"`
	Candidates []Candidate   `json:"candidates"`
	Issues     []ScanIssue   `json:"issues,omitempty"`
}

// PlaybackItem contains only the inventory fields needed to reconcile current
// playback state. It excludes media evidence and presentation metadata.
type PlaybackItem struct {
	ID              string
	PersonID        string
	RemoteAccountID string
	AccountName     string
	LibraryID       string
	ConnectionID    string
	ConnectionName  string
	ProviderKind    providers.Kind
	RemoteID        string
	CanonicalID     string
	MatchStatus     MatchStatus
	Playback        providers.Playback
}

type PlaybackView struct {
	Items  []PlaybackItem
	Issues []ScanIssue
}

const (
	DefaultPageSize = 50
	MaximumPageSize = 200
)

type PageView string

const (
	PageViewAll       PageView = "all"
	PageViewReview    PageView = "review"
	PageViewConflict  PageView = "conflict"
	PageViewSuggested PageView = "suggested"
	PageViewUnmatched PageView = "unmatched"
	PageViewMatched   PageView = "matched"
	PageViewDismissed PageView = "dismissed"
)

type PageRequest struct {
	Offset    int
	Limit     int
	View      PageView
	MediaType providers.MediaType
	Query     string
	// SkipSummary avoids the aggregate summary queries when the caller loads
	// summary data through the dedicated summary endpoint.
	SkipSummary bool
}

type LookupRequest struct {
	SourceIDs    []string
	CanonicalIDs []string
}

type PlaybackRefreshRequest struct {
	ConnectionID    string
	AccountRemoteID string
	AccountName     string
	RemoteItemID    string
}

// PlaybackGroupKey identifies one Person's matched media group.
type PlaybackGroupKey struct {
	PersonID    string
	CanonicalID string
}

// StoredActivePlayback holds the stored playback state and identity coordinates
// for one account item during lightweight polling.
type StoredActivePlayback struct {
	AccountItemID string
	ServerItemID  string
	LibraryID     string
	PersonID      string
	CanonicalID   string
	RemoteID      string
	DurationMS    int64
	Playback      providers.Playback
}

// ConnectionPollState summarizes previously scanned playback state for all
// libraries of one connection in a single indexed pass.
type ConnectionPollState struct {
	LibraryLastScanned map[string]time.Time
	// ActiveByLibAccount maps libraryID -> accountID -> remoteID -> StoredActivePlayback
	// for all stored items whose playback_status != 'unwatched'.
	ActiveByLibAccount map[string]map[string]map[string]StoredActivePlayback
}

// PlaybackUpdate represents a playback state change detected during polling.
type PlaybackUpdate struct {
	AccountItemID string
	Playback      providers.Playback
}

// PollResult summarizes one lightweight playback poll across all servers.
type PollResult struct {
	FullReconcile  bool
	FallbackReason string
	ChangedGroups  []PlaybackGroupKey
	Issues         []ScanIssue
	CheckedItems   int
}

// PlaybackRefreshResult explains whether one account item could be refreshed.
type PlaybackRefreshResult struct {
	Updated       bool
	Reason        string
	ProviderKind  providers.Kind
	AccountItemID string
	PersonID      string
	CanonicalID   string
}

func (request PageRequest) Normalize() PageRequest {
	request.Query = strings.TrimSpace(request.Query)
	if request.Offset < 0 {
		request.Offset = 0
	}
	if request.Limit <= 0 {
		request.Limit = DefaultPageSize
	}
	if request.Limit > MaximumPageSize {
		request.Limit = MaximumPageSize
	}
	if request.View == "" {
		request.View = PageViewAll
	}
	return request
}

func (view PageView) Valid() bool {
	switch view {
	case "", PageViewAll, PageViewReview, PageViewConflict, PageViewSuggested, PageViewUnmatched, PageViewMatched, PageViewDismissed:
		return true
	default:
		return false
	}
}

func ValidMediaType(mediaType providers.MediaType) bool {
	return mediaType == "" || mediaType == providers.MediaMovie || mediaType == providers.MediaEpisode
}

type Pagination struct {
	Offset int `json:"offset"`
	Limit  int `json:"limit"`
	Total  int `json:"total"`
}

type ScanStatus struct {
	State       string     `json:"state"`
	StartedAt   *time.Time `json:"started_at,omitempty"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
	Error       string     `json:"error,omitempty"`
}

type Page struct {
	Summary    Summary      `json:"summary"`
	Items      []ServerItem `json:"items"`
	Groups     []MediaGroup `json:"groups"`
	Candidates []Candidate  `json:"candidates"`
	Issues     []ScanIssue  `json:"issues,omitempty"`
	Pagination Pagination   `json:"pagination"`
	Scan       ScanStatus   `json:"scan"`
}

type SummaryView struct {
	Summary Summary     `json:"summary"`
	Issues  []ScanIssue `json:"issues,omitempty"`
	Scan    ScanStatus  `json:"scan"`
}

func (view View) Available(item AccountItem) bool {
	return playbackAvailable(view.Issues, item.RemoteAccountID, item.LibraryID)
}

func (view PlaybackView) Available(item PlaybackItem) bool {
	return playbackAvailable(view.Issues, item.RemoteAccountID, item.LibraryID)
}

func playbackAvailable(issues []ScanIssue, accountID, libraryID string) bool {
	for _, issue := range issues {
		if issue.AccountID != accountID {
			continue
		}
		if issue.LibraryID == "" || issue.LibraryID == libraryID {
			return false
		}
	}
	return true
}

func orderedPair(left, right string) (string, string) {
	if strings.Compare(left, right) <= 0 {
		return left, right
	}
	return right, left
}
