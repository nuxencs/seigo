---
name: seigo
description: A calm broadcast continuity board for safe playback synchronization.
colors:
  ink: "#071b2b"
  ink-soft: "#344a58"
  paper: "#f7f9f8"
  field: "#edf1f2"
  line: "#aebcc2"
  line-soft: "#d2dcdf"
  broadcast-blue: "#0b4ccb"
  broadcast-blue-deep: "#062745"
  signal-cyan: "#00a9c0"
  safety-amber: "#bb6800"
  safety-amber-soft: "#fff4dc"
  focus-orange: "#ec8800"
  success-green: "#08755b"
  danger-red: "#a32e0b"
  control-white: "#ffffff"
typography:
  display:
    fontFamily: "Archivo Variable, Arial Narrow, sans-serif"
    fontSize: "clamp(2.6rem, 5vw, 5.5rem)"
    fontWeight: 700
    lineHeight: 0.9
    letterSpacing: "-0.075em"
    fontVariation: "\"wdth\" 76"
  headline:
    fontFamily: "Archivo Variable, Arial Narrow, sans-serif"
    fontSize: "1.7rem"
    fontWeight: 700
    lineHeight: 1
    letterSpacing: "-0.05em"
  title:
    fontFamily: "Archivo Variable, Arial Narrow, sans-serif"
    fontSize: "1.25rem"
    fontWeight: 700
    lineHeight: 1.2
    letterSpacing: "-0.04em"
  body:
    fontFamily: "Archivo Variable, Arial Narrow, sans-serif"
    fontSize: "0.92rem"
    fontWeight: 400
    lineHeight: 1.55
    letterSpacing: "normal"
  label:
    fontFamily: "Archivo Variable, Arial Narrow, sans-serif"
    fontSize: "0.68rem"
    fontWeight: 720
    lineHeight: 1.2
    letterSpacing: "0.06em"
rounded:
  square: "0"
  field: "1px"
  control: "2px"
  round: "50%"
spacing:
  xs: "0.45rem"
  sm: "0.7rem"
  md: "1rem"
  lg: "1.4rem"
  xl: "2rem"
components:
  button-primary:
    backgroundColor: "{colors.broadcast-blue}"
    textColor: "{colors.control-white}"
    typography: "{typography.label}"
    rounded: "{rounded.control}"
    padding: "0.72rem 1.15rem"
    height: "46px"
  button-primary-hover:
    backgroundColor: "#083da4"
    textColor: "{colors.control-white}"
    rounded: "{rounded.control}"
  button-secondary:
    backgroundColor: "transparent"
    textColor: "{colors.ink}"
    typography: "{typography.label}"
    rounded: "{rounded.control}"
    padding: "0.72rem 1.15rem"
    height: "46px"
  button-danger:
    backgroundColor: "#9c310e"
    textColor: "{colors.control-white}"
    typography: "{typography.label}"
    rounded: "{rounded.control}"
    padding: "0.45rem 0.7rem"
    height: "36px"
  input:
    backgroundColor: "{colors.control-white}"
    textColor: "{colors.ink}"
    typography: "{typography.body}"
    rounded: "{rounded.field}"
    padding: "0 0.75rem"
    height: "44px"
  navigation-active:
    backgroundColor: "{colors.broadcast-blue}"
    textColor: "{colors.control-white}"
    typography: "{typography.label}"
    rounded: "{rounded.square}"
    height: "58px"
  state-chip:
    backgroundColor: "{colors.control-white}"
    textColor: "{colors.ink}"
    typography: "{typography.label}"
    rounded: "{rounded.square}"
    padding: "0.48rem 0.65rem"
  panel:
    backgroundColor: "{colors.paper}"
    textColor: "{colors.ink}"
    rounded: "{rounded.square}"
    padding: "1.4rem"
  provider-badge:
    backgroundColor: "{colors.broadcast-blue}"
    textColor: "{colors.control-white}"
    rounded: "{rounded.square}"
    size: "42px"
---

# Design System: seigo

## Overview

**Creative North Star: "The Broadcast Continuity Board"**

seigo looks like an operational broadcast console built for continuity work. A mineral-white work surface sits beside a deep ink control rail. Strong blue fields mark active routes and actions, cyan traces healthy synchronization, and amber isolates decisions that need human attention.

The system is dense but calm. Fine grid lines, compact labels, clipped controls, and narrow headings turn provider state into an inspectable board instead of a generic dashboard. Color and motion carry operational meaning, while explicit text and icons keep every state readable without color alone.

**Key Characteristics:**

- Mineral paper and cool field surfaces with dark ink structure.
- Broadcast blue for action, signal cyan for continuity, and safety amber for review.
- Compressed Archivo headings paired with compact operational labels.
- Square panels, fine dividers, and small-radius controls.
- Responsive tables and matrices that preserve relationships before they stack.

## Colors

The palette combines a cool mineral neutral field with controlled broadcast signals. Blue carries interaction, cyan carries continuity, and amber carries uncertainty.

### Primary

- **Broadcast Blue** (`broadcast-blue`): Primary actions, active navigation, selection, and operational emphasis.
- **Deep Broadcast Field** (`broadcast-blue-deep`): Dark console regions, ledger headers, and gated action zones.

### Secondary

- **Signal Cyan** (`signal-cyan`): Synchronized routes, live state, provider differentiation, and small directional accents.

### Tertiary

- **Safety Amber** (`safety-amber`): Review states, blocked decisions, and operator safeguards.
- **Safety Amber Wash** (`safety-amber-soft`): Background support for amber warnings without turning the whole surface into an alert.
- **Success Green** (`success-green`): Applied, automatic, and completed states.
- **Danger Red** (`danger-red`): Failed writes, destructive choices, and identity conflicts.
- **Focus Orange** (`focus-orange`): The universal visible keyboard focus outline.

### Neutral

- **Console Ink** (`ink`): Primary text, the control rail, strong borders, and provider marks.
- **Soft Ink** (`ink-soft`): Explanatory copy and secondary metadata.
- **Mineral Paper** (`paper`): Main panels and stable content surfaces.
- **Console Field** (`field`): Page background behind resources and ledgers.
- **Structural Line** (`line`): Panel edges and major divisions.
- **Soft Line** (`line-soft`): Row separators and internal grids.
- **Control White** (`control-white`): Inputs, quiet controls, and high-contrast text on dark fields.

### Named Rules

**The Signal Rarity Rule.** Use broadcast blue for action and active position. Reserve signal cyan for routes, synchronization, and live continuity marks.

**The State Has Two Channels Rule.** Pair each status color with text, an icon, a border, or a shape. Color never carries status alone.

## Typography

**Display Font:** Archivo Variable (with Arial Narrow and sans-serif fallbacks)  
**Body Font:** Archivo Variable (with Arial Narrow and sans-serif fallbacks)  
**Label/Mono Font:** Archivo Variable for labels; the platform monospace stack for provider identifiers and evidence values.

**Character:** One variable sans family keeps the interface direct and technical. Compressed, tightly tracked headings provide the broadcast character; body text stays at normal width and spacing for legibility.

### Hierarchy

- **Display** (700, `clamp(2.6rem, 5vw, 5.5rem)`, 0.9): Resource-page titles and major operational declarations.
- **Headline** (700, `1.7rem`, 1): Panel and console headings.
- **Title** (700, `1.25rem`, 1.2): Section titles, ledger headings, and named entities.
- **Body** (400, `0.92rem`, 1.55): Explanations, instructions, and page context.
- **Label** (720, `0.68rem`, `0.06em`, uppercase when it names a state or control group): Status, units, metadata, and compact controls.

### Named Rules

**The Compression Rule.** Compress display headings to 76% width and use tight negative tracking. Keep body text at normal width and tracking.

**The Operational Label Rule.** Uppercase only short state, unit, and category labels. Use sentence case for actions and explanatory copy.

## Layout

The desktop application uses a fixed 164px control rail, an 88px system status line, and a fluid workspace. Primary resource pages use fluid padding from 1.5rem to 3rem. Forms and lists use asymmetric two-column grids when the task benefits from persistent context. The continuity view gives the provider matrix the flexible area and keeps a 320px activity cue sheet beside it.

The spacing rhythm is compact and modular. Small control gaps use the `xs` and `sm` steps. Rows and cells use `md`; panels use `lg`; page-level separation uses `xl`. Fine one-pixel divisions preserve alignment across cards, tables, ledgers, and channel lanes.

At 1120px, the activity cue sheet moves below the matrix. At 1050px, resource forms and lists become one column. At 860px, the left rail becomes a fixed 66px bottom navigation bar and page headers simplify. At 560px, multi-column operational controls stack, while provider relationships either use a compact three-channel grid or horizontal access where needed. A 360px adjustment reduces navigation icons only.

**The Relationship Before Stack Rule.** Preserve provider-to-person relationships as a grid for as long as the viewport permits. Stack task controls before breaking the data relationship.

## Elevation & Depth

The system is flat by default. Paper and field tones, one-pixel borders, inset grid patterns, and dark control fields create depth. Soft ambient shadows appear only on primary actions and a small number of priority surfaces. Active route pulses add local depth without lifting whole panels.

### Shadow Vocabulary

- **Action Rest** (`box-shadow: 0 5px 14px rgb(7 27 43 / 20%)`): Primary actions at rest.
- **Action Hover** (`box-shadow: 0 7px 18px rgb(7 27 43 / 25%)`): Primary actions during pointer hover.
- **Priority Surface** (`box-shadow: 0 8px 22px rgb(7 27 43 / 12%)`): A focused setup or decision surface that must sit above a grid.

### Named Rules

**The Flat Console Rule.** Keep ordinary panels and rows flat. Use borders and tonal changes first; reserve shadows for primary actions and priority surfaces.

## Shapes

The form language is clipped and technical. Major panels, tables, chips, segmented controls, and navigation stay square. Text fields use a near-square 1px radius; standard buttons and icon controls use a restrained 2px radius. Circles belong to signal lights, route nodes, and timeline markers. Dashed diamonds mark absent or unresolved routes.

**The Signal Shape Rule.** Use circles for live or aligned state, diamonds for blocked or missing state, and lines for routes. Do not round general containers.

## Components

Components feel precise, compact, and inspectable. Their states use clear borders, text, and icons in addition to color.

### Buttons

- **Shape:** Clipped control corners (`control`, 2px) with a 46px standard minimum height.
- **Primary:** Broadcast blue field, white text, bold label weight, and `0.72rem 1.15rem` padding.
- **Hover / Focus:** Hover deepens the blue, lifts by 1px, and increases the ambient shadow. Keyboard focus uses the universal 3px focus-orange outline with a 3px offset.
- **Secondary / Ghost:** Transparent field, ink border, and ink text. Compact actions use a 36px minimum height and `0.45rem 0.7rem` padding.
- **Danger:** Dark red field and white text. Use only after an explicit destructive confirmation state.

### Chips

- **Style:** Square, compact labels with a one-pixel semantic border, white or pale tonal background, and uppercase state text.
- **State:** Ready and informational chips use ink or blue. Attention chips use amber with a pale wash. Completed and failed variants use green and red.

### Cards / Containers

- **Corner Style:** Square (`square`, 0).
- **Background:** Mineral paper over the console field. Dark blue fields identify gated or high-authority regions.
- **Shadow Strategy:** Flat by default. Only priority surfaces use the ambient priority shadow.
- **Border:** One-pixel structural lines outside; soft lines between rows and cells.
- **Internal Padding:** `md` for rows and cells, `lg` for panels, and `xl` for spacious empty states.

### Inputs / Fields

- **Style:** White field, ink text, a structural gray stroke, near-square corners (`field`, 1px), and a 44px standard height.
- **Focus:** Universal 3px focus-orange outline with a 3px offset.
- **Error / Disabled:** Error messages use an amber border and wash with explicit text. Disabled primary actions shift to a muted blue-gray and remove the shadow.

### Navigation

Desktop navigation is a dark 164px rail with 58px links. The active item uses broadcast blue plus a cyan leading rule. Hover uses a darker ink surface. At 860px and below, navigation becomes a fixed 66px bottom bar; the cyan rule moves to the top edge and labels switch to compact names.

### Continuity Matrix

The signature matrix maps Person lanes across three provider channels. Dark, blue, and cyan provider marks establish the channels. Fine grid lines carry alignment; cyan circles show mapped routes; dashed diamonds and dashed lines show missing routes. A separate legend always explains the marks.

### Activity Ledger

Activity appears as ordered rows or a vertical cue line. A bordered icon, timestamp, direct title, detail, and explicit event metadata make each observation traceable. Failed and blocked items use red support while retaining their written state.

## Do's and Don'ts

### Do:

- **Do** use mineral surfaces, fine grid lines, and clipped controls to preserve the continuity-board character.
- **Do** pair operational color with a written state and a distinct mark.
- **Do** keep page titles large and compressed while body copy stays calm and readable.
- **Do** preserve provider and Person relationships when layouts adapt.
- **Do** honor reduced-motion preferences for route pulses and loading sequences.

### Don't:

- **Don't** use signal cyan as a general accent or primary action color.
- **Don't** round panels, ledgers, chips, or navigation into soft product-card shapes.
- **Don't** lift ordinary surfaces with shadows when a border or tonal layer is sufficient.
- **Don't** replace operational labels with unexplained color or icon-only state.
- **Don't** use uppercase for paragraphs, primary actions, or descriptive headings.
