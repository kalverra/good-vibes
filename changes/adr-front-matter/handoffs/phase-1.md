# Phase 1: Phase 1: Write more at close and check it

## Done

### Task 1: Add decision-only `closed`, `tickets`, and `builds_on` to doc front matter. Make close write them: the date from an injectable UTC clock, the proposal's tickets, and the ADR ids of the `depends_on` changes that have one. Lint `closed` (valid date) and `builds_on` (resolves to a decision, not itself). Docs: `reference/doc-front-matter.md` fields and lint rules, `reference/commands.md` for what `done` writes.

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

### Task 2: Add optional `summary` to the proposal, checked by `check`, and used by close ahead of the Decision sentence. Fix `FirstSentence` so a list marker is not a sentence end, make `summaryProblem` reject a trailing `:` or list marker, and add the `summary-short` rule with `docs.lint.summary_min` (default 40). Update the proposal template and the `propose` and `close` skills, then refresh the repo's installed skills with `good-vibes update`. Docs: `reference/change-files.md` proposal fields, `reference/config.md` key table, `reference/doc-front-matter.md` lint rules.

- Added optional proposal `summary` front matter. `check` errors on a bad sentence and warns under `docs.lint.summary_min`,
  and `done` writes the supplied sentence as the ADR summary ahead of the Decision section's first sentence.
- Fixed `FirstSentence` so a dot after digits or one letter is a list marker, not a sentence end, and made
  `summaryProblem` reject summaries that end in a colon or a list marker.
- Added the always-warning `summary-short` rule with `docs.lint.summary_min` (default 40, `0` off), plus config
  validation and the `docs.lint.summary_min` row in the generated config table.
- Added the summary comment to the proposal template, taught the `propose` and `close` skills about it, and refreshed
  `.agents/skills` with `good-vibes update`.
- Updated `reference/change-files.md`, `reference/commands.md`, `reference/config.md`, and
  `reference/doc-front-matter.md`.

## Deviations

### Task 1

The design said a batched close records dependencies that close in the same batch. Every plan is rendered before the
first write, so a change sees only ADRs already on disk. I corrected that sentence in the design and left batch
recording out of this task.

## Open issues

### Task 1

The remaining existing ADRs carry no `closed`, so `good-vibes docs lint` prints one warning per old ADR and
`docs lint --all` fails until the Phase 3 backfill command lands and runs. The new close writes the field, so only
historical docs warn. `docs/decisions/decision-areas.md` was the one the Markdown fixer touched, so it already carries
its date.

### Task 2

Existing ADRs now report `summary-short` warnings under the default floor in addition to the missing `closed` warnings
from task 1. Both are warnings, so `docs lint` still exits 0; the Phase 3 backfill rewrites the short ADR summaries.

## Next-phase notes

### Task 1

The next Phase 1 task adds the proposal `summary`, summary rules, and `summary-short`. Its decision fixtures must include
`closed` or lint will add a finding next to the summary ones.

### Task 2

Phase 2 fixtures should carry both `closed` and a long-enough summary so the new lint rules do not add findings next to
the sort and lookup assertions. The end-to-end close fixture should set a proposal `summary` to exercise the ADR path.

## Files touched

- `.agents/skills/gv-close/SKILL.md`
- `.agents/skills/gv-propose/SKILL.md`
- `docs/decisions/decision-areas.md`
- `docs/reference/change-files.md`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `docs/reference/doc-front-matter.md`
- `internal/change/closeout_guide.md`
- `internal/change/done.go`
- `internal/change/done_test.go`
- `internal/change/export_test.go`
- `internal/change/proposal.go`
- `internal/change/provenance.go`
- `internal/change/provenance_test.go`
- `internal/change/record_test.go`
- `internal/check/check.go`
- `internal/check/check_test.go`
- `internal/cli/cli_test.go`
- `internal/closing/prepare.go`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/docs/decision.go`
- `internal/docs/decisionmeta.go`
- `internal/docs/decisionmeta_test.go`
- `internal/docs/doc.go`
- `internal/docs/docs_test.go`
- `internal/docs/lint.go`
- `internal/docs/overlap_test.go`
- `internal/docs/rootdocs_test.go`
- `internal/templates/files/proposal.md`
- `internal/templates/files/skills/close/SKILL.md`
- `internal/templates/files/skills/propose/SKILL.md`
- `internal/templates/testdata/proposal-lenses.golden.md`
- `internal/templates/testdata/proposal.golden.md`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: lint 15.8s, markdown 200ms, test 1m20.7s, tidy 0s, docs 1.9s; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 1
