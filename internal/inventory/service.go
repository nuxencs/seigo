package inventory

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/nuxencs/seigo/internal/connections"
	"github.com/nuxencs/seigo/internal/logging"
	"github.com/nuxencs/seigo/internal/people"
	"github.com/nuxencs/seigo/internal/providers"
	"github.com/rs/zerolog"
)

var (
	ErrCandidateNotFound = errors.New("match candidate not found")
	ErrScanInProgress    = errors.New("inventory scan is already in progress")
)

type Repository interface {
	ReplaceInventorySnapshots(context.Context, []AccountSnapshot) error
	ReplaceInventorySnapshotsChecked(context.Context, []AccountSnapshot) (bool, error)
	ListAccountItems(context.Context) ([]AccountItem, error)
	ListServerItems(context.Context) ([]ServerItem, error)
	ListManualMatches(context.Context) ([]ManualLink, error)
	ListMatchDismissals(context.Context) ([]ManualLink, error)
	SetMatchDismissed(context.Context, string, string, bool, time.Time) error
	MatchComponent(context.Context, string, string) (MatchComponent, error)
	SaveMatchDismissal(context.Context, ManualLink, bool, time.Time, MatchResult) error
	SaveMatchApproval(context.Context, ManualLink, time.Time, MatchResult) error
	ReplaceMatchResults(context.Context, MatchResult) error
	CreateManualMatch(context.Context, string, string, time.Time) error
	InventoryView(context.Context) (View, error)
	PlaybackInventory(context.Context, string) (PlaybackView, error)
	PlaybackInventoryForGroups(context.Context, []PlaybackGroupKey) (PlaybackView, error)
	InventoryPage(context.Context, PageRequest) (Page, error)
	MatchCandidate(context.Context, string) (Candidate, bool, error)
	ListMatchConflicts(context.Context, int) ([]Candidate, error)
	LookupAccountItems(context.Context, LookupRequest) ([]AccountItem, error)
	InventorySummary(context.Context, providers.MediaType) (Summary, error)
	UpdateAccountPlayback(context.Context, string, string, string, providers.Playback) (bool, error)
	PlaybackRefreshTarget(context.Context, string, string, string) (string, string, string, error)
	ConnectionPollState(context.Context, string, []string) (ConnectionPollState, error)
	CanonicalIDsForServerItems(context.Context, []string) (map[string]string, error)
	LookupAccountItemsByRemoteIDs(context.Context, string, string, string, []string) (map[string]StoredActivePlayback, error)
	ApplyPlaybackPollUpdates(context.Context, string, time.Time, []PlaybackUpdate) error
}

type Service struct {
	repository  Repository
	connections *connections.Service
	people      *people.Service
	providers   *providers.Registry
	logger      zerolog.Logger
	now         func() time.Time
	matchMu     sync.Mutex
	matchDirty  bool
	scanMu      sync.RWMutex
	scanStatus  ScanStatus
	scanIssues  []ScanIssue
}

func NewService(repository Repository, connectionService *connections.Service, peopleService *people.Service, registry *providers.Registry, logger zerolog.Logger) *Service {
	logger = logger.With().Str("component", "inventory").Logger()
	// A previous process can stop after saving inventory but before rebuilding matches.
	return &Service{repository: repository, connections: connectionService, people: peopleService, providers: registry, logger: logger, now: time.Now, matchDirty: true}
}

func (service *Service) Scan(ctx context.Context) (View, error) {
	if !service.beginScan() {
		return View{}, ErrScanInProgress
	}
	view, _, err := service.scanAcquired(ctx, scanOutputFull)
	return view, err
}

func (service *Service) ScanPlayback(ctx context.Context) (PlaybackView, error) {
	if !service.beginScan() {
		return PlaybackView{}, ErrScanInProgress
	}
	_, view, err := service.scanAcquired(ctx, scanOutputPlayback)
	return view, err
}

// PollPlayback checks providers for active playback changes without re-reading
// full library metadata or unwatched catalog items, falling back per library
// when new, missing, or unscanned media is encountered.
func (service *Service) PollPlayback(ctx context.Context) (PollResult, error) {
	if !service.beginScan() {
		return PollResult{}, ErrScanInProgress
	}
	return service.pollAcquired(ctx)
}

func (service *Service) StartScan(ctx context.Context) (ScanStatus, error) {
	if !service.beginScan() {
		return service.Status(), nil
	}
	go func() {
		_, _, _ = service.scanAcquired(ctx, scanOutputNone)
	}()
	return service.Status(), nil
}

func (service *Service) Page(ctx context.Context, request PageRequest) (Page, error) {
	page, err := service.repository.InventoryPage(ctx, request.Normalize())
	if err != nil {
		return Page{}, err
	}
	service.scanMu.RLock()
	page.Scan = service.scanStatus
	page.Issues = append([]ScanIssue(nil), service.scanIssues...)
	service.scanMu.RUnlock()
	if page.Scan.State == "" {
		page.Scan.State = "idle"
		if !page.Summary.LastScanAt.IsZero() {
			completedAt := page.Summary.LastScanAt
			page.Scan.State = "completed"
			page.Scan.CompletedAt = &completedAt
		}
	}
	return page, nil
}

func (service *Service) SummaryView(ctx context.Context, mediaType providers.MediaType) (SummaryView, error) {
	summary, err := service.repository.InventorySummary(ctx, mediaType)
	if err != nil {
		return SummaryView{}, err
	}
	service.scanMu.RLock()
	view := SummaryView{
		Summary: summary,
		Scan:    service.scanStatus,
		Issues:  append([]ScanIssue(nil), service.scanIssues...),
	}
	service.scanMu.RUnlock()
	if view.Scan.State == "" {
		view.Scan.State = "idle"
		if !summary.LastScanAt.IsZero() {
			completedAt := summary.LastScanAt
			view.Scan.State = "completed"
			view.Scan.CompletedAt = &completedAt
		}
	}
	return view, nil
}

func (service *Service) Status() ScanStatus {
	service.scanMu.RLock()
	defer service.scanMu.RUnlock()
	return service.scanStatus
}

// RunIfIdle runs a local data mutation only when no inventory scan is active.
// Holding scanMu prevents a new scan from starting before the mutation finishes.
func (service *Service) RunIfIdle(operation func() error) error {
	service.scanMu.Lock()
	defer service.scanMu.Unlock()
	if service.scanStatus.State == "running" {
		return ErrScanInProgress
	}
	return operation()
}

func (service *Service) Lookup(ctx context.Context, request LookupRequest) ([]AccountItem, error) {
	return service.repository.LookupAccountItems(ctx, request)
}

func (service *Service) RefreshPlayback(ctx context.Context, request PlaybackRefreshRequest) (result PlaybackRefreshResult, refreshErr error) {
	started := time.Now()
	metrics := providers.NewRequestMetrics()
	ctx = providers.WithRequestMetrics(ctx, metrics)
	defer func() {
		logger := logging.FromContext(ctx, service.logger)
		event := logger.Info()
		if refreshErr != nil {
			event = logger.Warn().Err(refreshErr)
		}
		snapshot := metrics.Snapshot()
		event.Str("connection_id", request.ConnectionID).Str("provider", string(result.ProviderKind)).
			Bool("updated", result.Updated).Str("reason", result.Reason).
			Int("provider_requests", snapshot.Requests).Int64("provider_response_bytes", snapshot.ResponseBytes).
			Int64("duration_ms", time.Since(started).Milliseconds()).Msg("playback refresh completed")
	}()
	result.Reason = "incomplete_hint"
	if request.ConnectionID == "" || request.RemoteItemID == "" {
		return result, nil
	}
	connectionList, err := service.connections.List(ctx)
	if err != nil {
		return result, err
	}
	var selectedConnection *connections.Connection
	for index := range connectionList {
		if connectionList[index].ID == request.ConnectionID {
			selectedConnection = &connectionList[index]
			break
		}
	}
	result.Reason = "connection_not_found"
	if selectedConnection == nil {
		return result, nil
	}
	result.ProviderKind = selectedConnection.Kind
	var selectedAccount *connections.RemoteAccount
	for index := range selectedConnection.Accounts {
		account := &selectedConnection.Accounts[index]
		if request.AccountRemoteID != "" && account.RemoteID == request.AccountRemoteID {
			selectedAccount = account
			break
		}
	}
	if selectedAccount == nil && request.AccountName != "" {
		for index := range selectedConnection.Accounts {
			account := &selectedConnection.Accounts[index]
			if !strings.EqualFold(account.Name, request.AccountName) {
				continue
			}
			if selectedAccount != nil {
				result.Reason = "ambiguous_account"
				return result, nil
			}
			selectedAccount = account
		}
	}
	result.Reason = "account_not_found"
	if selectedAccount == nil {
		return result, nil
	}
	result.Reason = "provider_error"
	connection, account, endpoint, err := service.connections.InventoryAccess(ctx, selectedAccount.ID)
	if err != nil {
		return result, err
	}
	reader, err := service.providers.PlaybackReader(connection.Kind)
	if err != nil {
		return result, err
	}
	playback, found, err := reader.ReadPlayback(ctx, providers.PlaybackReadRequest{
		Endpoint: endpoint, AccountRemoteID: account.RemoteID, RemoteItemID: request.RemoteItemID,
	})
	if err != nil {
		return result, err
	}
	result.Reason = "provider_item_not_found"
	if !found {
		return result, nil
	}
	result.Updated, err = service.repository.UpdateAccountPlayback(ctx, account.ID, connection.ID, request.RemoteItemID, playback)
	result.Reason = "item_not_in_inventory"
	if result.Updated {
		result.Reason = "updated"
		accountItemID, personID, canonicalID, targetErr := service.repository.PlaybackRefreshTarget(ctx, account.ID, connection.ID, request.RemoteItemID)
		if targetErr != nil {
			return result, targetErr
		}
		result.AccountItemID = accountItemID
		result.PersonID = personID
		result.CanonicalID = canonicalID
	}
	return result, err
}

func (service *Service) RecentConflicts(ctx context.Context, limit int) ([]Candidate, error) {
	if limit <= 0 {
		return []Candidate{}, nil
	}
	return service.repository.ListMatchConflicts(ctx, limit)
}

func (service *Service) beginScan() bool {
	service.scanMu.Lock()
	defer service.scanMu.Unlock()
	if service.scanStatus.State == "running" {
		return false
	}
	startedAt := service.now().UTC()
	service.scanStatus = ScanStatus{State: "running", StartedAt: &startedAt}
	return true
}

type scanOutput int

const (
	scanOutputFull scanOutput = iota
	scanOutputPlayback
	scanOutputNone
)

func (service *Service) scanAcquired(ctx context.Context, output scanOutput) (view View, playbackView PlaybackView, scanErr error) {
	scanStartedAt := time.Now()
	mode := output.String()
	logger := logging.FromContext(ctx, service.logger)
	logger.Info().Str("mode", mode).Msg("inventory scan started")
	providerMetrics := providers.NewRequestMetrics()
	ctx = providers.WithRequestMetrics(ctx, providerMetrics)
	var providerDuration, persistenceDuration, matchDuration, viewDuration time.Duration
	var providerItemCount, snapshotCount int
	issues := make([]ScanIssue, 0)
	defer func() {
		completedAt := service.now().UTC()
		service.scanMu.Lock()
		service.scanStatus.CompletedAt = &completedAt
		if scanErr != nil {
			service.scanStatus.State = "failed"
			service.scanStatus.Error = scanErr.Error()
		} else {
			service.scanStatus.State = "completed"
			service.scanStatus.Error = ""
		}
		service.scanIssues = append([]ScanIssue(nil), issues...)
		service.scanMu.Unlock()
		requestMetrics := providerMetrics.Snapshot()
		event := logger.Info()
		message := "inventory scan completed"
		state := "completed"
		if scanErr != nil {
			event = logger.Error().Err(scanErr)
			message = "inventory scan failed"
			state = "failed"
		}
		if len(issues) > 0 {
			if scanErr == nil {
				event = logger.Warn()
				state = "degraded"
			}
			event.Str("issue_summary", SummarizeIssues(issues))
		}
		event.
			Str("mode", mode).Str("state", state).
			Int64("duration_ms", time.Since(scanStartedAt).Milliseconds()).
			Int64("provider_read_total_ms", providerDuration.Milliseconds()).
			Int64("provider_request_total_ms", requestMetrics.RequestDuration.Milliseconds()).
			Int64("provider_http_wall_ms", requestMetrics.ActiveDuration.Milliseconds()).
			Int("provider_requests", requestMetrics.Requests).
			Int64("provider_response_bytes", requestMetrics.ResponseBytes).
			Int("provider_max_concurrent", requestMetrics.MaxConcurrent).
			Int64("persistence_ms", persistenceDuration.Milliseconds()).
			Int64("matching_ms", matchDuration.Milliseconds()).
			Int64("view_ms", viewDuration.Milliseconds()).
			Int("provider_items", providerItemCount).
			Int("snapshots", snapshotCount).
			Int("issues", len(issues)).
			Msg(message)
	}()

	peopleList, err := service.people.List(ctx)
	if err != nil {
		return View{}, PlaybackView{}, fmt.Errorf("list People for inventory: %w", err)
	}
	connectionsList, err := service.connections.List(ctx)
	if err != nil {
		return View{}, PlaybackView{}, fmt.Errorf("list connections for inventory: %w", err)
	}
	now := service.now().UTC()
	accountsByConnection := make(map[string][]mappedAccount, len(connectionsList))
	for _, person := range peopleList {
		for _, mapping := range person.Mappings {
			accountsByConnection[mapping.Account.ConnectionID] = append(accountsByConnection[mapping.Account.ConnectionID], mappedAccount{
				personID: person.ID,
				account:  mapping.Account,
			})
		}
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	results := make([]connectionScan, len(connectionsList))
	serverSlots := make(chan struct{}, maximumConcurrentInventoryServers)
	var scans sync.WaitGroup
	for index, connection := range connectionsList {
		mappedAccounts := accountsByConnection[connection.ID]
		if len(mappedAccounts) == 0 {
			continue
		}
		scans.Go(func() {
			select {
			case serverSlots <- struct{}{}:
				defer func() { <-serverSlots }()
			case <-ctx.Done():
				return
			}
			result, err := service.scanConnection(ctx, connection, mappedAccounts, now)
			results[index] = result
			if err != nil {
				cancel(err)
			}
		})
	}
	scans.Wait()
	serverChanged := false
	for _, result := range results {
		issues = append(issues, result.issues...)
		providerDuration += result.providerDuration
		persistenceDuration += result.persistenceDuration
		providerItemCount += result.providerItems
		snapshotCount += result.snapshots
		serverChanged = serverChanged || result.serverChanged
	}
	if err := context.Cause(ctx); err != nil {
		return View{}, PlaybackView{}, err
	}
	matchStartedAt := time.Now()
	if err := service.rebuildMatchesIfNeeded(ctx, serverChanged); err != nil {
		return View{}, PlaybackView{}, err
	}
	matchDuration = time.Since(matchStartedAt)
	viewStartedAt := time.Now()
	switch output {
	case scanOutputFull:
		view, err = service.repository.InventoryView(ctx)
		view.Issues = issues
	case scanOutputPlayback:
		playbackView, err = service.repository.PlaybackInventory(ctx, "")
		playbackView.Issues = issues
	}
	viewDuration = time.Since(viewStartedAt)
	if err != nil {
		return View{}, PlaybackView{}, err
	}
	return view, playbackView, nil
}

func (output scanOutput) String() string {
	switch output {
	case scanOutputFull:
		return "full"
	case scanOutputPlayback:
		return "playback"
	case scanOutputNone:
		return "background"
	default:
		return "unknown"
	}
}

// PlaybackView returns one person's playback state, or all people when personID is empty.
func (service *Service) PlaybackView(ctx context.Context, personID string) (PlaybackView, error) {
	return service.repository.PlaybackInventory(ctx, personID)
}

// PlaybackViewForGroups returns playback state for only the requested Person media groups.
func (service *Service) PlaybackViewForGroups(ctx context.Context, groups []PlaybackGroupKey) (PlaybackView, error) {
	return service.repository.PlaybackInventoryForGroups(ctx, groups)
}

func (service *Service) Summary(ctx context.Context) (Summary, error) {
	return service.repository.InventorySummary(ctx, "")
}

func (service *Service) Approve(ctx context.Context, candidateID string) (View, error) {
	if err := service.ApproveMatch(ctx, candidateID); err != nil {
		return View{}, err
	}
	return service.repository.InventoryView(ctx)
}

// ApproveMatch approves a review candidate by updating only its connected match component.
func (service *Service) ApproveMatch(ctx context.Context, candidateID string) error {
	service.matchMu.Lock()
	defer service.matchMu.Unlock()
	if service.matchDirty {
		if err := service.rebuildMatchesLocked(ctx); err != nil {
			return err
		}
	}
	selected, found, err := service.repository.MatchCandidate(ctx, candidateID)
	if err != nil {
		return err
	}
	if !found {
		return ErrCandidateNotFound
	}
	left, right := orderedPair(selected.LeftID, selected.RightID)
	component, err := service.repository.MatchComponent(ctx, left, right)
	if err != nil {
		return err
	}
	pair := ManualLink{LeftID: left, RightID: right}
	component.Dismissed = slices.DeleteFunc(component.Dismissed, func(link ManualLink) bool { return link == pair })
	if !slices.Contains(component.Manual, pair) {
		component.Manual = append(component.Manual, pair)
		slices.SortFunc(component.Manual, func(a, b ManualLink) int {
			return cmp.Or(cmp.Compare(a.LeftID, b.LeftID), cmp.Compare(a.RightID, b.RightID))
		})
	}
	result := MatchWithDismissals(component.Items, component.Manual, component.Dismissed, true)
	return service.repository.SaveMatchApproval(ctx, pair, service.now().UTC(), result)
}

func (service *Service) SetDismissed(ctx context.Context, candidateID string, dismissed bool) error {
	service.matchMu.Lock()
	defer service.matchMu.Unlock()
	// A scan can introduce new links that the saved match groups do not contain yet.
	if service.matchDirty {
		if err := service.rebuildMatchesLocked(ctx); err != nil {
			return err
		}
	}
	selected, found, err := service.repository.MatchCandidate(ctx, candidateID)
	if err != nil {
		return err
	}
	if !found {
		return ErrCandidateNotFound
	}
	left, right := orderedPair(selected.LeftID, selected.RightID)
	component, err := service.repository.MatchComponent(ctx, left, right)
	if err != nil {
		return err
	}
	pair := ManualLink{LeftID: left, RightID: right}
	component.Dismissed = slices.DeleteFunc(component.Dismissed, func(link ManualLink) bool { return link == pair })
	if dismissed {
		component.Dismissed = append(component.Dismissed, pair)
	}
	result := MatchWithDismissals(component.Items, component.Manual, component.Dismissed, true)
	return service.repository.SaveMatchDismissal(ctx, pair, dismissed, service.now().UTC(), result)
}

func (service *Service) rebuildMatchesIfNeeded(ctx context.Context, force bool) error {
	service.matchMu.Lock()
	defer service.matchMu.Unlock()
	if !force && !service.matchDirty {
		return nil
	}
	return service.rebuildMatchesLocked(ctx)
}

func (service *Service) rebuildMatches(ctx context.Context) error {
	service.matchMu.Lock()
	defer service.matchMu.Unlock()
	return service.rebuildMatchesLocked(ctx)
}

func (service *Service) rebuildMatchesLocked(ctx context.Context) error {
	items, err := service.repository.ListServerItems(ctx)
	if err != nil {
		return fmt.Errorf("list inventory for matching: %w", err)
	}
	manual, err := service.repository.ListManualMatches(ctx)
	if err != nil {
		return fmt.Errorf("list manual matches: %w", err)
	}
	dismissed, err := service.repository.ListMatchDismissals(ctx)
	if err != nil {
		return fmt.Errorf("list dismissed matches: %w", err)
	}
	result := MatchWithDismissals(items, manual, dismissed, true)
	sort.Slice(result.Decisions, func(left, right int) bool {
		return result.Decisions[left].ServerItemID < result.Decisions[right].ServerItemID
	})
	if err := service.repository.ReplaceMatchResults(ctx, result); err != nil {
		return fmt.Errorf("save match results: %w", err)
	}
	service.matchDirty = false
	return nil
}

func (service *Service) saveInventorySnapshots(ctx context.Context, snapshots []AccountSnapshot) (bool, error) {
	service.matchMu.Lock()
	defer service.matchMu.Unlock()
	serverChanged, err := service.repository.ReplaceInventorySnapshotsChecked(ctx, snapshots)
	if err != nil {
		return false, err
	}
	if serverChanged {
		service.matchDirty = true
	}
	return serverChanged, nil
}

// RebuildMatches reapplies automatic and manual identity decisions to the
// current server inventory after match configuration changes.
func (service *Service) RebuildMatches(ctx context.Context) error {
	return service.rebuildMatches(ctx)
}
