# Phase 2: Phase 2: Remove managed files

## Done

### Task 2: Apply the plan for files, skill folders, skill links, site files, and `.gitkeep` folders, then prune empty dirs; confirm once through `canAsk`/`ask`, ask once per edited item, take `--yes` for non-interactive use, and refuse without a TTY or `--yes`; test round trips for `init --harness claude` with and without `--site`, the edited-file answers, kept person content, foreign `.claude` files, and the rerun.

- `good-vibes uninstall` now applies the plan. It removes matched config files, high-level docs, repo skills, skill
  links, site files, and `.gitkeep` markers, then prunes folders left empty.
- Added `--yes` for non-interactive use and a single confirm through `canAsk`/`ask`. Without a TTY and without `--yes`
  it errors before writing. A declined confirm exits non-zero and changes nothing.
- Each `actionAsk` item is asked once. A no keeps it, a yes removes it, and `--yes` alone keeps every edited item.
- Added round-trip tests for `init` with and without each site starter and with `--harness claude`, plus edited-file
  answers, person content, foreign `.claude` files, no terminal, declined confirm, and an idempotent rerun.
- Updated the uninstall help and generated `docs/reference/commands.md` for `--yes`.

## Deviations

### Task 2

- `pruneUninstallDirs` prunes every empty ancestor of a removed path, not only the named changes, docs, and skill
  folders. Site starters write nested folders such as `layouts/_default/_markup` and `.github/workflows`, and the
  round-trip test expects those empty folders to go too.
- The round-trip test leaves `AGENTS.md` and `.gitignore` in place for now. Apply still skips `kindBlock` and
  `kindIgnore`; phase 3 must strip those, after which the test can assert only `.git/` remains.
- A declined confirm returns an error so the command exits 1, matching the design's flow.
- The reference prose now covers applying, `--yes`, and the no-terminal refusal, but phase 3 still owns the block,
  ignore-entry, runtime-state, and trial-folder detail.

## Open issues

### Task 2

- A second run on a cleaned repo lists `AGENTS.md` and the good-vibes ignore entries as remove items, then prints
  "nothing to remove" because apply skips those kinds. Phase 3 must apply them so the rerun output matches the plan.
- `applyUninstall` handles `kindBlock` and `kindIgnore` with an explicit skip. Phase 3 should replace that skip with the
  block and ignore cases rather than adding a second apply path.
- The round-trip test's expected set is `{AGENTS.md, .gitignore}`. Tighten it to `{.git/}` in phase 3.

## Next-phase notes

### Task 2

- Add `stripManagedBlock` beside `mergeAgentsBlock`, then handle `kindBlock` in `applyUninstall`: remove the file when
  only the init heading remains, rewrite it when person text remains, and keep a file with one marker.
- Ignore `Path` holds the entry text (for example `.good-vibes/`). Find that line in `.gitignore`, drop it only after
  checking the covered path, drop a header when no entry remains, drop the blank line before the header, and remove an
  empty `.gitignore`.
- Keep `applyUninstall` order: files, folders, and links first, blocks and ignore entries next, pruning last.

## Files touched

- `docs/reference/commands.md`
- `internal/cli/reference.go`
- `internal/cli/uninstall.go`
- `internal/cli/uninstall_test.go`

## Run log

- Mode: 
- Checkpoints: task-2
- Verify: verify passed: gv-fix 1s, lint 2.2s, markdown 100ms, test 1m21.2s, test-runs 1m30.2s, tidy 0s, docs 500ms; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
