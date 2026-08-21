# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Stack

Go backend and React with TypeScript frontend. The production frontend is embedded in one Go binary. SQLite is the default database, with PostgreSQL as a first-class option. The user selected this stack.

## Users

The primary user is an experienced self-hosted media-stack operator who already runs one or more Plex, Jellyfin, or Emby servers, often with tools such as Radarr and Sonarr. One Operator administers each `seigo` installation. The Operator maps several existing media-server accounts into canonical Person identities.

## Product Purpose

`seigo` keeps current movie and episode playback state consistent across Plex, Jellyfin, and Emby. It replaces fragile import and export workflows with a safe first-sync preview, explicit conflict handling, and an inspectable record of every observation and write. Success means an Operator can configure, understand, and repair synchronization without editing configuration files or reading raw logs.

## Positioning

`seigo` treats synchronization as an explainable, reversible operational workflow. Strong identity evidence permits automatic work. Weak or conflicting evidence enters a visible review queue. A temporary Operator-selected baseline seeds each Person, then trustworthy recent actions determine current state without a permanent master server.

## Operating Context

- Self-hosted home servers and media stacks.
- One or more Plex, Jellyfin, or Emby connections.
- Docker image or bare-metal binary deployment.
- SQLite without an external service, or PostgreSQL.
- Browser-based setup, daily health checks, conflict review, and activity inspection.
- Webhooks as an optional fast path, incremental polling as the universal fallback, periodic reconciliation, and manual runs.

## Capabilities and Constraints

- One built-in Operator account. No self-registration or viewer accounts.
- Multiple canonical Persons, each mapped to one or more remote media-server accounts.
- Movies and episodes only in V1.
- Current `unwatched`, `in_progress`, and `watched` state, resume position, duration, explicit unwatch, rewatch transitions, and best-effort last-played time.
- Preview and explicit apply for initial baseline synchronization.
- Append-only Observation journal plus a transactional current-state projection.
- Provider ID and episode identity first, normalized path as secondary evidence, and title with year for suggestions only.
- Manual matches are durable. Identifier conflicts block automatic writes.
- Configurable schedules and safety thresholds with documented defaults and bounds.
- No exact play-count or authoritative historical-play synchronization.
- No trackers, music, photos, live TV, playlists, ratings, statistics, calendars, metadata management, native apps, or public plugin system in V1.
- MIT license.

## Brand Commitments

The product, binary, repository, container, and default-path name is lowercase `seigo`. The name refers to the Japanese concept `整合`, with meanings that include consistency, alignment, and coordination. Product language is direct, calm, and operational. It must make state and consequences clear without exposing internal import and export terminology.

## Evidence on Hand

- The approved product and engineering intent is in `INTENT.md`.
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
