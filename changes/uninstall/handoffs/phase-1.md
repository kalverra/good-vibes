# Phase 1: Phase 1: Plan and dry run

## Done

### Task 1: Add `good-vibes uninstall --dry-run` in `internal/cli/uninstall.go`: refuse when any run is `Running`, build the remove, ask, and keep lists for config files, high-level docs, skills, skill links, site files, `.gitkeep` folders, managed blocks in `AGENTS.md` and `CLAUDE.md`, and ignore entries, and print them; test each class against a repo written by `init`, `update`, and `--site`. Run `good-vibes docs generate` for the `commands-setup` table and add an `uninstall` paragraph to `docs/reference/commands.md` covering what counts as managed and the active-run refusal.

- Added `good-vibes uninstall --dry-run` in `internal/cli/uninstall.go`. It builds a read-only plan and prints the
  remove, ask, and keep lists for config files, high-level docs, repo and legacy skills, skill links, site starter
  files, `.gitkeep` markers, managed blocks, and good-vibes `.gitignore` entries.
- Uninstall refuses while any run has status `running`, naming the slug and run id and pointing at
  `good-vibes status <slug>`. Stopped runs do not block.
- Registered the command under the setup group, added the reference prose in `internal/cli/reference.go`, and
  regenerated `docs/reference/commands.md`.
- Added tests covering init, update, both site starters, edited files, foreign `.claude` files, a directory-level
  skills symlink, both managed-block files, live ignore entries, an active run, an empty repo, a custom layout, and a
  no-write check on a dry run.

## Deviations

### Task 1

- The design calls the generated commands table `commands-setup`, but this repo has one `commands` region. Running
  `good-vibes docs generate` refreshed that region from the command tree, and the uninstall prose lives in the
  `referenceLong` entry so help and the reference stay in sync.
- Site files are checked against every starter and a shared path is listed once, so `.github/workflows/docs.yml` is not
  duplicated and still matches whichever starter wrote it.
- Repo and copied skills compare the managed body without the version stamp, so a skill from another release whose text
  matches is removed while a changed body is asked about. This matches `managed.Inspect`.
- This phase only plans, so the command returns an error without `--dry-run`; phase 2 should replace that guard with the
  confirmation and apply step.
- Managed blocks are detected and listed as one `block` item in this phase. `stripManagedBlock` and the whole-file
  versus rewrite decision belong to phase 3.

## Open issues

### Task 1

- Ignore plan items hold the entry text (for example `.good-vibes/`) in `Path`, not a file path. Apply needs to find and
  remove that line in `.gitignore`; header removal and removing an empty `.gitignore` are still phase 3 work.
- The keep list names `.good-vibes/`, `good-vibes.local.toml`, active change folders, and docs with content. Phase 4
  must move `.good-vibes/` to remove under `--all` and drop its ignore entry once the folder is gone.
- The doc paragraph currently describes a planning command. Phase 3 should finish it with blocks, ignore entries,
  runtime state, and trial folders.

## Next-phase notes

### Task 1

- `applyUninstall` should consume the same `uninstallPlan`. Files, folders, and links come before blocks and ignore
  entries; pruning empty folders comes last.
- Block items are whole-file paths with `Kind == "block"`. Phase 3 needs `stripManagedBlock` beside `mergeAgentsBlock`,
  then remove the file when only the init heading remains and rewrite it when person text remains.
- Skill folders classified `actionAsk` are ones with extra files, edited text, a stale body, or a legacy layout. The
  confirmation should ask once per item, and `--yes` alone should keep every asked item.
- The active-run guard lives in `refuseActiveRuns` and runs before planning. Keep it before any write in later phases.

## Files touched

- `docs/decisions/orchestration/personal-checks.md`
- `docs/reference/commands.md`
- `internal/cli/cli.go`
- `internal/cli/reference.go`
- `internal/cli/uninstall.go`
- `internal/cli/uninstall_test.go`

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: verify passed: gv-fix 300ms, lint 8s, markdown changed: docs/decisions/orchestration/personal-checks.md, test 1m10.1s, test-runs 1m27.9s, tidy 0s, docs 300ms; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
