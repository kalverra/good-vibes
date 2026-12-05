# Task 4 notes

## Done

- Added a "Remove good-vibes" section to `docs/guides/getting-started.md` after "Update an existing repo". It covers the
  dry run, what counts as managed, block and ignore handling, kept person work and runtime state, the trial folder,
  the no-terminal and active-run rules, and a rerun.
- Finished the `uninstall` entry in `docs/reference/commands.md` with block stripping, ignore entries and section
  headers, runtime state, the trial folder, pruning, and the `git status` follow-up.
- Linked the new section from the `skills remove` text in `docs/guides/agent-access.md`, so stub removal points at repo
  removal.

## Deviations

None. The docs leave `--all` out because phase 4 adds the flag and owns its documentation.

## Open issues

- The plan already prints "pass --all to remove" beside `.good-vibes/`, but `--all` does not exist yet. Phase 4 should
  add the flag so that line is true, then document it.
- Phase 4 must extend the reference flag line, prose, and examples, plus the getting-started section, with `--all`:
  worktree unregistration, user skill stubs, user config and cache, outside-repo runs, and binary removal hints.

## Next-phase notes

- Keep the reference as the detailed list and the guide as the short path. The guide deliberately says "the config
  files" and "the agent files" instead of naming each path to stay under the code-span budget.
- The runtime-state paragraph is the anchor for `--all`: `.good-vibes/` and its trial folder are kept today and become
  removable under the flag.

## Commit

docs: document uninstalling good-vibes

People need a clear way back out after trying good-vibes. The guide now walks
the plan and what it keeps, the reference explains blocks, ignore entries, and
runtime state, and stub removal points at repo removal.
