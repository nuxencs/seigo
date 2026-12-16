# Design System: seigo

Design tokens (light/dark palette, typography, radii, shadows, easing) live in `web/src/styles/theme.css`. Treat that file as the source of truth rather than duplicating token values here.

## Direction: The Quiet Admin Console

Compact self-hosted admin interface (Sonarr/Radarr lineage): stable dark desktop sidebar, theme-aware workspace, thin 1px dividers, low `0 2px 8px` panel shadows, and 3px corners on interactive controls, pills, and containers (circles only for status dots). Keep hierarchy compact—build it with weight, borders, and grouping rather than large display type, hover lift, gradients, or decorative metaphors.

- **Routine state stays quiet**: use neutral pills for completed, matched, sync active, event kinds, and both sync directions; omit routine Ready/Available labels.
- **Semantic color marks exceptions and active work**: blue for running work or pending suggestions, amber for review or required action, red for failed, blocked, degraded, or destructive states, and green sparingly for healthy dots/soft confirmation surfaces. Reserve provider colors (`Plex`, `Jellyfin`, `Emby`) for `ProviderMark` icons only.
- **Color plus words**: every status requires a written label alongside any dot, icon, border, or fill.
- **Typography**: Archivo Variable (`14px` desktop, `13px` below `560px`), monospace for provider IDs and diagnostics, tabular numerals for counts and timestamps. Use sentence case everywhere except uppercase `0.67rem` table headers and short product metadata.
- **Theme and motion**: top-bar control cycles system/light/dark (persisted locally) with matching browser `color-scheme`. Honor `prefers-reduced-motion` on all route, sidebar, dialog, toast, and loading transitions.

## Shell & Responsive Layout

- **Desktop shell**: 216px dark sidebar collapsing to a 60px icon rail (persisted locally; 300ms transition with icons anchored in a fixed 60px column, clipped/faded labels, fixed brand baseline, and footer controls animating cleanly between inline and stacked). Sidebar brand and sticky top bar share a 64px height and continuous 1px bottom border. Omit version and license metadata from the shell.
- **Global vs page chrome**: the top bar always holds global system status and the theme toggle. Keep page titles and page-specific feedback inside the centered content area (`1500px` max-width).
- **Breakpoints**:
  - `1100px`: Overview and Settings stack to one column.
  - `820px`: sidebar moves to the top with a single horizontal-scrolling nav row (`overflow-x: auto`) preserving full labels (no wrapping or icon-only bar); active 3px marker moves from left edge to bottom edge; hide desktop collapse control; top bar becomes static.
  - `560px`: `13px` base type, single-column summary strip and forms.

## Shared Components

Use Lucide icons (`15px` controls, `17px` nav): `ScanSearch` for Matches, `UsersRound` for the initial-sync prerequisite, and upright `ArrowUp` (**Send only**) / `ArrowDownUp` (**Send and receive**) with tooltips and accessible descriptions.

- **Buttons**: `Button` (default `type="button"`), `IconButton` (requires accessible name + hover title; use for familiar repeated row controls, keep text on consequential actions), `DetailButton` (record names that open detail dialogs), and `StatefulButton` (preserves width across <250ms idle/working transitions with a rotating `WorkingIcon`). Keep navigation on typed router links.
- **Pills & chips**: `Pill` and `StatusLabel` for non-interactive labels; `ActionPill` + `PillAction` for pills with leading action buttons; `AccountChip` for account identity and direction; `PillButton` for interactive pill triggers. Use a dashed action-blue outline for pending suggestions.
- **Headers & feedback**: `PageHeader` for page title/actions; `PanelHeader` for section headings/counts (compact `Toggle` inside a heading must not change heading height); `EmptyState` for empty panels (keep empty tables inside a spanning cell).
- **Errors vs toasts**: use `InlineMessage` (`role="alert"` for errors) for persistent page-load, query, and form errors; use the shared toast viewport for transient action results (saves, completed checks, copies, mutation failures). Toasts must float above modals without shifting layout, stack compactly on desktop (expanding on hover/focus), and stack vertically on touch.
- **Inputs & toggles**: `SyncDirectionField` for server creation, defaults, and overrides (offer **Server default** only on account fields). `Toggle` keeps fixed width on the right edge with no changing Included/Excluded text beside it; keep accessible labels visually hidden when the row already names the setting.
- **Tables, pagination & skeletons**: paginate dense lists at 50 rows/page via `PaginationBar` (visible range, bounded direct page input, First/Prev/Next/Last), preserving scroll position on page change. Keep table headers mounted and column widths fixed while loading. Use CSS shimmer row-shaped skeletons matching destination row geometry for initial loads only; never replace usable content during background refreshes.

## Dialogs vs Inline Workflows

Use native modal `DetailDialog` for dense record inspection (matches, activity events, sync items) and cohesive single-server management. Lock document scroll while open, support Escape and backdrop close, and keep diagnostics selectable.

Keep short, frequent decisions and configuration inline: account linking, match approve/dismiss, sync comparison, conflict resolution, Settings forms, and `ConfirmationDialog` / inline destructive confirmation.

## Page-Specific Patterns

- **Sign-in**: show app name, headline, and short provider description; omit feature bullets and local-auth footnotes. Start username empty. Place password form before the OIDC button (separated by **Or continue with** and the OpenID icon).
- **Overview**: health panel first (concise when healthy), followed by a 3-column summary strip, then configured servers and recent activity.
- **Servers**: Add server and Edit server share the same modal workspace. Order fields as Name/URL/Shared storage group/credential (**Test and add** / **Test and save**; blank credential preserves existing on edit), library inclusion, **Server default** sync direction + collapsible **Accounts and overrides** (showing account, override, and required PIN counts; direction saves independently of credential test), then technical details/capabilities. Keep refresh and remove on the server card.
- **People**: compact Person / Linked accounts / Sync table. Place the unlink control on the left edge of each linked account pill, with **Link account** beside them opening a searchable popover grouped by server. Render account link suggestions inline as dashed blue `ActionPill`s with adjacent accept/dismiss icons on the left (unmapped suggestions appear as a proposed row matching normal row height with a `32px` name input). Put **Show hidden** in the table header and a restore icon inside hidden suggestion pills.
- **Matches**: use **Scan and match** / **Scanning and matching...**; persist and restore running scan state across reloads and update all cached views on completion. Start with seven clickable views (Needs review default, Conflicts, Suggested, Dismissed, Unmatched, Matched media, All media) synced in the URL alongside media filter and page. Group Matched media and All media by canonical ID before pagination; keep Unmatched as individual server items. Keep Approve/Dismiss icons in review rows and Restore in Dismissed.
- **Initial Sync**: keep setup in one compact desktop row (Person, **Copy from**, **To linked users**, **Preview changes**; arrow only between source and destinations). Paginate previews at 50 rows/page in a fixed-height scrollable table with sticky headers; **Apply changes** applies the full plan. When a Person has fewer than two linked users, show a compact inline `UsersRound` notice (**Link at least two server users first.** + **Open people** link) directly below the controls.
