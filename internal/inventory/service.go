package inventory

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/nuxencs/seigo/internal/connections"
	"github.com/nuxencs/seigo/internal/id"
	"github.com/nuxencs/seigo/internal/people"
	"github.com/nuxencs/seigo/internal/providers"
)

var (
	ErrCandidateNotFound = errors.New("match candidate not found")
	ErrScanInProgress    = errors.New("inventory scan is already in progress")
)

type Repository interface {
	ReplaceInventory(context.Context, string, string, []AccountItem) error
	ListAccountItems(context.Context) ([]AccountItem, error)
	ListServerItems(context.Context) ([]ServerItem, error)
	ListManualMatches(context.Context) ([]ManualLink, error)
	ReplaceMatchResults(context.Context, MatchResult) error
	CreateManualMatch(context.Context, string, string, time.Time) error
	InventoryView(context.Context) (View, error)
	InventoryPage(context.Context, PageRequest) (Page, error)
	MatchCandidate(context.Context, string) (Candidate, bool, error)
	ListMatchConflicts(context.Context, int) ([]Candidate, error)
	LookupAccountItems(context.Context, LookupRequest) ([]AccountItem, error)
}

type Service struct {
	repository  Repository
	connections *connections.Service
	people      *people.Service
	providers   *providers.Registry
	now         func() time.Time
	scanMu      sync.RWMutex
	scanStatus  ScanStatus
	scanIssues  []ScanIssue
}

func NewService(repository Repository, connectionService *connections.Service, peopleService *people.Service, registry *providers.Registry) *Service {
	return &Service{repository: repository, connections: connectionService, people: peopleService, providers: registry, now: time.Now}
}

func (service *Service) Scan(ctx context.Context) (View, error) {
	if !service.beginScan() {
		return View{}, ErrScanInProgress
	}
	return service.scanAcquired(ctx)
}

func (service *Service) StartScan(ctx context.Context) (ScanStatus, error) {
	if !service.beginScan() {
		return service.Status(), nil
	}
	go func() {
		_, _ = service.scanAcquired(ctx)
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

func (service *Service) scanAcquired(ctx context.Context) (view View, scanErr error) {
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
		service.scanIssues = append([]ScanIssue(nil), view.Issues...)
		service.scanMu.Unlock()
	}()

	peopleList, err := service.people.List(ctx)
	if err != nil {
		return View{}, fmt.Errorf("list People for inventory: %w", err)
	}
	connectionsList, err := service.connections.List(ctx)
	if err != nil {
		return View{}, fmt.Errorf("list connections for inventory: %w", err)
	}
	connectionByID := make(map[string]connections.Connection, len(connectionsList))
	for _, connection := range connectionsList {
		connectionByID[connection.ID] = connection
	}

	now := service.now().UTC()
	issues := make([]ScanIssue, 0)
	for _, person := range peopleList {
		for _, mapping := range person.Mappings {
			connection, ok := connectionByID[mapping.Account.ConnectionID]
			if !ok {
				continue
			}
			_, account, endpoint, err := service.connections.InventoryAccess(ctx, mapping.Account.ID)
			if err != nil {
				issues = append(issues, ScanIssue{
					ConnectionID: connection.ID, ConnectionName: connection.Name,
					AccountID: mapping.Account.ID, AccountName: mapping.Account.Name,
					Message: fmt.Sprintf("prepare %s account: %v", connection.Kind, err),
				})
				continue
			}
			reader, err := service.providers.InventoryReader(connection.Kind)
			if err != nil {
				issues = append(issues, ScanIssue{
					ConnectionID: connection.ID, ConnectionName: connection.Name,
					AccountID: account.ID, AccountName: account.Name, Message: err.Error(),
				})
				continue
			}
			for _, library := range connection.Libraries {
				if !library.Enabled || !library.Supported {
					continue
				}
				providerItems, err := reader.ReadInventory(ctx, providers.InventoryRequest{
					Endpoint: endpoint, AccountRemoteID: account.RemoteID,
					LibraryRemoteID: library.RemoteID, CollectionType: library.CollectionType,
				})
				if err != nil {
					issues = append(issues, ScanIssue{
						ConnectionID: connection.ID, ConnectionName: connection.Name,
						AccountID: account.ID, AccountName: account.Name,
						LibraryID: library.ID, LibraryName: library.Name,
						Message: fmt.Sprintf("read %s library: %v", connection.Kind, err),
					})
					continue
				}
				items := make([]AccountItem, 0, len(providerItems))
				for _, item := range providerItems {
					if item.RemoteID == "" || item.Title == "" {
						continue
					}
					if item.Playback.DurationMS == 0 {
						item.Playback.DurationMS = item.DurationMS
					}
					items = append(items, AccountItem{
						ID:           id.Derive("source-item", mapping.Account.ID, item.RemoteID),
						ServerItemID: id.Derive("server-item", connection.ID, item.RemoteID), PersonID: person.ID,
						RemoteAccountID: mapping.Account.ID, LibraryID: library.ID, ConnectionID: connection.ID,
						ProviderKind: connection.Kind, RemoteID: item.RemoteID, MediaType: item.Type,
						Title: item.Title, NormalizedTitle: normalizeTitle(item.Title), Year: item.Year,
						SeriesTitle: item.SeriesTitle, SeasonNumber: item.SeasonNumber, EpisodeNumber: item.EpisodeNumber,
						DurationMS: item.DurationMS, Path: item.Path, NormalizedPath: normalizePath(item.Path),
						DirectIDs: item.DirectIDs, SeriesIDs: item.SeriesIDs, Playback: item.Playback, ScannedAt: now,
					})
				}
				if err := service.repository.ReplaceInventory(ctx, mapping.Account.ID, library.ID, items); err != nil {
					return View{}, fmt.Errorf("save inventory: %w", err)
				}
			}
		}
	}
	if err := service.rebuildMatches(ctx); err != nil {
		return View{}, err
	}
	view, err = service.repository.InventoryView(ctx)
	if err != nil {
		return View{}, err
	}
	view.Issues = issues
	return view, nil
}

func (service *Service) View(ctx context.Context) (View, error) {
	return service.repository.InventoryView(ctx)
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
