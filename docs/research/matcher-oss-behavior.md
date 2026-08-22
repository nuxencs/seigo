# WatchState and CrossWatch media identity behavior

Research date: 2026-08-22

Question: How do WatchState and CrossWatch match Plex and Jellyfin episodes when one provider ID disagrees, other provider IDs agree, and path evidence exists?

## Scope and versions

- WatchState means [`arabcoders/watchstate`](https://github.com/arabcoders/watchstate). Its default branch is `master`. The inspected commit is [`f68d528`](https://github.com/arabcoders/watchstate/commit/f68d5286648c1c1d0581d17d77caf3a149c7f13a), which is also the current [`v1.10.3`](https://github.com/arabcoders/watchstate/releases/tag/v1.10.3) release.
- CrossWatch means [`cenodude/CrossWatch`](https://github.com/cenodude/CrossWatch). Its default branch is `main`. The inspected commit is [`1ff92c5`](https://github.com/cenodude/CrossWatch/commit/1ff92c5829ddbc1bd59e2d63d14afe3e357c1d0d). The current release is [`v0.11.2`](https://github.com/cenodude/CrossWatch/releases/tag/v0.11.2) at commit `5ad2dfe`. The relevant matcher files did not change between that release and the inspected `main` commit.

## Direct answer for the Monster case

If Jellyfin reports the unrelated TMDB series ID on the Monster series while its IMDb and TVDB series IDs still identify Monster, the inconsistent metadata is present in Jellyfin's stored series record. Seigo is not creating that provider ID. This is a Jellyfin-side metadata problem in the broad sense, but it is not enough evidence to call it a Jellyfin core defect. The value can come from Jellyfin's metadata provider, an NFO file, a plugin, a prior manual identification, or stale metadata. WatchState reads Jellyfin `ProviderIds` directly and loads the episode's parent IDs from its `SeriesId`, which confirms where a downstream matcher receives the values ([source](https://github.com/arabcoders/watchstate/blob/f68d5286648c1c1d0581d17d77caf3a149c7f13a/src/Backends/Jellyfin/JellyfinActionTrait.php#L98-L120), [source](https://github.com/arabcoders/watchstate/blob/f68d5286648c1c1d0581d17d77caf3a149c7f13a/src/Backends/Jellyfin/JellyfinActionTrait.php#L148-L165)).

Neither WatchState nor CrossWatch uses a provider-ID disagreement as an automatic veto. Both can treat the episodes as the same item when at least one other supported provider ID agrees. This makes the Monster records sync in the usual case, but both designs have false-positive gaps.

## WatchState

### Matching algorithm

For an episode, WatchState creates one relative pointer for every parent provider ID. Each pointer consists of the parent provider ID plus season and episode numbers. It also creates pointers for direct episode IDs ([source](https://github.com/arabcoders/watchstate/blob/f68d5286648c1c1d0581d17d77caf3a149c7f13a/src/Libs/Entity/StateEntity.php#L358-L403)).

The mapper checks relative parent pointers first, then direct episode pointers, and returns the first existing pointer. It does not compare the complete ID sets and does not reject a candidate because another provider value conflicts ([source](https://github.com/arabcoders/watchstate/blob/f68d5286648c1c1d0581d17d77caf3a149c7f13a/src/Libs/Mappers/Import/DirectMapper.php#L1421-L1458)). The database fallback has the same semantics. It joins parent IDs, direct IDs, and the backend-local item ID with `OR`, while season and episode remain required for episode rows ([source](https://github.com/arabcoders/watchstate/blob/f68d5286648c1c1d0581d17d77caf3a149c7f13a/src/Libs/Database/PDO/PDOAdapter.php#L775-L827)).

Result for Monster:

- Same parent IMDb plus the same season and episode is sufficient.
- Same parent TVDB plus the same season and episode is sufficient.
- A shared direct episode IMDb or TVDB ID is also sufficient.
- The conflicting parent TMDB ID does not block the match.
- One wrong provider ID can also select the wrong stored item if that ID points to another item and is checked first. WatchState has no consensus threshold or conflict veto at this stage.

WatchState also has an option to disable direct episode GUID matching and rely on relative parent IDs ([source](https://github.com/arabcoders/watchstate/blob/f68d5286648c1c1d0581d17d77caf3a149c7f13a/config/env.spec.php#L566-L576)). This option does not add conflict handling. It only changes which pointer class is available.

### Path behavior

Path matching is optional. Both Plex and Jellyfin can add path-derived IDs when `guid.path.enabled` is true ([Jellyfin source](https://github.com/arabcoders/watchstate/blob/f68d5286648c1c1d0581d17d77caf3a149c7f13a/src/Backends/Jellyfin/JellyfinActionTrait.php#L195-L230), [Plex source](https://github.com/arabcoders/watchstate/blob/f68d5286648c1c1d0581d17d77caf3a149c7f13a/src/Backends/Plex/PlexActionTrait.php#L205-L241)).

WatchState does not hash the full mount path. For an episode, it lowercases and normalizes separators, then hashes the final three path segments plus season and episode. It separately hashes the final two parent segments for the show-relative pointer ([source](https://github.com/arabcoders/watchstate/blob/f68d5286648c1c1d0581d17d77caf3a149c7f13a/src/Libs/PathGuid.php#L25-L57), [source](https://github.com/arabcoders/watchstate/blob/f68d5286648c1c1d0581d17d77caf3a149c7f13a/src/Libs/PathGuid.php#L67-L113)). This lets different mount roots match when the trailing directory and file names are the same.

Path is another ordinary ID pointer. It is not supporting evidence that must agree with provider IDs. A matching path can cause a match despite all provider IDs disagreeing. A path mismatch does not block matching provider IDs. This is useful for identical library layouts, but it can cause a false positive when unrelated libraries use the same trailing names.

## CrossWatch

### Matching algorithm

CrossWatch chooses one canonical key. Its ID priority is TMDB, IMDb, then TVDB. For episodes, the canonical key uses the preferred show ID plus season and episode ([source](https://github.com/cenodude/CrossWatch/blob/1ff92c5829ddbc1bd59e2d63d14afe3e357c1d0d/cw_platform/id_map.py#L12-L43), [source](https://github.com/cenodude/CrossWatch/blob/1ff92c5829ddbc1bd59e2d63d14afe3e357c1d0d/cw_platform/id_map.py#L236-L281)). Therefore, the Plex and Jellyfin Monster rows get different canonical keys when their show TMDB IDs differ.

CrossWatch then builds alias evidence for all strong IDs. For episodes, it includes direct episode IDs and every show provider ID combined with the season and episode coordinates ([source](https://github.com/cenodude/CrossWatch/blob/1ff92c5829ddbc1bd59e2d63d14afe3e357c1d0d/cw_platform/orchestrator/_planner.py#L12-L82)). If any strong key overlaps, the planner treats the item as present even when the canonical keys differ ([source](https://github.com/cenodude/CrossWatch/blob/1ff92c5829ddbc1bd59e2d63d14afe3e357c1d0d/cw_platform/orchestrator/_planner.py#L85-L116)). The main orchestrator uses equivalent typed tokens and checks TMDB, then IMDb, then TVDB when it rekeys a destination item to the source keyspace ([source](https://github.com/cenodude/CrossWatch/blob/1ff92c5829ddbc1bd59e2d63d14afe3e357c1d0d/cw_platform/orchestrator/_pairs_oneway.py#L821-L883), [source](https://github.com/cenodude/CrossWatch/blob/1ff92c5829ddbc1bd59e2d63d14afe3e357c1d0d/cw_platform/orchestrator/_pairs_oneway.py#L978-L1028)).

Result for Monster:

- The different TMDB canonical keys do not prevent matching.
- A shared show IMDb or TVDB ID plus the same season and episode is sufficient.
- A shared direct episode ID is also sufficient.
- A conflicting TMDB value does not veto the shared evidence.
- CrossWatch does not require two agreeing IDs and does not score the disagreement against the agreement.

Target resolution is a separate step. For Jellyfin, CrossWatch tries an exact episode provider ID first. If that does not resolve, it tries show provider IDs in priority order and selects the episode by season and episode ([source](https://github.com/cenodude/CrossWatch/blob/1ff92c5829ddbc1bd59e2d63d14afe3e357c1d0d/providers/sync/jellyfin/_common.py#L1416-L1530)). In the reported case, a wrong source TMDB lookup normally misses the target Monster row, after which the shared IMDb or TVDB lookup resolves it.

Plex resolution has a sharper edge. Candidate GUIDs are sorted with TMDB before IMDb and TVDB, and Plex is queried one candidate at a time until the first hit ([source](https://github.com/cenodude/CrossWatch/blob/1ff92c5829ddbc1bd59e2d63d14afe3e357c1d0d/providers/sync/plex/_common.py#L584-L656), [source](https://github.com/cenodude/CrossWatch/blob/1ff92c5829ddbc1bd59e2d63d14afe3e357c1d0d/providers/sync/plex/_common.py#L1153-L1204)). If Plex also contains the unrelated title identified by Jellyfin's wrong TMDB ID, CrossWatch can resolve that show first and then select the same episode coordinates. Thus, CrossWatch will usually sync the reported Monster case, but its result is not safe against every library composition.

### Path behavior

CrossWatch has an exact-path index in its Jellyfin target resolver. It normalizes slashes and case, but it keeps the complete path. If an incoming item contains a path, this lookup runs before provider-ID lookup. Episode candidates are constrained by item type and, when possible, season and episode ([source](https://github.com/cenodude/CrossWatch/blob/1ff92c5829ddbc1bd59e2d63d14afe3e357c1d0d/providers/sync/jellyfin/_common.py#L670-L698), [source](https://github.com/cenodude/CrossWatch/blob/1ff92c5829ddbc1bd59e2d63d14afe3e357c1d0d/providers/sync/jellyfin/_common.py#L1183-L1237), [source](https://github.com/cenodude/CrossWatch/blob/1ff92c5829ddbc1bd59e2d63d14afe3e357c1d0d/providers/sync/jellyfin/_common.py#L1288-L1309)).

This path lookup is not normal cross-server identity evidence. CrossWatch's normalized item format does not preserve a path ([source](https://github.com/cenodude/CrossWatch/blob/1ff92c5829ddbc1bd59e2d63d14afe3e357c1d0d/cw_platform/id_map.py#L317-L341)). Its Jellyfin history request asks for `Path`, but the history event that enters matching omits it ([source](https://github.com/cenodude/CrossWatch/blob/1ff92c5829ddbc1bd59e2d63d14afe3e357c1d0d/providers/sync/jellyfin/_history.py#L520-L536), [source](https://github.com/cenodude/CrossWatch/blob/1ff92c5829ddbc1bd59e2d63d14afe3e357c1d0d/providers/sync/jellyfin/_history.py#L594-L627)). Plex and Jellyfin also commonly expose different mount roots. Path evidence therefore does not solve the normal Monster case in CrossWatch.

## Design lesson for Seigo

The useful part of both designs is evidence separation:

- Direct episode IDs identify an episode.
- Show IDs identify a series only when combined with season and episode coordinates.
- Paths are a separate local signal.

The unsafe part is their any-one-match behavior. Direct episode IDs were also evaluated as Seigo's primary identity. The local inventory showed that provider episode IDs can be swapped between adjacent episode coordinates. Using those IDs to generate pairs produced false conflict candidates between different episodes.

Seigo therefore uses these rules:

1. Match episodes by a shared series provider ID plus equal season and episode coordinates.
2. Require review when comparable series provider IDs disagree.
3. Keep direct episode IDs as diagnostic metadata. Do not use them to create or veto episode matches.
4. Let an exact normalized path override provider conflicts only when both servers are explicitly assigned to the same shared storage group.
5. Keep manual matches as the final operator override.

This choice favors stable episode coordinates within an identified series. It avoids false candidates from swapped or colliding direct episode IDs. Incorrect series metadata can still require review. An exact shared-storage path can resolve that case when both servers expose the same file path.
