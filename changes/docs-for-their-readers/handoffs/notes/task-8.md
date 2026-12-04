# Task 8

## Done

- The `docs` skill teaches generate-first: it names `hand-reference`, `hand-table`, and `hand-list`, says to check the
  repo's own stack before writing a printer, and lists native tools by the fact they document.
- The `configure` skill offers a generator for each `hand-reference` finding, writes the `[docs.generated.<name>]`
  table and region markers, records a `handwritten` reason when no source exists, and validates with `docs generate` and
  `docs lint`.
- The `docs-prune` skill gains the reader test and the generate-first audit, and its finding list now names
  `hand-table`, `hand-list`, and `hand-reference`.
- The Pruning section of `docs/concepts/living-docs.md` names both audits and points at the `docs` skill for the native
  tools.
- Ran `good-vibes update` here and on throwaway copies of parlay-club and pr-triage. Their copies picked up the new
  skills, `check` warned `hand-reference` on their reference docs, and `guide docs-prune` named both audits and the
  native tool table.

## Deviations

- `docs-prune` points at the native tool table in `good-vibes guide docs` instead of copying all six rows into a third
  skill. The guide output names the table and its fact categories, and keeping one copy avoids three texts drifting.
- The expanded Pruning section pushed `living-docs.md` six written lines over its concept budget, so it is one short
  paragraph that points at the skill for the full high-level guard list instead of repeating every step.

## Open issues

- The native tool table lives in both the `docs` and `configure` skills. They must be edited together until something
  shares a single source.
- parlay-club's throwaway check still exits 1 on a pre-existing `area` error in `changes/live-api-watch/proposal.md`; the
  baseline clone has the same error, so this change adds no failure. Its warnings drop by one after `update` (179 to
  178), and the seven `hand-reference` warnings are unchanged.
- The `reference.md` starter still leaves an unregistered `reference` region until its repo adds a `docs.generated` table
  or a generator; Task 7 notes that gap and `configure` is now the place that closes it.

## Next-phase notes

- Phase 5 and 6 can rely on `configure` to offer the `docs.generated` table for this repo's remaining hand-written
  references, though this repo already has `tools/docgen` for the printers.
- Phase 4 is now complete; Phase 5 starts with moving the commands reference into `Long` help and replacing its regions.
- If the duplicated native tool table becomes a maintenance problem, a shared template partial is the smallest fix.

## Commit

docs: teach generate-first in the docs skills

Repos had no guidance for wiring a generator, so hand-written reference docs stayed hand-written even when a native tool
could print them. The docs, configure, and prune skills now point at native tools and audit every `hand-reference`
finding.
