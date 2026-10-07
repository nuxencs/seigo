# Domain docs

This repository uses a single-context layout:

- `GLOSSARY.md`: domain vocabulary.
- `docs/adr/`: architecture decisions.

## Before codebase exploration

Read root `GLOSSARY.md` and the ADRs relevant to the work.

If a domain document is absent, continue silently. The
`domain-modeling` skill creates documents when terms or decisions
are resolved.

## Use the domain vocabulary

Use terms from `GLOSSARY.md` in issue titles, proposals, hypotheses,
and test names. Respect the synonyms that the glossary marks
to avoid.

If a concept is missing, check whether an existing term applies.
Record a real vocabulary gap for `domain-modeling`.

## Identify decision conflicts

If a proposal contradicts an ADR, name the ADR and explain why
the decision should be reconsidered.
