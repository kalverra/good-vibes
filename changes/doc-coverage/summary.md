---
slug: doc-coverage
run: 20261117-023033-doc-coverage
outcome: done
generated: 2026-11-17T03:25:58Z
---

# Run summary: doc-coverage

## Outcome

- Status: done
- Branch: doc-coverage
- Final verdict: claude@claude-opus-5-5 approved (issues: 0)

## Totals

- Tasks: 9 of 9
- Phases: 6
- Checkpoints: 10
- Duration: 50m2s
- Cost: $1.50
- Fresh input tokens: 3447767
- Cache read tokens: 32203802
- Cache write tokens: 0
- Output tokens: 224425

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 35875994 | $1.50 |

## Phases

### Phase 1: Name what a doc covers

Tasks:

- [x] Add `covers` to `docs.FrontMatter` and the `covers` lint rule in `internal/docs/coverage.go` (plain path, no duplicates, exists, not on a decision doc, changed level when the missing path is in `Changed`), called from `lintDoc`; update `docs/reference/doc-front-matter.md` (field table and lint rules) and the Front matter section of `docs/concepts/living-docs.md`, and add the **Coverage** term to `GLOSSARY.md`

Phase totals: 1 checkpoints, 3m45s, $0.09, 1763792 input / 15363 output / 1558570 cache read / 0 cache write tokens

Checkpoints: task-1 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `covers` to `docs.FrontMatter` and the `covers` lint rule in `internal/docs/coverage.go` (plain path, no duplicates, exists, not on a decision doc, changed level when the missing path is in `Changed`), called from `lintDoc`; update `docs/reference/doc-front-matter.md` (field table and lint rules) and the Front matter section of `docs/concepts/living-docs.md`, and add the **Coverage** term to `GLOSSARY.md`

- Added `Covers []string` to `docs.FrontMatter` with `yaml:"covers,omitempty"`, so strict decoding accepts the key.
- Added `internal/docs/coverage.go` with `lintCovers`: it rejects an empty entry, a glob, an absolute path, a path that
  leaves the project, and the project root; it rejects a duplicate after `path.Clean`; it rejects an entry that does not
  exist; and it rejects `covers` on a `decision` doc.
- A missing entry uses the changed level when the doc changed, or when the entry or a path under it is in
  `LintOptions.Changed`; drift from before the change stays at the existing level.
- Called `lintCovers` from `lintDoc`. `Lint` now passes a second `addAt` closure so one rule can pick a severity per
  finding; `changedSeverity` is the small helper behind it.
- Added `internal/docs/coverage_test.go` for loading, plain-path and duplicate findings, the four severity cases, the
  decision restriction, and a doc with no `covers`.
- Updated the `covers` row and lint-rule bullets in `docs/reference/doc-front-matter.md`, the Front matter section of
  `docs/concepts/living-docs.md`, and added the **Coverage** term to `GLOSSARY.md`.

### Phase 2: List the docs a diff touches

Tasks:

- [x] Add `Scan.Impact`, `gitx.Repo.ChangedFrom`, and `good-vibes docs impact [--base <ref>]`; run `good-vibes docs generate` so `docs/reference/commands.md` lists it, rewrite the session bullet of the Doc impact section in `docs/concepts/living-docs.md`, and add the **Impact list** term to `GLOSSARY.md`
- [x] Point the `implement` skill's handoff docs step and the `docs` skill's find step at `good-vibes docs impact`, with `docs/llms.txt` summaries as the fallback for docs with no `covers`, and the handoff's per-doc `updated` or `still true` line, in both `internal/templates/files/skills/` and `.agents/skills/`; refresh the template golden files

Phase totals: 2 checkpoints, 8m36s, $0.24, 5653345 input / 38782 output / 5125576 cache read / 0 cache write tokens

Checkpoints: task-2, task-3 Review fixes: 0 Integration checks: 0

#### Done

### Task 2: Add `Scan.Impact`, `gitx.Repo.ChangedFrom`, and `good-vibes docs impact [--base <ref>]`; run `good-vibes docs generate` so `docs/reference/commands.md` lists it, rewrite the session bullet of the Doc impact section in `docs/concepts/living-docs.md`, and add the **Impact list** term to `GLOSSARY.md`

- Added `docs.ImpactDoc` and `Scan.Impact(changed []string) []ImpactDoc` to `internal/docs/coverage.go`. It returns, sorted
  by `Rel`, the docs whose cleaned `covers` entries equal a changed path or contain one, skips decision docs, drops a doc
  the diff edited, and lists each hit entry with the changed paths under it.
- Added `gitx.Repo.ChangedFrom(base string) ([]string, error)`. An empty base compares the working tree with `HEAD`;
  a ref compares against that ref. It covers staged, unstaged, untracked, and deleted paths, trims the project prefix,
  and returns sorted unique paths. `GIT_OPTIONAL_LOCKS=0` and `ls-files --full-name` keep it read-only and make both
  sources repo-relative.
- Added `good-vibes docs impact [--base <ref>]`. It prints one tabwriter line per doc as
  `rel  entry: path, path`, then `N docs to check`; it prints `no docs to check` when the list is empty and fails
  outside a git repository.
- Ran `good-vibes docs generate`, which added the command row to `docs/reference/commands.md`.
- Rewrote the session bullet of the **Doc impact** section in `docs/concepts/living-docs.md` and added the **Impact
  list** term to `GLOSSARY.md`.
- Added tests for the impact matrix, entry cleaning, `ChangedFrom` (default, `--base`, project prefix, untouched index,
  not a repo), and the CLI (default, untracked file, edited doc drop-off, `--base`, outside a repo).

### Task 3: Point the `implement` skill's handoff docs step and the `docs` skill's find step at `good-vibes docs impact`, with `docs/llms.txt` summaries as the fallback for docs with no `covers`, and the handoff's per-doc `updated` or `still true` line, in both `internal/templates/files/skills/` and `.agents/skills/`; refresh the template golden files

- Rewrote step 5 of the `implement` skill so it runs `good-vibes docs impact --base <the commit the phase started
  from>`, updates each listed doc, falls back to `docs/llms.txt` summaries for docs with no `covers`, and notes each
  checked doc in the handoff's **Done** section as `updated` or `still true: <why>`. The **Done** bullet in step 6
  repeats that shape.
- Rewrote step 2 of the `docs` skill so it finds docs with `good-vibes docs impact` (`--base <ref>` for an older
  commit), judges every listed doc, and uses `docs/llms.txt` summaries only for docs without `covers`.
- Applied the same edits to `internal/templates/files/skills/`, `.agents/skills/`, and
  `internal/templates/testdata/golden/skills/`.
- Wrapped the new prose to the repo's 120-column Markdown limit after `rumdl` caught two lines; the template lint test
  now passes.

### Phase 3: Report uncovered code

Tasks:

- [x] Add `docs.coverage.ignore` with its defaults and `good-vibes docs coverage`, which lists code directories no `covers` entry reaches; run `good-vibes docs generate` for `docs/reference/commands.md` and the config keys table, and describe the report in `docs/reference/config.md` and `docs/concepts/living-docs.md`

Phase totals: 1 checkpoints, 5m53s, $0.14, 5016511 input / 29086 output / 4745714 cache read / 0 cache write tokens

Checkpoints: task-4 Review fixes: 0 Integration checks: 0

#### Done

### Task 4: Add `docs.coverage.ignore` with its defaults and `good-vibes docs coverage`, which lists code directories no `covers` entry reaches; run `good-vibes docs generate` for `docs/reference/commands.md` and the config keys table, and describe the report in `docs/reference/config.md` and `docs/concepts/living-docs.md`

- Added `docs.coverage.ignore` as `config.CoverageConfig` with the default globs
  `["**/testdata", "**/testdata/**", "vendor/**", "node_modules/**"]`, config validation, and a defaults.toml table.
- Added `Repo.TrackedFiles` and `good-vibes docs coverage`, backed by `Scan.Coverage`. It prints the tracked code
  directories no `covers` entry reaches, then `N of M code directories have no doc`, and always exits 0.
- Coverage skips the docs root, the change folder, hidden folders at any depth, and `docs.coverage.ignore` globs. A
  directory entry covers itself and everything under it; a file entry covers the directory that holds it. Decision docs
  never count.
- Added tests for the report, ignore defaults and validation, tracked-file lookup, and the CLI command.
- Regenerated `docs/reference/commands.md` and the config keys table, documented the report in
  `docs/reference/config.md` and `docs/concepts/living-docs.md`, and refreshed `docs/llms.txt` after `check` flagged it
  stale.

### Phase 4: Make the final reviewer judge each doc

Tasks:

- [x] Add `.ImpactDocs` to the final reviewer prompt on every turn, the `## Docs to check` section and summary-fallback wording in `prompts/final-reviewer.md`, the `## Docs checked` parse into `Verdict.Docs`, and the stale-verdict `[Docs]` issue, enforced only when the template source renders `.ImpactDocs`; update the final gate and prompt override text in `docs/concepts/orchestrated-runs.md` and `docs/reference/config.md`, the run bullet of the Doc impact section in `docs/concepts/living-docs.md`, and add the **Doc verdict** term to `GLOSSARY.md`
- [x] Re-ask a reviewer that left listed docs without a readable verdict: one turn per reviewer per round on its own session with `prompts/final-reviewer-docs.md`, writing `final-review-N-docs.md`, merged into its doc verdicts before `checkReviewTree` and the gate decision; docs still missing become one `[Docs]` issue per reviewer and are marked `not judged`; describe the re-ask in the final gate section of `docs/concepts/orchestrated-runs.md`

Phase totals: 2 checkpoints, 16m35s, $0.48, 14521639 input / 83671 output / 13518090 cache read / 0 cache write tokens

Checkpoints: task-5, task-6 Review fixes: 0 Integration checks: 0

#### Done

### Task 5: Add `.ImpactDocs` to the final reviewer prompt on every turn, the `## Docs to check` section and summary-fallback wording in `prompts/final-reviewer.md`, the `## Docs checked` parse into `Verdict.Docs`, and the stale-verdict `[Docs]` issue, enforced only when the template source renders `.ImpactDocs`; update the final gate and prompt override text in `docs/concepts/orchestrated-runs.md` and `docs/reference/config.md`, the run bullet of the Doc impact section in `docs/concepts/living-docs.md`, and add the **Doc verdict** term to `GLOSSARY.md`

- The final reviewer prompt now carries `ImpactDocs` on every turn, fresh or resumed, and `finalDocs` builds the list from
  the same scan and `ChangedSince` call as the docs map.
- The default `prompts/final-reviewer.md` adds `## Docs to check` before `## Docs`, makes the map summaries the fallback,
  and shows the `## Docs checked` verdict shape.
- `ParseVerdict` reads `## Docs checked` bullets into `Verdict.Docs` as `DocVerdict` values, with backticks, dash, colon,
  and continuation lines supported.
- `applyDocVerdicts` sorts each reviewer's verdicts, drops docs not on the list, and turns a stale doc into one
  `[Docs] <path> — <reason>` issue. It runs only when the final reviewer template source contains `.ImpactDocs`; an
  override without it keeps today's behavior and records no doc verdicts.
- `docs/concepts/orchestrated-runs.md`, `docs/reference/config.md`, the run bullet in `docs/concepts/living-docs.md`,
  and the **Doc verdict** term in `GLOSSARY.md` describe the list, the opt-in, and the verdict section.

### Task 6: Re-ask a reviewer that left listed docs without a readable verdict: one turn per reviewer per round on its own session with `prompts/final-reviewer-docs.md`, writing `final-review-N-docs.md`, merged into its doc verdicts before `checkReviewTree` and the gate decision; docs still missing become one `[Docs]` issue per reviewer and are marked `not judged`; describe the re-ask in the final gate section of `docs/concepts/orchestrated-runs.md`

- `lane.finalReview` now runs one re-ask turn per reviewer that left a listed doc without a readable verdict, in one
  parallel batch, each on the reviewer's own `reviewer-N-final` session. The embedded `prompts/final-reviewer-docs.md`
  names the missing docs with their changed paths, the full diff, and `final-review-N-docs.md`; the run view ignores
  that file when it looks for the newest final verdict.
- A re-ask answer is parsed only for `## Docs checked` and merged into that reviewer's doc verdicts before
  `checkReviewTree` and the gate decision. Its verdict front matter, `## Intent`, `## Good`, and `## Bad` are ignored,
  so it cannot change the reviewer's approve or changes answer.
- A doc still missing after the re-ask stays out of the reviewer's doc verdicts (the phase-5 record will call that
  `not judged`) and adds one issue per reviewer: `[Docs] reviewer N gave no verdict for <paths>; check them against the
  diff`. A stale re-ask answer becomes the same `[Docs]` issue a fresh verdict does.
- `reviewerTurn` gained `agent` and `docsOnly`, so a re-ask keeps its reviewer's event number and usage/step kind while
  the batch reads only doc verdicts from its file.
- `docs/concepts/orchestrated-runs.md` describes the re-ask, the missing-doc issue, and the new run-folder files;
  `docs/reference/config.md` says the re-ask prompt is embedded and not configurable; the **Doc verdict** glossary term
  now says a missing verdict is re-asked once before it becomes an issue.

### Phase 5: Record the verdicts

Tasks:

- [x] Save `GateState.Impact` across rounds and `GateState.Checked` at approval, render `## Docs checked` in `summary.md`, and have `good-vibes done` append that section to the ADR; update the Run summary section of `docs/concepts/orchestrated-runs.md` and the close section of `docs/concepts/change-lifecycle.md`
- [x] Tell the `close` skill that `done` carries `## Docs checked` into the ADR, in both skill copies, and refresh the golden files

Phase totals: 2 checkpoints, 7m4s, $0.21, 4505000 input / 25496 output / 3989014 cache read / 0 cache write tokens

Checkpoints: task-7, task-8 Review fixes: 0 Integration checks: 0

#### Done

### Task 7: Save `GateState.Impact` across rounds and `GateState.Checked` at approval, render `## Docs checked` in `summary.md`, and have `good-vibes done` append that section to the ADR; update the Run summary section of `docs/concepts/orchestrated-runs.md` and the close section of `docs/concepts/change-lifecycle.md`

- `GateState` gained `Impact`, the sorted union of every final review round's impact docs, and `Checked`, the per-doc
  outcome set at approval. `GateVerdict` now persists each reviewer's `Docs` verdicts.
- `approveFinalGate` reads the final diff once, marks an impact doc `updated` when the diff edits it, and otherwise
  keeps the reviewing round's still-true reasons as `reason (reviewer)`. A doc with neither is `not judged`.
- `BuildSummary` renders `## Docs checked` after `## Final gate` when `Checked` is non-empty:
  `path — updated`, `path — still true: reason (reviewer)`, or `path — not judged`.
- `Store.Done` reads `## Docs checked` from `summary.md` and appends that body as the ADR's last section. A change with
  no summary, or a summary without the section, produces the same ADR as before.
- `docs/concepts/orchestrated-runs.md` lists the new Run summary bullet and says `done` carries the section into the
  ADR; `docs/concepts/change-lifecycle.md` describes the carry in the close step and the Decisions section.

### Task 8: Tell the `close` skill that `done` carries `## Docs checked` into the ADR, in both skill copies, and refresh the golden files

- Both copies of the `close` skill (`.agents/skills/close/SKILL.md` and
  `internal/templates/files/skills/close/SKILL.md`) now say that `done` carries the run summary's `## Docs checked`
  section into the ADR, and that the close-out mentions a doc only when a judgment needs explaining.
- The wording matches the close step in `docs/concepts/change-lifecycle.md`, which task 7 already updated.
- `internal/templates/testdata/golden/skills/close/SKILL.md` was refreshed from the template; the golden test passes and
  no other golden file changed.

### Phase 6: Map this repo's docs

Tasks:

- [x] Add `covers` to every living doc under `docs/concepts`, `docs/reference`, `docs/guides`, and `docs/runbooks` that explains specific code, leaving `ARCHITECTURE.md` and `GLOSSARY.md` without it; set `docs.coverage.ignore` in `good-vibes.toml` if the defaults miss a directory we leave unmapped on purpose; run `good-vibes docs coverage` and `good-vibes docs lint --all`, and run `good-vibes docs index`

Phase totals: 2 checkpoints, 8m8s, $0.34, 4191282 input / 32027 output / 3266838 cache read / 0 cache write tokens

Checkpoints: task-9, final Review fixes: 0 Integration checks: 0

#### Done

### Task 9: Add `covers` to every living doc under `docs/concepts`, `docs/reference`, `docs/guides`, and `docs/runbooks` that explains specific code, leaving `ARCHITECTURE.md` and `GLOSSARY.md` without it; set `docs.coverage.ignore` in `good-vibes.toml` if the defaults miss a directory we leave unmapped on purpose; run `good-vibes docs coverage` and `good-vibes docs lint --all`, and run `good-vibes docs index`

- Added `covers` to every living doc that explains specific code: all four concepts, all three references, and the
  agent-access, docs-site, git-hooks, herdr, markdown, and tickets guides. Each entry names the packages or template
  files the doc's prose describes.
- Left `docs/guides/getting-started.md`, `docs/guides/install.md`, and `docs/runbooks/release.md` without `covers`: they
  walk commands or a release process, not the code behind them. `ARCHITECTURE.md` and `GLOSSARY.md` also stay unmapped.
- Added `docs.coverage.ignore` to `good-vibes.toml` with the defaults plus `internal/fsx` and `test/e2e/**`, the two
  folders left unmapped on purpose: the filesystem helper has no doc, and the e2e harness is test-only.
- `good-vibes docs coverage` now prints `all 40 code directories have a doc`; `good-vibes docs lint --all` prints `ok`;
  `good-vibes docs index` rewrote `docs/llms.txt` with no content change.

## Final gate

- Rounds used: 1; verify failures: 1
- Final verify: passed
- Open issues: none
