# Shared component audit

Scope: the seven production app pages, authentication, dialogs, and account linking. Prototype layouts remain trial surfaces.

| Shared purpose | Component | Current use |
| --- | --- | --- |
| Boxed action | `Button` | Forms, retry actions, approvals, confirmations |
| Icon action | `IconButton` | Sidebar, theme, dialog close, refresh, remove, pagination, password visibility |
| Action with pending content | `StatefulButton` | Saves, scans, previews, apply; composes `Button` |
| Inspect a record | `DetailButton` | Servers, matches, activity, sync history and preview |
| Page title and actions | `PageHeader` | Every production app page |
| Panel title and controls | `PanelHeader` | Overview, server list, People, matches, activity, sync, settings |
| Persistent feedback | `InlineMessage` | Query failures, form errors, account-link failures, retry notices |
| Empty panel or list | `EmptyState` | Overview, servers, People, matches, settings, sync preview |
| Compact label | `Pill`, `StatusLabel` | Status, sync state, requirements, capabilities |
| Label with actions | `ActionPill`, `PillAction`, `PillButton` | Linked accounts, suggestions, link-account trigger |
| Provider identity | `ProviderMark` | Server tiles, account labels and picker groups |
| Sync direction | `SyncDirectionField`, `SyncDirectionIcon`, `SyncDirectionPill` | Server creation, defaults, overrides, account labels, server list |
| Boolean setting | `Toggle` | Library scope, notifications, hidden suggestions |
| Pagination | `PaginationBar` | Matches, activity, initial-sync preview |
| Record inspection | `DetailDialog` | Server, media, and activity details |
| Destructive confirmation | `ConfirmationDialog` | Person removal |

## Color decisions

Routine state labels use neutral surfaces. This includes completed or matched results, event kinds, active sync configuration, and both sync directions. A different category alone does not need a different color.

Warnings retain amber when a user must act, such as setup, a PIN, or match review. Failures and conflicts retain red. Running work retains blue. Account suggestions retain a dashed blue treatment because they await a choice. Provider identity remains a small colored mark.

Status text and icon descriptions carry the meaning without color. Hover color identifies actions. It does not change the meaning of a record.

## Boundaries retained

Router links remain links, including links styled as buttons. Native form fields retain their labels, validation, and layout. A direction field shares its options and accessibility, while its caller owns network changes and cache updates.

Domain tables retain their columns and state logic. Shared pagination and loading components cover repeated behavior. An empty table retains a spanning cell, rather than inserting a list container into table markup.

Activity filters and provider choices remain separate controls because one filters records and the other is a required form choice. Server cards, health summaries, and People records retain their distinct layouts. Detail and confirmation dialogs remain separate because their focus and busy-state behavior differ.

Design rules and examples of component composition are recorded in [DESIGN.md](../../DESIGN.md).
