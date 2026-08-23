# First-sync comparison: WatchState and CrossWatch

Research date: 2026-08-23

## Source revisions

- WatchState: [arabcoders/watchstate](https://github.com/arabcoders/watchstate), commit `f68d5286648c1c1d0581d17d77caf3a149c7f13a`.
- CrossWatch: [cenodude/CrossWatch](https://github.com/cenodude/CrossWatch), commit `1ff92c5829ddbc1bd59e2d63d14afe3e357c1d0d`. The existing `CrossWatch-current` clone contains this revision. The other local clone is older at `5610586e53e7d7ad702a9c301161bd07b14f8a2c`.

Only first-party source code and repository documentation were used.

## Summary

Neither project provides a complete model that Seigo should copy.

| Concern | WatchState | CrossWatch | Recommended Seigo behavior |
| --- | --- | --- | --- |
| Bulk scheduling | Starts all queued HTTP requests asynchronously by default. Transport defaults allow 25 connections per host and 50 pending pushes. | Runs pairs and features in sequence. Plex watched writes use 12 workers by default. Jellyfin and Emby watched writes are serial. | Use a global limit of 16 writes. Limit Plex to 16, Jellyfin to 8, and untested Emby to 2 per physical server. Process different servers at the same time. |
| Provider writes | One request per item. No general media-server batch write. | One request per item for Plex, Jellyfin, and Emby. Batch support is used for destination-state reads, not state writes. | Keep one state mutation per item. Do not add a fake batch abstraction. |
| Retries | A Symfony retrying client has a default budget of three. Request callbacks isolate failures. | HTTP calls retry `429` and selected `5xx` responses, plus exceptions, with exponential delay. Apply chunks also have an outer three-attempt retry. | Retry each failed item only when the state operation is safe to repeat. Do not restart successful mutations. |
| Idempotency | Compares destination state and dates before it queues writes. It has no durable per-mutation key. | Compares source and destination snapshots. It records confirmed and unresolved keys and uses shadow state. It has no provider idempotency key. | Retain Seigo's durable mutation state and idempotency key. A repeated apply must skip successful mutations. |
| Active-session safety | Partial. Jellyfin and Emby protect progress clearing, but full export reads sessions from each item-processing call. Plex full export has no active-session check. | The bulk history write paths do not read active sessions before writes. Jellyfin can also set progress to zero after marking watched. | Fetch sessions once per physical server. Fail or defer a mutation when its destination item is active. If session discovery fails, do not assume that no session is active. |
| Failure completion | Continues after item failures. Export cursor handling appears unsafe because write callbacks log errors but do not set the `has_errors` flag that blocks cursor advancement. | Persists unresolved items and counts errors. The top-level result still returns `ok: true`, including when `errors` or `unresolved` are nonzero. | Mark a person initialized only after every mutation succeeds. Keep failed or active mutations retryable. |

## WatchState

### Initial-sync flow

The documented workflow first imports the primary backend into WatchState, then force-exports the local state to all export-enabled destinations. The multi-destination command is `state:export -fi -v -u main`. [Source: `guides/one-way-sync.md`, lines 25-31 and 59-98](https://github.com/arabcoders/watchstate/blob/f68d5286648c1c1d0581d17d77caf3a149c7f13a/guides/one-way-sync.md#L25-L98).

The export command prevents two command instances from running at the same time. Within one command, the default is asynchronous request dispatch. The command describes this as faster but less reliable. [Source: `src/Commands/State/ExportCommand.php`, lines 76-124](https://github.com/arabcoders/watchstate/blob/f68d5286648c1c1d0581d17d77caf3a149c7f13a/src/Commands/State/ExportCommand.php#L76-L124).

Full export does two phases:

1. Preload local state, then build destination comparison requests for each backend.
2. Send comparison requests, collect per-item state-change requests, then send those writes.

The backend loop and comparison dispatch are in [`src/Commands/State/ExportCommand.php`, lines 720-806](https://github.com/arabcoders/watchstate/blob/f68d5286648c1c1d0581d17d77caf3a149c7f13a/src/Commands/State/ExportCommand.php#L720-L806). The final mutation queue is sent at [lines 536-608](https://github.com/arabcoders/watchstate/blob/f68d5286648c1c1d0581d17d77caf3a149c7f13a/src/Commands/State/ExportCommand.php#L536-L608).

### Concurrency and batching

`send_requests()` starts every request in the current queue before it waits for responses. Follow-up requests are processed in later queue passes. A synchronous mode is also available. [Source: `src/Libs/helpers.php`, lines 1452-1580](https://github.com/arabcoders/watchstate/blob/f68d5286648c1c1d0581d17d77caf3a149c7f13a/src/Libs/helpers.php#L1452-L1580).

The HTTP transport defaults to 25 connections per host and 50 pending pushes. [Source: `config/services.php`, lines 62-69](https://github.com/arabcoders/watchstate/blob/f68d5286648c1c1d0581d17d77caf3a149c7f13a/config/services.php#L62-L69). This is concurrent per-item I/O, not a provider batch write.

### Provider write APIs

- Plex: one `/:/scrobble` or `/:/unscrobble` GET per changed item. [Source: `src/Backends/Plex/Action/Export.php`, lines 170-220](https://github.com/arabcoders/watchstate/blob/f68d5286648c1c1d0581d17d77caf3a149c7f13a/src/Backends/Plex/Action/Export.php#L170-L220).
- Jellyfin and Emby: one POST or DELETE to `/Users/{user}/PlayedItems/{id}`. A successful watched write can enqueue a second request that clears residual progress. [Source: `src/Backends/Jellyfin/Action/Export.php`, lines 259-325](https://github.com/arabcoders/watchstate/blob/f68d5286648c1c1d0581d17d77caf3a149c7f13a/src/Backends/Jellyfin/Action/Export.php#L259-L325).

### Retries, idempotency, and failures

The shared client is a Symfony `RetryableHttpClient` with a configured default budget of three. Exact eligibility remains controlled by Symfony's retry strategy. [Source: `config/services.php`, lines 79-85](https://github.com/arabcoders/watchstate/blob/f68d5286648c1c1d0581d17d77caf3a149c7f13a/config/services.php#L79-L85) and [`config/config.php`, lines 207-215](https://github.com/arabcoders/watchstate/blob/f68d5286648c1c1d0581d17d77caf3a149c7f13a/config/config.php#L207-L215).

Idempotency comes from comparison, not from a durable mutation key. Full export skips equal state and state with a newer destination date before it queues the item write. Plex shows this at [`src/Backends/Plex/Action/Export.php`, lines 143-195](https://github.com/arabcoders/watchstate/blob/f68d5286648c1c1d0581d17d77caf3a149c7f13a/src/Backends/Plex/Action/Export.php#L143-L195).

Each request failure is handled independently, so later requests continue. However, the final write callbacks only log HTTP and transport failures. [Source: `src/Commands/State/ExportCommand.php`, lines 555-599](https://github.com/arabcoders/watchstate/blob/f68d5286648c1c1d0581d17d77caf3a149c7f13a/src/Commands/State/ExportCommand.php#L555-L599). Cursor advancement is blocked only when `Message("{backend}.has_errors")` is true. [Source: the same file, lines 621-640](https://github.com/arabcoders/watchstate/blob/f68d5286648c1c1d0581d17d77caf3a149c7f13a/src/Commands/State/ExportCommand.php#L621-L640). The export write callbacks do not set that flag. At this revision, an item write failure can therefore be logged while the backend export cursor still advances.

### Active-session safety

The Jellyfin and Emby full-export item processor calls `getActiveSessions()` for every processed item. It uses the result only to avoid progress clearing on an active item. It does not stop the watched or unwatched state mutation itself. [Source: `src/Backends/Jellyfin/Action/Export.php`, lines 78-80, 190-223, and 295-325](https://github.com/arabcoders/watchstate/blob/f68d5286648c1c1d0581d17d77caf3a149c7f13a/src/Backends/Jellyfin/Action/Export.php#L78-L80). The helper filters sessions by backend user, but returns an empty set on a session-read failure. [Source: the same file, lines 361-384](https://github.com/arabcoders/watchstate/blob/f68d5286648c1c1d0581d17d77caf3a149c7f13a/src/Backends/Jellyfin/Action/Export.php#L361-L384).

WatchState's incremental push path is better: it gets active sessions once before its entity loop. [Source: `src/Backends/Jellyfin/Action/Push.php`, lines 82-91](https://github.com/arabcoders/watchstate/blob/f68d5286648c1c1d0581d17d77caf3a149c7f13a/src/Backends/Jellyfin/Action/Push.php#L82-L91). The result is still per configured backend account, not shared once per physical server. Plex full export does not call an active-session helper before it queues scrobble or unscrobble writes. [Source: `src/Backends/Plex/Action/Export.php`, lines 170-262](https://github.com/arabcoders/watchstate/blob/f68d5286648c1c1d0581d17d77caf3a149c7f13a/src/Backends/Plex/Action/Export.php#L170-L262).

## CrossWatch

### Initial-sync flow and scheduling

CrossWatch builds current source and destination snapshots, calculates a diff, and applies updates, additions, and removals. Snapshot construction follows the requested order and is sequential. [Source: `cw_platform/orchestrator/_snapshots.py`, lines 680-752](https://github.com/cenodude/CrossWatch/blob/1ff92c5829ddbc1bd59e2d63d14afe3e357c1d0d/cw_platform/orchestrator/_snapshots.py#L680-L752).

The outer orchestrator also iterates sync pairs and their features sequentially. A failure in one feature increments the error count and allows later features to continue. [Source: `cw_platform/orchestrator/_pairs.py`, lines 344-510](https://github.com/cenodude/CrossWatch/blob/1ff92c5829ddbc1bd59e2d63d14afe3e357c1d0d/cw_platform/orchestrator/_pairs.py#L344-L510).

### Chunking, concurrency, and batching

The applier divides work into chunks and processes chunks sequentially. Default runtime values are 100 items per chunk and a 50 ms pause, with 500-item overrides for Plex, Jellyfin, and Emby. [Source: `cw_platform/orchestrator/_applier.py`, lines 365-451](https://github.com/cenodude/CrossWatch/blob/1ff92c5829ddbc1bd59e2d63d14afe3e357c1d0d/cw_platform/orchestrator/_applier.py#L365-L451) and [`cw_platform/config_base.py`, lines 704-715](https://github.com/cenodude/CrossWatch/blob/1ff92c5829ddbc1bd59e2d63d14afe3e357c1d0d/cw_platform/config_base.py#L704-L715).

Provider behavior differs:

- Plex resolves the full input list, then scrobbles independent items with a thread pool. The default is 12 workers. Failed items become unresolved entries. [Source: `providers/sync/plex/_history.py`, lines 1732-1877](https://github.com/cenodude/CrossWatch/blob/1ff92c5829ddbc1bd59e2d63d14afe3e357c1d0d/providers/sync/plex/_history.py#L1732-L1877).
- Jellyfin groups destination-state reads, then writes each item serially. A watched write uses `/PlayedItems`, then tries `/UserData` to normalize playback position. It performs a grouped readback when normalization fails. [Source: `providers/sync/jellyfin/_history.py`, lines 824-978](https://github.com/cenodude/CrossWatch/blob/1ff92c5829ddbc1bd59e2d63d14afe3e357c1d0d/providers/sync/jellyfin/_history.py#L824-L978).
- Emby also groups destination-state reads, then writes each item serially. Its mark-played helper tries the PlayedItems endpoint in two forms, then falls back to UserData. [Source: `providers/sync/emby/_history.py`, lines 517-567 and 1171-1359](https://github.com/cenodude/CrossWatch/blob/1ff92c5829ddbc1bd59e2d63d14afe3e357c1d0d/providers/sync/emby/_history.py#L517-L567).

These are not general batch writes. Plex still sends one scrobble request per item. Jellyfin and Emby only batch the reads used to avoid unnecessary or stale writes.

### Retries, idempotency, and failure isolation

The general HTTP helper retries exceptions, `429`, and selected `5xx` responses. It uses a default budget of three and exponential delay, and it honors `Retry-After` for `429`. It applies to all methods passed by the provider clients. [Source: `providers/sync/_mod_common.py`, lines 589-707](https://github.com/cenodude/CrossWatch/blob/1ff92c5829ddbc1bd59e2d63d14afe3e357c1d0d/providers/sync/_mod_common.py#L589-L707).

The applier has an additional three-attempt wrapper around a provider chunk call. [Source: `cw_platform/orchestrator/_applier.py`, lines 25-32 and 383-410](https://github.com/cenodude/CrossWatch/blob/1ff92c5829ddbc1bd59e2d63d14afe3e357c1d0d/cw_platform/orchestrator/_applier.py#L25-L32). Provider methods usually convert item failures to unresolved results, so the outer retry primarily handles thrown chunk-level failures.

CrossWatch has stronger per-item accounting than WatchState. Providers return confirmed and unresolved keys. The orchestrator records unresolved items, writes successful items into its destination baseline, and leaves unresolved items available for later retry. [Source: `cw_platform/orchestrator/_pairs_oneway.py`, lines 1707-1860](https://github.com/cenodude/CrossWatch/blob/1ff92c5829ddbc1bd59e2d63d14afe3e357c1d0d/cw_platform/orchestrator/_pairs_oneway.py#L1707-L1860). This is state-based idempotency, not a provider-supported idempotency key.

### Active-session safety and completion

The Plex, Jellyfin, and Emby bulk history write paths do not read active sessions before they write. Plex sends scrobble directly. [Source: `providers/sync/plex/_history.py`, lines 1831-1864](https://github.com/cenodude/CrossWatch/blob/1ff92c5829ddbc1bd59e2d63d14afe3e357c1d0d/providers/sync/plex/_history.py#L1831-L1864). Jellyfin can explicitly set `PlaybackPositionTicks` to zero after marking an item watched. [Source: `providers/sync/jellyfin/_history.py`, lines 382-397](https://github.com/cenodude/CrossWatch/blob/1ff92c5829ddbc1bd59e2d63d14afe3e357c1d0d/providers/sync/jellyfin/_history.py#L382-L397). These paths do not provide Seigo's required protection for an item that is currently playing.

CrossWatch reports unresolved and error totals, but its top-level run result still has `ok: true`. This remains true when `unresolved`, `errors`, or `cancelled` are nonzero. [Source: `cw_platform/orchestrator/_pairs.py`, lines 604-637](https://github.com/cenodude/CrossWatch/blob/1ff92c5829ddbc1bd59e2d63d14afe3e357c1d0d/cw_platform/orchestrator/_pairs.py#L604-L637). Its completion means that the run ended and recorded its results. It does not mean that every planned item was applied.

## Implementation guidance for Seigo

1. Reuse the steady-state propagation limits for first sync: 16 total provider operations, with per-server limits of 16 for Plex, 8 for Jellyfin, and 2 for Emby. These limits remain lower than WatchState's 25 connections per host. Emby keeps the conservative limit until it has equivalent live measurements.
2. Fetch active sessions through the connection credential once per physical server and sync run. Filter the shared result by destination account and item. Do not use account-scoped credentials for the server-wide request.
3. Treat a failed session read as a failed mutation. Treat an active destination as deferred or failed and retryable. Do not write and do not mark the person initialized.
4. Keep durable mutation results. Start only pending or failed mutations on a repeated apply. Never repeat a mutation already marked successful.
5. Preserve per-item failure isolation. Wait for all started work, save every result, set the plan to failed if any mutation did not succeed, and initialize the person only after the complete plan succeeds.
6. Keep one provider write per changed item. Plex, Jellyfin, and Emby do not expose a common bulk state-write operation in these implementations. Concurrency is the available optimization.
7. Keep result order deterministic even if execution order is concurrent. Index results by the original plan position, then persist or summarize them in plan order.
8. Do not copy CrossWatch's nested retry layers. If Seigo adds write retries later, use one retry owner, retry only transient failures, and keep the same durable mutation identity.

This design keeps first-sync semantics strict while reducing elapsed time for people with changes on multiple destinations. A person with one destination provider remains close to provider latency, while people with several independent providers benefit from concurrent writes.

## Subsequent live validation

Live no-change writes used 64 items that belonged to one authorized account. Every item was unwatched with zero progress and no last-played time before each test. Active items were excluded. Exact playback state was unchanged after testing.

Three Plex runs had median elapsed times of 306 ms at concurrency 8, 176 ms at 16, and 146 ms at 32. The 32-request level reduced elapsed time by only 17 percent compared with 16 while doubling pressure, so the implemented Plex limit is 16.

Six order-balanced Jellyfin runs had median elapsed times of 1,287 ms at concurrency 4, 1,068 ms at 8, and 1,113 ms at 16. The implemented Jellyfin limit is therefore 8, not 16. No live Emby instance was available, so its limit remains 2.
