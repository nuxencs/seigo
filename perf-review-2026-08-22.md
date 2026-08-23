# Performance Review - seigo

Date: 2026-08-22
Scope: Production frontend profile, authenticated API timing, SQLite inspection, inventory scan sampling, and static review of the provider, inventory, matching, sync, and React paths

## Live Metrics (Track A)

> Lab data from three local runs of the production build. These values are directional, not field data. Each run used the authenticated Overview route, Lighthouse mobile throttling, the embedded Go server, and an isolated copy of the current SQLite database.

| Metric | Value | Threshold (good) | Status |
|---|---:|---:|---|
| LCP | 2.875-2.877 s | <= 2.5 s | Warning |
| CLS | 0 | <= 0.1 | Good |
| TBT (INP proxy) | 0 ms | <= 200 ms | Good |
| TTFB | 0-1.2 ms | <= 0.8 s | Good |

The performance score was 92 in all three runs. The authenticated Overview request finished about 1.73 seconds after it started in the Lighthouse trace. The LCP element was static page-header text. This means the backend request, route startup, and client-rendered shell are the main LCP path. Main-thread blocking and layout stability are not current problems.

### Backend measurements

All API timings below are three warm local requests against the same isolated database copy. The scan used the configured media servers and wrote only to the copy.

| Operation | Measured result | Notes |
|---|---:|---|
| Start inventory scan | 0.6 ms | Correctly starts background work and returns HTTP 202. |
| Complete inventory scan and match | 75 s | 36,033 server items and 72,066 account items. |
| Overview API | 1.57-1.70 s | Returns 15.5 KB but materializes the complete inventory and sync view. |
| Sync API | 0.79-0.88 s | Returns 1.65 MB for 6 plans and 968 mutations. |
| Matched-media page | 0.256-0.270 s | Returns 107.7 KB for 50 canonical groups and their server copies. |
| Needs-review page | 0.073-0.074 s | Three candidates in the current data. |
| Activity first page | 2.2-4.1 ms | 50 rows. |
| Activity last page | 87.6-90.1 ms | Offset 38,050. Runtime grows with the requested offset. |

The scan process reached a 322 MB physical-memory peak. A 12-second process sample found scan work in `ReplaceInventory`, SQLite statement preparation/execution, and JSON decoding. The provider client and SQLite work are sequential.

The SQLite file is 261 MB. It has 66,881 pages and 39,470 free pages, so 59 percent of the file is unused space. `VACUUM INTO` produced an equivalent 100 MB copy with no free pages. The database has no `sqlite_stat1` statistics because `ANALYZE` has not run.

## Implementation results

Measurements after the performance work used a new isolated copy of the same database. The scan made read-only requests to the configured media servers and wrote only to the copy.

| Operation | Before | After |
|---|---:|---:|
| Full inventory scan and match | 75 s | 48.9-49.5 s |
| Scan peak resident memory | 322 MB | 224 MB |
| Overview summary reads | 1.57-1.70 s | 73-99 ms |
| Sync history read | 0.79-0.88 s | 0.3-1.2 ms |
| Activity last page | 87.6-90.1 ms | about 25 ms |
| Matched-media first page | 256-270 ms | 111-120 ms plus a separately cached 71-72 ms summary |
| Matched-media last page | 272 ms | 124-125 ms plus the cached summary |
| Needs-review and unmatched page queries | 70-77 ms | about 0.1 ms plus the cached summary |
| Targeted playback webhook data refresh | Full 48.9 s scan | 944 ms for one provider read, one state update, and the inventory view |

The scan completed with 72,066 account items, 36,033 server items, and no provider issues. Database page count and free-page count did not increase during the scan. This confirms that differential batch writes prevent the previous replacement churn.

The explicit compaction command reduced a database copy from 273,944,576 bytes to 105,721,856 bytes. It reclaimed 168,222,720 bytes, removed all free pages, and created planner statistics. Compaction remains an offline, operator-run maintenance action.

The instrumented full scan made 162 provider requests and decoded 144,030,515 response bytes. Summed provider request time was 88.4 seconds because two reads overlap. Overlap-aware provider-active wall time was 44.2 seconds. Persistence took 3.15 seconds, matching took 0.54 seconds, and the final inventory view took 0.83 seconds. Provider communication is 90 percent of total scan wall time.

Matches paging now uses a `status, canonical_id, server_item_id` index and no longer recalculates the aggregate summary for every page or filter request. The summary has its own TanStack Query cache. The current indexed grouping query meets the page target, so no persisted `media_groups` table was added.

## Findings

Severity tags:

- **Critical** - Direct Core Web Vital failure or a scaling problem with high user impact.
- **Warning** - A measured problem that needs more work but does not block interaction.
- **Info** - A low-impact fact or a deliberate tradeoff.

### Critical

- **[Scan write amplification]** `internal/inventory/service.go:143`, `internal/storage/inventory.go:93`, `internal/storage/inventory.go:805` - Each account-library result rewrites shared server metadata, deletes and reinserts every provider ID, and upserts account state one row at a time. The current data causes about 600,800 inventory statements, followed by about 36,000 row-by-row match-result inserts. Squirrel also rebuilds each SQL statement in the inner loops. This is the main measured scan cost and explains the 75-second scan, high CPU use, memory peak, and database free-list growth. Aggregate one scan snapshot in memory, write unique server items once, write account states separately, and use prepared multi-row batches inside short transactions. Persist unchanged match decisions without a delete-all cycle.

- **[Steady reconciliation work amplification]** `internal/sync/steady.go:22`, `internal/sync/steady.go:90`, `internal/sync/steady.go:93`, `internal/sync/steady.go:179` - Reconciliation records or attempts to record every available item, then marks every person-canonical pair as affected even when playback did not change. Each affected pair can issue conflict and observation queries. Propagation then scans the complete inventory again for each affected pair. The steady-state path should compare against `LatestObservedBySource`, skip unchanged sources before the insert, add only inserted or changed observations to `affected`, and build a one-time `person + canonical ID` destination index.

- **[Overview full-data reads]** `internal/httpapi/server.go:257`, `internal/httpapi/server.go:263` - Overview calls `InventoryView` only to read its summary and `SyncView` only to count open conflicts. Those methods materialize 72,066 account items, load provider IDs, attach sync mutations, and then discard almost all data. AppShell requests Overview on every route and every 30 seconds. On SQLite, its 1.6-second read also occupies the only database connection. Add narrow summary and open-conflict count methods. Keep the shell status response small.

### Warning

- **[Sync response and lookup]** `internal/storage/sync.go:205`, `internal/storage/sync.go:265` - Attaching mutations loads all 72,066 account items to resolve 968 destination IDs. Query only destination IDs referenced by the selected plans. Return plan summaries for history and load one plan's mutations on demand. This removes most of the measured 0.8-second query and 1.65 MB response.

- **[Activity pagination]** `internal/httpapi/activity.go:80` - A request at offset N asks every activity source for N + page size rows, merges the results in Go, sorts them, and discards the first N. The current last page is about 40 times slower than the first page. Move the union, timestamp ordering, limit, and offset into storage. If activity grows much larger, add cursor navigation while retaining exact counts for first and last controls.

- **[Long SQLite writer occupancy]** `internal/storage/store.go:51`, `internal/storage/inventory.go:93` - One SQLite connection is a reasonable safety default, but long row-by-row transactions make unrelated UI reads wait. More connections do not fix the write path and can introduce lock contention. Bulk writes and shorter per-snapshot transactions are the safe first fix.

- **[Provider pipeline]** `internal/inventory/service.go:128`, `internal/providers/client.go:83` - Accounts, libraries, and provider pages are read sequentially. Each JSON response is also read into a byte slice, copied to a string, then decoded from another reader. After the storage rewrite, add bounded per-server concurrency and decode directly from a size-limited stream. Keep a conservative concurrency limit so seigo does not overload Plex, Jellyfin, or Emby.

- **[Search scaling]** `internal/storage/inventory.go:536`, `internal/storage/inventory.go:698` - Case-folded `%query%` matching scans inventory rows and cannot use the title indexes. It is acceptable at 36,033 rows, but it will not scale linearly. Add SQLite FTS and PostgreSQL text-search or trigram support only when measured data sizes justify the extra database-specific code.

- **[Database maintenance]** `internal/storage/store.go:42` - Repeated replacement leaves 161 MB of unused pages in the current SQLite file. Stop the delete-and-reinsert pattern first. Then provide an explicit maintenance operation or a carefully scheduled incremental-vacuum policy. Run `ANALYZE` after large migrations or imports so the query planner has table statistics.

### Info

- **[Frontend main thread]** Lighthouse reports 0 ms TBT and 0 CLS. No current evidence supports adding memoization, virtualization, or another client-state layer.
- **[Caching]** `web/src/main.tsx:13`, `web/src/router.tsx:46` - TanStack Query keeps data warm for 15 seconds, and TanStack Router preloads routes on intent. Matches and Activity preserve the prior page while pagination fetches. These are good snappiness defaults.
- **[React Compiler]** React Compiler is not enabled. The static pass found no high-confidence render problem that justifies adding it now.

## Runtime re-renders (Track A / DevTools commit hook)

The runtime commit hook could not run because the available browser does not support the required pre-load script injection. Static review found no high-confidence broad re-render. The measured main-thread result, 0 ms TBT, also shows that React work is not the current limiting factor.

## Bundle notes

- Main runtime: 98.73 KB gzip.
- CSS: 15.64 KB gzip.
- Largest route chunk: Activity at 9.17 KB gzip.
- Motion runtime: 14.24 KB gzip in its largest lazy chunk.
- Credentials form: 15.58 KB gzip and loaded only for setup or login.
- No chunk exceeds 200 KB gzip.
- Routes are split. No duplicate request, date, state, or UI libraries were found.

## Summary

1. Add structured scan-stage timings and counters while replacing steady reconciliation's unchanged-item and repeated full-inventory work.
2. Replace row-by-row inventory and match persistence with a server-item snapshot plus account-state batches. Measure scan time, statements, peak memory, and database growth before and after.
3. Add narrow Overview and Sync queries. The target is under 100 ms for Overview and a small summary response on every route.
4. Move Activity merge and pagination into storage. Keep exact counts, then decide whether cursor navigation is needed at larger data sizes.
5. Only then add bounded provider concurrency and streaming decode. This order improves speed without increasing media-server load before the local bottleneck is fixed.

## Follow-up after commit `9f3faa4`

Date: 2026-08-23

The follow-up used the same 72,066-account-item SQLite data set. Provider base URLs in the isolated copy pointed to an unreachable loopback port. This kept the local matching, inventory-view, and reconciliation work representative without sending provider writes.

### Process footprint

| Measurement | Before | Compact playback snapshot | Change |
|---|---:|---:|---:|
| Peak physical memory | 236.1 MB | 168.7 MB | -28.5% |
| Physical memory one second after scan | 233.4 MB | 132.5 MB | -43.2% |
| Local reconciliation wall time | 2.01 s | 1.26 s | -37.1% |
| Process CPU time | about 1.74 s | about 1.16 s | -33.3% |
| Inventory output stage | 997 ms | 470 ms | -52.9% |

The empty-database idle process used 13.7 MB of physical memory and reported 0.0 percent CPU in five one-second samples. A 128 MiB `GOMEMLIMIT` reduced the large-data peak to 163.8 MB before the code change, but increased CPU time from about 1.74 seconds to 4.13 seconds. A forced memory limit is not the default recommendation.

The storage benchmark confirms the source of the reduction:

| Inventory load | Time | Allocated bytes | Allocations |
|---|---:|---:|---:|
| Full UI view | 713 ms | 358.7 MB | 6,320,448 |
| Playback snapshot | 409 ms | 138.3 MB | 2,106,700 |

Automatic reconciliation now loads a compact playback snapshot. It excludes titles, paths, provider identity evidence, candidates, and aggregate summaries. Initial-sync previews retain the full view because the UI needs that evidence. Background scans do not build an unused view.

### Binary size

The native Darwin arm64 binary was 25,804,626 bytes with default Go debug data and 17,766,530 bytes with the release settings `CGO_ENABLED=0`, `-trimpath`, and `-ldflags="-s -w"`. The stripped binary was 6,698,497 bytes with gzip compression, a 31.2 percent raw-size reduction. GoReleaser already uses these settings. Local builds remain unstripped so normal development and debugging are unchanged.

### Watch-state update audit

Seigo synchronizes current playback state, not authoritative provider watch history or exact play counts. The append-only observation journal records what seigo observed and wrote for audit and conflict resolution.

- Plex uses scrobble, unscrobble, and timeline endpoints. Plex does not accept the source `last_played_at` timestamp.
- Jellyfin and Emby use played-item and user-data endpoints. Watched and in-progress writes include `last_played_at` when it is available.
- Successful writes have stable idempotency keys. A repeated apply or reconciliation does not repeat the same logical write.
- A provider echo within 10 minutes is recorded as confirmation, not a new explicit action.
- Active playback blocks the destination write. The next reconciliation retries it.
- A two-minute timing conflict requires an Operator decision.

One semantic limit remains: playback equality ignores `last_played_at` when the status is already watched or unwatched. A rewatch propagates when seigo observes `watched -> in_progress -> watched`. If both polls miss the in-progress state, a later watched timestamp alone does not cause another provider write. Changing this would also change provider play counts and could create cross-provider timestamp echoes, so it needs an explicit product decision rather than a performance patch.

The current database has 36,880 observed rows for 36,022 account items. Only 858 rows are older history for an already-observed source. `LatestObservedBySource` still reads all observed rows before keeping the newest row per source. This is not material at the current cardinality, but it is the next history-growth target if the journal becomes much larger.
