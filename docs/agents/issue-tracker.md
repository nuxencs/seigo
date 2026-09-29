# Issue tracker: Local Markdown

Issues and specifications live as Markdown files under `.scratch/`.

## Conventions

- One feature per directory: `.scratch/<feature-slug>/`.
- Specification: `.scratch/<feature-slug>/spec.md`.
- Implementation tickets: `.scratch/<feature-slug>/issues/<NN>-<slug>.md`.
  Number tickets from `01`. Use one file per ticket.
- Record the triage role in a `Status:` line near the top.
  Use the values in `docs/agents/triage-labels.md`.
- Record the category in a `Category:` line: `bug` or `enhancement`.
- Append comments and conversation history under `## Comments`.

## Publish to the issue tracker

Create the specification or ticket at its conventional path.
Create parent directories as needed.

## Fetch the relevant ticket

Read the referenced file. Ticket numbers are local to a feature.
If a number matches multiple features, ask which feature the user means.

## Wayfinding operations

Used by `/wayfinder`.

- Map: `.scratch/<effort>/map.md`, with Notes, Decisions-so-far,
  and Fog sections.
- Child ticket: `.scratch/<effort>/issues/<NN>-<slug>.md`,
  numbered from `01`, with the question in the body.
- Type: record `research`, `prototype`, `grilling`, or `task`
  in a `Type:` line.
- Execution state: wayfinding tickets use `Status: open`,
  `Status: claimed`, or `Status: resolved` instead of triage roles.
- Blocking: record dependencies as `Blocked by: NN, NN`.
  A ticket is unblocked when all listed tickets are resolved.
- Next ticket: select the lowest-numbered open, unblocked ticket.
- Claim: set `Status: claimed` and save before work starts.
- Resolve: append the answer under `## Answer`, set
  `Status: resolved`, and append a summary and ticket link
  to the map's Decisions-so-far section.
