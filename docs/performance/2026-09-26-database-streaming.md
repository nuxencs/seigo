# Database and page conversion performance, 26 September 2026

## Scope and method

This follows the [sync performance pass](2026-09-26-sync.md). Measurements used
Go 1.27 on an Apple M4 Pro with SQLite. The consistent database snapshot contained
36,244 server items, 108,732 account items, and 57,628 playback observations for
54,324 distinct account items. Database benchmarks copied that snapshot and made
no provider requests.

Values below are medians of three benchmark repetitions. Handler measurements
exclude browser rendering, network transport, and authentication. Allocation
figures are total bytes allocated per operation, not retained or peak memory.

## Database results

| Operation | Before | After |
| --- | ---: | ---: |
| Overview handler | 85 ms | 37 ms |
| Match summary handler | 70 ms | 25 ms |
| Matched-items page handler | 108 ms | 93 ms |
| Outbound echo lookup, busy time window | 15.09 ms | 0.0162 ms |
| Outbound echo lookup, empty time window | 0.0167 ms | 0.0161 ms |
| Explicit-change history lookup | 0.0309 ms | 0.0309 ms |

Summary aggregates and unfiltered matched-group counts now read `source_matches`
without joining full media metadata. Media-type and text filters retain the joins
they need. Response sizes and counts did not change. Regression assertions also
cover items that have been scanned but not yet matched, empty media-type results,
and the last-scan timestamp.

The outbound echo query previously used the activity-time index to search all
recent observations before filtering by account item and event kind. Migration
`0019_observation_account_index.sql` adds an index on
`(account_item_id, event_kind, observed_at_unix DESC)` for SQLite and PostgreSQL.
The SQLite query plan now seeks the relevant account, event kind, and time range.
The query and playback comparison are unchanged.

The busy-window benchmark covers the ten minutes ending at the snapshot's latest
observation. It contains 18,080 observations and no outbound events, so this
measures the cost of proving that no outbound echo exists after a bulk preview.
The idle benchmark starts after the latest observation. The large improvement
applies to that busy lookup, not every query or the entire sync process.

The new index used about 2.8 MB in the snapshot. It adds storage and index updates
when observations are inserted. A follow-up preview with 18,164 changes still took
about 1.47 seconds with 428 MB allocated, consistent with the first pass.

## Page conversion and streaming

Provider readers already fetch pages of 1,000 records. They previously retained
all decoded provider records and then converted the complete library. They now
convert each page before fetching the next. Raw page structures can be collected
earlier, and normalized pages are joined into a result with one final allocation.

An in-memory HTTP transport served 18 pre-encoded pages with 18,000 movies. This
measures the real JSON decoding and conversion code, without provider latency.
Each run returned all 18,000 items in order and made exactly 18 requests.

| Provider | Allocated before | Allocated after | Reduction | Time before | Time after |
| --- | ---: | ---: | ---: | ---: | ---: |
| Plex | 53.22 MB | 24.42 MB | 54% | 18.01 ms | 15.94 ms |
| Jellyfin | 37.74 MB | 27.64 MB | 27% | 15.19 ms | 14.37 ms |
| Emby | 37.73 MB | 27.63 MB | 27% | 15.17 ms | 14.26 ms |

This bounds retention of raw pages. It does not stream partial libraries into the
database: the normalized library still reaches storage only after every page
succeeds. A later-page failure discards the partial result and preserves the old
snapshot. Jellyfin and Emby episodes still receive series identifiers when their
series metadata appears on a later page. Tests cover both contracts.

Streaming provider data directly into storage would require staging or another
atomic publication mechanism. Otherwise a failed request could expose an incomplete
library, or a transaction could hold the SQLite writer during provider requests.
The measured page-conversion change avoids those costs without a new storage model.

Preview responses already separate plan metadata from pages of 50 changes. HTTP
streaming would not remove the work needed to produce a complete, validated plan.
It could support future progress feedback, but these measurements do not justify
a new response protocol.

## Other paths left unchanged

- Latest-state loading returns 54,324 current observations from 57,628 records.
  The current snapshot has little redundant history. A separate current-state
  table was not justified by this measurement.
- Targeted webhook reconciliation also retries unrelated pending updates.
  Restricting that read would change retry timing, so it remains unchanged.
- SQLite already uses WAL. Connection limits, write scheduling, history retention,
  matching rules, sync directions, and conflict handling remain unchanged.

## Verification and repeatability

```sh
go test ./...
go vet ./...
go test -race ./internal/providers ./internal/inventory ./internal/sync ./internal/storage ./internal/httpapi
make build-backend
```

All checks passed. After rebuilding and restarting the local backend, migration
0019 was present and a real scan completed in 34.78 seconds. It made the same
132 provider requests, decoded 217,389,081 bytes, and retained 36,244 server items
and 108,732 account items with zero provider issues. This single scan confirms
integration and counts; it is not a controlled latency comparison. No playback
writes occurred. Overview and the Matches views were also checked in Firefox;
counts, row alignment, and page controls remained correct.

PostgreSQL integration tests require `SEIGO_TEST_POSTGRES_URL`. They were not run
in this environment; the database timings above apply to SQLite.

To repeat measurements, use a consistent SQLite backup:

```sh
SEIGO_BENCHMARK_DATABASE=/path/to/snapshot.db \
  go test ./internal/httpapi -run '^$' \
  -bench '^BenchmarkDatabaseRequests/(overview|match_summary|matched_page)$' \
  -benchmem -benchtime=3x -count=3

SEIGO_BENCHMARK_DATABASE=/path/to/snapshot.db \
  go test ./internal/httpapi -run '^$' \
  -bench '^BenchmarkDatabaseSyncQueries' -benchmem -benchtime=300ms -count=3

go test ./internal/providers -run '^$' \
  -bench '^BenchmarkInventoryPages$' -benchmem -benchtime=300ms -count=3
```

Database benchmarks copy the supplied file before opening it. Do not use a live
database file with uncheckpointed WAL data. Before-and-after comparisons require
the same snapshot, without migration 0019 already applied to the baseline.
