# Task 3 notes

## Done

- Added `stripManagedBlock` beside `mergeAgentsBlock`. It removes the marker range and the one blank line init added
  before it, reports whether only the init heading is left, and keeps a file with one marker untouched.
- `applyUninstall` now strips `kindBlock` items from `AGENTS.md` and `CLAUDE.md`. A file left empty or with only the
  `# Agents` heading is removed, a file with person text is rewritten, and a single-marker file keeps its error note
  in the plan without any write.
- `applyUninstall` now drops good-vibes ignore entries whose covered path is gone, removes a header when all its
  entries are gone, drops the blank line before that header, and removes an empty `.gitignore`. Entries still covering
  a kept path, such as `.good-vibes/`, stay.
- Round-trip tests now expect an empty tree after `uninstall --yes`. New tests cover byte-identical `AGENTS.md`,
  `CLAUDE.md`, and `.gitignore` restoration, block-only file removal, single-marker keep, and the `.good-vibes/` kept
  case where its section survives and the rumdl section goes.

## Deviations

- `stripManagedBlock` takes the init heading the caller knows (`# Agents` for `AGENTS.md`, empty for `CLAUDE.md`). The
  sibling `adopt-existing-repo` change does not define a `CLAUDE.md` heading, so a block-only `CLAUDE.md` is removed
  while one with any other text is kept. A person file ending in a blank line loses that extra line, because the
  pre-block separator and the file's own trailing blank line are indistinguishable after init appends.
- Ignore entries are re-checked for existence at apply time as well as plan time, so the "path exists after apply"
  rule holds even when another planned removal changed the tree.

## Open issues

- None.

## Next-phase notes

- Phase 4 must move `.good-vibes/` from keep to remove and drop its ignore entry, since the entry now survives while
  the folder exists. Unregister stopped worktrees first so git bookkeeping stays clean.
- User-level stub removal should reuse the same managed marker rule as `skills remove`; this task only touched repo
  blocks and `.gitignore`.

## Commit

feat(uninstall): strip blocks and ignore entries

Uninstall left `AGENTS.md` and the good-vibes `.gitignore` sections behind,
so a cleaned repo still carried traces of setup. This strips the managed block
while preserving person text and drops only ignore entries whose path is gone.
