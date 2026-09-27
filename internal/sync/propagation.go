package sync

import (
	"context"
	"errors"
	"fmt"
	stdsync "sync"
	"time"

	"github.com/nuxencs/seigo/internal/connections"
	"github.com/nuxencs/seigo/internal/id"
	"github.com/nuxencs/seigo/internal/inventory"
	"github.com/nuxencs/seigo/internal/logging"
	"github.com/nuxencs/seigo/internal/providers"
)

const (
	maximumConcurrentProviderRequests        = providers.MaximumConcurrentStateWrites
	maximumConcurrentPropagationDestinations = maximumConcurrentProviderRequests
)

type propagationAccess struct {
	connection connections.Connection
	account    connections.RemoteAccount
	endpoint   providers.Endpoint
}

type connectionAccess struct {
	connection connections.Connection
	endpoint   providers.Endpoint
}

type propagationMetrics struct {
	mu                  stdsync.Mutex
	sessionFetches      int
	sessionDuration     time.Duration
	writeOperations     int
	writeDuration       time.Duration
	activeRequests      int
	maximumConcurrent   int
	providerActiveSince time.Time
	providerActiveWall  time.Duration
}

type propagationRun struct {
	service   *Service
	operation string
	started   time.Time
	ctx       context.Context

	accessMu         stdsync.Mutex
	accountAccess    map[string]func() (propagationAccess, error)
	connectionAccess map[string]func() (connectionAccess, error)
	sessions         map[string]func() ([]providers.ActiveSession, error)
	prefetched       map[string]bool
	serverSlots      map[string]chan struct{}
	providerSlots    chan struct{}
	prefetches       stdsync.WaitGroup
	metrics          propagationMetrics
}

type propagationBatch struct {
	winner Observation
	items  []inventory.PlaybackItem
}

type propagationJob struct {
	winner      Observation
	destination inventory.PlaybackItem
}

func newPropagationRun(ctx context.Context, service *Service, operation string) *propagationRun {
	return &propagationRun{
		service: service, operation: operation, started: time.Now(), ctx: ctx,
		accountAccess:    make(map[string]func() (propagationAccess, error)),
		connectionAccess: make(map[string]func() (connectionAccess, error)),
		sessions:         make(map[string]func() ([]providers.ActiveSession, error)),
		prefetched:       make(map[string]bool),
		serverSlots:      make(map[string]chan struct{}), providerSlots: make(chan struct{}, maximumConcurrentProviderRequests),
	}
}

func (run *propagationRun) finish() {
	run.prefetches.Wait()
	run.metrics.mu.Lock()
	sessionFetches := run.metrics.sessionFetches
	sessionDuration := run.metrics.sessionDuration
	writeOperations := run.metrics.writeOperations
	writeDuration := run.metrics.writeDuration
	providerActiveWall := run.metrics.providerActiveWall
	maximumConcurrent := run.metrics.maximumConcurrent
	run.metrics.mu.Unlock()
	if sessionFetches == 0 && writeOperations == 0 {
		return
	}
	logger := logging.FromContext(run.ctx, run.service.logger)
	logger.Info().
		Str("operation", run.operation).
		Int64("duration_ms", time.Since(run.started).Milliseconds()).
		Int("active_session_fetches", sessionFetches).
		Int64("active_session_total_ms", sessionDuration.Milliseconds()).
		Int("provider_write_operations", writeOperations).
		Int64("provider_write_total_ms", writeDuration.Milliseconds()).
		Int64("provider_http_wall_ms", providerActiveWall.Milliseconds()).
		Int("provider_operation_max_concurrent", maximumConcurrent).
		Msg("playback propagation completed")
}

func (run *propagationRun) prefetchSessions(ctx context.Context, winner Observation, items []inventory.PlaybackItem) {
	for _, destination := range items {
		if destination.RemoteAccountID == winner.RemoteAccountID ||
			(destination.MatchStatus != inventory.MatchAutomatic && destination.MatchStatus != inventory.MatchManual) ||
			playbackEqual(destination.Playback, winner.Playback) || !run.markSessionPrefetched(destination.ConnectionID) {
			continue
		}
		connectionID := destination.ConnectionID
		kind := destination.ProviderKind
		run.prefetches.Go(func() {
			_, _ = run.activeSessions(ctx, connectionID, kind)
		})
	}
}

func (run *propagationRun) markSessionPrefetched(connectionID string) bool {
	run.accessMu.Lock()
	defer run.accessMu.Unlock()
	if run.prefetched[connectionID] {
		return false
	}
	run.prefetched[connectionID] = true
	return true
}

func (run *propagationRun) propagateItems(ctx context.Context, winner Observation, items []inventory.PlaybackItem) (ReconcileReport, error) {
	run.prefetchSessions(ctx, winner, items)
	return run.propagateBatches(ctx, []propagationBatch{{winner: winner, items: items}})
}

func (run *propagationRun) propagateBatches(ctx context.Context, batches []propagationBatch) (ReconcileReport, error) {
	jobsList := make([]propagationJob, 0)
	for _, batch := range batches {
		for _, destination := range batch.items {
			if destination.RemoteAccountID == batch.winner.RemoteAccountID ||
				(destination.MatchStatus != inventory.MatchAutomatic && destination.MatchStatus != inventory.MatchManual) ||
				playbackEqual(destination.Playback, batch.winner.Playback) {
				continue
			}
			jobsList = append(jobsList, propagationJob{winner: batch.winner, destination: destination})
		}
	}
	if len(jobsList) == 0 {
		return ReconcileReport{}, nil
	}

	results := make([]ReconcileReport, len(jobsList))
	errorsByDestination := make([]error, len(jobsList))
	run.parallel(len(jobsList), func(index int) {
		job := jobsList[index]
		results[index], errorsByDestination[index] = run.propagateDestination(ctx, job.winner, job.destination)
	})

	report := ReconcileReport{}
	var firstErr error
	for index := range results {
		report.Writes += results[index].Writes
		report.Active += results[index].Active
		report.Failed += results[index].Failed
		report.Issues = append(report.Issues, results[index].Issues...)
		if firstErr == nil && errorsByDestination[index] != nil {
			firstErr = errorsByDestination[index]
		}
	}
	return report, firstErr
}

func (run *propagationRun) parallel(count int, operation func(int)) {
	jobs := make(chan int)
	workers := min(count, maximumConcurrentPropagationDestinations)
	var group stdsync.WaitGroup
	for range workers {
		group.Go(func() {
			for index := range jobs {
				operation(index)
			}
		})
	}
	for index := range count {
		jobs <- index
	}
	close(jobs)
	group.Wait()
}

func (run *propagationRun) propagateDestination(ctx context.Context, winner Observation, destination inventory.PlaybackItem) (ReconcileReport, error) {
	report := ReconcileReport{}
	key := id.Derive("propagation", winner.ID, destination.ID)
	state, err := run.service.repository.PropagationState(ctx, key)
	if err != nil || state == "succeeded" {
		return report, err
	}
	access, err := run.inventoryAccess(ctx, destination.RemoteAccountID)
	if err != nil {
		return propagationFailure(destination, err), nil
	}
	if access.account.SyncDirection == connections.SendOnly {
		return report, nil
	}
	sessions, err := run.activeSessions(ctx, access.connection.ID, access.connection.Kind)
	if err != nil {
		return propagationFailure(destination, fmt.Errorf("read active %s sessions: %w", access.connection.Kind, err)), nil
	}
	now := run.service.now().UTC()
	if activeSessionMatches(access.connection.Kind, sessions, access.account, destination.RemoteID) {
		if err := run.service.repository.SavePropagation(ctx, key, winner, destination.ID, "active", "Destination item is in an active session", now, nil); err != nil {
			return report, err
		}
		report.Active = 1
		return report, nil
	}
	err = run.providerRequest(ctx, access.connection.ID, false, func() error {
		return run.service.connections.WritePlaybackState(ctx, destination.RemoteAccountID, providers.StateWriteRequest{
			Endpoint: access.endpoint, AccountRemoteID: access.account.RemoteID, RemoteItemID: destination.RemoteID,
			PreviousStatus: destination.Playback.Status, Playback: winner.Playback,
		})
	})
	if errors.Is(err, connections.ErrAccountSendOnly) {
		return report, nil
	}
	appliedAt := run.service.now().UTC()
	if err != nil {
		if saveErr := run.service.repository.SavePropagation(ctx, key, winner, destination.ID, "failed", err.Error(), appliedAt, nil); saveErr != nil {
			return report, saveErr
		}
		return propagationFailure(destination, err), nil
	}
	outboundFingerprint := id.Derive("outbound-observation", key)
	outbound := Observation{
		ID: id.Derive("observation", outboundFingerprint), PersonID: winner.PersonID, CanonicalID: winner.CanonicalID,
		AccountItemID: destination.ID, RemoteAccountID: destination.RemoteAccountID, ProviderKind: destination.ProviderKind,
		EventKind: "outbound", Playback: winner.Playback, ObservedAt: appliedAt, ActionAt: appliedAt,
		TimeQuality: "outbound", ExplicitAction: false, Provenance: "propagated from observation " + winner.ID,
		Fingerprint: outboundFingerprint,
	}
	if err := run.service.repository.SavePropagation(ctx, key, winner, destination.ID, "succeeded", "", appliedAt, &outbound); err != nil {
		return report, err
	}
	report.Writes = 1
	return report, nil
}

func propagationFailure(destination inventory.PlaybackItem, err error) ReconcileReport {
	return ReconcileReport{Failed: 1, Issues: []inventory.ScanIssue{{
		ConnectionID: destination.ConnectionID, ConnectionName: destination.ConnectionName,
		AccountID: destination.RemoteAccountID, AccountName: destination.AccountName,
		LibraryID: destination.LibraryID, Message: err.Error(),
	}}}
}

func (run *propagationRun) inventoryAccess(ctx context.Context, accountID string) (propagationAccess, error) {
	run.accessMu.Lock()
	load, ok := run.accountAccess[accountID]
	if !ok {
		load = stdsync.OnceValues(func() (propagationAccess, error) {
			connection, account, endpoint, err := run.service.connections.InventoryAccess(ctx, accountID)
			return propagationAccess{connection: connection, account: account, endpoint: endpoint}, err
		})
		run.accountAccess[accountID] = load
	}
	run.accessMu.Unlock()
	return load()
}

func (run *propagationRun) serverAccess(ctx context.Context, connectionID string) (connectionAccess, error) {
	run.accessMu.Lock()
	load, ok := run.connectionAccess[connectionID]
	if !ok {
		load = stdsync.OnceValues(func() (connectionAccess, error) {
			connection, endpoint, err := run.service.connections.ConnectionAccess(ctx, connectionID)
			return connectionAccess{connection: connection, endpoint: endpoint}, err
		})
		run.connectionAccess[connectionID] = load
	}
	run.accessMu.Unlock()
	return load()
}

func (run *propagationRun) activeSessions(ctx context.Context, connectionID string, kind providers.Kind) ([]providers.ActiveSession, error) {
	run.accessMu.Lock()
	load, ok := run.sessions[connectionID]
	if !ok {
		load = stdsync.OnceValues(func() ([]providers.ActiveSession, error) {
			access, err := run.serverAccess(ctx, connectionID)
			if err != nil {
				return nil, err
			}
			reader, err := run.service.providers.ActiveSessionReader(kind)
			if err != nil {
				return nil, err
			}
			var sessions []providers.ActiveSession
			err = run.providerRequest(ctx, connectionID, true, func() error {
				sessions, err = reader.ActiveSessions(ctx, providers.ActiveSessionRequest{Endpoint: access.endpoint})
				return err
			})
			return sessions, err
		})
		run.sessions[connectionID] = load
	}
	run.accessMu.Unlock()
	return load()
}

func (run *propagationRun) providerRequest(ctx context.Context, connectionID string, session bool, request func() error) error {
	serverSlot := run.serverSlot(connectionID)
	select {
	case <-ctx.Done():
		return ctx.Err()
	case serverSlot <- struct{}{}:
	}
	defer func() { <-serverSlot }()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case run.providerSlots <- struct{}{}:
	}
	defer func() { <-run.providerSlots }()
	finished := run.beginProviderRequest(session)
	defer finished()
	return request()
}

func (run *propagationRun) beginProviderRequest(session bool) func() {
	started := time.Now()
	run.metrics.mu.Lock()
	if session {
		run.metrics.sessionFetches++
	} else {
		run.metrics.writeOperations++
	}
	if run.metrics.activeRequests == 0 {
		run.metrics.providerActiveSince = started
	}
	run.metrics.activeRequests++
	run.metrics.maximumConcurrent = max(run.metrics.maximumConcurrent, run.metrics.activeRequests)
	run.metrics.mu.Unlock()
	return func() {
		completed := time.Now()
		run.metrics.mu.Lock()
		if session {
			run.metrics.sessionDuration += completed.Sub(started)
		} else {
			run.metrics.writeDuration += completed.Sub(started)
		}
		run.metrics.activeRequests--
		if run.metrics.activeRequests == 0 {
			run.metrics.providerActiveWall += completed.Sub(run.metrics.providerActiveSince)
		}
		run.metrics.mu.Unlock()
	}
}

func (run *propagationRun) serverSlot(connectionID string) chan struct{} {
	run.accessMu.Lock()
	defer run.accessMu.Unlock()
	slot, ok := run.serverSlots[connectionID]
	if !ok {
		slot = make(chan struct{}, providers.MaximumConcurrentStateWrites)
		run.serverSlots[connectionID] = slot
	}
	return slot
}

func activeSessionMatches(kind providers.Kind, sessions []providers.ActiveSession, account connections.RemoteAccount, itemID string) bool {
	for _, session := range sessions {
		if session.RemoteItemID != itemID {
			continue
		}
		if kind == providers.Plex {
			if account.Name == "" || session.AccountName == "" || session.AccountName == account.Name {
				return true
			}
			continue
		}
		if session.AccountRemoteID == account.RemoteID {
			return true
		}
	}
	return false
}
