---
name: seigo
description: A compact, calm admin interface for watch-state synchronization.
colors:
  sidebar: "#26343d"
  sidebar-dark: "#1f2a31"
  sidebar-text: "#c9d2d7"
  surface: "#ffffff"
  surface-muted: "#f7f8fa"
  page: "#eef1f4"
  line: "#d5dce1"
  line-strong: "#b9c3ca"
  text: "#263238"
  text-muted: "#667681"
  blue: "#3c7fb1"
  blue-dark: "#2f668f"
  blue-soft: "#e7f1f8"
  green: "#2f8f5b"
  green-soft: "#e8f5ed"
  amber: "#a96812"
  amber-soft: "#fff4df"
  red: "#b0443b"
  red-soft: "#fbecea"
  focus-ring: "#0f6fae"
  provider-plex: "#d89b17"
  provider-jellyfin: "#7654b9"
  provider-emby: "#38a058"
typography:
  headline:
    fontFamily: "Archivo Variable, Inter, system-ui, sans-serif"
    fontSize: "1.55rem"
    fontWeight: 650
    lineHeight: 1.2
    letterSpacing: "-0.02em"
  title:
    fontFamily: "Archivo Variable, Inter, system-ui, sans-serif"
    fontSize: "1rem"
    fontWeight: 650
    lineHeight: 1.45
    letterSpacing: "normal"
  body:
    fontFamily: "Archivo Variable, Inter, system-ui, sans-serif"
    fontSize: "14px"
    fontWeight: 400
    lineHeight: 1.45
    letterSpacing: "normal"
  label:
    fontFamily: "Archivo Variable, Inter, system-ui, sans-serif"
    fontSize: "0.78rem"
    fontWeight: 600
    lineHeight: 1.45
    letterSpacing: "normal"
rounded:
  square: "0"
  control: "3px"
  round: "50%"
spacing:
  xxs: "0.3rem"
  xs: "0.55rem"
  sm: "0.75rem"
  md: "0.9rem"
  lg: "1rem"
  xl: "1.5rem"
components:
  button-primary:
    backgroundColor: "{colors.blue}"
    textColor: "{colors.surface}"
    typography: "{typography.label}"
    rounded: "{rounded.control}"
    padding: "0.42rem 0.8rem"
    height: "35px"
  button-primary-hover:
    backgroundColor: "{colors.blue-dark}"
    textColor: "{colors.surface}"
    rounded: "{rounded.control}"
  button-secondary:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.text}"
    typography: "{typography.label}"
    rounded: "{rounded.control}"
    padding: "0.42rem 0.8rem"
    height: "35px"
  button-compact:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.text}"
    typography: "{typography.label}"
    rounded: "{rounded.control}"
    padding: "0.32rem 0.65rem"
    height: "30px"
  icon-button:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.text}"
    rounded: "{rounded.control}"
    size: "32px"
  input:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.text}"
    typography: "{typography.body}"
    rounded: "{rounded.control}"
    padding: "0.4rem 0.55rem"
    height: "35px"
  navigation-active:
    backgroundColor: "{colors.sidebar-dark}"
    textColor: "{colors.surface}"
    typography: "{typography.body}"
    rounded: "{rounded.square}"
    height: "42px"
  pill:
    backgroundColor: "{colors.surface-muted}"
    textColor: "{colors.text}"
    typography: "{typography.label}"
    rounded: "{rounded.control}"
    padding: "2px 7px"
    height: "22px"
  panel:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.text}"
    rounded: "{rounded.control}"
    padding: "0.9rem"
---

# Design System: seigo

## Overview

**Creative North Star: "The Quiet Admin Console"**

seigo is a compact self-hosted media administration interface. It follows the familiar structure of tools such as Sonarr and Radarr: a stable dark sidebar, a theme-aware work area, small controls, clear tables, and direct status text. The interface supports quick checks and occasional exception handling. It does not compete with the work.

Routine health stays quiet. The Overview starts with current system status, then shows counts, configured servers, and recent activity. Strong color and urgent language appear only when an item needs attention. Panels, rows, and form groups provide structure without large type or decorative effects.

**Key Characteristics:**

- Compact type and controls for an experienced administrator.
- Dark desktop sidebar with light and dark workspace themes.
- Theme-aware panels with thin borders and low shadows.
- Muted blue actions, quiet green success, amber warnings, and red problems.
- Status-first information order with plain, specific labels.
- One shared top bar for global system status on every page.
- Horizontal, scrollable navigation on narrow screens.

## Colors

The palette uses cool blue-gray neutrals for most of the interface. Semantic color stays soft in routine states and becomes stronger only for actions or exceptions.

### Primary

- **Action Blue** (`blue`): Primary buttons, running state dots, and selected segmented controls.
- **Action Blue Dark** (`blue-dark`): Links, primary-button hover, and selected-control borders.
- **Action Blue Soft** (`blue-soft`): Running, checking, observation, preview, and applying backgrounds.

### Secondary

- **Healthy Green** (`green`): Healthy dots, completed events, available servers, and successful counts.
- **Healthy Green Soft** (`green-soft`): Healthy panels, success messages, and positive state tags.

### Tertiary

- **Attention Amber** (`amber`): Warning icons and counts that need review.
- **Attention Amber Soft** (`amber-soft`): Warning messages and pending or suggested state tags.
- **Problem Red** (`red`): Failed, degraded, blocked, and destructive states.
- **Problem Red Soft** (`red-soft`): Error messages and problem state tags.
- **Plex Gold** (`provider-plex`): Plex provider icons only.
- **Jellyfin Purple** (`provider-jellyfin`): Jellyfin provider icons only.
- **Emby Green** (`provider-emby`): Emby provider icons only.

### Neutral

- **Sidebar Blue-Gray** (`sidebar`): Desktop sidebar, shared top bar, and authentication summary.
- **Sidebar Active** (`sidebar-dark`): The selected desktop navigation item.
- **Sidebar Text** (`sidebar-text`): Default navigation labels.
- **White Surface** (`surface`): Panels, controls, and table rows.
- **Muted Surface** (`surface-muted`): Panel footers, subdued rows, and secondary fills.
- **Page Gray** (`page`): The workspace background.
- **Divider** (`line`): Panel borders and row separators.
- **Strong Divider** (`line-strong`): Form controls and table headers.
- **Primary Text** (`text`): Headings, values, and normal content.
- **Muted Text** (`text-muted`): Descriptions, metadata, helper text, and timestamps.
- **Focus Blue** (`focus-ring`): The universal visible keyboard focus outline.

### Dark Theme

The top-bar theme control cycles through system, light, and dark preferences. Store the explicit preference locally. System mode follows `prefers-color-scheme` and updates while the app is open. The dark palette uses near-black blue-gray pages, lighter blue-gray panels, visible dividers, and lighter semantic text. Provider brand colors do not change. All controls set the matching browser `color-scheme`.

### Named Rules

**The Healthy Is Quiet Rule.** Use a small green dot, a soft green fill, or a short positive tag for routine health. Do not make healthy state louder than the task content.

**The Exception Color Rule.** Use amber for review and red for blocked, failed, degraded, or destructive state. Keep both colors out of routine decoration.

**The Color Plus Words Rule.** Every status needs a written label. Use an icon, dot, border, or fill as support, never as the only signal.

## Typography

**Display Font:** Not used in the admin interface.

**Body Font:** Archivo Variable (with Inter, system-ui, and sans-serif fallbacks)

**Label/Mono Font:** Archivo Variable for labels; the platform monospace stack for identifiers and diagnostic values.

**Character:** Typography is compact and plain. Weight, spacing, borders, and grouping create hierarchy. Large editorial type and compressed display styling do not belong in the admin interface.

### Hierarchy

- **Headline** (650, `1.55rem`, 1.2): Page titles such as Overview and Settings.
- **Title** (650, `1rem`, 1.45): Panel headings, health titles, and list section names.
- **Small Title** (650, `0.95rem`, 1.45): Row headings and named records.
- **Body** (400, `14px`, 1.45): Default desktop content and descriptions. It becomes 13px at narrow mobile widths.
- **Label** (600, `0.78rem`, normal case): Form labels, buttons, and compact metadata labels.
- **Table Label** (650, `0.67rem`, `0.025em`, uppercase): Column headings only.
- **Code** (400, `0.78rem`): Provider identifiers and diagnostic values.

### Named Rules

**The Small Type Rule.** Keep page titles near 1.55rem and panel titles near 1rem. Build hierarchy with weight and grouping, not oversized headings.

**The Sentence Case Rule.** Use sentence case for buttons, navigation, panel titles, and form labels. Reserve uppercase for table headings and short product metadata.

## Layout

The desktop shell uses a 216px sidebar that can collapse to a 60px icon rail. The sidebar brand and sticky top bar share a 64px header height. Their bottom dividers form one continuous line. The page area has a 1500px maximum width, centered alignment, and 1.5rem padding. The sidebar keeps the product and all main destinations in stable positions. Its footer shows the username beside compact Sign out and collapse icon buttons in one row. The two buttons stack in the collapsed rail. Omit version and license metadata from the shell. The shared top bar shows global system status and the theme control. Page headings stay in the page content and do not replace the global status.

Content uses simple panels and practical grids. Overview uses a three-item summary strip followed by two columns for servers and recent activity. Settings uses two columns. Forms use up to three columns. Dense records use rows and tables with horizontal scrolling when their relationships must remain intact.

At 1100px, Overview and Settings become one column, and dense rows simplify. At 820px, the sidebar moves to the top of the page. Its navigation becomes a single horizontal row with `overflow-x: auto`; items keep their full labels and do not wrap. The active marker moves from the left edge to the bottom edge. The top bar becomes static, page padding reduces to 1rem, and multi-column forms stack. At 560px, the base type becomes 13px, summary items become one column, and controls stack where needed.

**The Stable Desktop Shell Rule.** Keep the 216px expanded sidebar, 60px collapsed rail, and shared 64px shell-header height on desktop. Store the collapse preference locally. Do not replace them with floating or decorative navigation.

**The Shared Status Rule.** Use the top bar for global system status on every page. Keep page titles and page-specific feedback in the content area. Do not repeat a page title in the top bar.

**The Scroll, Do Not Squeeze Rule.** On mobile, preserve all navigation items in one horizontal scroll row. Do not hide destinations, wrap labels, or convert navigation to an icon-only bar.

## Elevation & Depth

The interface uses one low elevation family. Panels and summary strips use thin gray borders with a soft `0 2px 8px` shadow at 5% to 6% opacity. The sticky top bar shares the sidebar's opaque background in both themes, with light status text and no shadow. It shares the sidebar brand's 1px bottom border, theme-aware divider color, and fixed height, so the header stays continuous during scrolling and sidebar transitions. Most depth comes from the page-gray background, white panels, muted panel footers, and row dividers. Buttons do not lift or move on hover.

### Shadow Vocabulary

- **Panel Low** (`box-shadow: 0 2px 8px rgb(43 56 64 / 6%)`): Standard content panels.
- **Summary Low** (`box-shadow: 0 2px 8px rgb(43 56 64 / 5%)`): Overview summary strips.

### Named Rules

**The Low Elevation Rule.** Use only the low `0 2px 8px` shadow family. Do not add strong, colored, offset, or hover-lift shadows.

## Shapes

The common corner radius is 3px. It applies to panels, buttons, icon buttons, fields, messages, provider icons, and small nested cards. Pills and status labels use the same 3px radius. Status and event markers are circles. Segmented controls use 3px only on the outside corners.

**The Small Radius Rule.** Use 3px for interactive controls and content containers. Use the same subtle corners for status labels and account pills. Use circles only for status markers.

## Components

Components are small, direct, and consistent. Lucide is the interface icon pack. Standard controls use 15px Lucide icons and 3px corners. State changes use borders and fills without movement.

### Buttons

Use `Button` for boxed actions, `IconButton` for named icon actions, and `DetailButton` for record names that open details. `StatefulButton` composes `Button` and keeps its content width stable during work. Native button attributes and refs pass through. The default button type is `button`; form submission must set `type="submit"`. Navigation keeps typed router links.

- **Shape:** 3px radius and 35px height. Compact buttons use a 30px height.
- **Primary:** Action blue background, dark-blue border, white text, and `0.42rem 0.8rem` padding.
- **Hover / Focus:** Hover changes primary buttons to dark blue. Secondary buttons use a slightly darker border and pale gray fill. Keyboard focus uses a 2px blue outline with a 2px offset.
- **Secondary:** White surface, strong gray border, and primary text.
- **Danger:** Problem red background, dark-red border, and white text. Show it only in a clear confirmation flow. A trash icon button uses problem-red text and border before confirmation.
- **Icon Button:** 32px square by default, 30px beside compact actions, and 35px beside fields. Use a 3px radius, 15px icon, and a standard divider border. Every icon-only button needs an accessible name and a short hover title. Use icon-only actions for familiar, repeated row controls. Keep text on consequential or uncommon actions.
- **Disabled:** Use reduced opacity and the not-allowed cursor. A disabled control must never retain the hand cursor.

### Chips

- **Style:** Use `Pill` for non-interactive labels. Compact labels have a 22px minimum height, 3px corners, a 1px border, `2px 7px` padding, and 0.68rem text. Regular account pills have a 32px minimum height and 0.74rem text. Both sizes share semantic surface, border, and text colors.
- **Composition:** `Pill` is the small visual base. `StatusLabel` maps domain states to its semantic tones. `ActionPill` adds a leading group of `PillAction` buttons; `AccountChip` adds account identity and direction. `PillButton` is a native button with the same base styles. Keep independent actions as sibling buttons, each with an accessible name. Support soft, outlined, and dashed suggestion variants through shared styles, not page-specific copies.
- **Value:** Show a label when it explains state, a required action, or a sync direction. Omit routine Ready and Available labels. Preserve PIN warnings, unsupported libraries, failures, and progress.
- **State:** Keep routine states neutral, including completed, matched, sync active, event kinds, and both sync directions. Blue marks active work. Amber marks a required step or review. Red marks blocked, failed, or degraded states. Dashed suggestion pills use blue to show a pending choice. Each status label contains a clear state word. Do not use color merely to distinguish categories.

### Cards / Containers

Use `PageHeader` for page titles, descriptions, and actions. Use `PanelHeader` for section titles, counts, and controls. Its optional ID belongs to the heading so the section can reference it. Use the compact `Toggle` in panel headings; showing **Show hidden** must not change the heading height.

Use `InlineMessage` for persistent errors and notices. Error messages use an alert role, other tones use a status role, and callers can override it. Compact form errors retain their ID for field or form descriptions. Retry actions share the message row. Use `EmptyState` for empty panels and lists, with an optional title, icon, and next action. Keep empty table content in a spanning cell to preserve table semantics.

- **Corner Style:** Small 3px radius.
- **Background:** White over the page-gray workspace. Use the muted surface for panel footers and subordinate rows.
- **Shadow Strategy:** Low elevation only.
- **Border:** One-pixel divider border outside and between rows.
- **Internal Padding:** Most panel content uses 0.75rem to 0.9rem. Page sections use a 1rem vertical rhythm.

### Inputs / Fields

Use `SyncDirectionField` for server creation, server defaults, and account overrides. Only account fields offer **Server default**. Keep accessible labels, associated help text, and busy locking inside the shared field. Data changes and cache updates remain in the caller. `SyncDirectionIcon` and `SyncDirectionPill` use the same direction vocabulary. Use `ProviderMark` for small provider dots and server tiles.

- **Style:** 35px minimum height, white background, strong divider border, 3px radius, and `0.4rem 0.55rem` padding.
- **Focus:** A 2px blue outline with a 2px offset.
- **Error / Disabled:** Put field errors in problem red text. Use a pale red message panel for form-level errors. Disabled controls keep their layout and use 0.58 opacity.
- **Grouped Units:** Join the input and unit label with shared outside 3px corners and no internal gap.
- **Toggles:** Use `Toggle` for library inclusion, hidden suggestions, and notification preferences. Keep its width fixed and align it at the right of the setting. Put meaningful labels before the control. Where the row already names the setting, keep the toggle label accessible but visually hidden. Do not add changing Included or Excluded text beside it. Unsupported libraries keep an explanation beside their name.

### Navigation

Desktop navigation is a collapsible dark sidebar. Links are 42px high with 17px Lucide icons and full labels when expanded. Collapsed links keep accessible names and hover titles. The active link uses the darker sidebar surface, white text, a light-blue 3px left marker, and a light-blue icon. Use Lucide `ScanSearch` for Matches. Use the short `Sync` label for initial sync. Put the username, Sign out, and the collapse control at the bottom. On mobile, show the username and Sign out beside the brand, above the horizontal scroll row. Hide the desktop collapse control. Links keep full labels regardless of the desktop collapse preference, and the active marker becomes a light-blue 3px bottom border.

The authenticated shell stays mounted during route changes. Move one shared Motion layout marker between active links instead of recreating the sidebar. Each route page enters with a short 8px upward movement and fade. The status dot animates when its state changes. Add server uses the shared modal dialog. Disable page-entry and layout movement when the user requests reduced motion.

Sidebar expansion and collapse take 300ms. Keep navigation icons in a fixed 60px column. Clip and fade labels without removing them from the layout. Keep the brand baseline fixed. Animate the footer buttons between their inline and stacked positions so they do not snap during the transition.

### Authentication

Keep the app name, headline, and short provider description on the sign-in page. Omit feature bullets and the local-authentication footnote. Start the username field empty. Successful sign-out shows the sign-in form immediately and clears private cached data. If the server cannot end the session, keep the current screen and show a retry message.

### Health Panel

The Overview health panel is the first content block. It combines a written state, short detail, last-check time, and next-check time. Healthy, checking, attention, and degraded states use the matching soft semantic surface. The status is also present in the top bar. Routine healthy state stays concise; exceptions explain what needs attention.

### Summary Strip

The Overview summary strip shows a small icon, a plain label, and a tabular numeric value. Use three equal columns on desktop, two columns below 820px, and one column below 560px. Use semantic value color only when the value itself is an exception or success signal.

### Tables and Compact Lists

Tables use 0.78rem body text, 0.67rem uppercase headers, 36px headers, and rows with at least 44px content height. Compact lists use 54px rows. Keep timestamps and numeric values tabular. Long diagnostic content can wrap, but the primary record name and result stay easy to scan. Paginated media tables show 50 rows at a time. Put the visible range, a bounded direct page field, and First, Previous, Next, and Last icon controls in a muted panel footer. Keep the scroll position when the page changes so rapid review does not force the user back to the top. Stack this footer on narrow screens.

### Match Review

Use the action label **Scan and match** for the combined library scan and identity-match task. While it runs, use **Scanning and matching...**, disable duplicate actions, and keep the running state visible after reload. Store one authoritative scan state across all cached views. When a fresh response reports completion, update every cached view before the user changes filters. A long-running task belongs to the system, not to one browser session.

Start the page with seven clickable views: Needs review, Conflicts, Suggested, Dismissed, Unmatched, Matched media, and All media. Use seven columns on wide desktop, three below 1200px, and two below 560px. Default to Needs review, which combines suggested and conflicting records. Use semantic accents: amber for review, red for conflicts, blue for suggestions, gray for unmatched, green for matched, and blue for the complete inventory. Put the media filter with the page action. Keep the selected view, media filter, and current page in the URL. Summary counts must follow the selected media type and remain stable while another view loads. The Overview Needs review count uses the same conflict-plus-suggestion definition. Each review row contains a fixed-width written state tag, the item, both server sources, strong identity evidence, and compact Approve and Dismiss icon buttons. Matching is global because it identifies server items, not People. Group Matched media and All media by canonical ID before server-side pagination. Their summary values count media groups and retain server-item counts as secondary data. Opening a group lists every server item and its identity metadata. Keep Unmatched as individual server items because grouping those records would imply an identity that matching has not established. Do not show matched media on the first load.

The Activity page uses server-side All, Playback, Problems, and Checks filters. Show 50 records per page with an exact, indexed total. Use the shared pagination bar with first, previous, direct-page, next, and last controls. Keep the table and its headers mounted while filters load. Use fixed column widths so filter changes do not move the table structure. Use row-shaped skeletons for initial list and table loads. Skeletons preserve expected row height, use a slow diagonal CSS shimmer, and never replace background refreshes that already have usable content. Match skeleton geometry to the destination row. Match review, unmatched media, and grouped media use distinct structures. Do not load Motion only for a repeated skeleton effect.

Use the shared toast viewport for transient action results, such as saved settings, completed checks, copied URLs, and mutation failures. Keep persistent page-load and query errors inline because they describe missing or stale page content. Toasts must not change document layout, must remain visible above modal dialogs, and must support manual dismissal. Multiple desktop notifications form a compact layered stack and expand vertically on hover or keyboard focus. Touch layouts show the full vertical stack. Use a short decelerating arrival, a faster exit, and a reduced-motion alternative.

When a button changes between idle and working states, transition its icon, label, and occupied size as one control. Keep the transition below 250ms, preserve the disabled treatment, and use a rotating WorkingIcon only while work is active. Apply the same pattern to checks, scans, saves, previews, account setup, and destructive confirmations.

### Account Link Suggestions

Use a compact People table with Person, Linked accounts, and Sync columns. Keep linked accounts in small labels with account and server names. Put the unlink control inside the left edge of each label. Keep **Link account** beside the labels. It opens a searchable popover with accounts grouped by server. Close the popover after a successful link; retain the search and show an error when linking fails. Show pending state and prevent duplicate submissions. Preserve keyboard navigation, Escape, outside-click dismissal, and focus return. Reposition the popover when the viewport changes. Stack each record on narrow screens.

Use the shared subtle control radius for account labels, the link action, and sync status. Add short hover, press, and entry feedback with a reduced-motion alternative. Use Lucide `ArrowUp` for **Send only** and `ArrowDownUp` for **Send and receive**. Keep both icons upright, without rotation, so they do not suggest external navigation. Both icons stay neutral and include a tooltip and accessible description. Keep direction controls in server management: **Send only** supplies state and receives no writes; **Send and receive** supplies and receives state. Sync direction does not establish an authoritative source. Retain confirmation for removing a Person. Removal is refused while an inventory scan or synchronization runs, and the error toast asks the operator to retry after it finishes.

On People, suggest exact normalized display-name matches only when the accounts come from different servers. If all accounts are unmapped, show a proposed row in the People table with an editable name. Keep its normal height equal to existing rows: use a 32px name field with an accessible label and no visible label above it. Let validation messages and wrapped accounts expand the row when needed. If one account already belongs to a Person, place only the additional proposed accounts inline beside that Person's linked account labels. Group the accept check mark and dismissal icon on the left inside the suggested pill. Use the same button width and icon size as the unlink control. Keep the two buttons adjacent, with the standard gap only before the account content. Use a dashed action-colored outline to distinguish a suggestion from a confirmed link. Keep all accounts in one suggestion within the same pill because approval and dismissal apply to the complete group. Use explicit accessible labels and tooltips that name every affected account. Do not add a separate suggestion heading, divider, or action row. Put **Show hidden** in the table heading and use a restore icon inside hidden suggestion pills. Do not use a separate suggestion card list. Do not create an approval when accounts already belong to different People or when one server has multiple same-name candidates.

**Not the same person** hides only that exact suggestion. The decision is persistent, visible through **Show hidden**, and reversible through **Restore**. It never removes an account from manual selection or prevents a later manual link.

Unlinking a server user removes its Person-specific observations and projections in the same transaction as the mapping. It retains server items and the last account snapshot so the account can be relinked without rebuilding media identity. It never changes the remote media server. If the account was the initial-sync baseline, reset that Person to the initial-sync-needed state.

### Detail Dialogs

Use a modal detail dialog when a dense record benefits from protected inspection or a cohesive management task must keep list context. Match titles open identity evidence, provider IDs, paths, playback state, and source metadata. Keep Approve and Dismiss together in each review row. Dismissal removes the pair from review and global attention counts. Use the separate Dismissed tab, with its own media-filtered count, to open dismissed pairs. Use a Restore icon button in each row. All row action icons have accessible names and hover titles. Dismissed pairs stay separate until restored. Activity titles identify the check trigger or playback change. They open the full event, timestamp, status, and diagnostic text. Check details show the trigger, webhook target, scan scope, fallback reason, duration, and results. Playback details show the Person, account, server, position, and reason. Sync item titles open the same media details. Server names and Edit actions open one management dialog for settings, library scope, Plex Home PINs, users, capabilities, and technical server metadata.

Keep short decisions in context. Account linking, match approval, sync comparison, conflict resolution, settings forms, and destructive confirmation stay inline. People do not need a detail dialog because their useful details and actions already fit in the mapping record. Settings do not need dialogs because configuration values must remain visible while they are edited.

Use a native modal dialog for focus containment, Escape handling, and an inert background. Lock document scrolling while it is open. Provide a written title and a visible close control. Keep diagnostics selectable and copyable. Close on the backdrop as a convenience. Honor reduced-motion preferences for dialog entry.

**The Context Preservation Rule.** Use dialogs for dense inspection and cohesive record management. Keep frequent one-step actions in their row. Do not hide required workflow decisions in a dialog.

Automatic checks default to 30 minutes and cannot run more often than every 30 minutes. Full reconciliation defaults to 24 hours. Provider webhooks remain the low-latency path.

**The Durable Task State Rule.** Long-running work must restore its current state after reload. Do not make a persisted task look idle because the page was reopened.

### Server Management

Add server opens the same modal frame as server editing. Show the provider choice, name, URL, and required credential. Keep Cancel beside **Test and add**. Preserve the form when dismissed and close it after a successful connection. Connection errors remain visible above the dialog.

Open one server management dialog from the server name or Edit action. Put Name, URL, optional Shared storage group, and the provider credential first. Servers use shared-storage path trust only when they have the same non-empty group name and expose the same full paths. Explain that incorrect grouping can create false matches. The credential is optional during edit; a blank value keeps the current credential. Use **Test and save** as the primary action. Show library inclusion next, then the server sync direction and an expandable account list for overrides and Plex Home PIN management, then technical details and capabilities. Excluding a library removes its media from matching and sync. Including it requires a new scan. Stack the settings fields to one column below 560px.

Show one **Server default** direction control. Existing and new accounts follow it unless overridden. Keep **Accounts and overrides** collapsed initially, with account, override, and required PIN counts visible in its summary. Each account can use **Server default**, **Send only**, or **Send and receive**. Highlight explicit overrides and keep inherited rows quiet. Saving a server default preserves account overrides. Keep direction changes separate from credential testing so they save immediately.

**The Cohesive Management Rule.** Group settings that describe one server in one modal workspace. Keep common row actions, including refresh and remove, on the server card.

### Initial Sync

Keep initial-sync setup in one compact desktop row: Person, **Copy from**, **To linked users**, and **Preview changes**. Group source and destinations together, with an arrow only between them. The Person supplies context and is never an arrow endpoint. Stack controls as space decreases. Changing the Person or starting server clears the visible preview.

Load preview changes from the server in pages of 50. Keep the Person, starting server account, total count, and Apply action outside the bounded table scroll area. Keep column headings visible while scrolling and use the shared pagination controls below the table. Show skeletons during page changes. Retain the previous cells' geometry underneath the skeletons so placeholder content cannot change column widths or row heights. Keep the table height fixed for paginated plans, including the last page, so the controls do not move. Page labels show the requested page during loading. Use a check icon and **Apply changes** for the primary action. It covers the complete plan, including changes on other pages. Do not load or render the full mutation list in the browser.

When the selected Person has fewer than two linked server users, place a compact notice directly below the initial-sync controls. Align the Lucide `UsersRound` icon with the plain instruction **Link at least two server users first.** Add the **Open people** link in the same line. Separate the notice with the panel divider and standard 0.75rem by 0.9rem spacing. Do not use a large empty state or urgent error treatment for this prerequisite.

## Do's and Don'ts

### Do:

- **Do** show current sync status before counts, setup details, or activity.
- **Do** keep global status in the shared top bar and page-specific feedback in the page content.
- **Do** keep routine healthy state quiet and reserve stronger attention for exceptions.
- **Do** use plain labels such as Servers, People, Check now, Needs review, and Recent activity.
- **Do** use Scan and match for the combined matching task and restore its running state after reload.
- **Do** paginate scanned media in 50-row pages with a visible item range, direct page entry, and stable scroll position.
- **Do** open details from clear record-name buttons when the list omits useful metadata.
- **Do** keep server settings, library scope, and Plex Home PIN management together.
- **Do** use Lucide icons, including ScanSearch for Matches and UsersRound for the initial-sync prerequisite.
- **Do** keep type and controls compact enough for administration work.
- **Do** preserve full navigation labels in the mobile horizontal scroll row.
- **Do** pair every status color with text and another visible cue.
- **Do** honor reduced-motion preferences for route, navigation, form, and loading animation.
- **Do** keep light, dark, and system theme choices available from the shared top bar.

### Don't:

- **Don't** reintroduce broadcast-console metaphors, continuity-board imagery, signal-route decoration, or fancy operational wording.
- **Don't** use oversized page titles, compressed display type, or landing-page typography in the admin interface.
- **Don't** make healthy state look urgent or fill routine screens with semantic color.
- **Don't** replace global status in the top bar with a repeated page title or page-local status.
- **Don't** show a long-running scan as idle after reload.
- **Don't** split server management across unrelated inline forms.
- **Don't** use a dialog for settings, linking, approval, conflict resolution, or destructive confirmation.
- **Don't** turn the mobile navigation into a bottom bar, hidden menu, wrapped grid, or icon-only control.
- **Don't** add large radii, strong shadows, hover lift, gradients, or decorative texture.
- **Don't** hide diagnostic details that help an administrator understand a failed check.
