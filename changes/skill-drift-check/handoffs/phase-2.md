# Phase 2: Phase 2: Report drift in check and implement

## Done

### Task 3: Add `check.Options.Version` and `check.Managed`, run it in both `check` paths including `--fast`, and print one `managed-*` warning per state. Docs: update the `check` entry in `docs/reference/commands.md` and the hooks section of `docs/guides/git-hooks.md`.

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

### Task 4: Print the same lines as `note:` from `implement` before the plan or start screen. Run `update` in this repo so its copies are stamped. Docs: update `docs/concepts/implement-sessions.md`.

- `implement` calls `check.Managed` before it prints the plan or opens the start screen, and prints each finding to
  stderr as `note: managed-<state>: <message>`.
- A test covers `implement --print` on a stale repo: it prints the note and still writes the plan.
- `update` now stamps a matching copy that has no stamp, so this repo's skills and `AGENTS.md` block are stamped.
  Running `update` here wrote `<!-- good-vibes dev -->` to every skill and `dev` in the `AGENTS.md` notice.
- `docs/concepts/implement-sessions.md` describes the note. The update docs and the design risk now say that an
  unstamped matching copy gains a stamp once.

## Deviations

### Task 3

The commands reference was at its 785-line budget after the new prose, so its `budget.max_lines` rose to 792 and the
budget reason now names the check managed-copy warning. The behavior matches the design.

### Task 4

Task 1 left a matching unstamped copy alone, so `update` reported `unchanged` for every copy in this repo and nothing
got stamped. The task asked for stamped copies, so `update` now writes a stamp when the body matches but no stamp
exists. An existing stamp still stays on an unchanged body, so a new release does not touch all nine files. The
`TestUpdateLeavesMatchingUnstampedCopiesAlone` test became `TestUpdateStampsMatchingUnstampedCopies`, and the design's
risk and verification sections were corrected to match.

`docs/reference/commands.md` grew by one body line after the update prose, so its budget rose from 792 to 793 and the
reason now names the unstamped-copy stamp.

## Open issues

### Task 3

The warning lists repo-relative paths after the finding's first path. A stale copy under a copied harness folder appears
in the same state and counts as a skill, so the skill count can include harness copies.

### Task 4

The repo's own stamps say `dev` because `go run` builds without a release version. A later binary leaves those stamps
alone while the text matches, so they stay `dev` until a release changes the skill or block text.

## Next-phase notes

### Task 3

- Phase 2 still needs `update` run in this repo so its own copies are stamped; `internal/templates/lint_test.go` pins the
  old notice and must change in the same step.
- `implement` can call `check.Managed(check.Options{ProjectDir: dir, Version: c.app.Version})` and print each finding's
  message as a `note:` line on stderr before the plan or start screen.

### Task 4

None: this is the last task in the change. Closing needs the close-out; the repo copies already report current under
`check`.

## Files touched

- `.agents/skills/gv-analyze/SKILL.md`
- `.agents/skills/gv-areas/SKILL.md`
- `.agents/skills/gv-close/SKILL.md`
- `.agents/skills/gv-configure/SKILL.md`
- `.agents/skills/gv-design/SKILL.md`
- `.agents/skills/gv-docs-prune/SKILL.md`
- `.agents/skills/gv-docs/SKILL.md`
- `.agents/skills/gv-implement/SKILL.md`
- `.agents/skills/gv-propose/SKILL.md`
- `AGENTS.md`
- `docs/concepts/implement-sessions.md`
- `docs/guides/agent-access.md`
- `docs/guides/git-hooks.md`
- `docs/reference/commands.md`
- `internal/check/check.go`
- `internal/check/check_test.go`
- `internal/cli/check.go`
- `internal/cli/cli_test.go`
- `internal/cli/implement.go`
- `internal/cli/implement_test.go`
- `internal/cli/init.go`
- `internal/cli/update_test.go`
- `internal/managed/managed.go`
- `internal/templates/lint_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: gv-fix 300ms, lint 2.3s, markdown 0s, test 1m6.2s, test-runs 1m18.5s, tidy 0s, docs 300ms; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
