package providers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Kind string

const (
	Plex     Kind = "plex"
	Jellyfin Kind = "jellyfin"
	Emby     Kind = "emby"
)

const (
	// MaximumConcurrentInventoryRequestsPerServer limits the heavier library
	// reads used by background inventory scans.
	MaximumConcurrentInventoryRequestsPerServer = 2
	// MaximumConcurrentStateWrites bounds playback propagation across all
	// servers and on each physical server.
	MaximumConcurrentStateWrites = 16
)

var (
	ErrUnauthorized = errors.New("provider rejected the credential")
	ErrNotFound     = errors.New("provider item not found")
)

type Endpoint struct {
	BaseURL string
	Token   string
}

type ServerInfo struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version string `json:"version"`
}

type CredentialState string

const (
	CredentialConnection  CredentialState = "connection"
	CredentialAccount     CredentialState = "account"
	CredentialRequiresPIN CredentialState = "requires_pin"
)

type Capabilities struct {
	PlaybackStates        bool   `json:"playback_states"`
	ResumePosition        bool   `json:"resume_position"`
	LastPlayedAtWrite     bool   `json:"last_played_at_write"`
	ActiveSessionGuard    bool   `json:"active_session_guard"`
	AccountCredentials    string `json:"account_credentials"`
	ActiveSessionIdentity string `json:"active_session_identity"`
}

type RemoteAccount struct {
	RemoteID        string          `json:"remote_id"`
	Name            string          `json:"name"`
	IsAdministrator bool            `json:"is_administrator"`
	IsDisabled      bool            `json:"is_disabled"`
	CredentialState CredentialState `json:"credential_state"`
	Token           string          `json:"-"`
}

type Library struct {
	RemoteID       string `json:"remote_id"`
	Name           string `json:"name"`
	CollectionType string `json:"collection_type"`
	Supported      bool   `json:"supported"`
}

type MediaType string

const (
	MediaMovie   MediaType = "movie"
	MediaEpisode MediaType = "episode"
)

type ProviderID struct {
	Namespace string `json:"namespace"`
	Value     string `json:"value"`
}

type InventoryRequest struct {
	Endpoint        Endpoint
	AccountRemoteID string
	LibraryRemoteID string
	CollectionType  string
}

type InventoryItem struct {
	RemoteID      string       `json:"remote_id"`
	Type          MediaType    `json:"type"`
	Title         string       `json:"title"`
	Year          int          `json:"year,omitempty,omitzero"`
	SeriesTitle   string       `json:"series_title,omitempty"`
	SeasonNumber  int          `json:"season_number,omitempty,omitzero"`
	EpisodeNumber int          `json:"episode_number,omitempty,omitzero"`
	DurationMS    int64        `json:"duration_ms,omitempty,omitzero"`
	Path          string       `json:"path,omitempty"`
	DirectIDs     []ProviderID `json:"direct_ids"`
	SeriesIDs     []ProviderID `json:"series_ids"`
	Playback      Playback     `json:"playback"`
}

type PlaybackStatus string

const (
	PlaybackUnwatched  PlaybackStatus = "unwatched"
	PlaybackInProgress PlaybackStatus = "in_progress"
	PlaybackWatched    PlaybackStatus = "watched"
)

type Playback struct {
	Status       PlaybackStatus `json:"status"`
	PositionMS   int64          `json:"position_ms"`
	DurationMS   int64          `json:"duration_ms"`
	LastPlayedAt time.Time      `json:"last_played_at"`
}

type PlaybackRecord struct {
	RemoteID string   `json:"remote_id"`
	Playback Playback `json:"playback"`
}

// WatchedHeadPage is one reverse-chronological page of watched items plus the
// server's exact total watched count for count-verified incremental polling.
type WatchedHeadPage struct {
	TotalWatched int
	Records      []PlaybackRecord
}

type StateWriteRequest struct {
	Endpoint        Endpoint
	AccountRemoteID string
	RemoteItemID    string
	PreviousStatus  PlaybackStatus
	Playback        Playback
}

type PlaybackReadRequest struct {
	Endpoint        Endpoint
	AccountRemoteID string
	RemoteItemID    string
}

type ActiveSessionRequest struct {
	Endpoint Endpoint
}

type ActiveSession struct {
	RemoteItemID    string
	AccountRemoteID string
	AccountName     string
}

type AccountCredentialRequest struct {
	Endpoint        Endpoint
	ServerID        string
	AccountRemoteID string
	PIN             string
}

type Inspector interface {
	Inspect(context.Context, Endpoint) (ServerInfo, error)
}

type AccountDiscoverer interface {
	DiscoverAccounts(context.Context, Endpoint, ServerInfo) ([]RemoteAccount, error)
}

type LibraryDiscoverer interface {
	DiscoverLibraries(context.Context, Endpoint) ([]Library, error)
}

type InventoryReader interface {
	ReadInventory(context.Context, InventoryRequest) ([]InventoryItem, error)
}

// PlaybackInventoryReader provides lighter-weight library playback queries
// without fetching full media metadata or scanning unwatched items.
type PlaybackInventoryReader interface {
	ReadAccountPlayback(context.Context, InventoryRequest) ([]PlaybackRecord, error)
	ReadActivePlayback(context.Context, InventoryRequest) ([]PlaybackRecord, error)
}

// IncrementalPlaybackReader supports count-verified incremental polling by
// reading recently watched items newest-first along with total watched count
// and all currently in-progress items.
type IncrementalPlaybackReader interface {
	ReadRecentWatched(context.Context, InventoryRequest, int, int) (WatchedHeadPage, error)
	ReadInProgress(context.Context, InventoryRequest) ([]PlaybackRecord, error)
	SupportsAccountWidePoll() bool
}

type StateWriter interface {
	WritePlaybackState(context.Context, StateWriteRequest) error
}

type PlaybackReader interface {
	ReadPlayback(context.Context, PlaybackReadRequest) (Playback, bool, error)
}

type ActiveSessionReader interface {
	ActiveSessions(context.Context, ActiveSessionRequest) ([]ActiveSession, error)
}

type AccountCredentialProvisioner interface {
	ProvisionAccountCredential(context.Context, AccountCredentialRequest) (string, error)
}

type Adapter interface {
	Inspector
	AccountDiscoverer
	LibraryDiscoverer
}

type Registry struct {
	adapters map[Kind]Adapter
}

func NewRegistry(client *http.Client) *Registry {
	if client == nil {
		client = http.DefaultClient
	}
	return &Registry{adapters: map[Kind]Adapter{
		Plex:     NewPlexAdapter(client, "https://plex.tv"),
		Jellyfin: NewMediaBrowserAdapter(Jellyfin, client),
		Emby:     NewMediaBrowserAdapter(Emby, client),
	}}
}

func NewTestRegistry(adapters map[Kind]Adapter) *Registry {
	return &Registry{adapters: adapters}
}

func (registry *Registry) Adapter(kind Kind) (Adapter, error) {
	adapter, ok := registry.adapters[kind]
	if !ok {
		return nil, fmt.Errorf("unsupported provider %q", kind)
	}
	return adapter, nil
}

func (registry *Registry) InventoryReader(kind Kind) (InventoryReader, error) {
	adapter, err := registry.Adapter(kind)
	if err != nil {
		return nil, err
	}
	reader, ok := adapter.(InventoryReader)
	if !ok {
		return nil, fmt.Errorf("provider %q does not support inventory reads", kind)
	}
	return reader, nil
}

func (registry *Registry) PlaybackInventoryReader(kind Kind) (PlaybackInventoryReader, bool) {
	adapter, err := registry.Adapter(kind)
	if err != nil {
		return nil, false
	}
	reader, ok := adapter.(PlaybackInventoryReader)
	return reader, ok
}

func (registry *Registry) IncrementalPlaybackReader(kind Kind) (IncrementalPlaybackReader, bool) {
	adapter, err := registry.Adapter(kind)
	if err != nil {
		return nil, false
	}
	reader, ok := adapter.(IncrementalPlaybackReader)
	return reader, ok
}

func (registry *Registry) StateWriter(kind Kind) (StateWriter, error) {
	adapter, err := registry.Adapter(kind)
	if err != nil {
		return nil, err
	}
	writer, ok := adapter.(StateWriter)
	if !ok {
		return nil, fmt.Errorf("provider %q does not support playback writes", kind)
	}
	return writer, nil
}

func (registry *Registry) PlaybackReader(kind Kind) (PlaybackReader, error) {
	adapter, err := registry.Adapter(kind)
	if err != nil {
		return nil, err
	}
	reader, ok := adapter.(PlaybackReader)
	if !ok {
		return nil, fmt.Errorf("provider %q does not support playback reads", kind)
	}
	return reader, nil
}

func (registry *Registry) ActiveSessionReader(kind Kind) (ActiveSessionReader, error) {
	adapter, err := registry.Adapter(kind)
	if err != nil {
		return nil, err
	}
	reader, ok := adapter.(ActiveSessionReader)
	if !ok {
		return nil, fmt.Errorf("provider %q does not expose active sessions", kind)
	}
	return reader, nil
}

func (registry *Registry) AccountCredentialProvisioner(kind Kind) (AccountCredentialProvisioner, error) {
	adapter, err := registry.Adapter(kind)
	if err != nil {
		return nil, err
	}
	provisioner, ok := adapter.(AccountCredentialProvisioner)
	if !ok {
		return nil, fmt.Errorf("provider %q does not support account credential provisioning", kind)
	}
	return provisioner, nil
}

func CapabilitiesFor(kind Kind) (Capabilities, error) {
	capabilities := Capabilities{
		PlaybackStates: true, ResumePosition: true, ActiveSessionGuard: true,
		AccountCredentials: "connection", ActiveSessionIdentity: "remote_id",
	}
	switch kind {
	case Plex:
		capabilities.AccountCredentials = "per_account"
		capabilities.ActiveSessionIdentity = "display_name"
	case Jellyfin, Emby:
		capabilities.LastPlayedAtWrite = true
	default:
		return Capabilities{}, fmt.Errorf("unsupported provider %q", kind)
	}
	return capabilities, nil
}

func NormalizeBaseURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	parsed, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("parse server URL: %w", err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", errors.New("server URL must use http or https")
	}
	if parsed.Host == "" {
		return "", errors.New("server URL must include a host")
	}
	if parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", errors.New("server URL cannot contain credentials, a query, or a fragment")
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	return parsed.String(), nil
}

func SupportedCollectionType(value string) bool {
	switch strings.ToLower(value) {
	case "movie", "movies", "show", "shows", "tv", "tvshows", "mixed":
		return true
	default:
		return false
	}
}
