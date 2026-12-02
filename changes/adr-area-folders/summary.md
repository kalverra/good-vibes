---
slug: adr-area-folders
run: 20261202-203909-adr-area-folders
outcome: done
generated: 2026-12-03T00:49:02Z
---

# Run summary: adr-area-folders

## Outcome

- Status: done
- Branch: adr-area-folders
- Close-out: written
- Close: pending
- Final verdict: claude@claude-opus-5-5 approved (issues: 0)

## Totals

- Tasks: 11 of 11
- Phases: 4
- Checkpoints: 12
- Duration: 3h6m
- Cost: $2.35
- Fresh input tokens: 1995331
- Cache read tokens: 43082032
- Cache write tokens: 132556
- Output tokens: 311622

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 43825981 | $1.21 |
| claude-opus-5-5 | 1695560 | $1.13 |

## Phases

### Phase 1: Find ADRs through one resolver

Tasks:

- [x] Add `docs.Decisions` with `DecisionsFor`, `Find`, `FindIn`, and a flat-only `Place`. Remove `change.ADRPath` and `change.ADRFile`, and switch `closing.Prepare`, `change.Dependencies` (`resolve`, `Problems`), and every `NewDependencies` caller (`check`, `cli/check`, `cli/change_cmds`, `feed`, `implement`) to it, with tests for nested and duplicate ADRs.
- [x] Give `change.FileSource` a `List`, implement it on `DirSource` and `gitx.RevFiles` (`git ls-tree`), make `change.Layout` carry `docs.Decisions`, and resolve the ADR in `ReadRecord` and `recordPaths`. Switch `cli/prbody`, `cli/publish`, and `orchestrate.snapshotRunMetadata` to it, and have `autoClose` store the path the close wrote.
- [x] Make `gitx.decisionCommits` read `--name-status -M`, drop rename-only entries, and keep the base-name slug, so `docs for --git` finds an ADR after it moves and does not tie every ADR to a move commit. Fixture-repo test for both.

Phase totals: 3 checkpoints, 33m25s, $0.16, 7277536 input / 41490 output / 7065836 cache read / 0 cache write tokens

Checkpoints: task-1, task-2, task-3 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `docs.Decisions` with `DecisionsFor`, `Find`, `FindIn`, and a flat-only `Place`. Remove `change.ADRPath` and `change.ADRFile`, and switch `closing.Prepare`, `change.Dependencies` (`resolve`, `Problems`), and every `NewDependencies` caller (`check`, `cli/check`, `cli/change_cmds`, `feed`, `implement`) to it, with tests for nested and duplicate ADRs.

- Added `docs.Decisions` with `DecisionsFor`, `Find`, `FindIn`, and a flat-only `Place` in
  `internal/docs/decisions.go`.
- `Find` and `FindIn` walk all depths, skip hidden folders and the `areas/` map folder, and error when one slug has two
  paths.
- Removed `change.ADRPath` and `change.ADRFile`; `change.Dependencies` and every `NewDependencies` caller now take a
  `docs.Decisions`.
- `closing.Prepare` places its ADR through the resolver, and `recordPaths`/`snapshotRunMetadata` call `Place` so the
  removed helpers have no leftover callers.
- Added resolver tests for flat, nested, replaced, duplicate, and map-folder ADRs, plus dependency tests for a nested
  `depends_on`/`replaces` and duplicate detection.
- Repaired the markdown gate's stale links in `changes/conventional-commits/proposal.md` and
  `docs/decisions/commit-provenance.md`, and renamed that ADR's proposal-side alternatives heading so it no longer
  repeats the close-out heading.

### Task 2: Give `change.FileSource` a `List`, implement it on `DirSource` and `gitx.RevFiles` (`git ls-tree`), make `change.Layout` carry `docs.Decisions`, and resolve the ADR in `ReadRecord` and `recordPaths`. Switch `cli/prbody`, `cli/publish`, and `orchestrate.snapshotRunMetadata` to it, and have `autoClose` store the path the close wrote.

- `change.FileSource` gained `List(dirRel string) ([]string, error)`. `DirSource` walks the working tree, `MemSource`
  filters its keys, and `gitx.RevFiles` runs `git ls-tree -r --name-only --full-name <rev> -- <dir>`.
- `change.Layout` now carries a `docs.Decisions` instead of `DecisionsDir`. `ReadRecord` and `recordPaths` resolve an
  existing ADR through `FindIn`, so links point at a nested path, and fall back to `Place` when the ADR does not exist.
- `cli/prbody`'s `recordLayout` builds a project-relative `docs.Decisions`; `pr-body` and `publish` now read a nested ADR
  from both the working tree and a git revision.
- `autoClose` stores the path the close actually wrote on `run.ADRPath` after its checkpoint succeeds, so later commit
  trailers and PR bodies name the real ADR.
- Added tests for recursive listings, nested and duplicate ADR records, revision listings inside a project subfolder, and
  the auto-close run path.

### Task 3: Make `gitx.decisionCommits` read `--name-status -M`, drop rename-only entries, and keep the base-name slug, so `docs for --git` finds an ADR after it moves and does not tie every ADR to a move commit. Fixture-repo test for both.

- `gitx.decisionCommits` now reads `git log --name-status -M`, so it sees each path's status instead of a bare name.
- Rename entries at or above 90% similarity are dropped, which covers an `R100` move and a move that only rewrites
  relative links. A code path changed alongside a `docs area sync` commit no longer picks up every ADR.
- Lower-similarity renames keep both ends, so a move that really edits an ADR still ties the slug to the commit. Copies
  keep only their destination.
- Slugs still come from `path.Base`, so an ADR edited at a nested path after a move resolves to the same slug.
- Added a fixture-repo test: code that landed with an ADR keeps it, a move commit's unrelated code gets nothing, and a
  later edit at the new area folder finds the base-name slug.

### Phase 2: Lay out ADRs by area and migrate a flat folder

Tasks:

- [x] Make `Place` return `<area>/slug.md`, `<area>/replaced/slug.md`, or `unsorted/slug.md` when areas are declared, and reject `areas`, `replaced`, and `unsorted` in `validateAreas`. Have close write the new ADR at `Place(slug, area, false)`.
- [x] Add `markdown.Links`, `Scan.PlanMoves`, and `docs.Relocate` (outbound and inbound link rewrite, write-then-remove, empty-folder cleanup), and expose them as `good-vibes docs area sync [--dry-run]`, which regenerates the indexes after moving.
- [x] Docs: document `docs area sync` and the folder layout in `docs/reference/commands.md`, `docs/reference/doc-front-matter.md`, and `docs/reference/config.md` (reserved area names), and add sync as the migration step in `docs/guides/reorganize-adr-areas.md`.

Phase totals: 3 checkpoints, 52m27s, $0.34, 10314998 input / 85195 output / 9729904 cache read / 0 cache write tokens

Checkpoints: task-4, task-5, task-6 Review fixes: 0 Integration checks: 0

#### Done

### Task 4: Make `Place` return `<area>/slug.md`, `<area>/replaced/slug.md`, or `unsorted/slug.md` when areas are declared, and reject `areas`, `replaced`, and `unsorted` in `validateAreas`. Have close write the new ADR at `Place(slug, area, false)`.

- `Decisions.Place(slug, area, replaced)` keeps the flat `Root/slug.md` layout when no areas are declared, and otherwise
  returns `Root/<area>/slug.md`, `Root/<area>/replaced/slug.md`, or `Root/unsorted/[replaced/]slug.md` for an empty or
  undeclared area.
- `config.validateAreas` rejects `areas`, `replaced`, and `unsorted` as area names with a reserved-name error.
- `closing.Prepare` loads the proposal and writes the new ADR at `Place(slug, proposal.Meta.Area, false)`.
- `recordPaths` predicts an active change's ADR from the proposal's area, and `snapshotRunMetadata` predicts from
  `proposal.Meta.Area`.
- Tests cover the `Place` layout table, the three reserved names, close into an area folder and into `unsorted`, the
  record's predicted path, and the run snapshot.

### Task 5: Add `markdown.Links`, `Scan.PlanMoves`, and `docs.Relocate` (outbound and inbound link rewrite, write-then-remove, empty-folder cleanup), and expose them as `good-vibes docs area sync [--dry-run]`, which regenerates the indexes after moving.

- `markdown.Links` returns the byte span of every inline-link and reference-definition destination, skipping code spans,
  fences, HTML comments, and generated regions.
- `Scan.PlanMoves` compares each ADR with `Place`, filters by ADR id when asked, skips files already in place, and
  finishes a partial move when the stale copy and the placed copy hold the same bytes.
- `docs.Relocate` resolves every outbound and inbound relative link, writes the new bodies first, removes the old paths,
  cleans up empty folders, and returns every path it wrote or removed.
- `good-vibes docs area sync [--dry-run]` plans the moves, rewrites links across the docs tree, changes folder, and
  root-level Markdown, then regenerates the indexes. A second sync is a no-op.
- Tests cover link parsing, the move plan for area, replaced, unsorted, filtered, flat, and partial cases, the link
  rewrite and folder cleanup, dry run, index regeneration, and the no-op rerun.

### Task 6: Docs: document `docs area sync` and the folder layout in `docs/reference/commands.md`, `docs/reference/doc-front-matter.md`, and `docs/reference/config.md` (reserved area names), and add sync as the migration step in `docs/guides/reorganize-adr-areas.md`.

- `docs/reference/commands.md` names `docs area sync [--dry-run]` in the generated table and explains the area folder
  layout: live ADRs under `<area>/`, replaced ADRs under `<area>/replaced/`, and unsorted ADRs under `unsorted/`.
- `docs/reference/doc-front-matter.md` says where a decision doc sits with and without declared areas, including the
  optional `replaced/` level and the `unsorted/` fallback.
- `docs/reference/config.md` documents the reserved `areas`, `replaced`, and `unsorted` names and that config rejects
  them, with a pointer to `docs area sync`.
- `docs/guides/reorganize-adr-areas.md` adds sync as step 7 with a dry run first, moves the maps step to step 8, and
  adds `internal/docs/relocate.go` to the guide's `covers`.
- Regenerated `commands-docs`; `good-vibes docs lint` and `rumdl check` pass on the changed docs.

### Phase 3: Keep folders in step with the area field

Tasks:

- [x] Have `docs area set` and `rename` relocate the ADRs they rewrite, and have close relocate each ADR its `replaces` names into `replaced/`, reporting moved paths in `closing.Result`, the `done` output, and the close commit body.
- [x] Add the `adr-folder` lint rule (error, names the expected path and `docs area sync`), so `check` fails when a folder and an `area` field disagree.
- [x] Docs: update `docs/concepts/change-lifecycle.md`, `docs/concepts/orchestrated-runs.md`, `docs/reference/config.md` (`auto_close`), and `docs/reference/commands.md` (`done`) where they say the ADR lands at `docs/decisions/<slug>.md`, and add `adr-folder` to the lint rules in `docs/reference/doc-front-matter.md`.

Phase totals: 3 checkpoints, 48m51s, $0.37, 15916167 input / 94422 output / 15380964 cache read / 0 cache write tokens

Checkpoints: task-7, task-8, task-9 Review fixes: 0 Integration checks: 0

#### Done

### Task 7: Have `docs area set` and `rename` relocate the ADRs they rewrite, and have close relocate each ADR its `replaces` names into `replaced/`, reporting moved paths in `closing.Result`, the `done` output, and the close commit body.

- `docs area set` and `rename` now rescan after writing the area line, plan moves for the ids they changed, relocate the files, rewrite relative links, and regenerate the maps.
- Close plans a move into each replaced ADR's own area `replaced/` folder for every slug in the proposal's `replaces`, applies it after writing the new ADR, and keeps the existing worktree rollback around it.
- `closing.Result` gains `Moved`, `done` prints a `moved` line per path, and the close commit body names the moved ADRs.
- `docs.Scan.RelocateSources` is the one source-set helper for the CLI and close, so both rewrite the same docs, changes files, and root-level Markdown.

### Task 8: Add the `adr-folder` lint rule (error, names the expected path and `docs area sync`), so `check` fails when a folder and an `area` field disagree.

- `docs.Scan.lintADRFolders` adds the `adr-folder` rule: it compares each ADR's `Rel` with `Place(slug, area, replaced)` using `Scan.ReplacedBy`, and the message names the expected path and `good-vibes docs area sync`.
- A wrong folder is an error even when the path is not in the changed set. A flat ADR in a repo with declared areas is the pre-migration state and reports at the existing level, so `docs lint` stays green until `docs area sync` runs.
- `docs.LintOptions` gains `Decisions`, so a caller supplies the resolver instead of rebuilding the root; both `check.Docs` and `good-vibes docs lint` pass `docs.DecisionsFor`, and the zero value turns the rule off.
- Tests cover a matching folder, a wrong area folder, a flat ADR before the migration, an undeclared area in `unsorted/`, a replaced ADR in `replaced/`, a live ADR misfiled under `replaced/`, a nested ADR in a flat repo, the error level without a changed set, and the off level; a `check.Docs` test proves a wrong folder fails the run.

### Task 9: Docs: update `docs/concepts/change-lifecycle.md`, `docs/concepts/orchestrated-runs.md`, `docs/reference/config.md` (`auto_close`), and `docs/reference/commands.md` (`done`) where they say the ADR lands at `docs/decisions/<slug>.md`, and add `adr-folder` to the lint rules in `docs/reference/doc-front-matter.md`.

- `docs/concepts/change-lifecycle.md`, `docs/concepts/orchestrated-runs.md`, `docs/reference/config.md` (`auto_close`), and `docs/reference/commands.md` (`done`) now say the close writes `docs/decisions/<slug>.md` with no declared areas, or `docs/decisions/<area>/<slug>.md` once `docs.areas` declares areas.
- The same passages say close moves every replaced ADR into its own area's `replaced/` folder, and the `done` reference names the `moved <path>` line it prints.
- `docs/reference/doc-front-matter.md` adds `adr-folder` to the lint rules, including the error level for a wrong folder and the existing-level report for a flat ADR before `docs area sync`.
- Corrected the `docs area set` and `rename` paragraph in `docs/reference/commands.md`: phase 3 made them move files, fix links, and rewrite the index, so the old "rewrite only the `area` line" and "run `docs index` after them" text no longer held.

### Phase 4: Migrate this repo

Tasks:

- [x] Run `good-vibes docs area sync` on this repo, then `docs index`, and confirm `check`, `status`, `docs for internal/change --git`, and `pr-body` on a closed slug still work. Commit the move as its own commit.
- [x] Docs: amend the glossary entries **Area** (drop "a field, not a folder, so an ADR keeps one path") and **ADR** (an ADR lives in its area's folder under `docs/decisions/`), pending `amends: [glossary]` on the proposal, and update the `docs/guides/reorganize-adr-areas.md` steps to say `set` and `rename` move files.

Phase totals: 3 checkpoints, 40m32s, $1.24, 5329853 input / 37948 output / 5037234 cache read / 132556 cache write tokens

Checkpoints: task-10, task-11, final Review fixes: 0 Integration checks: 0

#### Done

### Task 10: Run `good-vibes docs area sync` on this repo, then `docs index`, and confirm `check`, `status`, `docs for internal/change --git`, and `pr-body` on a closed slug still work. Commit the move as its own commit.

- Ran `good-vibes docs area sync` on this repo. It moved all 129 ADRs into their area folders, sent the two replaced
  Herdr ADRs to `docs/decisions/herdr/replaced/`, and rewrote the relative links in the moved files.
- Ran `good-vibes docs index`; it regenerated `docs/llms.txt`, `docs/decisions/llms.txt`, and the nine area maps with
  the new paths.
- A second `docs area sync --dry-run` reports `would move 0`, so the migration is idempotent.
- `good-vibes check`, `good-vibes docs lint`, `good-vibes status`, `good-vibes docs for internal/change --git`, and
  `good-vibes pr-body commit-provenance` all succeed. The docs lookup and PR body show the nested ADR paths.
- Reflowed the three long lines that the longer links created in `changes/conventional-commits/proposal.md`, so the
  markdown check passes.

### Task 11: Docs: amend the glossary entries **Area** (drop "a field, not a folder, so an ADR keeps one path") and **ADR** (an ADR lives in its area's folder under `docs/decisions/`), pending `amends: [glossary]` on the proposal, and update the `docs/guides/reorganize-adr-areas.md` steps to say `set` and `rename` move files.

- Added `amends: [glossary]` to the proposal front matter so the glossary edit is allowed under the guard.
- **ADR** now says it lives in its area's folder under `docs/decisions/`, or in `unsorted/` when it has no declared
  area.
- **Area** drops "a field, not a folder" and says `docs area set`, `rename`, and `sync` file each ADR under its area
  folder.
- Guide step 5 now says `set` and `rename` move each ADR into its area folder and fix relative links, not that they
  rewrite only the `area` line.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask

## Docs checked

- docs/concepts/implement-sessions.md — still true: it describes the dependency gate in prose and never names an ADR path; `UnmetDependencies` only swapped its resolver. (claude@claude-opus-5-5)
- docs/concepts/living-docs.md — still true: the map section describes `llms.txt` and `areas/<area>.txt`, which keep their place and format; it states nothing about where ADR files sit. (claude@claude-opus-5-5)
- docs/guides/agent-access.md — still true: it explains how `good-vibes guide areas` prints the embedded skill, and the skill's new content does not change that mechanism. (claude@claude-opus-5-5)
- docs/guides/git-hooks.md — still true: the hook and CI snippets run `good-vibes check` unchanged; the new rule runs inside it. (claude@claude-opus-5-5)
- docs/guides/herdr.md — still true: the feed's dependency states read the same; only the resolver behind them changed. (claude@claude-opus-5-5)
- docs/guides/markdown.md — still true: it covers the rumdl standard; `markdown.Links` is an internal parser with no user-facing rule. (claude@claude-opus-5-5)
- docs/reference/run-state.md — still true: it does not document `ADRPath` or its prediction, so the close overwriting it changes nothing it states. (claude@claude-opus-5-5)
