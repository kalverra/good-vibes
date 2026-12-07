# Phase 2: Phase 2: Read root and nested REVIEW.md files from the base

## Done

### Task 3: Read `REVIEW.md` files at the run's base: list and read them in `review.Load` with…

- `review.Load` now takes per-entry origins, a `*gitx.Repo`, and a revision, and reads the root and nested
  `REVIEW.md` files at that revision. The root joins `Stable()`; nested files sort by folder depth then path.
- Added `Stack.Scoped(paths)` and `RulesBlock`, with tests for folder matching, root exclusion, long-file warnings, and
  reading the revision instead of the worktree.
- The lane caches the stack per base commit and reloads it when a base sync moves the base, so the final review reads
  rules that landed on the base branch.
- Every task, phase, handoff, and final reviewer turn gets `.Rules`; each packet gets `rules.md`. The block inlines
  under 24 KiB and otherwise lists the files with the saved path. Handoff reviews save under `handoff-p<N>/rules.md`.
- Override validation rejects a custom reviewer, handoff, or final template that omits `.Rules` while the base holds a
  nested file. Docs updated in `ARCHITECTURE.md`, `docs/concepts/orchestrated-runs.md`, and `defaults.toml` (regenerated
  into `docs/reference/config.md`).

### Task 4: Scaffold and lint `REVIEW.md`: `init` writes a starter root `REVIEW.md` from…

- `init` writes a starter root `REVIEW.md` from `internal/templates/files/review/REVIEW.md`, skipping an existing file
  unless `--force` is set, and `uninstall` removes the unedited starter so its round trip still leaves a clean repo.
- Root `REVIEW.md` joins `standardRootMetaFiles`, so `docs lint` reports no root-doc finding for it.
- The docs tree skips any nested `REVIEW.md` by exact base name, so it needs no front matter and is not reported as a
  broken doc.
- `README.md` lists `REVIEW.md` among the files `init` scaffolds for a new repo.
- Tests cover the starter content, the skip on a second `init`, the kept hand-edited file, the root-doc exemption, the
  nested docs-tree skip, and the uninstall plan.

### Phase review fix

- A base-sync reload now keeps the standards read at start and replaces only the repo files: `review.Stack.AtRev`
  clears and rereads `Root`, `Nested`, and `Warnings`, and `loadReviewStack` calls it instead of `review.Load`. A
  standards file deleted after start no longer changes the prompt or fails the final review, and a new test deletes one
  across a sync.
- Staged diffs and changed-path lists are now project-relative: `Worktree.DiffSince` and `ChangedSince` pass
  `--relative`. A project in a repo subfolder matches its nested `REVIEW.md` for task, phase, and final reviews, and a
  new task-review test covers it.
- The `.Context` guard recomputes its remedy from the stack it checks and names the root `REVIEW.md` as a source. The
  reload test asserts the error points at the file and no longer suggests clearing `review_context`.
- Setup still resolves and validates prompts before `EnsureWorktree`, and a reused branch that moves the base reloads
  them before the change copy. The `.Context` and `.Rules` guards re-run there, and both loads share
  `runner.loadPrompts`.
- `review.ReviewFileName` remains the one definition of the file name; `Stack.Scoped` keeps its simplified matching, and
  tests pin that a bad prompt leaves no worktree or branch and that project-list origins stay project-relative.

## Deviations

### Task 3

- `rules.md` contains the nested files only, not the root. `Stable()` already carries the root into `.Context`, so
  including it again would duplicate it on fresh turns. Nested files still render root-to-deepest.
- Handoff reviews have no diff packet, so their rules file lives at `handoff-p<N>/rules.md` in the run folder.
- `review.Load` reads through `FilesAt(rev).ReadFile` rather than `Repo.FileAt`: `FileAt` takes a repo-root path, while
  `FilesAt` handles a project subfolder and returns project-relative paths.
- `gitx.RevFiles.List` no longer asks for `--full-name` and trims the project prefix; git already reports paths relative
  to the working directory. That removed one git process per list. The run git budget moved from 65 to 66 for the one
  `ls-tree` a run now needs to find `REVIEW.md` files at its base.
- Per-entry origins are plumbed through `review.Load`, but the run still passes nil until phase 3 can supply
  `Loaded.ListOrigins`.

### Task 4

None. Uninstall needed the new starter in its plan to keep the existing round-trip test passing.

## Open issues

### Task 3

- The review stack is cached per lane and keyed by `run.Base`; a base sync reloads it and re-renders the final reviewer's
  system text. A custom template with `.Rules` is required only at setup, so a nested file that appears only after a
  sync could reach a template that does not render it.
- `Source.Origin` for repo files is the full base revision. Phase 3 will likely shorten it for display.
- New tests start real `git` processes through `exec`, as the existing orchestrate budget tests do.

### Task 4

- The docs-tree skip matches `REVIEW.md` exactly, like `review.Load`'s base-name check. A differently cased file is
  treated as an ordinary doc.

### Phase review fix

- A reused branch parses the prompt templates twice: once for the main tree's head and again for the branch head. The
  second parse only runs when the two bases differ.
- `--relative` also leaves files outside a project subfolder out of a staged diff. That matches the project scope the
  packet and `.Rules` selection already use.

## Next-phase notes

### Task 3

- Phase 3 can pass per-entry origins into `review.Load`; `Source.Origin` already carries the configured layer or the
  base revision. `Loaded.ListOrigins` is available but not currently on `orchestrate.Options`.
- The `standards` command can reuse `review.Load` with a `*gitx.Repo` and `--rev`, and `review.RulesBlock` for `--full`.
- Use `review.ResolvePath` for any new path input; do not add another `~/` check.

### Task 4

- `templates/files/review/REVIEW.md` is rendered by the template lint test like every other Markdown template, so keep
  it under the shared line-length rules.
- Use `templates.TemplateReview` for the starter path rather than a second string literal.

### Phase review fix

- `runner.loadPrompts` is the one place setup and resync validate the reviewer prompts; new guarded inputs belong there
  with the load-time and reload checks.
- `good-vibes standards` can read `review.Load` directly; a mid-run reload uses `Stack.AtRev` so configured files are
  never reread.

## Files touched

- `ARCHITECTURE.md`
- `README.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/reference/config.md`
- `internal/cli/cli_test.go`
- `internal/cli/init.go`
- `internal/cli/uninstall.go`
- `internal/cli/uninstall_test.go`
- `internal/config/defaults.toml`
- `internal/docs/docs_test.go`
- `internal/docs/rootdocs.go`
- `internal/docs/rootdocs_test.go`
- `internal/docs/tree.go`
- `internal/gitx/gitx.go`
- `internal/gitx/gitx_test.go`
- `internal/gitx/worktree.go`
- `internal/orchestrate/budget_test.go`
- `internal/orchestrate/final.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/packet_internal_test.go`
- `internal/orchestrate/prompt.go`
- `internal/orchestrate/prompt_templates.go`
- `internal/orchestrate/prompt_templates_test.go`
- `internal/orchestrate/prompts/final-reviewer.md`
- `internal/orchestrate/prompts/handoff-reviewer.md`
- `internal/orchestrate/prompts/reviewer.md`
- `internal/orchestrate/resync.go`
- `internal/orchestrate/review_rules.go`
- `internal/orchestrate/review_rules_internal_test.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/run_test.go`
- `internal/review/review.go`
- `internal/review/review_test.go`
- `internal/templates/files/review/REVIEW.md`
- `internal/templates/templates.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4, phase-2-review-2, phase-2-review-1, phase-2-review-2, phase-2-review-1, phase-2-review-2, phase-2-review-1, phase-2-review-2
- Verify: verify passed: gv-fix reused, lint 12.6s, markdown reused, test 1m14.8s, test-runs 1m39.9s, tidy 0s, docs reused; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 2 of 4; verify failures: 0
