# Silo Media Server support evaluation

Research date: 2026-12-16

## Decision

Skip Silo Media Server support for now and revisit when prioritizing new providers. If support is added later, build a dedicated native `/api/v2` adapter rather than relying on Silo’s Jellyfin compatibility endpoint.

## Sources inspected

- Seigo revision `b79c2986ce517e2d1e1df0efbeb85a0a38d47aab`:
  - [provider types and capabilities](../../internal/providers/types.go)
  - [provider client headers](../../internal/providers/client.go)
  - [MediaBrowser adapter](../../internal/providers/mediabrowser.go)
  - [inventory scan](../../internal/inventory/scan.go) and [playback poll](../../internal/inventory/poll.go)
- `Silo-Server/silo-server` commit `73ecb73206e8b9d0e0f3d5341c7c34120512775f` (local shallow clone).

## Summary

1. **Jellyfin compatibility endpoint (`jellycompat`, default `:8096`)**: Works partially for a **single profile** (the admin account’s primary profile) using an unscoped admin API key (`sa_`), including watch-state writes with historical `LastPlayedAt`. It cannot support multi-account or multi-profile households, returns an empty active-session list to Seigo, caps/filters `IsResumable` through Continue Watching, hides real file paths, lacks outbound playback webhooks, and triggers two heavy server-side performance paths under Seigo’s current queries.
2. **Native `/api/v2` endpoint (default `:8090`)**: Substantially faster and cleaner for catalog scans, active-playback reads, bulk progress writes, server-wide active-session protection, real file paths, and realtime WebSocket events. Its main integration constraints are that progress and watched endpoints are strictly profile-scoped to the token’s own account (requiring per-account API keys for multi-account servers), `POST /api/v2/watched/{id}` does not accept a historical `LastPlayedAt`, and `POST /api/v2/sync/progress` applies resume/watched thresholds and a one-way `completed` latch.

---

## 1. Jellyfin compatibility endpoint (`jellycompat`)

### What works with Seigo’s existing Jellyfin adapter

- **Authentication**: `ExtractToken` accepts Seigo’s `Authorization: MediaBrowser ... Token="sa_..."` header ([token extraction](https://github.com/Silo-Server/silo-server/blob/73ecb73206e8b9d0e0f3d5341c7c34120512775f/internal/jellycompat/auth.go#L72-L109)). An unscoped admin API key synthesizes a compatibility session bound to the admin’s primary profile; scoped or profile-bound keys are rejected with HTTP 403 ([API key auth](https://github.com/Silo-Server/silo-server/blob/73ecb73206e8b9d0e0f3d5341c7c34120512775f/internal/jellycompat/auth_api_key.go#L207-L252)).
- **Server and library discovery**: `GET /System/Info` and `GET /Library/VirtualFolders` return the identifiers, names, and collection types Seigo expects.
- **Inventory metadata**: `IncludeItemTypes=Movie,Series,Episode` returns `Imdb`, `Tmdb`, and `Tvdb` in `ProviderIds` along with `SeriesId`, season/episode numbers, and `RunTimeTicks`.
- **Watch-state writes**:
  - `POST /Users/{userId}/PlayedItems/{itemId}?DatePlayed=...` and `DELETE /Users/{userId}/PlayedItems/{itemId}` work and preserve historical `DatePlayed` via `event_at`.
  - `POST /Users/{userId}/Items/{itemId}/UserData` accepts `PlaybackPositionTicks`, `Played: false`, and `LastPlayedDate`, clears `completed` atomically on `watched -> in_progress`, and bypasses Silo’s 5%/90% thresholds ([ApplyJellycompatProgress](https://github.com/Silo-Server/silo-server/blob/73ecb73206e8b9d0e0f3d5341c7c34120512775f/internal/userstore/pgstore/jellycompat_progress.go#L63-L93)).
- **Incremental recent-watched ordering**: `Filters=IsPlayed&SortBy=DatePlayed&SortOrder=Descending` orders by `event_at DESC` via `ListJellycompatPlayedByDate` ([played-by-date query](https://github.com/Silo-Server/silo-server/blob/73ecb73206e8b9d0e0f3d5341c7c34120512775f/internal/userstore/pgstore/jellycompat_progress.go#L48-L61)).

### Functional blockers and gaps

1. **Single profile only**:
   - `GET /Users` intentionally returns only a 1-element list containing the caller’s own user ([caller-only user list](https://github.com/Silo-Server/silo-server/blob/73ecb73206e8b9d0e0f3d5341c7c34120512775f/internal/jellycompat/handlers_auth.go#L444-L459)), and all `/Users/{userId}/...` routes enforce `validatePseudoUser` ([item auth check](https://github.com/Silo-Server/silo-server/blob/73ecb73206e8b9d0e0f3d5341c7c34120512775f/internal/jellycompat/handlers_items.go#L207)).
   - With an admin API key, only the admin’s primary profile is visible. Secondary profiles and other accounts would require per-profile password/PIN login sessions (`account#Profile`) that expire.
2. **`Filters=IsResumable` is Continue Watching, not all in-progress items**:
   - Silo serves `Filters=IsResumable` via its Continue Watching section fetcher, which hard-caps results at `maxResumeItems = 50` (returning empty for `StartIndex >= 50`) and hides dismissed items, dropped series, and superseded episodes ([resume sections path](https://github.com/Silo-Server/silo-server/blob/73ecb73206e8b9d0e0f3d5341c7c34120512775f/internal/jellycompat/handlers_items.go#L3733-L3880), [FilterResumeProgress](https://github.com/Silo-Server/silo-server/blob/73ecb73206e8b9d0e0f3d5341c7c34120512775f/internal/jellycompat/userdata_direct.go#L251-L292)); even the fallback progress scan caps at `resumeScanMaxRows = 300`.
   - In Seigo’s incremental poll ([reconcileIncrementalScope](../../internal/inventory/poll.go)), stored in-progress items omitted by Continue Watching trigger per-item `ReadPlayback` verification on every poll, and newly started hidden/51st+ items are missed until a full inventory scan.
3. **Blind active-session guard**:
   - `GET /Sessions` calls `ListActiveForToken(ctx, session.Token)` ([sessions handler](https://github.com/Silo-Server/silo-server/blob/73ecb73206e8b9d0e0f3d5341c7c34120512775f/internal/jellycompat/handlers_sessions.go#L101)), returning only Jellyfin playback sessions opened with that exact token. For Seigo’s API key it always returns `[]`, providing no protection against overwriting active playback on native Silo clients or other Jellyfin clients.
4. **Latent 1,000-item truncation in `ReadAccountPlayback`**:
   - Seigo’s `readPlaybackPages` requests `Limit=2000` with `EnableTotalRecordCount=false` and stops paging whenever `len(Items) < 2000` ([readPlaybackPages](../../internal/providers/mediabrowser.go)).
   - Silo clamps browse requests to `compatBrowseMaxLimit = 1000` ([browse clamp](https://github.com/Silo-Server/silo-server/blob/73ecb73206e8b9d0e0f3d5341c7c34120512775f/internal/jellycompat/content_direct.go#L71), [appendEpisodePage](https://github.com/Silo-Server/silo-server/blob/73ecb73206e8b9d0e0f3d5341c7c34120512775f/internal/jellycompat/handlers_items.go#L3093)). Because `ReadAccountPlayback` only runs for secondary accounts during full scans ([scan.go](../../internal/inventory/scan.go)), this does not fire on a single-profile connection, but would silently truncate at 1,000 items if multi-account `jellycompat` were ever used. (`Filters=IsPlayed` uses `loadProgressPage`, which is not clamped to 1,000.)
5. **No real file paths and no outbound playback webhooks**:
   - `jellycompat` emits synthetic paths `/silo/{file_id}.{container}` ([compatMediaPath](https://github.com/Silo-Server/silo-server/blob/73ecb73206e8b9d0e0f3d5341c7c34120512775f/internal/jellycompat/mapping.go#L1059-L1068)), preventing **Shared storage group** path matching.
   - Silo’s `webhook-sync` feature is inbound-only (from Plex/Jellyfin/Emby into Silo), and outbound notification webhooks only cover new media/requests, not playback events.

---

## 2. Performance comparison: `jellycompat` vs. native `/api/v2`

| Operation | `jellycompat` (`:8096`) | Native `/api/v2` (`:8090`) |
| --- | --- | --- |
| Full inventory scan | Heavy: Seigo requests `Fields=ProviderIds,...` ([ReadInventory](../../internal/providers/mediabrowser.go)), which triggers `needsDetailFields` ([fieldsRequiringDetail](https://github.com/Silo-Server/silo-server/blob/73ecb73206e8b9d0e0f3d5341c7c34120512775f/internal/jellycompat/query.go#L760-L773)) and runs `GetItemDetailsByIDs` + per-series episode detail fetches on every 1,000-item `OFFSET` page ([batch details](https://github.com/Silo-Server/silo-server/blob/73ecb73206e8b9d0e0f3d5341c7c34120512775f/internal/jellycompat/content_direct.go#L805-L815)). | Fast: `GET /api/v2/admin/catalog/items?include_file_paths=true&limit=200` uses keyset cursor pagination (`content_id > $1`, `RepeatableRead`, 2 SQL queries per page) and returns movies, series, episodes, external IDs, and real `file_path` in one server-wide pass ([ListAdminCatalogItems](https://github.com/Silo-Server/silo-server/blob/73ecb73206e8b9d0e0f3d5341c7c34120512775f/internal/catalog/admin_item_listing.go#L113-L165)). |
| Periodic watch poll | Heavy on large watch histories: `ReadRecentWatched` sends `EnableTotalRecordCount=true&Limit=50` ([ReadRecentWatched](../../internal/providers/mediabrowser.go)). Silo’s `loadProgressPage` scans the **entire** completed history in 200-row batches and runs `hydrateProgressItems` on every watched item just to compute `TotalRecordCount` ([loadProgressPage](https://github.com/Silo-Server/silo-server/blob/73ecb73206e8b9d0e0f3d5341c7c34120512775f/internal/jellycompat/handlers_items.go#L4057-L4143)). | Fast: `GET /api/v2/progress?limit=200` uses keyset pagination on `updated_at DESC` and returns compact 5-field unhydrated rows (`media_item_id`, `position_seconds`, `duration_seconds`, `completed`, `updated_at`) with no catalog hydration, no 50-item cap, and no Continue Watching hiding. |
| Playback writes | 1 HTTP request per item (`PlayedItems` / `UserData`). | `POST /api/v2/sync/progress` batches up to 100 items per request; `POST`/`DELETE /api/v2/watched/{id}` is 1 per item. |
| Active session guard | Always `[]`. | `GET /api/v2/admin/sessions` returns all active sessions across all accounts, profiles, and clients (native, Jellyfin compat, ABS compat) in 1 request. |
| Realtime events | Polling only (or single-profile compat `/socket`). | Native WebSocket (`POST /api/v2/events/ws-ticket` + `GET /api/v2/events/ws`) exposes server-wide `sessions` (`session.stopped`) and `catalog` (`catalog.item.changed`) topics to admin keys, plus per-account `user_state`. |
| Rate limits | Shared IP/account limits (default 120 RPS per IP / 480 RPS per account). | API keys use `standard` (20 RPS / 1,200 RPM) or `elevated` (100 RPS / 6,000 RPM) tiers ([rate limit defaults](https://github.com/Silo-Server/silo-server/blob/73ecb73206e8b9d0e0f3d5341c7c34120512775f/internal/ratelimit/config.go#L88-L95)). |

---

## 3. Native `/api/v2` constraints for a future `silo` adapter

If Seigo adds a native `silo` provider later, these API details need to be handled:

1. **Identity and credential model (accounts vs. profiles)**:
   - Watch state in Silo belongs to a **household profile**, so a Seigo **Remote account** should map to `(account_id, profile_id)`.
   - Admin endpoints discover server identity (`GET /api/v2/system/info`, `GET /api/v2/system/identity`, `GET /api/v2/theme/branding`), libraries (`GET /api/v2/libraries`, `GET /api/v2/admin/users/{id}/profiles/{profile_id}/libraries`), accounts (`GET /api/v2/admin/users`), profiles (`GET /api/v2/admin/users/{id}/profiles`), catalog items, and active sessions.
   - However, `/api/v2/progress`, `/api/v2/watched/{id}`, and `/api/v2/sync/progress` are strictly profile-scoped to the token’s own account, and `POST /api/v2/admin/users/{id}/impersonate` rejects API keys ([ImpersonateAdminAccount](https://github.com/Silo-Server/silo-server/blob/73ecb73206e8b9d0e0f3d5341c7c34120512775f/internal/api/handlers/admin_users_service.go#L396-L405)).
   - One account API key can read and write **all profiles on its own account** via `X-Profile-Id` without profile PINs. Syncing **multiple Silo accounts** requires per-account API keys (matching Seigo’s `CredentialAccount` model), optionally provisioned for non-admin/Owner-eligible accounts via `POST /api/v2/admin/api-keys`.
2. **No historical `LastPlayedAt` write**:
   - `POST /api/v2/watched/{id}` takes no date and records `time.Now().UTC()` ([watch state service](https://github.com/Silo-Server/silo-server/blob/73ecb73206e8b9d0e0f3d5341c7c34120512775f/internal/api/handlers/watch_state_service.go#L224)). Set `Capabilities.LastPlayedAtWrite = false` (as with Plex).
3. **`POST /api/v2/sync/progress` threshold and latch behavior**:
   - `SyncProgress` runs `ResolveProgressState` ([handler](https://github.com/Silo-Server/silo-server/blob/73ecb73206e8b9d0e0f3d5341c7c34120512775f/internal/api/handlers/progress.go#L338), [threshold logic](https://github.com/Silo-Server/silo-server/blob/73ecb73206e8b9d0e0f3d5341c7c34120512775f/internal/userstore/threshold.go#L44-L68)): positions below `min_resume_threshold` (default 5%) are silently skipped even with `force_overwrite: true`, and positions at/above `watched_threshold` (default 90%) are promoted to `completed = true, position = 0`.
   - `completed` is a one-way latch in SQL (`completed = user_watch_progress.completed OR excluded.completed`, [pgstore progress](https://github.com/Silo-Server/silo-server/blob/73ecb73206e8b9d0e0f3d5341c7c34120512775f/internal/userstore/pgstore/progress.go#L233)). Transitioning `watched -> in_progress` must call `DELETE /api/v2/watched/{id}` before `POST /api/v2/sync/progress`.
   - Passing `updated_at` enters last-write-wins `SetProgressIfNewer` and ignores `force_overwrite` ([handler](https://github.com/Silo-Server/silo-server/blob/73ecb73206e8b9d0e0f3d5341c7c34120512775f/internal/api/handlers/progress.go#L364)), so explicit sync writes/overrides must omit `updated_at` and set `force_overwrite: true`.
4. **No duration on admin catalog items**:
   - `AdminCatalogItem` omits runtime/duration ([struct](https://github.com/Silo-Server/silo-server/blob/73ecb73206e8b9d0e0f3d5341c7c34120512775f/internal/apiv2/admin_catalog_items.go#L39-L89)); duration is present on `GET /api/v2/progress` rows and single-item detail responses.
5. **No total count on `GET /api/v2/progress` and no lightweight single-item progress endpoint**:
   - `GET /api/v2/progress` uses keyset pagination without `TotalRecordCount`, so a native adapter should use `ReadActivePlayback` (full active-state diff over compact 200-item pages) rather than Seigo’s count-verified `IncrementalPlaybackReader`, optionally paired with WebSocket `session.stopped` triggers.
   - Single-item reads can use `GET /api/v2/catalog/items/{id}` (or admin-scoped `GET /api/v2/admin/users/{id}/profiles/{profile_id}/catalog/items/{item_id}`), whose `user_data` (`WatchRollup`) includes `played`, `position_seconds`, and `duration_seconds` but not `updated_at`.

## Potential upstream Silo improvements

If coordinating with Silo before implementing a native adapter, three small upstream additions would remove most of the remaining friction:

1. Admin-scoped profile progress/watched endpoints under `/api/v2/admin/users/{id}/profiles/{profile_id}/progress` and `/watched/{item_id}` (eliminating per-account API keys).
2. Optional `watched_at` on `POST /api/v2/watched/{id}` and a raw/no-threshold progress override mode for sync clients.
3. `duration_seconds` on `GET /api/v2/admin/catalog/items`.
