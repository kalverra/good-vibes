# Task 3: Warn about managed-copy drift in `check`

## Done

- Added `check.Options.Version` and `check.Managed`, which runs `managed.Inspect` and returns one warning per non-current
  state: `managed-missing`, `managed-older`, `managed-newer`, `managed-differs`, and `managed-edited`.
- The `check` command calls it after either path, so the slug check, the full check, and `--fast` all report drift. An
  absent or current repo stays quiet.
- Each warning names the first file as its path, uses a singular or plural subject and verb, and lists up to five other
  files followed by a count. A test covers a full stale repo printing one line for nine skills and the `AGENTS.md` block.
- Tests cover every state from `check.Managed`, a quiet current and empty repo, the full command and `--fast`, and the
  single-change path.
- Updated the `check` short and long help, the `check` entry and prose in `docs/reference/commands.md`, the generated
  command table, and the "What runs when" section of `docs/guides/git-hooks.md`.

## Deviations

The commands reference was at its 785-line budget after the new prose, so its `budget.max_lines` rose to 792 and the
budget reason now names the check managed-copy warning. The behavior matches the design.

## Open issues

The warning lists repo-relative paths after the finding's first path. A stale copy under a copied harness folder appears
in the same state and counts as a skill, so the skill count can include harness copies.

## Next-phase notes

- Phase 2 still needs `update` run in this repo so its own copies are stamped; `internal/templates/lint_test.go` pins the
  old notice and must change in the same step.
- `implement` can call `check.Managed(check.Options{ProjectDir: dir, Version: c.app.Version})` and print each finding's
  message as a `note:` line on stderr before the plan or start screen.

## Commit

feat(check): warn on stale managed copies

A repo could carry skills and an AGENTS.md block from another release without any command saying so. Check now compares
those copies with the running binary and prints one warning per drift state in both the fast hook and the full check.
