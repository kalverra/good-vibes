---
slug: docs-for-their-readers
run: 20261204-183256-docs-for-their-readers
outcome: done
generated: 2026-12-04T20:07:54Z
---

# Run summary: docs-for-their-readers

## Outcome

- Status: done
- Branch: docs-for-their-readers
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 12 of 12
- Phases: 7
- Checkpoints: 13
- Duration: 1h31m
- Cost: $2.48
- Fresh input tokens: 2372628
- Cache read tokens: 105669440
- Cache write tokens: 118113
- Output tokens: 488812

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 106781041 | $1.91 |
| claude-sonnet-5-5 | 1867952 | $0.58 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 47m48s | 52% |
| Worker commands | 26m40s | 29% |
| Worker other | 2m58s | 3% |
| Gate checks | 11m58s | 13% |
| Review | 1m59s | 2% |
| Other | 2s | 0% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `go test ./internal/analyze/ ./internal/orchestrate/` | test | 4 | 2m54s |
| `go test -short ./...` | test | 10 | 2m31s |
| `go test ./internal/orchestrate/ ./internal/cli/ -count=1` | test | 2 | 1m34s |
| `go test -race ./internal/change ./internal/orchestrate` | test | 1 | 1m22s |
| `go test ./internal/orchestrate/ ./internal/config/ -count=1` | test | 2 | 1m19s |

Duplicate work:

- `go test -short ./...`: 10 runs, 2m31s; the gate ran `test` 7 times, 5m25s.
- `go run ./cmd/good-vibes docs generate --check`: 9 runs, 1m4s; the gate ran `docs-generated` 2 times, 9s.
- `go test ./internal/orchestrate/ ./internal/cli/`: 1 run, 23s; the gate ran `test-runs` 6 times, 10m2s.
- `go run ./cmd/good-vibes docs lint`: 24 runs, 13s; the gate ran `docs` 10 times, 2s.
## Phases

### Phase 1: Say who docs are for

Tasks:

- [x] Add the Readers rule to the shipped text: the `agents.md` template's Rules (which also feeds the `guide` overview), and the `docs`, `propose`, and `design` skill templates, naming each doc type's readers in the `docs` skill. Add a Readers section to `docs/concepts/living-docs.md`, the **Planner** term to `GLOSSARY.md`, and one line to the README's Document section. Run `good-vibes update` to refresh this repo's `AGENTS.md` block and `.agents/skills/`.

Phase totals: 1 checkpoints, 2m7s, $0.05, 1940376 input / 13577 output / 1849226 cache read / 0 cache write tokens

Checkpoints: task-1 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add the Readers rule to the shipped text: the `agents.md` template's Rules (which also feeds the `guide` overview), and the `docs`, `propose`, and `design` skill templates, naming each doc type's readers in the `docs` skill. Add a Readers section to `docs/concepts/living-docs.md`, the **Planner** term to `GLOSSARY.md`, and one line to the README's Document section. Run `good-vibes update` to refresh this repo's `AGENTS.md` block and `.agents/skills/`.

- Replaced the unscoped `docs for` rule in `agents.md` with a Readers line: docs are for people and planners, and a
  planner distills what a worker needs into the design.
- Added a Readers section and per-type readers to the `docs` skill, and planner doc-reading guidance to the `propose`
  and `design` skills.
- Added a Readers section with the transcript counts to `docs/concepts/living-docs.md`, a **Planner** term to
  `GLOSSARY.md`, and one readers line to the README's Document section.
- Ran `good-vibes update`, which refreshed the repo's `AGENTS.md` block and the `gv-docs`, `gv-propose`, and
  `gv-design` skills.

### Phase 2: Move doc upkeep to the planner and one pass

Tasks:

- [x] Narrow the `design` skill's doc rule to edits a person or planner reads, never a generated doc, a local why, or list syncing. Drop the high-level doc read, the `docs for` step, the impact sweep, and the handoff doc lines from the `implement` skill. Docs: update `docs/concepts/implement-sessions.md`.
- [x] Add the session docs pass to the `close` skill: `docs impact --base <change base>`, judge, fix, and list verdicts in the close-out. Scope the `docs for` rule in `AGENTS.md` and the `agents.md` template to planners. Docs: update `docs/concepts/change-lifecycle.md`. Run `good-vibes update`.

Phase totals: 2 checkpoints, 6m52s, $0.15, 6646177 input / 44334 output / 6449568 cache read / 0 cache write tokens

Checkpoints: task-2, task-3 Review fixes: 0 Integration checks: 0

#### Done

### Task 2: Narrow the `design` skill's doc rule to edits a person or planner reads, never a generated doc, a local why, or list syncing. Drop the high-level doc read, the `docs for` step, the impact sweep, and the handoff doc lines from the `implement` skill. Docs: update `docs/concepts/implement-sessions.md`.

- Narrowed the `design` skill's doc rule: schedule a doc edit only when the change alters something a person or planner
  reads, and never for a generated doc or region, a local why, or a list kept in sync by hand.
- Removed the `ARCHITECTURE.md`/`GLOSSARY.md` read, the `docs for` step, the phase-end `docs impact` sweep, and the doc
  lines from the handoff **Done** section in the `implement` skill. It now says to work from the design and the code and
  edit only the docs a task names.
- Added a Docs section to `docs/concepts/implement-sessions.md` and changed the living-docs session bullet to the close
  step's one `docs impact` pass.
- Ran `good-vibes update`, which refreshed the repo's `gv-design` and `gv-implement` skills.

### Task 3: Add the session docs pass to the `close` skill: `docs impact --base <change base>`, judge, fix, and list verdicts in the close-out. Scope the `docs for` rule in `AGENTS.md` and the `agents.md` template to planners. Docs: update `docs/concepts/change-lifecycle.md`. Run `good-vibes update`.

- Added a Docs section to the `close` skill: run `good-vibes docs impact --base <change base>` before the close-out,
  update the stale docs, and record each verdict under `## Docs checked`. It skips the pass when a run summary exists.
- `done` now falls back to the close-out's `## Docs checked` when there is no run summary, so a session's verdicts reach
  the ADR. Added a test for the fallback.
- Updated `docs/concepts/change-lifecycle.md`: Step 4 now says manual runs edit only the docs a task names, Step 5 adds
  the session docs pass, and the Decisions section records either a summary's or a close-out's `Docs checked`.
- Confirmed `AGENTS.md` and the `agents.md` template already carry the planner-scoped `docs for` rule from Task 1;
  `good-vibes update` reported `AGENTS.md` unchanged.
- Ran `good-vibes update` to refresh `.agents/skills/gv-close/SKILL.md`.

### Phase 3: Add the final gate docs pass

Tasks:

- [x] Add the docs pass turn with `prompts/final-docs.md`, the `docs-final` session, `final-docs-r<k>` files, the `implement.final.docs_pass` key, and verdict merging through `applyDocVerdicts`, `missingDocIssues`, and the re-ask. Docs: update the final gate section of `docs/concepts/orchestrated-runs.md` and the key in `docs/reference/config.md`.
- [x] Drop the docs map, touched docs, impact list, doc rules, and the `Docs` rank from the default `final-reviewer.md`, and teach `analyze` to parse `final-docs-r<k>.md`. Amend `GLOSSARY.md`: **Impact list** and **Doc verdict** name the docs pass as the judge. Amend `ARCHITECTURE.md`: add the docs pass to the reviewer roles in the Lenses diagram and the invariant on who keeps docs true. Amend the README flow diagram so the docs pass judges doc impact and the worker writes "code, tests, named docs".

Phase totals: 2 checkpoints, 22m47s, $0.48, 26212396 input / 95586 output / 25495978 cache read / 0 cache write tokens

Checkpoints: task-4, task-5 Review fixes: 0 Integration checks: 0

#### Done

### Task 4: Add the docs pass turn with `prompts/final-docs.md`, the `docs-final` session, `final-docs-r<k>` files, the `implement.final.docs_pass` key, and verdict merging through `applyDocVerdicts`, `missingDocIssues`, and the re-ask. Docs: update the final gate section of `docs/concepts/orchestrated-runs.md` and the key in `docs/reference/config.md`.

- Added `prompts/final-docs.md` and a docs pass that runs after the code reviewers, using the first final reviewer's role in a `docs-final` session.
- It writes `final-docs-r<k>.md` and `final-docs-r<k>.log`, re-asks missing listed docs once as `final-docs-r<k>-docs.md`, and merges its verdict with the label `docs:<spec>`.
- Added `implement.final.docs_pass`, defaulted to `true`, and carried it through the run policy.
- Updated the final gate section of `docs/concepts/orchestrated-runs.md` and the generated key table plus final-gate prose in `docs/reference/config.md`.
- Added config, prompt, and fake-run tests for the pass and its re-ask.

### Task 5: Drop the docs map, touched docs, impact list, doc rules, and the `Docs` rank from the default `final-reviewer.md`, and teach `analyze` to parse `final-docs-r<k>.md`. Amend `GLOSSARY.md`: **Impact list** and **Doc verdict** name the docs pass as the judge. Amend `ARCHITECTURE.md`: add the docs pass to the reviewer roles in the Lenses diagram and the invariant on who keeps docs true. Amend the README flow diagram so the docs pass judges doc impact and the worker writes "code, tests, named docs".

- The default `final-reviewer.md` no longer renders the docs map, touched docs, impact list, doc rules, or the `Docs`
  rank, and `finalDocsAsked` is false for it.
- `analyze.parseReviewName` reads `final-docs-r<k>.md` as final scope, round `k`, reviewer 0; a test proves a docs-pass
  finding is counted with its own reviewer label.
- `GLOSSARY.md` now names the docs pass as the judge of the impact list and doc verdicts.
- `ARCHITECTURE.md` lists the docs pass in the Lenses diagram and states the invariant that it judges doc impact while
  a custom template can still ask a code reviewer.
- The README flow and Document section, `docs/concepts/orchestrated-runs.md`, `docs/concepts/living-docs.md`, and the
  `docs` skill now name the docs pass instead of the final reviewer.

### Phase 4: Generate first in every repo

Tasks:

- [x] Add `generated: true` front matter, the `generated-prose` rule, the budget skip, and the `Scan.Impact` skip. Docs: update `docs/reference/doc-front-matter.md` and the Generated regions section of `docs/concepts/living-docs.md`.
- [x] Add `hand-list` beside `hand-table`. Add the `generate_first` doc-type key (on for `reference` in the embedded defaults), the `hand-reference` warning, and the `handwritten` reason with its no-longer-needed report. Give the `reference.md` starter a generated-region placeholder. Docs: add the key to `docs/reference/config.md` and the rules to `docs/reference/doc-front-matter.md`.
- [x] Teach the `docs` and `configure` skills generate-first with the native tool table, and have `configure` offer to wire a generator per hand-written reference doc. Add the reader test and the generate-first audit to the `docs-prune` skill. Run `good-vibes update`, then verify on throwaway copies of parlay-club and pr-triage. Docs: update the Pruning section of `docs/concepts/living-docs.md`.

Phase totals: 3 checkpoints, 12m41s, $0.33, 15868580 input / 90000 output / 15453080 cache read / 0 cache write tokens

Checkpoints: task-6, task-7, task-8 Review fixes: 0 Integration checks: 0

#### Done

### Task 6: Add `generated: true` front matter, the `generated-prose` rule, the budget skip, and the `Scan.Impact` skip. Docs: update `docs/reference/doc-front-matter.md` and the Generated regions section of `docs/concepts/living-docs.md`.

- `generated: true` is a front-matter field, parsed strictly like every other key.
- A generated doc gets a `generated-prose` finding when a non-blank line outside a generated region is not its H1; region
  markers and blank lines do not count.
- Generated docs skip `budget-lines`, `budget-spans`, `budget-fences`, and `budget-override` entirely.
- `Scan.Impact` keeps generated docs off the impact list; a doc with only some regions stays on it.
- `docs/reference/doc-front-matter.md` documents the field, a Whole-doc generation section, the rule, and the budget
  skip. The Generated regions section of `docs/concepts/living-docs.md` explains the flag and both skips.

### Task 7: Add `hand-list` beside `hand-table`. Add the `generate_first` doc-type key (on for `reference` in the embedded defaults), the `hand-reference` warning, and the `handwritten` reason with its no-longer-needed report. Give the `reference.md` starter a generated-region placeholder. Docs: add the key to `docs/reference/config.md` and the rules to `docs/reference/doc-front-matter.md`.

- `hand-list` flags a bullet list of three or more names from one vocabulary, sharing `hand-table`'s patterns and
  exclusions. Markdown gained `BulletLists`, and `Tables` and `BulletLists` now share one visible-line mask.
- `generate_first` is a doc-type key, `true` on `reference` in the embedded defaults. A doc of that type with no
  generated region and no `generated: true` gets a `hand-reference` warning at `warn` level, even when the doc changed.
- A `handwritten` front-matter reason clears `hand-reference`; a reason the doc no longer needs once it has a region is
  reported as `handwritten`.
- The `reference.md` starter carries a generated-region placeholder and a comment that names the generate-first rule.
- `docs/reference/config.md` has the generated `generate_first` key row, and `docs/reference/doc-front-matter.md`
  documents the field, the key, and the `hand-list`, `hand-reference`, and `handwritten` rules.

### Task 8: Teach the `docs` and `configure` skills generate-first with the native tool table, and have `configure` offer to wire a generator per hand-written reference doc. Add the reader test and the generate-first audit to the `docs-prune` skill. Run `good-vibes update`, then verify on throwaway copies of parlay-club and pr-triage. Docs: update the Pruning section of `docs/concepts/living-docs.md`.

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

### Phase 5: Generate the commands reference

Tasks:

- [x] Move each command's reference prose into its `Long` help, generate `docs/reference/commands.md` whole from the CLI tree and the TUI key maps with `generated: true`, and drop the per-group regions from `good-vibes.toml`.

Phase totals: 1 checkpoints, 11m49s, $0.28, 20673239 input / 73876 output / 20455504 cache read / 0 cache write tokens

Checkpoints: task-9 Review fixes: 0 Integration checks: 0

#### Done

### Task 9: Move each command's reference prose into its `Long` help, generate `docs/reference/commands.md` whole from the CLI tree and the TUI key maps with `generated: true`, and drop the per-group regions from `good-vibes.toml`.

- `docs/reference/commands.md` is now `generated: true` and one whole-body `commands` region. `tools/docgen commands`
  renders it from the CLI tree, each command's `Long` help and examples, the TUI key maps, and the exit-code text.
- The old per-group `commands-setup`, `commands-changes`, `commands-docs`, and `commands-hooks` regions are gone from
  `good-vibes.toml`, replaced by one `[docs.generated.commands]` table.
- The reference prose moved into `internal/cli/reference.go`, which appends it to each command's `Long` help at
  construction. `--help` and the generated reference now share one text.
- The dashboard, landing, and landing-recovery key tables come from `internal/tui/keys.go`.
- The large `status --json` schema example moved to `docs/reference/run-state.md` under `## Status feed`.

### Phase 6: Generate the config, run-state, and front-matter references

Tasks:

- [x] Generate `docs/reference/config.md` whole from the embedded defaults and schema, moving its prose into the defaults file's comments and the layering narrative into `docs/concepts/living-docs.md` or a new concept link.
- [x] Generate `docs/reference/run-state.md` from the run record's fields and `docs/reference/doc-front-matter.md` from the front-matter fields and lint rules, moving their prose into doc comments.

Phase totals: 2 checkpoints, 20m8s, $0.41, 26435265 input / 109177 output / 26025856 cache read / 0 cache write tokens

Checkpoints: task-10, task-11 Review fixes: 0 Integration checks: 0

#### Done

### Task 10: Generate `docs/reference/config.md` whole from the embedded defaults and schema, moving its prose into the defaults file's comments and the layering narrative into `docs/concepts/living-docs.md` or a new concept link.

- `docs/reference/config.md` is now `generated: true` with one whole-body `config` region. `tools/docgen config` renders
  it from the prose block in `internal/config/defaults.toml` plus the key table from `config.Keys()`.
- The prose that used to be hand-written in the reference now lives in a marked comment block in `defaults.toml`, beside
  the settings it describes. The generator strips the comment prefix and fills the key-table placeholder from the schema
  and the existing key comments.
- `[docs.generated.config-keys]` is replaced by `[docs.generated.config]` in `good-vibes.toml`. The `config-keys` name
  vocabulary still works because it calls `docgen names config-keys`, not the generator.
- The config layering narrative moved to a new `docs/concepts/configuration.md`. The config reference links to it, and
  the new concept covers `internal/config`.
- The duplicated `## Generated doc regions` section left the config reference; `living-docs.md` already owns those rules.
  The `docs generate` help text in `internal/cli/reference.go` now links there.

### Task 11: Generate `docs/reference/run-state.md` from the run record's fields and `docs/reference/doc-front-matter.md` from the front-matter fields and lint rules, moving their prose into doc comments.

- `docs/reference/run-state.md` is `generated: true` with one `run-state` region. `docgen run-state` renders the prose
  block in `internal/orchestrate/doc.go` and builds the cursor, command, gate-check, pair, sync, forecast, and blocker
  tables from the structs' JSON tags and field doc comments.
- `docs/reference/doc-front-matter.md` is `generated: true` with one `doc-front-matter` region. `docgen
  doc-front-matter` builds the field table from `FrontMatter`, the doc-type and budget tables from the embedded
  defaults, and the lint-rule list from the new `docs.LintRules` registry.
- Added `config.Defaults()` so generators render the embedded baseline without a project or user layer, and registered
  both generators under `[docs.generated]` in `good-vibes.toml`.
- Added field doc comments where the old tables held the only description, so the generated tables keep the same facts.
- Added generator tests, a lint-registry test, a source scan that keeps `LintRules` and the code that reports findings in
  step, and a `config.Defaults` test.

### Phase 7: Trim the orchestrated-runs concept

Tasks:

- [x] Docs: rewrite `docs/concepts/orchestrated-runs.md` as a concept under the default budget, move mechanics into `orchestrate` package comments or the generated references, replace restated rules with links, drop its `budget` override, and fix `covers` and `related` on the docs that pointed into it.

Phase totals: 2 checkpoints, 13m45s, $0.75, 9606879 input / 51278 output / 9229398 cache read / 118113 cache write tokens

Checkpoints: task-12, final Review fixes: 0 Integration checks: 0

#### Done

### Task 12: Docs: rewrite `docs/concepts/orchestrated-runs.md` as a concept under the default budget, move mechanics into `orchestrate` package comments or the generated references, replace restated rules with links, drop its `budget` override, and fix `covers` and `related` on the docs that pointed into it.

- Rewrote `docs/concepts/orchestrated-runs.md` from 1,394 lines to 194, under the default 250-line concept budget. It
  now names the stages, the people and binary roles, review, parallel groups, landing, the final gate, close-out, and
  resume, and links to the references that own the fields and keys.
- Dropped the `budget` override, so the concept uses the default line, span, and Mermaid-only fence limits.
- Narrowed `covers` to `internal/gate`, `internal/gitx`, `internal/publish`, and `internal/ship`. Run state and the Herdr
  guide already own the orchestrate, runview, feed, watch, runner, herdr, and TUI paths. Added the references the page
  links to in `related`.
- Added a package comment in `internal/orchestrate/doc.go` for the loop, lane, final-gate, docs-pass, and resume
  mechanics, and removed the old package comment from `state.go` so the package has one.
- Corrected the config reference's pair-ranking paragraph, which pointed at the old concept section for details it no
  longer held, and regenerated `docs/reference/config.md` and `docs/llms.txt`.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask

## Docs checked

- docs/guides/agent-access.md — still true: it covers the stubs, `guide`, and version stamps, none of which changed; the skill rewrites alter text it does not quote. (claude@claude-sonnet-5-5)
- docs/guides/analyze-reviews.md — still true: clusters, levers, and coverage are unchanged; `final-docs-r<k>.md` is just read as final scope. (claude@claude-sonnet-5-5)
- docs/guides/git-hooks.md — still true: the only covered change is a test helper parameter, with no behavior change. (claude@claude-sonnet-5-5)
- docs/guides/herdr.md — still true: `keys.go` records the existing dashboard keys, and the doc's hosted-layout claim (`u` and `q` only) matches them. (claude@claude-sonnet-5-5)
- docs/guides/markdown.md — still true: the `internal/markdown` additions are lint helpers and do not change the rumdl standard or where it runs. (claude@claude-sonnet-5-5)
