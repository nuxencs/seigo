package inventory

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/nuxencs/seigo/internal/connections"
	"github.com/nuxencs/seigo/internal/id"
	"github.com/nuxencs/seigo/internal/people"
	"github.com/nuxencs/seigo/internal/providers"
)

var ErrCandidateNotFound = errors.New("match candidate not found")

type Repository interface {
	ReplaceInventory(context.Context, string, string, []SourceItem) error
	ListSourceItems(context.Context) ([]SourceItem, error)
	ListManualMatches(context.Context) ([]ManualLink, error)
	ReplaceMatchResults(context.Context, MatchResult) error
	CreateManualMatch(context.Context, string, string, time.Time) error
	InventoryView(context.Context) (View, error)
}

type Service struct {
	repository  Repository
	connections *connections.Service
	people      *people.Service
	providers   *providers.Registry
	now         func() time.Time
}

func NewService(repository Repository, connectionService *connections.Service, peopleService *people.Service, registry *providers.Registry) *Service {
	return &Service{repository: repository, connections: connectionService, people: peopleService, providers: registry, now: time.Now}
}

func (service *Service) Scan(ctx context.Context) (View, error) {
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
	for _, person := range peopleList {
		for _, mapping := range person.Mappings {
			connection, ok := connectionByID[mapping.Account.ConnectionID]
			if !ok {
				continue
			}
			_, account, endpoint, err := service.connections.InventoryAccess(ctx, mapping.Account.ID)
			if err != nil {
				return View{}, fmt.Errorf("prepare %s account %s: %w", connection.Kind, mapping.Account.Name, err)
			}
			reader, err := service.providers.InventoryReader(connection.Kind)
			if err != nil {
				return View{}, err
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
					return View{}, fmt.Errorf("read %s library %s for %s: %w", connection.Kind, library.Name, person.Name, err)
				}
				items := make([]SourceItem, 0, len(providerItems))
				for _, item := range providerItems {
					if item.RemoteID == "" || item.Title == "" {
						continue
					}
					if item.Playback.DurationMS == 0 {
						item.Playback.DurationMS = item.DurationMS
					}
					items = append(items, SourceItem{
						ID: id.Derive("source-item", mapping.Account.ID, item.RemoteID), PersonID: person.ID,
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
	return service.repository.InventoryView(ctx)
}

func (service *Service) View(ctx context.Context) (View, error) {
	return service.repository.InventoryView(ctx)
}

func (service *Service) Approve(ctx context.Context, candidateID string) (View, error) {
	view, err := service.repository.InventoryView(ctx)
	if err != nil {
		return View{}, err
	}
	var selected *Candidate
	for index := range view.Candidates {
		if view.Candidates[index].ID == candidateID {
			selected = &view.Candidates[index]
			break
		}
	}
	if selected == nil {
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
	items, err := service.repository.ListSourceItems(ctx)
	if err != nil {
		return fmt.Errorf("list inventory for matching: %w", err)
	}
	manual, err := service.repository.ListManualMatches(ctx)
	if err != nil {
		return fmt.Errorf("list manual matches: %w", err)
	}
	result := Match(items, manual, true)
	sort.Slice(result.Decisions, func(left, right int) bool {
		return result.Decisions[left].SourceItemID < result.Decisions[right].SourceItemID
	})
	if err := service.repository.ReplaceMatchResults(ctx, result); err != nil {
		return fmt.Errorf("save match results: %w", err)
	}
	return nil
}
