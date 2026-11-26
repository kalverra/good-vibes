# Task 1

## Done

- Added decision-only `closed`, `tickets`, and `builds_on` to doc front matter and to the ADR renderer.
- `done` now writes `closed` from an injectable UTC clock on `DoneOptions`, `tickets` from the proposal, and
  `builds_on` from `depends_on` changes whose ADRs exist in the docs scan.
- Lint requires a valid `closed` date on every decision doc, resolves every `builds_on` id to another decision doc,
  and rejects all three fields on a non-decision doc.
- Documented the fields and rules in `docs/reference/doc-front-matter.md`, and what `done` writes in
  `docs/reference/commands.md`.
- Added close, provenance, renderer, and lint tests.
- Backfilled `closed` on `docs/decisions/decision-areas.md` after the Markdown fixer reflowed it. A changed decision doc
  needs the new field, and the file now carries the date its ADR landed.

## Deviations

The design said a batched close records dependencies that close in the same batch. Every plan is rendered before the
first write, so a change sees only ADRs already on disk. I corrected that sentence in the design and left batch
recording out of this task.

## Open issues

The remaining existing ADRs carry no `closed`, so `good-vibes docs lint` prints one warning per old ADR and
`docs lint --all` fails until the Phase 3 backfill command lands and runs. The new close writes the field, so only
historical docs warn. `docs/decisions/decision-areas.md` was the one the Markdown fixer touched, so it already carries
its date.

## Next-phase notes

The next Phase 1 task adds the proposal `summary`, summary rules, and `summary-short`. Its decision fixtures must include
`closed` or lint will add a finding next to the summary ones.

## Commit

Write close date, tickets, and builds_on to ADRs

An ADR should say when it closed, what tickets it served, and which decisions it builds on, so a reader can trace the
decision without reopening the change folder.
