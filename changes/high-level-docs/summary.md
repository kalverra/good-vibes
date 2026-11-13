---
slug: high-level-docs
run: 20261113-184657-high-level-docs
outcome: done
generated: 2026-11-13T20:51:53Z
---

# Run summary: high-level-docs

## Outcome

- Status: done
- Branch: high-level-docs
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 6 of 6
- Phases: 3
- Checkpoints: 7
- Duration: 1h27m
- Cost: $0.76
- Fresh input tokens: 1060074
- Cache read tokens: 33130520
- Cache write tokens: 0
- Output tokens: 201913

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 34392507 | $0.76 |

## Phases

### Phase 1: Add high-level docs to config, docs, and init

Tasks:

- [x] Add `docs.high_level.<name>` with path, template, required sections, and guard to config and defaults; scan and lint configured files as built-in types, with diagram sections, the prose cap, and the entries format check for `guard = "entries"`; list them first in `llms.txt`; update `docs/reference/config.md` and `docs/reference/doc-front-matter.md`
- [x] Add the architecture and glossary templates and have `init` write each when missing; name both in the managed `AGENTS.md` block; update `docs/reference/commands.md` and `docs/concepts/living-docs.md`

Phase totals: 2 checkpoints, 15m10s, $0.24, 10953882 input / 70558 output / 10636182 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `docs.high_level.<name>` with path, template, required sections, and guard to config and defaults; scan and lint configured files as built-in types, with diagram sections, the prose cap, and the entries format check for `guard = "entries"`; list them first in `llms.txt`; update `docs/reference/config.md` and `docs/reference/doc-front-matter.md`

- Added `docs.high_level.<name>` to config and defaults, with `architecture` (`ARCHITECTURE.md`) and `glossary`
  (`GLOSSARY.md`). Each table has `path`, `template`, `required_sections`, `diagram_sections`, `max_prose_lines`, and
  `guard`.
- Validation rejects absolute or escaping paths, unknown guards, negative prose caps, empty names, and two names that
  share a path. An omitted guard defaults to `file`; an empty path turns the doc off.
- `Tree.Scan` loads each configured file that exists as one extra doc with its table name as the type. A missing file
  is skipped, and a file that lives inside `docs.root` is not loaded twice.
- Lint treats those types as built in: no folder rule, plus required sections, a Mermaid fence in each diagram section,
  the prose cap outside code fences, and the entries format check (unique terms ignoring case, each with a definition)
  for `guard = "entries"`.
- `llms.txt` writes a `## High-level` group first, then the type groups. `nav.json` still groups high-level docs by type.
- Updated `docs/reference/config.md` and `docs/reference/doc-front-matter.md`, and added tests for config, scan, lint,
  index order, and the two new markdown helpers.

### Task 2: Add the architecture and glossary templates and have `init` write each when missing; name both in the managed `AGENTS.md` block; update `docs/reference/commands.md` and `docs/concepts/living-docs.md`

- Added embedded `architecture.md` and `glossary.md` starters. The architecture template has the four default sections,
  each with a starter Mermaid diagram and a caption prompt; the glossary template explains the one-heading-per-term
  format with a fenced example that lint ignores.
- `init` now writes every configured high-level doc whose path is set and whose file is missing, using its `template`,
  with the table name as the id and type. Existing copies are skipped unless `--force`; an empty path or template is
  skipped.
- The managed `AGENTS.md` block, in both the template and this repo's copy, names `ARCHITECTURE.md` and `GLOSSARY.md`
  and states when a change must amend each.
- Updated `docs/reference/commands.md` and `docs/concepts/living-docs.md`, and added init tests for the default docs,
  skipping hand-edited copies, a custom path, and a turned-off doc.

### Phase 2: Guard edits with amends

Tasks:

- [x] Add `amends` to proposal front matter and `--amends` to `propose`, add `Entries`, `AmendedEntries`, and `Guard`, and add the `high-level` rule to `check` in full and fast modes, reading `HEAD` for the before copy; set `amends: [architecture, glossary]` in this change's proposal; update `docs/concepts/change-lifecycle.md` and the commands reference
- [x] Prepend guard issues in `finalReviewStep` for high-level docs the run diff touches without an accepted amending change, including runs with no final reviewers; update `docs/concepts/orchestrated-runs.md`

Phase totals: 2 checkpoints, 28m8s, $0.29, 15296508 input / 76590 output / 14947078 cache read / 0 cache write tokens

Checkpoints: task-3, task-4 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add `amends` to proposal front matter and `--amends` to `propose`, add `Entries`, `AmendedEntries`, and `Guard`, and add the `high-level` rule to `check` in full and fast modes, reading `HEAD` for the before copy; set `amends: [architecture, glossary]` in this change's proposal; update `docs/concepts/change-lifecycle.md` and the commands reference

- Added `amends` to `change.Meta` and the proposal template, with `propose --amends architecture,glossary` writing
  `amends: [architecture, glossary]`. Blanks and duplicates collapse; `check` reports a name that is not a configured
  high-level doc.
- Added `docs.Entry`, `docs.Entries`, `docs.AmendedEntries`, `docs.Violation`, and `docs.Guard`. `Entries` now backs
  `lintEntries`, so lint and the guard share one parser. Entry bodies are trimmed and their internal whitespace
  collapsed, so a reflow is not an amendment; additions are ignored by `AmendedEntries`.
- Added `gitx.Repo.ShowHead(path)` and a `high-level` rule in `check`. It runs for changed configured docs in both full
  and fast modes, reads the before copy from `HEAD`, and allows the edit only when an active change with
  `NeedsAcceptance()` and no acceptance problems lists the doc in `amends`.
- Set `amends: [architecture, glossary]` on this change's proposal and updated `docs/concepts/change-lifecycle.md` and
  `docs/reference/commands.md`.
- Added tests for the entries diff, both guards, the architecture and glossary rules (full and fast), a new glossary at
  `HEAD`, unknown `amends`, `ShowHead`, and the `propose` flag.

### Task 4: Prepend guard issues in `finalReviewStep` for high-level docs the run diff touches without an accepted amending change, including runs with no final reviewers; update `docs/concepts/orchestrated-runs.md`

- `finalReviewStep` now applies the high-level doc guards to the run diff before the no-reviewer shortcut. It compares
  each configured doc in the diff with its copy at the run base and reports a `[Docs]` issue for a `file` edit or a
  changed or removed `entries` term.
- A doc is allowed only when the run's own change lists it in `amends` and is accepted with no acceptance problems, so
  another accepted change cannot unlock a run.
- Guard issues are prepended to the reviewer issues, so a verify-only run with no final reviewers still blocks. The
  existing fix loop and round budget handle them, and the issue text matches the `check` finding.
- Added `gitx.Repo.ShowAt`, the general form of `ShowHead`, so the gate can read a base copy that is missing at that
  revision.
- Added fake-harness tests for a reworded glossary term blocked with no final reviewers, an added term approved, an
  accepted `amends: [glossary]` change approved, and a guard issue joined with a reviewer's intent. Updated
  `docs/concepts/orchestrated-runs.md` and corrected the design's git-helper sentence.

### Phase 3: Teach the skills and write this repo's docs

Tasks:

- [x] Update the `propose`, `design`, `implement`, and `docs` skills in `internal/templates/files/skills` and `.agents/skills` to read the high-level docs first, set `amends` only when needed, and add glossary terms as they are coined
- [x] Write this repo's `ARCHITECTURE.md` and `GLOSSARY.md`, run `good-vibes docs index` and `good-vibes docs lint`

Phase totals: 3 checkpoints, 44m3s, $0.23, 7940204 input / 54765 output / 7547260 cache read / 0 cache write tokens

Checkpoints: task-5, task-6, final Review fixes: 0 Integration checks: 0

#### Done

### Task 5: Update the `propose`, `design`, `implement`, and `docs` skills in `internal/templates/files/skills` and `.agents/skills` to read the high-level docs first, set `amends` only when needed, and add glossary terms as they are coined

- The `propose` skill now reads `ARCHITECTURE.md` and `GLOSSARY.md` first, passes `--amends` only when a change edits a
  guarded doc, explains the amendment in the Decision, and states the `architecture` and `glossary` thresholds.
- The `design` skill reads both docs first, uses glossary terms exactly, and tells the TODO to name a task for each
  amended high-level doc.
- The `implement` and `docs` skills add a glossary term as the work coins it, refuse to reword an existing term without
  an amending change, and keep the architecture doc in step with a moved boundary or invariant.
- Updated the four skills under `internal/templates/files/skills`, their golden copies, and this repo's
  `.agents/skills` copies.

### Task 6: Write this repo's `ARCHITECTURE.md` and `GLOSSARY.md`, run `good-vibes docs index` and `good-vibes docs lint`

- Wrote `ARCHITECTURE.md` as four diagram-led sections: overview, a layered code map, lifecycle and file-ownership
  invariants, and cross-cutting diagrams for config, harnesses, git and worktrees, and Herdr.
- Rewrote `GLOSSARY.md` with front matter and one `##` heading per term, keeping every existing term and adding the
  missing flow terms: turn, round, verify, gate, effort, tier, and the avoid lines.
- Regenerated `docs/llms.txt`; the high-level docs now lead the map under `## High-level`.
- `docs lint` and `good-vibes check` pass with no errors.

## Final gate

- Rounds used: 2; verify failures: 1
- Final verify: passed
- Open issues: none
