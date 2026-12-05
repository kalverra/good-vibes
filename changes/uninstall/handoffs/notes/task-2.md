# Task 2 notes

## Done

- `good-vibes uninstall` now applies the plan. It removes matched config files, high-level docs, repo skills, skill
  links, site files, and `.gitkeep` markers, then prunes folders left empty.
- Added `--yes` for non-interactive use and a single confirm through `canAsk`/`ask`. Without a TTY and without `--yes`
  it errors before writing. A declined confirm exits non-zero and changes nothing.
- Each `actionAsk` item is asked once. A no keeps it, a yes removes it, and `--yes` alone keeps every edited item.
- Added round-trip tests for `init` with and without each site starter and with `--harness claude`, plus edited-file
  answers, person content, foreign `.claude` files, no terminal, declined confirm, and an idempotent rerun.
- Updated the uninstall help and generated `docs/reference/commands.md` for `--yes`.

## Deviations

- `pruneUninstallDirs` prunes every empty ancestor of a removed path, not only the named changes, docs, and skill
  folders. Site starters write nested folders such as `layouts/_default/_markup` and `.github/workflows`, and the
  round-trip test expects those empty folders to go too.
- The round-trip test leaves `AGENTS.md` and `.gitignore` in place for now. Apply still skips `kindBlock` and
  `kindIgnore`; phase 3 must strip those, after which the test can assert only `.git/` remains.
- A declined confirm returns an error so the command exits 1, matching the design's flow.
- The reference prose now covers applying, `--yes`, and the no-terminal refusal, but phase 3 still owns the block,
  ignore-entry, runtime-state, and trial-folder detail.

## Open issues

- A second run on a cleaned repo lists `AGENTS.md` and the good-vibes ignore entries as remove items, then prints
  "nothing to remove" because apply skips those kinds. Phase 3 must apply them so the rerun output matches the plan.
- `applyUninstall` handles `kindBlock` and `kindIgnore` with an explicit skip. Phase 3 should replace that skip with the
  block and ignore cases rather than adding a second apply path.
- The round-trip test's expected set is `{AGENTS.md, .gitignore}`. Tighten it to `{.git/}` in phase 3.

## Next-phase notes

- Add `stripManagedBlock` beside `mergeAgentsBlock`, then handle `kindBlock` in `applyUninstall`: remove the file when
  only the init heading remains, rewrite it when person text remains, and keep a file with one marker.
- Ignore `Path` holds the entry text (for example `.good-vibes/`). Find that line in `.gitignore`, drop it only after
  checking the covered path, drop a header when no entry remains, drop the blank line before the header, and remove an
  empty `.gitignore`.
- Keep `applyUninstall` order: files, folders, and links first, blocks and ignore entries next, pruning last.

## Commit

feat(uninstall): apply the managed file plan

People need a safe way to back out of good-vibes, and planning alone does not
clean a repo. This removes only paths that still match what init or update
writes, asks before deleting an edit, and keeps person-written work.
