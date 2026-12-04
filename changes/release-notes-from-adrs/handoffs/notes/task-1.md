# Task 1 note

## Done

- Proposals accept a `breaking` string through `propose --breaking`, hand edits, and the scaffold template, and `check` validates it with the same one-sentence rule as `summary`.
- `done` copies the trimmed note into the ADR, `docs.FrontMatter` and `docs.Decision` carry it, and `RenderDecision` writes it.
- `docs lint` reports `breaking` on any non-decision doc.
- Updated `docs/reference/change-files.md`, `docs/reference/doc-front-matter.md`, and `docs/reference/commands.md`.

## Deviations

- `commands.md` and `doc-front-matter.md` are generated regions. I added the propose paragraph to the command's Long help and the rule to `LintRules`, then regenerated both docs with `good-vibes docs generate` instead of relying on hand edits.

## Open issues

None.

## Next-phase notes

The `breaking` field now flows through to the ADR front matter, so Task 2 can read `Doc.Meta.Breaking` directly. A future notes renderer should treat an empty value as not breaking; no backfill is needed.

## Commit

feat(changes): carry breaking notes into ADRs

Release notes need a durable signal for breaking changes and a sentence telling
users what to do. Recording it on the proposal copies the author's intent into
the ADR without a second place to keep in step.
