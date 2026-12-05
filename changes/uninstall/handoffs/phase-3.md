# Phase 3: Phase 3: Strip blocks and ignore entries

## Done

### Task 3: Add `stripManagedBlock` beside `mergeAgentsBlock` and apply it to `AGENTS.md` and `CLAUDE.md`, removing a file left empty or with only its init heading and keeping one with a single marker; drop good-vibes ignore entries whose path is gone, their headers, and an empty `.gitignore`; test byte-identical round trips on a repo with its own `AGENTS.md`, `CLAUDE.md`, and `.gitignore`, and the `.good-vibes/` kept case.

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

### Task 4: Docs: add a "Remove good-vibes" section to `docs/guides/getting-started.md` after "Update an existing repo", and finish the `uninstall` paragraph in `docs/reference/commands.md` with blocks, ignore entries, runtime state, and trial folders; link it from the `skills remove` text in `docs/guides/agent-access.md`.

- Added a "Remove good-vibes" section to `docs/guides/getting-started.md` after "Update an existing repo". It covers the
  dry run, what counts as managed, block and ignore handling, kept person work and runtime state, the trial folder,
  the no-terminal and active-run rules, and a rerun.
- Finished the `uninstall` entry in `docs/reference/commands.md` with block stripping, ignore entries and section
  headers, runtime state, the trial folder, pruning, and the `git status` follow-up.
- Linked the new section from the `skills remove` text in `docs/guides/agent-access.md`, so stub removal points at repo
  removal.

## Deviations

### Task 3

- `stripManagedBlock` takes the init heading the caller knows (`# Agents` for `AGENTS.md`, empty for `CLAUDE.md`). The
  sibling `adopt-existing-repo` change does not define a `CLAUDE.md` heading, so a block-only `CLAUDE.md` is removed
  while one with any other text is kept. A person file ending in a blank line loses that extra line, because the
  pre-block separator and the file's own trailing blank line are indistinguishable after init appends.
- Ignore entries are re-checked for existence at apply time as well as plan time, so the "path exists after apply"
  rule holds even when another planned removal changed the tree.

### Task 4

None. The docs leave `--all` out because phase 4 adds the flag and owns its documentation.

## Open issues

### Task 3

- None.

### Task 4

- The plan already prints "pass --all to remove" beside `.good-vibes/`, but `--all` does not exist yet. Phase 4 should
  add the flag so that line is true, then document it.
- Phase 4 must extend the reference flag line, prose, and examples, plus the getting-started section, with `--all`:
  worktree unregistration, user skill stubs, user config and cache, outside-repo runs, and binary removal hints.

## Next-phase notes

### Task 3

- Phase 4 must move `.good-vibes/` from keep to remove and drop its ignore entry, since the entry now survives while
  the folder exists. Unregister stopped worktrees first so git bookkeeping stays clean.
- User-level stub removal should reuse the same managed marker rule as `skills remove`; this task only touched repo
  blocks and `.gitignore`.

### Task 4

- Keep the reference as the detailed list and the guide as the short path. The guide deliberately says "the config
  files" and "the agent files" instead of naming each path to stay under the code-span budget.
- The runtime-state paragraph is the anchor for `--all`: `.good-vibes/` and its trial folder are kept today and become
  removable under the flag.

## Files touched

- `docs/guides/agent-access.md`
- `docs/guides/getting-started.md`
- `docs/reference/commands.md`
- `internal/cli/init.go`
- `internal/cli/uninstall.go`
- `internal/cli/uninstall_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: gv-fix 300ms, markdown 0s, docs 200ms; skipped: lint (no matching files), test (no matching files), test-runs (no matching files), mod (no matching files), tidy (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
