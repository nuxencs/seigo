package inventory

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/nuxencs/seigo/internal/connections"
	"github.com/nuxencs/seigo/internal/id"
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
	ListAccountItems(context.Context) ([]AccountItem, error)
	ListServerItems(context.Context) ([]ServerItem, error)
	ListManualMatches(context.Context) ([]ManualLink, error)
	ReplaceMatchResults(context.Context, MatchResult) error
	CreateManualMatch(context.Context, string, string, time.Time) error
	InventoryView(context.Context) (View, error)
	PlaybackInventory(context.Context) (PlaybackView, error)
	InventoryPage(context.Context, PageRequest) (Page, error)
	MatchCandidate(context.Context, string) (Candidate, bool, error)
	ListMatchConflicts(context.Context, int) ([]Candidate, error)
	LookupAccountItems(context.Context, LookupRequest) ([]AccountItem, error)
	InventorySummary(context.Context, providers.MediaType) (Summary, error)
	UpdateAccountPlayback(context.Context, string, string, string, providers.Playback) (bool, error)
}

type Service struct {
	repository  Repository
	connections *connections.Service
	people      *people.Service
	providers   *providers.Registry
	logger      zerolog.Logger
	now         func() time.Time
	scanMu      sync.RWMutex
	scanStatus  ScanStatus
	scanIssues  []ScanIssue
}

func NewService(repository Repository, connectionService *connections.Service, peopleService *people.Service, registry *providers.Registry, logger zerolog.Logger) *Service {
	logger = logger.With().Str("component", "inventory").Logger()
	return &Service{repository: repository, connections: connectionService, people: peopleService, providers: registry, logger: logger, now: time.Now}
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

func (service *Service) RefreshPlayback(ctx context.Context, request PlaybackRefreshRequest) (bool, error) {
	if request.ConnectionID == "" || request.RemoteItemID == "" {
		return false, nil
	}
	connectionList, err := service.connections.List(ctx)
	if err != nil {
		return false, err
	}
	var selectedConnection *connections.Connection
	for index := range connectionList {
		if connectionList[index].ID == request.ConnectionID {
			selectedConnection = &connectionList[index]
			break
		}
	}
	if selectedConnection == nil {
		return false, nil
	}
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
				return false, nil
			}
			selectedAccount = account
		}
	}
	if selectedAccount == nil {
		return false, nil
	}
	connection, account, endpoint, err := service.connections.InventoryAccess(ctx, selectedAccount.ID)
	if err != nil {
		return false, err
	}
	reader, err := service.providers.PlaybackReader(connection.Kind)
	if err != nil {
		return false, err
	}
	playback, found, err := reader.ReadPlayback(ctx, providers.PlaybackReadRequest{
		Endpoint: endpoint, AccountRemoteID: account.RemoteID, RemoteItemID: request.RemoteItemID,
	})
	if err != nil || !found {
		return false, err
	}
	return service.repository.UpdateAccountPlayback(ctx, account.ID, connection.ID, request.RemoteItemID, playback)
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
	service.logger.Info().Str("mode", mode).Msg("inventory scan started")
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
		event := service.logger.Info()
		message := "inventory scan completed"
		if scanErr != nil {
			event = service.logger.Error().Err(scanErr)
			message = "inventory scan failed"
		}
		if len(issues) > 0 {
			event.Str("issue_summary", scanIssueSummary(issues))
		}
		event.
			Str("mode", mode).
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
	type mappedAccount struct {
		personID string
		account  connections.RemoteAccount
	}
	accountsByConnection := make(map[string][]mappedAccount, len(connectionsList))
	for _, person := range peopleList {
		for _, mapping := range person.Mappings {
			accountsByConnection[mapping.Account.ConnectionID] = append(accountsByConnection[mapping.Account.ConnectionID], mappedAccount{
				personID: person.ID,
				account:  mapping.Account,
			})
		}
	}
	for _, connection := range connectionsList {
		mappedAccounts := accountsByConnection[connection.ID]
		if len(mappedAccounts) == 0 {
			continue
		}
		reader, err := service.providers.InventoryReader(connection.Kind)
		if err != nil {
			for _, mapped := range mappedAccounts {
				issues = append(issues, ScanIssue{
					ConnectionID: connection.ID, ConnectionName: connection.Name,
					AccountID: mapped.account.ID, AccountName: mapped.account.Name, Message: err.Error(),
				})
			}
			continue
		}
		type accountAccess struct {
			mappedAccount
			remote   connections.RemoteAccount
			endpoint providers.Endpoint
		}
		accesses := make([]accountAccess, 0, len(mappedAccounts))
		for _, mapped := range mappedAccounts {
			_, account, endpoint, err := service.connections.InventoryAccess(ctx, mapped.account.ID)
			if err != nil {
				issues = append(issues, ScanIssue{
					ConnectionID: connection.ID, ConnectionName: connection.Name,
					AccountID: mapped.account.ID, AccountName: mapped.account.Name,
					Message: fmt.Sprintf("prepare %s account: %v", connection.Kind, err),
				})
				continue
			}
			accesses = append(accesses, accountAccess{mappedAccount: mapped, remote: account, endpoint: endpoint})
		}
		for _, library := range connection.Libraries {
			if !library.Enabled || !library.Supported {
				continue
			}
			type accountResult struct {
				snapshot         AccountSnapshot
				providerItems    int
				providerDuration time.Duration
				err              error
			}
			results := make([]accountResult, len(accesses))
			semaphore := make(chan struct{}, providers.MaximumConcurrentInventoryRequestsPerServer)
			var waitGroup sync.WaitGroup
			for index := range accesses {
				waitGroup.Add(1)
				go func() {
					defer waitGroup.Done()
					select {
					case semaphore <- struct{}{}:
						defer func() { <-semaphore }()
					case <-ctx.Done():
						results[index].err = ctx.Err()
						return
					}
					access := accesses[index]
					requestStartedAt := time.Now()
					providerItems, err := reader.ReadInventory(ctx, providers.InventoryRequest{
						Endpoint: access.endpoint, AccountRemoteID: access.remote.RemoteID,
						LibraryRemoteID: library.RemoteID, CollectionType: library.CollectionType,
					})
					results[index].providerDuration = time.Since(requestStartedAt)
					if err != nil {
						results[index].err = err
						return
					}
					results[index].providerItems = len(providerItems)
					items := make([]AccountItem, 0, len(providerItems))
					for _, item := range providerItems {
						if item.RemoteID == "" || item.Title == "" {
							continue
						}
						if item.Playback.DurationMS == 0 {
							item.Playback.DurationMS = item.DurationMS
						}
						items = append(items, AccountItem{
							ID:           id.Derive("source-item", access.remote.ID, item.RemoteID),
							ServerItemID: id.Derive("server-item", connection.ID, item.RemoteID), PersonID: access.personID,
							RemoteAccountID: access.remote.ID, LibraryID: library.ID, ConnectionID: connection.ID,
							ProviderKind: connection.Kind, RemoteID: item.RemoteID, MediaType: item.Type,
							Title: item.Title, NormalizedTitle: normalizeTitle(item.Title), Year: item.Year,
							SeriesTitle: item.SeriesTitle, SeasonNumber: item.SeasonNumber, EpisodeNumber: item.EpisodeNumber,
							DurationMS: item.DurationMS, Path: item.Path, NormalizedPath: normalizePath(item.Path),
							DirectIDs: item.DirectIDs, SeriesIDs: item.SeriesIDs, Playback: item.Playback, ScannedAt: now,
						})
					}
					results[index].snapshot = AccountSnapshot{AccountID: access.remote.ID, LibraryID: library.ID, Items: items}
				}()
			}
			waitGroup.Wait()
			snapshots := make([]AccountSnapshot, 0, len(results))
			for index, result := range results {
				providerDuration += result.providerDuration
				providerItemCount += result.providerItems
				access := accesses[index]
				if result.err != nil {
					issues = append(issues, ScanIssue{
						ConnectionID: connection.ID, ConnectionName: connection.Name,
						AccountID: access.remote.ID, AccountName: access.remote.Name,
						LibraryID: library.ID, LibraryName: library.Name,
						Message: fmt.Sprintf("read %s library: %v", connection.Kind, result.err),
					})
					continue
				}
				snapshots = append(snapshots, result.snapshot)
			}
			if len(snapshots) > 0 {
				persistenceStartedAt := time.Now()
				if err := service.repository.ReplaceInventorySnapshots(ctx, snapshots); err != nil {
					return View{}, PlaybackView{}, fmt.Errorf("save inventory: %w", err)
				}
				persistenceDuration += time.Since(persistenceStartedAt)
				snapshotCount += len(snapshots)
			}
		}
	}
	matchStartedAt := time.Now()
	if err := service.rebuildMatches(ctx); err != nil {
		return View{}, PlaybackView{}, err
	}
	matchDuration = time.Since(matchStartedAt)
	viewStartedAt := time.Now()
	switch output {
	case scanOutputFull:
		view, err = service.repository.InventoryView(ctx)
		view.Issues = issues
	case scanOutputPlayback:
		playbackView, err = service.repository.PlaybackInventory(ctx)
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

func scanIssueSummary(issues []ScanIssue) string {
	seen := make(map[string]bool, len(issues))
	messages := make([]string, 0, min(len(issues), 3))
	for _, issue := range issues {
		message := issue.Message
		if issue.ConnectionName != "" {
			message = issue.ConnectionName + ": " + message
		}
		if message == "" || seen[message] {
			continue
		}
		seen[message] = true
		messages = append(messages, message)
		if len(messages) == 3 {
			break
		}
	}
	return strings.Join(messages, "; ")
}

func (service *Service) View(ctx context.Context) (View, error) {
	return service.repository.InventoryView(ctx)
}

func (service *Service) PlaybackView(ctx context.Context) (PlaybackView, error) {
	return service.repository.PlaybackInventory(ctx)
}

func (service *Service) Summary(ctx context.Context) (Summary, error) {
	return service.repository.InventorySummary(ctx, "")
}

func (service *Service) Approve(ctx context.Context, candidateID string) (View, error) {
	selected, found, err := service.repository.MatchCandidate(ctx, candidateID)
	if err != nil {
		return View{}, err
	}
	if !found {
		return View{}, ErrCandidateNotFound
	}
	left, right := orderedPair(selected.LeftID, selected.RightID)
	if err := service.repository.CreateManualMatch(ctx, left, right, service.now().UTC()); err != nil {
		return View{}, fmt.Errorf("approve match: %w", err)
	}
	if err := service.rebuildMatches(ctx); err != nil {
		return View{}, err
	}
	return service.repository.InventoryView(ctx)
}

func (service *Service) rebuildMatches(ctx context.Context) error {
	items, err := service.repository.ListServerItems(ctx)
	if err != nil {
		return fmt.Errorf("list inventory for matching: %w", err)
	}
	manual, err := service.repository.ListManualMatches(ctx)
	if err != nil {
		return fmt.Errorf("list manual matches: %w", err)
	}
	result := Match(items, manual, true)
	sort.Slice(result.Decisions, func(left, right int) bool {
		return result.Decisions[left].ServerItemID < result.Decisions[right].ServerItemID
	})
	if err := service.repository.ReplaceMatchResults(ctx, result); err != nil {
		return fmt.Errorf("save match results: %w", err)
	}
	return nil
}

// RebuildMatches reapplies automatic and manual identity decisions to the
// current server inventory after match configuration changes.
func (service *Service) RebuildMatches(ctx context.Context) error {
	return service.rebuildMatches(ctx)
}
