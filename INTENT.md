# Intent Lock: seigo

**Goal:** Build a safe, understandable self-hosted service that keeps current playback state consistent across Plex, Jellyfin, and Emby. An experienced media-stack operator must be able to configure, inspect, and repair synchronization without learning internal import and export terminology or reading raw logs.

**Core decision:** Build `seigo` as a focused replacement for WatchState and CrossWatch. Compete on usability, safe conflict handling, and explainability. Do not compete on provider count or general media tracking.

## Success criteria

- A new Operator can create the local account, connect media servers, map remote accounts into a Person, select a baseline, preview the first synchronization, and apply it without editing configuration files. A representative first-time setup should take no more than 10 minutes.
- Plex, Jellyfin, and Emby support movies and episodes. All three adapters pass the same capability and behavior contract tests.
- `unwatched`, `in_progress`, and `watched` states synchronize for every mapped Person. Resume position, duration, explicit unwatch actions, and rewatch transitions are covered by automated tests.
- A webhook change normally reaches other available servers within 30 seconds. Poll-only changes synchronize within the configured interval. Missed events are recovered by reconciliation.
- Initial synchronization is preview-first. No remote write occurs until the Operator applies the plan.
- Weak or conflicting media identity evidence never causes an automatic state write. The UI explains the evidence and gives the Operator a repair path.
- Every observation, resolution decision, and outbound mutation has provenance and an inspectable result. Repeated delivery and process restarts do not create sync loops or duplicate logical mutations.
- SQLite and PostgreSQL pass the same storage conformance suite. SQLite requires no external database service.
- Releases include a Docker image and bare-metal binaries. Backup, restore, upgrade, and first-run instructions are documented and tested.
- The primary UI clearly shows system health, blocked conflicts, unmatched media, and recent activity without requiring log inspection.

## Non-goals

- Multiple application administrators, viewer accounts, or self-registration.
- Exact provider play-count synchronization or authoritative historical-play synchronization.
- Music, photos, live TV, playlists, ratings, statistics, calendars, or metadata management.
- Trakt, Simkl, or other tracker integrations in V1.
- Native desktop or mobile applications.
- Kubernetes-specific, Docker Compose-specific, or other orchestrator-specific optimization.
- Automatic matching from title and year alone.
- A public plugin system or arbitrary third-party provider SDK in V1.
- Reusing GPL or AGPL implementation code. WatchState MIT code may be adapted only with required attribution and notice retention.

## Product model

- **Operator:** The only person who authenticates to and configures `seigo`.
- **Person:** One canonical human identity whose playback state is synchronized.
- **Connection:** One configured Plex, Jellyfin, or Emby server.
- **Remote account:** A media-server user discovered through a Connection.
- **Account mapping:** The association of one or more Remote accounts with one Person.
- **Baseline:** The Remote account selected by the Operator to seed a Person's first synchronization. It is not a permanent source of truth.
- **Observation:** An append-only record of what a provider or the Operator reported.
- **Playback state:** The current projection for one Person and one canonical media item.

## Locked synchronization behavior

- The Operator selects a Baseline for each Person. A system-wide default may reduce repeated setup, but each Person can override it.
- The first synchronization generates a preview. Applying it seeds other mapped accounts from the Baseline.
- After initialization, no server is permanently authoritative. The newest explicit action wins when timestamps and provenance are trustworthy.
- An explicit unwatch is an event. Absence from a provider response is not an unwatch.
- Active playback is protected from unrelated destination writes.
- Clock skew, uncertain timestamps, and equally plausible conflicting actions create a visible conflict instead of an arbitrary write.
- Webhooks are the fast path. Incremental polling is the universal fallback. Periodic full reconciliation repairs missed events. Manual synchronization remains available.
- Default incremental polling is 5 minutes. Default full reconciliation is 24 hours. Operational settings are configurable through validated values with documented safe minimums and maximums.
- Current playback state, resume position, duration, and best-effort `last_played_at` are synchronized where provider capabilities allow it.
- A rewatch is projected as `watched -> in_progress -> watched`. The previous completion remains in the Observation journal while the current projection changes.
- The Observation journal supports audit and diagnosis. It is not presented as authoritative provider watch history.

## Locked matching behavior

1. For episodes, match by exact series provider ID plus season and episode.
2. For movies and other direct identities, match by exact supported provider ID.
3. Use an exact normalized media-path identity as secondary evidence when enabled.
4. Use title and year only to suggest a match for Operator review.
5. Preserve approved manual matches as explicit overrides.
6. Block automatic writes when strong identifiers conflict.
7. Keep unmatched and conflicting items in first-class review queues.

## Technical givens

- Product, binary, repository, container, and default-path name: lowercase `seigo`.
- Repository and Go module target: `github.com/nuxencs/seigo`.
- License: MIT.
- Backend: Go, one deployable process, clear domain modules, capability-focused provider interfaces, and explicit storage and transport boundaries.
- Frontend: React and TypeScript. The production frontend is embedded in and served by the Go binary.
- API: authenticated JSON HTTP API used by the React application. Provider webhook endpoints use provider-specific authentication and validation.
- Authentication: one built-in local Operator account created during first-run setup. No self-registration. Password storage uses a current memory-hard password hash. Browser authentication uses secure server-side sessions and HTTP-only cookies.
- Persistence: SQLite by default and PostgreSQL as a fully tested V1 option.
- SQL: `database/sql` at the boundary. Squirrel is isolated inside storage implementations for shared DML construction. Explicit dialect implementations handle migrations, placeholders, upserts, JSON operations, and locking differences.
- State model: append-only Observations plus a transactional current-state projection. Every record is scoped to a Person and canonical media identity.
- Ingestion: optional webhooks, incremental polling, periodic full reconciliation, and manual runs. No webhook or paid-provider feature is required for basic operation.
- Configuration: useful operational settings are available in the UI with sensible defaults and validated limits. Deployment-only settings may use flags or environment variables. Important product behavior must not be hidden in undocumented environment variables.
- Distribution: OCI-compatible Docker image and bare-metal binaries. The normal deployment does not require Docker Compose or an external database.
- External services: none required after media-server connection.

## Buckets

1. **Foundation and secure first run:** Establish the repository, module boundaries, Go service, React shell, embedded assets, configuration, migrations, SQLite and PostgreSQL storage harnesses, and the single-Operator setup and login flow. Done when both database modes start, migrate, authenticate, and serve the application.
2. **Connections and Person mappings:** Implement capability-focused Plex, Jellyfin, and Emby connection adapters, connection testing, remote user and library discovery, Person management, and account mapping. Done when the Operator can configure all three provider types and create mappings through the UI against contract-test servers.
3. **Inventory and explainable matching:** Import movie and episode inventories, build canonical identities, apply the locked confidence hierarchy, and expose matched, unmatched, and conflicting evidence. Done when matching decisions are deterministic, tested, visible, and manually repairable without any state writes.
4. **Previewed baseline synchronization:** Implement baseline selection, plan generation, change preview, apply, idempotency keys, echo suppression, and the Observation journal. Done when an Operator can safely seed a Person across mapped Plex and Jellyfin accounts and inspect every decision and result.
5. **Playback semantics and conflict resolution:** Add explicit unwatch, resume progress, duration, `last_played_at` quality, rewatch transitions, active-session protection, clock-skew handling, and conflict resolution. Done when the full current-state model synchronizes bidirectionally between Plex and Jellyfin under automated scenario tests.
6. **Emby parity and provider capability handling:** Bring Emby to the same supported behavior while making unsupported provider operations explicit and safe. Done when all three provider adapters pass the shared synchronization scenarios and the UI explains capability differences.
7. **Hybrid automation and recovery:** Add authenticated webhooks, incremental polls, full reconciliation, manual runs, bounded schedule configuration, retries, backoff, and restart recovery. Done when dropped events and duplicate delivery recover without loops and meet the timing targets under integration tests.
8. **Operational UX and release hardening:** Complete the health dashboard, activity and conflict views, configuration, backup and restore, accessibility, responsive behavior, Docker image, binary releases, upgrade path, security checks, and operator documentation. Done when a clean installation can complete the documented 10-minute setup and all release gates pass.

## Build log

## Bucket 1 - Foundation and secure first run - aligned

Built: Go service, React and TypeScript application shell, embedded production assets, environment configuration, SQLite and PostgreSQL migrations, Argon2id password storage, server-side sessions, setup, sign-in, sign-out, and responsive first-run and continuity views.

Serves goal/decision because: A new installation now has one secure, understandable browser path from first start to an authenticated operational workspace. The same storage contract passes against SQLite and PostgreSQL.

Notes/risks: Provider connections and real continuity data intentionally remain locked until Bucket 2. The visual direction uses a broadcast continuity board to expose channels, Person lanes, evidence, and activity without generic dashboard cards.

## Bucket 2 - Connections and Person mappings - aligned

Built: Capability-focused Plex, Jellyfin, and Emby adapters; encrypted provider credentials; server, account, and library discovery; connection refresh and removal; canonical Person management; and constrained remote-account mappings in the API and responsive UI.

Serves goal/decision because: The Operator can establish the exact provider channels and human identity lanes that synchronization needs without editing files. Discovery performs no playback writes, and database constraints prevent one remote account from belonging to several Persons or one Person from using two accounts on the same connection.

Notes/risks: Plex Home users that require a PIN are visible and marked as not ready. PIN-based credential exchange belongs to the later Plex capability pass. Shared Plex users with a server access token and the token owner are ready immediately.

## Bucket 3 - Inventory and explainable matching - aligned

Built: Read-only, paginated movie and episode inventory adapters for Plex, Jellyfin, and Emby; normalized direct, series, path, and title evidence; deterministic confidence rules; durable manual approvals; PostgreSQL and SQLite inventory storage; and responsive evidence-review and source-ledger views.

Serves goal/decision because: Weak title evidence is a visible suggestion, conflicting strong IDs block the identity, and only exact or Operator-approved evidence joins source items. Every source row explains its current decision before any playback-state write exists.

Notes/risks: Path matching is enabled with a conservative exact normalized full-path rule. A later settings bucket must expose this option. Multi-episode files remain one provider item in this initial inventory model and need explicit provider capability treatment before they can synchronize.

## Bucket 4 - Previewed baseline synchronization - aligned

Built: Per-Person baseline selection, frozen first-sync plans, exact destination diffs, an explicit apply gate, provider-specific Plex and Jellyfin state writers, per-mutation idempotency, successful-write replay protection, persisted plan results, Person initialization state, and an append-only Observation journal.

Serves goal/decision because: The Operator sees every proposed change before the first write. The baseline seeds only that frozen plan, repeated Apply calls do not repeat successful writes, and every observed or outbound state has provenance.

Notes/risks: The initial writer supports the complete three-state representation, including resume position, but post-initialization newest-action resolution and active-session protection belong to Bucket 5. A provider can still change after preview and before Apply; Bucket 5 adds stale-plan and clock-quality guards.

## Bucket 5 - Playback semantics and conflict resolution - aligned

Built: Bidirectional newest-action reconciliation after initialization; explicit unwatch and rewatch transitions; resume position, duration, and best-effort last-played propagation; provider timestamp-quality handling; two-minute clock-skew conflicts; active-session write protection; echo suppression; durable current-state projections; idempotent propagation records; retryable failed and deferred writes; and Operator conflict resolution in the API and UI.

Serves goal/decision because: Plex and Jellyfin now converge without a permanent authority after the previewed baseline. Simultaneous plausible actions stop for review, active playback is not overwritten, repeated scans do not create loops, and all decisions retain observation and mutation provenance.

Notes/risks: Active Plex sessions are matched conservatively by account display name because the session response does not expose the configured remote account identifier. Emby uses the same MediaBrowser protocol implementation as Jellyfin and now passes shared discovery, inventory, write, and active-session contracts. Bucket 6 must complete credential capability handling and an end-to-end Emby synchronization scenario.

## Bucket 6 - Emby parity and provider capability handling - aligned

Built: Shared full synchronization scenarios for Plex, Jellyfin, and Emby; provider capability metadata in the authenticated API and connection UI; shared MediaBrowser discovery, inventory, state-write, and active-session contracts for Jellyfin and Emby; and Plex Home account credential exchange with encrypted server-specific token storage.

Serves goal/decision because: All three target providers now use the same synchronization state machine while their real protocol differences remain visible. Plex Home users have an in-product PIN path, and the Operator can see that Plex reads but cannot write `last_played_at` while Jellyfin and Emby support the best-effort write.

Notes/risks: Plex Home account switching depends on Plex cloud availability during setup. The four-digit PIN is sent only to Plex over HTTPS and is not stored. Plex active-session protection still uses the account display name and is labeled as such in capability data.

## Bucket 7 - Hybrid automation and recovery - aligned

Built: Runtime-managed five-minute polling and 24-hour full-reconciliation schedules; validated 30-second to 24-hour poll and 15-minute to seven-day reconciliation bounds; authenticated per-Connection webhook URLs; manual runs through the same durable runner; one-run-at-a-time deduplication; three bounded reconciliation attempts; persisted run outcomes; interrupted-run recovery on restart; encrypted webhook credentials; immediate schedule reload; and responsive Settings controls.

Serves goal/decision because: Webhooks provide the fast path while polling and full reconciliation recover missed or unavailable events. Duplicate triggers cannot create overlapping runs, failed provider access receives bounded retry, and the Operator can inspect every run without reading logs.

Notes/risks: Poll-triggered reconciliation currently performs complete enabled-library reads, then applies only observed state deltas. This is correct and loop-safe but can be heavier than provider-specific changed-since queries on very large libraries. Provider-specific incremental cursors are a post-V1 optimization unless scale testing shows a release blocker.

## Bucket 8 - Operational UX and release hardening - aligned

Built: A live continuity dashboard with Connection and Person coverage, blocked-decision actions, manual synchronization, and recent activity; a filterable provenance journal; responsive navigation and operational screens; accessible focus, motion, and semantic state treatments; self-hosted Archivo variable typography; SQLite backup and restore guidance; upgrade, provider, first-setup, and security documentation; GitHub Actions checks; GoReleaser binaries; and a non-root OCI image built with Bun 1.4.0.

Serves goal/decision because: The Operator can now see health, mapping coverage, blocked identity evidence, playback conflicts, runs, observations, and outbound writes without reading raw logs. The same repository builds a single embedded Go binary and a rootless container, while the documented setup keeps SQLite as the no-service default and PostgreSQL as a tested option.

Notes/risks: The V1 scheduler uses full enabled-library reads for poll recovery, and Plex Home PIN setup depends on Plex cloud availability. The final independent visual review returned `ship` after all eight material fixes were resolved. Bun is the only frontend package manager and is pinned as `bun@1.4.0`.
