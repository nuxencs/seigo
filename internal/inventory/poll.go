package inventory

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/nuxencs/seigo/internal/connections"
	"github.com/nuxencs/seigo/internal/logging"
	"github.com/nuxencs/seigo/internal/providers"
)

type connectionPoll struct {
	issues                                []ScanIssue
	changedGroups                         []PlaybackGroupKey
	providerDuration, persistenceDuration time.Duration
	checkedItems                          int
	serverChanged                         bool
	fullReconcile                         bool
	fallbackReason                        string
}

type pendingPollChange struct {
	personID     string
	serverItemID string
	canonicalID  string
}

type incrementalScopeResult struct {
	complete         bool
	checkedItems     int
	newWatched       []providers.PlaybackRecord
	changedWatched   []providers.PlaybackRecord
	inProgress       []providers.PlaybackRecord
	providerDuration time.Duration
	err              error
}

func (service *Service) pollAcquired(ctx context.Context) (result PollResult, pollErr error) {
	pollStartedAt := time.Now()
	logger := logging.FromContext(ctx, service.logger)
	logger.Info().Str("mode", "poll").Msg("inventory scan started")
	providerMetrics := providers.NewRequestMetrics()
	ctx = providers.WithRequestMetrics(ctx, providerMetrics)
	var providerDuration, persistenceDuration, matchDuration time.Duration
	var checkedItems int
	issues := make([]ScanIssue, 0)
	defer func() {
		completedAt := service.now().UTC()
		service.scanMu.Lock()
		service.scanStatus.CompletedAt = &completedAt
		if pollErr != nil {
			service.scanStatus.State = "failed"
			service.scanStatus.Error = pollErr.Error()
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
		if pollErr != nil {
			event = logger.Error().Err(pollErr)
			message = "inventory scan failed"
			state = "failed"
		}
		if len(issues) > 0 {
			if pollErr == nil {
				event = logger.Warn()
				state = "degraded"
			}
			event.Str("issue_summary", SummarizeIssues(issues))
		}
		event.
			Str("mode", "poll").Str("state", state).
			Bool("full_reconcile", result.FullReconcile).
			Str("fallback_reason", result.FallbackReason).
			Int64("duration_ms", time.Since(pollStartedAt).Milliseconds()).
			Int64("provider_read_total_ms", providerDuration.Milliseconds()).
			Int64("provider_request_total_ms", requestMetrics.RequestDuration.Milliseconds()).
			Int64("provider_http_wall_ms", requestMetrics.ActiveDuration.Milliseconds()).
			Int("provider_requests", requestMetrics.Requests).
			Int64("provider_response_bytes", requestMetrics.ResponseBytes).
			Int("provider_max_concurrent", requestMetrics.MaxConcurrent).
			Int64("persistence_ms", persistenceDuration.Milliseconds()).
			Int64("matching_ms", matchDuration.Milliseconds()).
			Int("checked_items", checkedItems).
			Int("changed_groups", len(result.ChangedGroups)).
			Int("issues", len(issues)).
			Msg(message)
	}()

	if err := service.rebuildMatchesIfNeeded(ctx, false); err != nil {
		return PollResult{}, err
	}

	peopleList, err := service.people.List(ctx)
	if err != nil {
		return PollResult{}, fmt.Errorf("list People for poll: %w", err)
	}
	connectionsList, err := service.connections.List(ctx)
	if err != nil {
		return PollResult{}, fmt.Errorf("list connections for poll: %w", err)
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
	results := make([]connectionPoll, len(connectionsList))
	serverSlots := make(chan struct{}, maximumConcurrentInventoryServers)
	var polls sync.WaitGroup
	for index, connection := range connectionsList {
		mappedAccounts := accountsByConnection[connection.ID]
		if len(mappedAccounts) == 0 {
			continue
		}
		polls.Go(func() {
			select {
			case serverSlots <- struct{}{}:
				defer func() { <-serverSlots }()
			case <-ctx.Done():
				return
			}
			res, err := service.pollConnection(ctx, connection, mappedAccounts, now)
			results[index] = res
			if err != nil {
				cancel(err)
			}
		})
	}
	polls.Wait()

	groupSet := make(map[PlaybackGroupKey]struct{})
	serverChanged := false
	for _, res := range results {
		issues = append(issues, res.issues...)
		providerDuration += res.providerDuration
		persistenceDuration += res.persistenceDuration
		checkedItems += res.checkedItems
		serverChanged = serverChanged || res.serverChanged
		if res.fullReconcile {
			result.FullReconcile = true
			if result.FallbackReason == "" {
				result.FallbackReason = res.fallbackReason
			}
		}
		for _, group := range res.changedGroups {
			if group.PersonID != "" && group.CanonicalID != "" {
				groupSet[group] = struct{}{}
			}
		}
	}
	if err := context.Cause(ctx); err != nil {
		return PollResult{}, err
	}
	if serverChanged {
		matchStartedAt := time.Now()
		if err := service.rebuildMatchesIfNeeded(ctx, true); err != nil {
			return PollResult{}, err
		}
		matchDuration = time.Since(matchStartedAt)
	}
	result.ChangedGroups = make([]PlaybackGroupKey, 0, len(groupSet))
	for group := range groupSet {
		result.ChangedGroups = append(result.ChangedGroups, group)
	}
	result.Issues = issues
	result.CheckedItems = checkedItems
	return result, nil
}

func (service *Service) pollConnection(
	ctx context.Context,
	connection connections.Connection,
	mappedAccounts []mappedAccount,
	now time.Time,
) (connectionPoll, error) {
	var out connectionPoll
	reader, err := service.providers.InventoryReader(connection.Kind)
	if err != nil {
		for _, mapped := range mappedAccounts {
			out.issues = append(out.issues, ScanIssue{
				ConnectionID: connection.ID, ConnectionName: connection.Name,
				AccountID: mapped.account.ID, AccountName: mapped.account.Name, Message: err.Error(),
			})
		}
		return out, nil
	}
	playbackReader, hasLight := service.providers.PlaybackInventoryReader(connection.Kind)
	incReader, hasIncremental := service.providers.IncrementalPlaybackReader(connection.Kind)
	singleReader, singleErr := service.providers.PlaybackReader(connection.Kind)
	accesses, prepIssues := service.prepareAccountAccesses(ctx, connection, mappedAccounts)
	out.issues = append(out.issues, prepIssues...)
	if len(accesses) == 0 {
		return out, nil
	}

	accountIDs := make([]string, len(accesses))
	for index, access := range accesses {
		accountIDs[index] = access.remote.ID
	}

	fallbackScan := func(library connections.Library, reason string) error {
		libRes := scanLibrary(ctx, connection, library, reader, playbackReader, accesses, now)
		out.providerDuration += libRes.providerDuration
		out.checkedItems += libRes.providerItems
		out.issues = append(out.issues, libRes.issues...)
		out.fullReconcile = true
		if out.fallbackReason == "" {
			out.fallbackReason = reason
		}
		if len(libRes.snapshots) > 0 {
			started := time.Now()
			changed, err := service.saveInventorySnapshots(ctx, libRes.snapshots)
			if err != nil {
				return fmt.Errorf("save inventory: %w", err)
			}
			out.persistenceDuration += time.Since(started)
			out.serverChanged = out.serverChanged || changed
		}
		return nil
	}

	enabledLibraries := make([]connections.Library, 0, len(connection.Libraries))
	allSupportedEnabled := true
	for _, library := range connection.Libraries {
		if !library.Supported {
			continue
		}
		if !library.Enabled {
			allSupportedEnabled = false
			continue
		}
		enabledLibraries = append(enabledLibraries, library)
	}
	if len(enabledLibraries) == 0 {
		return out, nil
	}

	if !hasLight || singleErr != nil {
		for _, library := range enabledLibraries {
			if err := fallbackScan(library, ""); err != nil {
				return out, err
			}
		}
		return out, nil
	}

	connState, err := service.repository.ConnectionPollState(ctx, connection.ID, accountIDs)
	if err != nil {
		return out, fmt.Errorf("load connection poll state: %w", err)
	}

	// Any library never scanned yet falls back to a full scan immediately.
	pollableLibraries := make([]connections.Library, 0, len(enabledLibraries))
	for _, library := range enabledLibraries {
		if connState.LibraryLastScanned[library.ID].IsZero() {
			if err := fallbackScan(library, "initial_library_scan"); err != nil {
				return out, err
			}
			continue
		}
		pollableLibraries = append(pollableLibraries, library)
	}
	if len(pollableLibraries) == 0 {
		return out, nil
	}

	semaphore := make(chan struct{}, providers.MaximumConcurrentInventoryRequestsPerServer)
	var pendingChanges []pendingPollChange

	// Fast path A: account-wide count-verified incremental poll (Jellyfin/Emby
	// when every supported library is enabled and previously scanned).
	remainingAccesses := accesses
	accountWideAttempted := false
	updatesByLibrary := make(map[string][]PlaybackUpdate, len(pollableLibraries))
	succeededByLibrary := make(map[string]bool, len(pollableLibraries))
	missingMediaLibraries := make(map[string]bool)

	if hasIncremental && incReader.SupportsAccountWidePoll() && allSupportedEnabled && len(pollableLibraries) == len(enabledLibraries) {
		accountWideAttempted = true
		type accountWideOutcome struct {
			inc              incrementalScopeResult
			storedWatched    map[string]StoredActivePlayback
			storedInProgress map[string]StoredActivePlayback
		}
		outcomes := make([]accountWideOutcome, len(accesses))
		var waitGroup sync.WaitGroup
		for index := range accesses {
			access := accesses[index]
			storedWatched, storedInProgress := splitStoredActiveAccountWide(connState, pollableLibraries, access.remote.ID)
			outcomes[index].storedWatched = storedWatched
			outcomes[index].storedInProgress = storedInProgress
			waitGroup.Go(func() {
				req := providers.InventoryRequest{
					Endpoint:        access.endpoint,
					AccountRemoteID: access.remote.RemoteID,
				}
				outcomes[index].inc = pollScopeIncremental(ctx, incReader, req, storedWatched, storedInProgress, semaphore)
			})
		}
		waitGroup.Wait()

		remainingAccesses = make([]accountAccess, 0)
		for index, outcome := range outcomes {
			access := accesses[index]
			out.providerDuration += outcome.inc.providerDuration
			if outcome.inc.err != nil {
				out.issues = append(out.issues, ScanIssue{
					ConnectionID: connection.ID, ConnectionName: connection.Name,
					AccountID: access.remote.ID, AccountName: access.remote.Name,
					Message: fmt.Sprintf("read %s playback: %v", connection.Kind, outcome.inc.err),
				})
				continue
			}
			if !outcome.inc.complete {
				remainingAccesses = append(remainingAccesses, access)
				continue
			}
			out.checkedItems += outcome.inc.checkedItems
			updates, changes, issues, fallbackReason, missingLibs, dur, err := service.reconcileIncrementalScope(
				ctx, connection, "", access, singleReader, outcome.storedWatched, outcome.storedInProgress, outcome.inc,
			)
			out.providerDuration += dur
			if err != nil {
				return out, err
			}
			if fallbackReason == "new_media" {
				// Re-poll this account per library so only the library with new media falls back to full scan.
				remainingAccesses = append(remainingAccesses, access)
				continue
			}
			for libID := range missingLibs {
				missingMediaLibraries[libID] = true
			}
			out.issues = append(out.issues, issues...)
			pendingChanges = append(pendingChanges, changes...)
			for libID, list := range updates {
				updatesByLibrary[libID] = append(updatesByLibrary[libID], list...)
			}
			if len(issues) == 0 {
				for _, lib := range pollableLibraries {
					succeededByLibrary[lib.ID] = true
				}
			}
		}
	}

	// Fast path B: per-library shared-semaphore polling (Plex, disabled-library
	// Jellyfin/Emby, or individual accounts whose count check required a full
	// active diff).
	if len(remainingAccesses) > 0 {
		type libAcctTask struct {
			libIndex  int
			acctIndex int
		}
		type libAcctOutcome struct {
			usedIncremental  bool
			inc              incrementalScopeResult
			activeRecords    []providers.PlaybackRecord
			storedWatched    map[string]StoredActivePlayback
			storedInProgress map[string]StoredActivePlayback
			providerDuration time.Duration
			err              error
		}
		tasks := make([]libAcctTask, 0, len(pollableLibraries)*len(remainingAccesses))
		for libIndex := range pollableLibraries {
			if missingMediaLibraries[pollableLibraries[libIndex].ID] {
				continue
			}
			for acctIndex := range remainingAccesses {
				tasks = append(tasks, libAcctTask{libIndex: libIndex, acctIndex: acctIndex})
			}
		}
		outcomes := make([][]libAcctOutcome, len(pollableLibraries))
		for libIndex := range pollableLibraries {
			outcomes[libIndex] = make([]libAcctOutcome, len(remainingAccesses))
		}
		var waitGroup sync.WaitGroup
		for _, task := range tasks {
			library := pollableLibraries[task.libIndex]
			access := remainingAccesses[task.acctIndex]
			storedActive := connState.ActiveByLibAccount[library.ID][access.remote.ID]
			storedWatched, storedInProgress := splitStoredActive(storedActive)
			outcomes[task.libIndex][task.acctIndex].storedWatched = storedWatched
			outcomes[task.libIndex][task.acctIndex].storedInProgress = storedInProgress
			waitGroup.Go(func() {
				req := providers.InventoryRequest{
					Endpoint: access.endpoint, AccountRemoteID: access.remote.RemoteID,
					LibraryRemoteID: library.RemoteID, CollectionType: library.CollectionType,
				}
				// Try count-verified incremental polling first when not already attempted
				// account-wide (e.g. Plex, or Jellyfin/Emby with disabled libraries).
				if hasIncremental && !accountWideAttempted {
					inc := pollScopeIncremental(ctx, incReader, req, storedWatched, storedInProgress, semaphore)
					if inc.err != nil {
						outcomes[task.libIndex][task.acctIndex].providerDuration = inc.providerDuration
						outcomes[task.libIndex][task.acctIndex].err = inc.err
						return
					}
					if inc.complete {
						outcomes[task.libIndex][task.acctIndex].usedIncremental = true
						outcomes[task.libIndex][task.acctIndex].inc = inc
						outcomes[task.libIndex][task.acctIndex].providerDuration = inc.providerDuration
						return
					}
					outcomes[task.libIndex][task.acctIndex].providerDuration = inc.providerDuration
				}
				// Full active diff fallback (unwatch detected, count mismatch, or
				// adapter implementing only PlaybackInventoryReader).
				select {
				case semaphore <- struct{}{}:
					defer func() { <-semaphore }()
				case <-ctx.Done():
					outcomes[task.libIndex][task.acctIndex].err = ctx.Err()
					return
				}
				started := time.Now()
				records, readErr := playbackReader.ReadActivePlayback(ctx, req)
				outcomes[task.libIndex][task.acctIndex].providerDuration += time.Since(started)
				outcomes[task.libIndex][task.acctIndex].activeRecords = records
				outcomes[task.libIndex][task.acctIndex].err = readErr
			})
		}
		waitGroup.Wait()

		for libIndex, library := range pollableLibraries {
			if missingMediaLibraries[library.ID] {
				continue
			}
			var (
				libIssues      []ScanIssue
				libUpdates     []PlaybackUpdate
				libChanges     []pendingPollChange
				fallbackReason string
				succeededCount int
			)
			for acctIndex, outcome := range outcomes[libIndex] {
				access := remainingAccesses[acctIndex]
				out.providerDuration += outcome.providerDuration
				if outcome.err != nil {
					libIssues = append(libIssues, ScanIssue{
						ConnectionID: connection.ID, ConnectionName: connection.Name,
						AccountID: access.remote.ID, AccountName: access.remote.Name,
						LibraryID: library.ID, LibraryName: library.Name,
						Message: fmt.Sprintf("read %s library: %v", connection.Kind, outcome.err),
					})
					continue
				}
				succeededCount++
				if outcome.usedIncremental {
					out.checkedItems += outcome.inc.checkedItems
					updates, changes, issues, reason, missingLibs, dur, err := service.reconcileIncrementalScope(
						ctx, connection, library.ID, access, singleReader, outcome.storedWatched, outcome.storedInProgress, outcome.inc,
					)
					out.providerDuration += dur
					if err != nil {
						return out, err
					}
					if reason != "" {
						fallbackReason = reason
						break
					}
					if missingLibs[library.ID] {
						fallbackReason = "missing_media"
						break
					}
					libIssues = append(libIssues, issues...)
					libChanges = append(libChanges, changes...)
					libUpdates = append(libUpdates, updates[library.ID]...)
					continue
				}

				// Full active playback diff for this (library, account).
				out.checkedItems += len(outcome.activeRecords)
				storedActive := connState.ActiveByLibAccount[library.ID][access.remote.ID]
				seenActive := make(map[string]struct{}, len(outcome.activeRecords))
				unknownActive := make([]providers.PlaybackRecord, 0)
				for _, rec := range outcome.activeRecords {
					if rec.RemoteID == "" {
						continue
					}
					seenActive[rec.RemoteID] = struct{}{}
					stored, exists := storedActive[rec.RemoteID]
					if !exists {
						unknownActive = append(unknownActive, rec)
						continue
					}
					playback := rec.Playback
					if playback.DurationMS == 0 {
						playback.DurationMS = stored.DurationMS
					}
					if !storedPlaybackMatches(stored.Playback, playback) {
						libUpdates = append(libUpdates, PlaybackUpdate{
							AccountItemID: stored.AccountItemID,
							Playback:      playback,
						})
						libChanges = append(libChanges, pendingPollChange{
							personID:     access.personID,
							serverItemID: stored.ServerItemID,
						})
					}
				}
				if len(unknownActive) > 0 {
					remoteIDs := make([]string, len(unknownActive))
					for i, rec := range unknownActive {
						remoteIDs[i] = rec.RemoteID
					}
					lookedUp, err := service.repository.LookupAccountItemsByRemoteIDs(ctx, connection.ID, access.remote.ID, library.ID, remoteIDs)
					if err != nil {
						return out, fmt.Errorf("lookup polled items: %w", err)
					}
					for _, rec := range unknownActive {
						stored, exists := lookedUp[rec.RemoteID]
						if !exists {
							fallbackReason = "new_media"
							break
						}
						playback := rec.Playback
						if playback.DurationMS == 0 {
							playback.DurationMS = stored.DurationMS
						}
						if !storedPlaybackMatches(stored.Playback, playback) {
							libUpdates = append(libUpdates, PlaybackUpdate{
								AccountItemID: stored.AccountItemID,
								Playback:      playback,
							})
							if stored.CanonicalID != "" {
								libChanges = append(libChanges, pendingPollChange{
									personID:    stored.PersonID,
									canonicalID: stored.CanonicalID,
								})
							}
						}
					}
					if fallbackReason != "" {
						break
					}
				}
				for remoteID, stored := range storedActive {
					if _, stillActive := seenActive[remoteID]; stillActive {
						continue
					}
					out.checkedItems++
					started := time.Now()
					playback, found, err := singleReader.ReadPlayback(ctx, providers.PlaybackReadRequest{
						Endpoint: access.endpoint, AccountRemoteID: access.remote.RemoteID, RemoteItemID: remoteID,
					})
					out.providerDuration += time.Since(started)
					if err != nil {
						libIssues = append(libIssues, ScanIssue{
							ConnectionID: connection.ID, ConnectionName: connection.Name,
							AccountID: access.remote.ID, AccountName: access.remote.Name,
							LibraryID: library.ID, LibraryName: library.Name,
							Message: fmt.Sprintf("read %s item playback: %v", connection.Kind, err),
						})
						break
					}
					if !found {
						fallbackReason = "missing_media"
						break
					}
					if playback.DurationMS == 0 {
						playback.DurationMS = stored.DurationMS
					}
					if !storedPlaybackMatches(stored.Playback, playback) {
						libUpdates = append(libUpdates, PlaybackUpdate{
							AccountItemID: stored.AccountItemID,
							Playback:      playback,
						})
						libChanges = append(libChanges, pendingPollChange{
							personID:     access.personID,
							serverItemID: stored.ServerItemID,
						})
					}
				}
				if fallbackReason != "" {
					break
				}
			}
			if fallbackReason != "" {
				if err := fallbackScan(library, fallbackReason); err != nil {
					return out, err
				}
				delete(succeededByLibrary, library.ID)
				delete(updatesByLibrary, library.ID)
				continue
			}
			out.issues = append(out.issues, libIssues...)
			pendingChanges = append(pendingChanges, libChanges...)
			updatesByLibrary[library.ID] = append(updatesByLibrary[library.ID], libUpdates...)
			if succeededCount > 0 {
				succeededByLibrary[library.ID] = true
			}
		}
	}

	// Execute full fallback scans for any libraries where an account-wide poll
	// detected a deleted in-progress item.
	for _, library := range pollableLibraries {
		if !missingMediaLibraries[library.ID] {
			continue
		}
		if err := fallbackScan(library, "missing_media"); err != nil {
			return out, err
		}
		delete(succeededByLibrary, library.ID)
		delete(updatesByLibrary, library.ID)
	}

	for _, library := range pollableLibraries {
		if !succeededByLibrary[library.ID] {
			continue
		}
		started := time.Now()
		if err := service.repository.ApplyPlaybackPollUpdates(ctx, library.ID, now, updatesByLibrary[library.ID]); err != nil {
			return out, fmt.Errorf("apply playback poll updates: %w", err)
		}
		out.persistenceDuration += time.Since(started)
	}

	if len(pendingChanges) > 0 {
		var needCanonical []string
		for _, change := range pendingChanges {
			if change.canonicalID == "" && change.serverItemID != "" {
				needCanonical = append(needCanonical, change.serverItemID)
			}
		}
		var canonicalByServer map[string]string
		if len(needCanonical) > 0 {
			canonicalByServer, err = service.repository.CanonicalIDsForServerItems(ctx, needCanonical)
			if err != nil {
				return out, fmt.Errorf("resolve changed canonical IDs: %w", err)
			}
		}
		for _, change := range pendingChanges {
			canonicalID := change.canonicalID
			if canonicalID == "" {
				canonicalID = canonicalByServer[change.serverItemID]
			}
			if change.personID != "" && canonicalID != "" {
				out.changedGroups = append(out.changedGroups, PlaybackGroupKey{
					PersonID: change.personID, CanonicalID: canonicalID,
				})
			}
		}
	}
	return out, nil
}

// pollScopeIncremental runs a count-verified reverse-chronological watched head
// check plus a full in-progress read under the shared server semaphore.
func pollScopeIncremental(
	ctx context.Context,
	incReader providers.IncrementalPlaybackReader,
	request providers.InventoryRequest,
	storedWatched, storedInProgress map[string]StoredActivePlayback,
	semaphore chan struct{},
) incrementalScopeResult {
	const (
		headPageSize = 50
		maxHeadPages = 4
	)
	var out incrementalScopeResult
	newWatchedMap := make(map[string]providers.PlaybackRecord)
	changedWatchedMap := make(map[string]providers.PlaybackRecord)
	serverTotal := -1

	for page := 0; page < maxHeadPages; page++ {
		var head providers.WatchedHeadPage
		var err error
		if err = withSemaphore(ctx, semaphore, func() error {
			started := time.Now()
			head, err = incReader.ReadRecentWatched(ctx, request, page*headPageSize, headPageSize)
			out.providerDuration += time.Since(started)
			return err
		}); err != nil {
			out.err = err
			return out
		}
		out.checkedItems += len(head.Records)
		if page == 0 {
			serverTotal = head.TotalWatched
		}
		if serverTotal == 0 {
			if len(storedWatched) == 0 {
				out.complete = true
			}
			break
		}
		if serverTotal < len(storedWatched) {
			// A watched item was unwatched or deleted; fall back to full active diff.
			break
		}
		hitUnchanged := false
		for _, rec := range head.Records {
			if rec.RemoteID == "" {
				continue
			}
			if stored, isStored := storedWatched[rec.RemoteID]; isStored {
				playback := rec.Playback
				if playback.DurationMS == 0 {
					playback.DurationMS = stored.DurationMS
				}
				if !storedPlaybackMatches(stored.Playback, playback) {
					changedWatchedMap[rec.RemoteID] = rec
					continue
				}
				hitUnchanged = true
				if serverTotal == len(storedWatched)+len(newWatchedMap) {
					out.complete = true
				}
				break
			}
			newWatchedMap[rec.RemoteID] = rec
		}
		if hitUnchanged {
			break
		}
		if len(head.Records) < headPageSize || (page+1)*headPageSize >= serverTotal {
			if serverTotal == len(storedWatched)+len(newWatchedMap) {
				out.complete = true
			}
			break
		}
	}

	if !out.complete {
		return out
	}

	// Always fetch all in-progress items (typically 0-20 items, 1 tiny request).
	var inProgress []providers.PlaybackRecord
	if err := withSemaphore(ctx, semaphore, func() error {
		started := time.Now()
		var err error
		inProgress, err = incReader.ReadInProgress(ctx, request)
		out.providerDuration += time.Since(started)
		return err
	}); err != nil {
		out.err = err
		return out
	}
	out.checkedItems += len(inProgress)
	out.inProgress = inProgress
	out.newWatched = make([]providers.PlaybackRecord, 0, len(newWatchedMap))
	for _, rec := range newWatchedMap {
		out.newWatched = append(out.newWatched, rec)
	}
	out.changedWatched = make([]providers.PlaybackRecord, 0, len(changedWatchedMap))
	for _, rec := range changedWatchedMap {
		out.changedWatched = append(out.changedWatched, rec)
	}
	return out
}

func (service *Service) reconcileIncrementalScope(
	ctx context.Context,
	connection connections.Connection,
	libraryID string,
	access accountAccess,
	singleReader providers.PlaybackReader,
	storedWatched, storedInProgress map[string]StoredActivePlayback,
	inc incrementalScopeResult,
) (
	updatesByLib map[string][]PlaybackUpdate,
	changes []pendingPollChange,
	issues []ScanIssue,
	fallbackReason string,
	missingLibs map[string]bool,
	providerDuration time.Duration,
	err error,
) {
	updatesByLib = make(map[string][]PlaybackUpdate)
	missingLibs = make(map[string]bool)
	becameWatched := make(map[string]struct{}, len(inc.newWatched))
	unknownActive := make([]providers.PlaybackRecord, 0)

	for _, rec := range inc.changedWatched {
		stored := storedWatched[rec.RemoteID]
		playback := rec.Playback
		if playback.DurationMS == 0 {
			playback.DurationMS = stored.DurationMS
		}
		updatesByLib[stored.LibraryID] = append(updatesByLib[stored.LibraryID], PlaybackUpdate{
			AccountItemID: stored.AccountItemID,
			Playback:      playback,
		})
		changes = append(changes, pendingPollChange{
			personID:     access.personID,
			serverItemID: stored.ServerItemID,
		})
	}

	for _, rec := range inc.newWatched {
		becameWatched[rec.RemoteID] = struct{}{}
		if stored, wasInProgress := storedInProgress[rec.RemoteID]; wasInProgress {
			playback := rec.Playback
			if playback.DurationMS == 0 {
				playback.DurationMS = stored.DurationMS
			}
			updatesByLib[stored.LibraryID] = append(updatesByLib[stored.LibraryID], PlaybackUpdate{
				AccountItemID: stored.AccountItemID,
				Playback:      playback,
			})
			changes = append(changes, pendingPollChange{
				personID:     access.personID,
				serverItemID: stored.ServerItemID,
			})
			continue
		}
		unknownActive = append(unknownActive, rec)
	}

	seenInProgress := make(map[string]struct{}, len(inc.inProgress))
	for _, rec := range inc.inProgress {
		if rec.RemoteID == "" {
			continue
		}
		if rec.Playback.Status == providers.PlaybackWatched {
			if stored, isWatched := storedWatched[rec.RemoteID]; isWatched {
				playback := rec.Playback
				if playback.DurationMS == 0 {
					playback.DurationMS = stored.DurationMS
				}
				if !storedPlaybackMatches(stored.Playback, playback) {
					updatesByLib[stored.LibraryID] = append(updatesByLib[stored.LibraryID], PlaybackUpdate{
						AccountItemID: stored.AccountItemID,
						Playback:      playback,
					})
					changes = append(changes, pendingPollChange{
						personID:     access.personID,
						serverItemID: stored.ServerItemID,
					})
				}
			}
			continue
		}
		seenInProgress[rec.RemoteID] = struct{}{}
		if stored, wasInProgress := storedInProgress[rec.RemoteID]; wasInProgress {
			playback := rec.Playback
			if playback.DurationMS == 0 {
				playback.DurationMS = stored.DurationMS
			}
			if !storedPlaybackMatches(stored.Playback, playback) {
				updatesByLib[stored.LibraryID] = append(updatesByLib[stored.LibraryID], PlaybackUpdate{
					AccountItemID: stored.AccountItemID,
					Playback:      playback,
				})
				changes = append(changes, pendingPollChange{
					personID:     access.personID,
					serverItemID: stored.ServerItemID,
				})
			}
			continue
		}
		if _, nowWatched := becameWatched[rec.RemoteID]; !nowWatched {
			unknownActive = append(unknownActive, rec)
		}
	}

	if len(unknownActive) > 0 {
		remoteIDs := make([]string, len(unknownActive))
		for i, rec := range unknownActive {
			remoteIDs[i] = rec.RemoteID
		}
		lookedUp, lookupErr := service.repository.LookupAccountItemsByRemoteIDs(ctx, connection.ID, access.remote.ID, libraryID, remoteIDs)
		if lookupErr != nil {
			return nil, nil, nil, "", nil, providerDuration, fmt.Errorf("lookup polled items: %w", lookupErr)
		}
		for _, rec := range unknownActive {
			stored, exists := lookedUp[rec.RemoteID]
			if !exists {
				return nil, nil, nil, "new_media", nil, providerDuration, nil
			}
			playback := rec.Playback
			if playback.DurationMS == 0 {
				playback.DurationMS = stored.DurationMS
			}
			if !storedPlaybackMatches(stored.Playback, playback) {
				updatesByLib[stored.LibraryID] = append(updatesByLib[stored.LibraryID], PlaybackUpdate{
					AccountItemID: stored.AccountItemID,
					Playback:      playback,
				})
				if stored.CanonicalID != "" {
					changes = append(changes, pendingPollChange{
						personID:    stored.PersonID,
						canonicalID: stored.CanonicalID,
					})
				}
			}
		}
	}

	// Verify previously in-progress items that disappeared without becoming watched.
	for remoteID, stored := range storedInProgress {
		if _, stillInProgress := seenInProgress[remoteID]; stillInProgress {
			continue
		}
		if _, nowWatched := becameWatched[remoteID]; nowWatched {
			continue
		}
		started := time.Now()
		playback, found, readErr := singleReader.ReadPlayback(ctx, providers.PlaybackReadRequest{
			Endpoint: access.endpoint, AccountRemoteID: access.remote.RemoteID, RemoteItemID: remoteID,
		})
		providerDuration += time.Since(started)
		if readErr != nil {
			issues = append(issues, ScanIssue{
				ConnectionID: connection.ID, ConnectionName: connection.Name,
				AccountID: access.remote.ID, AccountName: access.remote.Name,
				LibraryID: stored.LibraryID,
				Message:   fmt.Sprintf("read %s item playback: %v", connection.Kind, readErr),
			})
			break
		}
		if !found {
			missingLibs[stored.LibraryID] = true
			continue
		}
		if playback.DurationMS == 0 {
			playback.DurationMS = stored.DurationMS
		}
		if !storedPlaybackMatches(stored.Playback, playback) {
			updatesByLib[stored.LibraryID] = append(updatesByLib[stored.LibraryID], PlaybackUpdate{
				AccountItemID: stored.AccountItemID,
				Playback:      playback,
			})
			changes = append(changes, pendingPollChange{
				personID:     access.personID,
				serverItemID: stored.ServerItemID,
			})
		}
	}

	return updatesByLib, changes, issues, "", missingLibs, providerDuration, nil
}

func withSemaphore(ctx context.Context, semaphore chan struct{}, operation func() error) error {
	select {
	case semaphore <- struct{}{}:
		defer func() { <-semaphore }()
	case <-ctx.Done():
		return ctx.Err()
	}
	return operation()
}

func splitStoredActive(active map[string]StoredActivePlayback) (watched, inProgress map[string]StoredActivePlayback) {
	watched = make(map[string]StoredActivePlayback, len(active))
	inProgress = make(map[string]StoredActivePlayback)
	for remoteID, entry := range active {
		if entry.Playback.Status == providers.PlaybackWatched {
			watched[remoteID] = entry
		} else if entry.Playback.Status == providers.PlaybackInProgress {
			inProgress[remoteID] = entry
		}
	}
	return watched, inProgress
}

func splitStoredActiveAccountWide(
	connState ConnectionPollState,
	libraries []connections.Library,
	accountID string,
) (watched, inProgress map[string]StoredActivePlayback) {
	watched = make(map[string]StoredActivePlayback)
	inProgress = make(map[string]StoredActivePlayback)
	for _, lib := range libraries {
		for remoteID, entry := range connState.ActiveByLibAccount[lib.ID][accountID] {
			if entry.Playback.Status == providers.PlaybackWatched {
				watched[remoteID] = entry
			} else if entry.Playback.Status == providers.PlaybackInProgress {
				inProgress[remoteID] = entry
			}
		}
	}
	return watched, inProgress
}

func storedPlaybackMatches(stored, current providers.Playback) bool {
	if stored.Status != current.Status || stored.PositionMS != current.PositionMS {
		return false
	}
	if stored.LastPlayedAt.IsZero() && current.LastPlayedAt.IsZero() {
		return true
	}
	if stored.LastPlayedAt.IsZero() || current.LastPlayedAt.IsZero() {
		return false
	}
	return stored.LastPlayedAt.Unix() == current.LastPlayedAt.Unix()
}
