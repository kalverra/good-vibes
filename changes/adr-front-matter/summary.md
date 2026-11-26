---
slug: adr-front-matter
run: 20261126-011603-adr-front-matter
outcome: done
generated: 2026-11-26T02:09:14Z
---

# Run summary: adr-front-matter

## Outcome

- Status: done
- Branch: adr-front-matter
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 6 of 6
- Phases: 3
- Checkpoints: 7
- Duration: 50m6s
- Cost: $1.17
- Fresh input tokens: 888548
- Cache read tokens: 39569877
- Cache write tokens: 103808
- Output tokens: 207460

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 39739586 | $0.74 |
| claude-sonnet-5-5 | 1030107 | $0.43 |

## Phases

### Phase 1: Write more at close and check it

Tasks:

- [x] Add decision-only `closed`, `tickets`, and `builds_on` to doc front matter. Make close write them: the date from an injectable UTC clock, the proposal's tickets, and the ADR ids of the `depends_on` changes that have one. Lint `closed` (valid date) and `builds_on` (resolves to a decision, not itself). Docs: `reference/doc-front-matter.md` fields and lint rules, `reference/commands.md` for what `done` writes.
- [x] Add optional `summary` to the proposal, checked by `check`, and used by close ahead of the Decision sentence. Fix `FirstSentence` so a list marker is not a sentence end, make `summaryProblem` reject a trailing `:` or list marker, and add the `summary-short` rule with `docs.lint.summary_min` (default 40). Update the proposal template and the `propose` and `close` skills, then refresh the repo's installed skills with `good-vibes update`. Docs: `reference/change-files.md` proposal fields, `reference/config.md` key table, `reference/doc-front-matter.md` lint rules.

Phase totals: 2 checkpoints, 20m21s, $0.34, 24112519 input / 81012 output / 23773074 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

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

### Phase 2: Use the date

Tasks:

- [x] Sort every ADR list newest first, ties by id and undated last, and show the date on each ADR map line, in the flat map and in each area map. Docs: `concepts/living-docs.md` where it describes the decision maps.
- [x] Add `docs list --since` and `--ticket`, and order `docs for` decisions newest first with `closed` in text and JSON. Docs: `reference/commands.md` for both commands.

Phase totals: 2 checkpoints, 8m53s, $0.13, 4181451 input / 34074 output / 3980338 cache read / 0 cache write tokens

Checkpoints: task-3, task-4 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Sort every ADR list newest first, ties by id and undated last, and show the date on each ADR map line, in the flat map and in each area map. Docs: `concepts/living-docs.md` where it describes the decision maps.

- Decision maps now sort every ADR list by `closed` date newest first, ties by id, and undated ADRs last. The order
  applies to the flat decision map, the main map when ADRs are listed inline, area live and replaced lists, and nav.
- Each ADR map line now carries its close date: `- [Title](file.md) (2026-11-25): summary`. An undated ADR keeps the
  old line shape without the parenthetical.
- Added a map test with dated, tied, older, and undated ADRs in both the flat map and an area map.
- Updated `concepts/living-docs.md` to describe the order and the date on each line.

### Task 4: Add `docs list --since` and `--ticket`, and order `docs for` decisions newest first with `closed` in text and JSON. Docs: `reference/commands.md` for both commands.

- `docs list` takes `--since <YYYY-MM-DD>`, which keeps docs closed on or after the date and drops docs with no
  `closed`, and `--ticket <key>`, which matches a ticket with or without its `<system>:` prefix. Both combine with
  `--type`, `--tag`, and `--area`.
- `docs for` orders decisions newest first, ties by id, and undated ADRs last. The order also survives `--git` matches.
- The `docs for` decision table shows a `CLOSED` column (`-` when undated), and JSON decisions carry `closed`.
- Added a CLI test with dated, tied, older, and undated ADRs covering both list filters, the combined filters, the
  lookup order, and the text and JSON close dates.
- Updated `reference/commands.md` prose and regenerated its command table.

### Phase 3: Backfill this repo

Tasks:

- [x] Add `good-vibes docs dates` with `--check`: write `closed` on every ADR that lacks one from the first commit that added its file, skip an ADR with no history, and never overwrite an existing date. Docs: `reference/commands.md`.
- [x] Run it on this repo. Run `docs lint --fix` for the summaries cut at a list marker, rewrite by hand each summary that `summary-short` names so it says what changed, run `good-vibes docs index`, and confirm `docs lint --all`, `check`, and `docs index` pass with the maps newest first.

Phase totals: 3 checkpoints, 20m1s, $0.68, 11863059 input / 87296 output / 11451531 cache read / 103808 cache write tokens

Checkpoints: task-5, task-6, final Review fixes: 0 Integration checks: 0

#### Done

### Task 5: Add `good-vibes docs dates` with `--check`: write `closed` on every ADR that lacks one from the first commit that added its file, skip an ADR with no history, and never overwrite an existing date. Docs: `reference/commands.md`.

- Added `good-vibes docs dates`, which fills `closed` on every ADR that lacks one from the UTC author date of the commit
  that first added the file. `gitx.Repo.FirstAddedDate` follows renames and reports a path with no add commit as absent.
- `docs dates --check` prints `would date <path> <date>` lines and exits `1` without writing while a date is available,
  and exits `0` when the only undated ADRs are ones git cannot date.
- An ADR with no history (uncommitted, unborn HEAD, or outside a git repository) is reported as skipped and the command
  still succeeds. An ADR that already carries a date is never listed or rewritten.
- `docs.Scan.SetClosedDates` reads every target before writing any and changes only the `closed` key, so a read failure
  leaves the tree alone and the body and other keys stay byte for byte.
- Added gitx and CLI tests for UTC conversion, a later edit, a rename, an uncommitted ADR, an outside path, a non-repo,
  never overwriting an existing date, the before/after `--check` exit codes, and the skipped output. Updated
  `reference/commands.md` prose and regenerated its command table.

### Task 6: Run it on this repo. Run `docs lint --fix` for the summaries cut at a list marker, rewrite by hand each summary that `summary-short` names so it says what changed, run `good-vibes docs index`, and confirm `docs lint --all`, `check`, and `docs index` pass with the maps newest first.

- Backfilled `closed` on every committed ADR with `good-vibes docs dates`, including the one file whose add exists only
  in a merge result. `docs dates --check` now reports `no missing dates`.
- Let `docs lint --fix` repair the five summaries that failed the summary rule, then rewrote by hand the ten summaries
  `summary-short` named plus the three fixed summaries that came back malformed.
- Regenerated `docs/llms.txt`, `docs/decisions/llms.txt`, and the nine `docs/decisions/areas/*.txt` maps. Each list is
  newest first with the date on the line.
- Added `--diff-merges=first-parent --no-patch` to `gitx.Repo.FirstAddedDate` so a path first carried by a merge commit
  still gets a date, with a regression test for that shape.
- Added the missing `area: review` to `changes/review-doc-suggestions/proposal.md`, which was the only thing keeping
  `good-vibes check` red. `docs lint --all` and `check` both pass.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask

## Docs checked

- docs/concepts/change-lifecycle.md — updated
- docs/concepts/orchestrated-runs.md — still true: the only `internal/gitx` change is `FirstAddedDate`, used by `docs dates`, and the doc makes no claim about it. (claude@claude-sonnet-5-5)
- docs/guides/agent-access.md — still true: the propose and close skills only gain a `summary` note; the guide's `guide` command, stub, and skill-name claims are unchanged. (claude@claude-sonnet-5-5)
- docs/guides/git-hooks.md — still true: pre-commit and pre-push still run the same `check`; the new `summary` finding is one more proposal check, and the guide claims nothing about individual rules. (claude@claude-sonnet-5-5)
