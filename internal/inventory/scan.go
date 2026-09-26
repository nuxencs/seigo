package inventory

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/nuxencs/seigo/internal/connections"
	"github.com/nuxencs/seigo/internal/id"
	"github.com/nuxencs/seigo/internal/providers"
)

// Each worker retains one library's snapshots; bound both memory and provider load.
const maximumConcurrentInventoryServers = 2

type mappedAccount struct {
	personID string
	account  connections.RemoteAccount
}

type connectionScan struct {
	issues                                []ScanIssue
	providerDuration, persistenceDuration time.Duration
	providerItems, snapshots              int
}

func (service *Service) scanConnection(ctx context.Context, connection connections.Connection, mappedAccounts []mappedAccount, now time.Time) (connectionScan, error) {
	var scan connectionScan
	reader, err := service.providers.InventoryReader(connection.Kind)
	if err != nil {
		for _, mapped := range mappedAccounts {
			scan.issues = append(scan.issues, ScanIssue{
				ConnectionID: connection.ID, ConnectionName: connection.Name,
				AccountID: mapped.account.ID, AccountName: mapped.account.Name, Message: err.Error(),
			})
		}
		return scan, nil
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
			scan.issues = append(scan.issues, ScanIssue{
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
			waitGroup.Go(func() {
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
			})
		}
		waitGroup.Wait()
		snapshots := make([]AccountSnapshot, 0, len(results))
		for index, result := range results {
			scan.providerDuration += result.providerDuration
			scan.providerItems += result.providerItems
			access := accesses[index]
			if result.err != nil {
				scan.issues = append(scan.issues, ScanIssue{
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
				return scan, fmt.Errorf("save inventory: %w", err)
			}
			scan.persistenceDuration += time.Since(persistenceStartedAt)
			scan.snapshots += len(snapshots)
		}
	}
	return scan, nil
}
