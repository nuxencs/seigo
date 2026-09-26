# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Stack

Go 1.27 backend with Chi and `encoding/json/v2`. React and TypeScript frontend with TanStack Router, Query, Form, and Table, Tailwind CSS, and Motion. The production frontend is embedded in one Go binary. SQLite is the default database, with PostgreSQL as a first-class option. The user selected this stack.

## Users

The primary user is an experienced self-hosted media-stack administrator who already runs one or more Plex, Jellyfin, or Emby servers, often with tools such as Radarr and Sonarr. One administrator manages each `seigo` installation. The administrator maps several existing media-server accounts to People.

## Product Purpose

`seigo` keeps current movie and episode playback state consistent across Plex, Jellyfin, and Emby. It replaces fragile import and export workflows with a safe first-sync preview, explicit conflict handling, and a clear activity record. Success means an administrator can configure, understand, and repair synchronization without editing configuration files or reading raw logs.

## Positioning

`seigo` treats synchronization as an explainable, reversible workflow. Strong identity evidence permits automatic work. Weak or conflicting evidence enters a visible review list. An administrator selects a starting server for each Person, then trustworthy recent actions determine current state without a permanent master server.

## Operating Context

- Self-hosted home servers and media stacks.
- One or more Plex, Jellyfin, or Emby connections.
- Docker image or bare-metal binary deployment.
- SQLite without an external service, or PostgreSQL.
- Browser-based setup and occasional exception handling.
- Automatic checks after startup, configurable polling, periodic full scans, retry with backoff, optional provider webhooks, manual checks, and problem notifications.

## Capabilities and Constraints

- One built-in administrator account. No self-registration or viewer accounts.
- Multiple canonical Persons, each mapped to one or more remote media-server accounts.
- Movies and episodes only in V1.
- Current `unwatched`, `in_progress`, and `watched` state, resume position, duration, explicit unwatch, rewatch transitions, and best-effort last-played time.
- Preview and explicit apply for initial synchronization from a selected starting server.
- Append-only Observation journal plus a transactional current-state projection.
- Episodes match by a shared series ID plus season and episode coordinates. Comparable series-ID conflicts require review. Exact paths can override metadata conflicts only for servers in the same configured shared storage group. Direct episode IDs remain diagnostic metadata and do not create or veto episode matches.
- Media identity and manual matches are global across People. Account playback state and synchronization remain Person-scoped.
- Manual matches are durable. Identifier conflicts block automatic writes.
- Configurable schedules and safety thresholds with documented defaults and bounds.
- No exact play-count or authoritative historical-play synchronization.
- No trackers, music, photos, live TV, playlists, ratings, statistics, calendars, metadata management, native apps, or public plugin system in V1.
- MIT license.

## Brand Commitments

The product, binary, repository, container, and default-path name is lowercase `seigo`. The name refers to the Japanese concept `整合`, with meanings that include consistency, alignment, and coordination. Product language is direct, calm, and operational. It must make state and consequences clear without exposing internal import and export terminology.

## Evidence on Hand

- The approved product and engineering intent is in [docs/design/intent.md](docs/design/intent.md).
- Competitive research is in `../watchstate-sync-landscape.md`.
- Playback semantics research is in `../watchstate-history-semantics.md`.
- Matching research is in `../watchstate-matching-order.md`.
- Name research is in `../watch-sync-name-research.md`.
- License research is in `../seigo-license-comparison.md`.
- No customer testimonials, production benchmarks, screenshots, logos, or other proof assets exist. Future work must not fabricate them.

## Product Principles

1. Prevent uncertain writes. A visible unresolved item is better than silent state corruption.
2. Explain every decision. Show the source, evidence, selected action, and result.
3. Keep the common path short. Sensible defaults must support a first setup in 10 minutes or less.
4. Recover by design. Duplicate events, missed webhooks, restarts, and offline servers must converge safely.
5. Preserve operator control. Important behavior is configurable through validated product settings, while safe defaults avoid unnecessary setup.

## Accessibility & Inclusion

The web interface must support keyboard operation, visible focus, semantic controls, sufficient contrast, reduced motion, and responsive use on desktop and mobile browsers. Status and severity must never depend on color alone.
