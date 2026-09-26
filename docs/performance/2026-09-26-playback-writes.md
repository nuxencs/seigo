# Playback write performance, 26 September 2026

## Scope and isolation

This pass follows checkpoint `2960f1b`. It measures `Service.Apply`, including
plan loading, active-session checks, real provider adapters, sync-direction checks,
and per-result persistence. No requests were sent to configured media servers.
All writes used local HTTP or HTTPS test servers, generated credentials, and fresh
temporary SQLite databases. The running application was not restarted.

The fixture creates a preview with 1,001 watched-state changes. Preview creation
and inventory setup are outside the measured interval. Every apply completes all
1,001 changes and makes exactly 1,002 requests: one session read and 1,001 writes.
The benchmark includes HTTP and HTTPS cases for Plex, Jellyfin, and Emby.

Measurements used Go 1.27 on an Apple M4 Pro. Values below are medians of three
single-apply repetitions. Allocation figures include both the client and the local
test server in the benchmark process. They measure allocated bytes, not retained
or peak memory. Simulated delays are explicit fixture inputs, not measurements of
a production server or network.

## Findings and retained change

Writes already have a limit of 16 concurrent operations. Active-session requests
and credentials are cached within each propagation run. Each write still checks
the current sync direction, and successful results are committed before the
worker takes another item.

The HTTP client previously used the default idle pool, which retains only two
connections per host. Bursts of 16 writes repeatedly discarded reusable connections.
For example, two complete bursts opened 30 connections instead of reusing the first
16. A regression test reproduced this for all three providers.

`providers.NewHTTPClient` now creates a dedicated transport with an idle pool of
16 connections per host, using the existing write concurrency limit. The shared
client retains its 30-second timeout and the standard transport's proxy, TLS,
HTTP/2, idle timeout, and overall idle-pool settings. Shutdown closes its idle
connections. This change applies to initial sync and automatic propagation.

### Representative HTTPS results

The table uses the Plex adapter. Both columns use the same current apply code;
the control uses the original default transport pool.

| Fixture for 1,001 writes | Time before | Time after | Connections before | Connections after | Allocated before | Allocated after |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Immediate responses | 201 ms | 195 ms | 79 | 12 | 63.6 MB | 53.3 MB |
| Fixed 10 ms response delay | 731 ms | 762 ms | 295 | 16 | 94.6 MB | 53.8 MB |
| 10 ms responses, 20 ms connection delay | 811 ms | 798 ms | 442 | 18 | 116.0 MB | 54.2 MB |

The clear win is less connection churn and fewer TLS allocations. Overall delivery
time does not improve consistently. The fixed-delay case is about 4% slower: with
reused connections, completed requests arrive together and wait for serialized
SQLite persistence. This is a resource-efficiency improvement, not evidence for a
large throughput gain. Actual server and network behavior can change the balance.

Connections accepted over an entire run can exceed 16 because a pending dial can
finish after another connection becomes reusable. The idle-pool setting does not
increase the application write concurrency limit.

## Database trial and paths left unchanged

A CPU profile scoped to the apply operation showed that durable result commits
cost substantially more than SQL preparation or account checks. A bounded trial
grouped already-completed mutation results in one transaction. Workers waited for
their commit before taking another item, and the writer added no batching timer.

That trial reduced the immediate-response case from about 195 ms to 146 ms, but
increased the fixed-delay case from about 762 ms to 805 ms. It was removed because
the benefit was inconsistent and required more coordination. Each result retains
its existing immediate transaction.

The retained change does not alter provider request methods, payloads, ordering
within a state write, active-session protection, sync-direction enforcement,
concurrency limits, conflict rules, retry policy, or result persistence. Plex's
watched-to-in-progress transition still clears watched state before sending the
new position. No database migration or dependency was added.

## Verification and repeatability

The regression test drives real provider adapters through a local HTTP server.
Each response waits until a full burst arrives, making connection overlap and
reuse deterministic. It failed with 30 connections before the fix and passes with
16 after it.

```sh
go test ./internal/providers -run '^TestStateWritesReuseConnectionsAcrossBursts$' -count=3
go test ./internal/providers ./internal/sync ./internal/inventory ./internal/connections ./cmd/seigo
go vet ./internal/providers ./internal/sync ./internal/inventory ./internal/connections ./cmd/seigo
go test -race ./internal/providers ./internal/sync
make build-backend
```

To compare pool sizes while keeping all other code unchanged:

```sh
go test ./internal/sync -run '^$' \
  -bench '^BenchmarkApplyPlayback/plex/https$' -benchmem -benchtime=1x -count=3
```

The benchmark's `default` case uses the standard idle pool; `provider` uses the
application's client. `persistence-total-ms/op` sums elapsed persistence calls
across concurrent workers, including database wait time. It is not wall-clock time.
The `phase=apply` profiling label excludes preview and fixture preparation when
filtering a CPU profile.

Tests also cover partial failures, retries without repeating successful writes,
active destinations, and direction changes while writes are in progress. Provider
contract tests cover watched, unwatched, and resume requests. The change was built
but not started against configured servers.
