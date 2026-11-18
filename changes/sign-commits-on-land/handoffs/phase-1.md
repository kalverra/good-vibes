# Phase 1: Phase 1: Add commit signing to the landing flow

## Done

### Task 1: Add `Signed` and `Sign` to `tui.LandOptions` and implement `landSession.sign` (removing any worktree before replay and preserving `s.signed` in `landSession.cycle`) in `internal/cli/land.go`, with tests in `internal/cli/land_test.go`.

- Added `Signed bool` and `Sign func(grouping string) (int, error)` to `tui.LandOptions`.
- `landSession` now carries `signed`, initialized to true when `implement.commit` is `sign`.
- `landSession.sign` rewrites the branch from checkpoints with `sign=true`, marks the session signed, saves the run, and
  prints `signed <branch> at <hash> (N <grouping> commit(s))`.
- `landSession.canSign` offers signing for checkpoint and unsigned runs with checkpoints, and never for sign-mode runs.
- `landSession.cycle` passes `s.signed` to `repo.Replay`, so changing grouping after signing keeps signatures.
- `landSession.options` wires `Signed` and `Sign` into the screen options.
- Tests in `internal/cli/land_test.go` cover deferred-run signing plus post-sign cycling, unsigned-run signing with
  worktree removal, and sign-mode runs arriving signed with no `Sign` hook. Tests generate a passphrase-free SSH key and
  configure `gpg.format=ssh` locally; they skip when `ssh-keygen` is missing.

### Task 2: Add the `signed`/`unsigned` status indicator, `LandSign` option (`s` in ready view), and signing confirmation/execution screen using `tea.Exec` in `internal/tui/land.go`, with tests in `internal/tui/land_test.go` covering signing, cancellation, errors, and recovery-view `s` isolation.

- The landing header now ends its branch metadata line with `signed` or `unsigned`, seeded from `LandOptions.Signed`.
- The ready view lists `Sign every commit` (`s`) only when `opts.Sign` is set, the branch is unsigned, and no problem is
  on screen; the recovery view keeps `s` for `LandStash`.
- `s` opens a signing screen that names the branch, commit count, and grouping and offers `Sign every commit`
  (`enter`/`s`) or `Back` (`b`/`esc`). Confirming sets `busy` and runs `opts.Sign(grouping)` through `tea.Exec` with a
  `signCommand` adapter, so GPG/SSH prompts get the terminal.
- A successful run returns to the ready view, sets `signed`, updates the commit count, hides the option, and leaves a
  `signed N commit(s) <grouping>` note. A failed run stays on the signing screen with the error and can be retried or
  left. A later `p` keeps the signed state the CLI already preserves in `landSession.cycle`.
- All landing screen tests now live in `internal/tui/land_test.go` (moved out of `tui_test.go`), plus new tests for the
  status header, signing success, back/cancel, retry after an error, and recovery-view `s` isolation.
- Updated `docs/concepts/orchestrated-runs.md`, `docs/reference/commands.md`, `docs/reference/config.md`, and
  `README.md` for the new key, status, and signing screen.

### Task 3: Docs: update `docs/concepts/orchestrated-runs.md` (`The landing screen` section) to document the sign option and commit status indicator.

- `docs/concepts/orchestrated-runs.md` (`The landing screen`) now gives the header's exact shape,
  `branch  ·  N commit(s)  ·  per task  ·  unsigned`, and says when it reads `signed`.
- The section documents the `s` option's limits (unsigned branch, checkpoints to replay), the confirmation screen's
  keys (`enter`/`s` to sign, `b`/`esc` back), and that it signs at the grouping on screen, so `p` comes first.
- It records that signing removes the run worktree, releases the terminal for GPG/SSH prompts, keeps the signatures
  through a later `p`, and stays on the confirmation screen after an error for a retry or `b`.
- The recovery view note still says `s` stays bound to the stash while a blocker is on screen.

## Deviations

### Task 3

- Task 2 had already written most of this section while adding the screen. This task kept that pass, checked it against
  `internal/tui/land.go` and `internal/cli/land.go`, and tightened it: the header example, the signing screen's keys, the
  grouping rule, and the worktree removal were missing or vague.

## Open issues

### Task 1

- The TUI does not show `Signed` or call `Sign` yet; that is task 2. Until then the landing screen ignores both fields.
- `assertSignedHistory` checks for a `gpgsig` header rather than verifying trust, since the test repo has no
  `gpg.ssh.allowedSignersFile`.

### Task 2

- `go test` cannot drive `tea.Exec` itself. The tests exercise the same seam the screen uses (`signRequest().Run()`) and
  feed `signDoneMsg` back through `Update`, so a break in Bubble Tea's exec callback wiring would not be caught here.
- The signing screen's grouping is fixed at the current `m.grouping`; the design does not offer a grouping change on that
  screen. Use `p` before `s` to change it.
- `signRequest` and `signOptions` are the test seams. Keep them when adding choices to the signing screen.

### Task 3

- None.

## Next-phase notes

### Task 1

- `landModel` needs `m.signed` seeded from `opts.Signed` and updated to true when `opts.Sign` succeeds, or the ready
  view will keep offering `Sign every commit` after a successful signing.
- `opts.Sign` returns the commit count for the grouping it was given, matching `Cycle`; on success update `m.signed`,
  `m.commits`, and the note.
- `Sign` stays non-nil for checkpoint runs after signing, because `canSign` only knows the config mode. The screen must
  gate on `m.signed` to hide the option, as designed.

### Task 2

- `opts.Sign` stays non-nil after a successful signing because the CLI's `canSign` only knows the config mode. The screen
  must keep gating on `m.signed`; do not gate on `opts.Sign != nil`.
- The success note is cleared by the next keypress, like every other note on the screen.
- Run `go test ./internal/tui/ ./internal/cli/` and `go run ./cmd/good-vibes docs lint` after any further screen change;
  `docs/reference/commands.md` sits exactly at its 600-line budget, so trim elsewhere when adding landing prose.

### Task 3

- `docs/concepts/orchestrated-runs.md` has almost no room left in its 1200-line budget, so fold or trim nearby prose
  before adding a line to it.
- `docs/reference/commands.md` sits exactly at its 600-line budget, so trim elsewhere when adding landing prose there.
- Run `go run ./cmd/good-vibes docs lint` after any further doc change. `go` may need
  `~/.local/share/mise/installs/go/1.27.4/bin` on `PATH`.

## Files touched

- `README.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `internal/cli/land.go`
- `internal/cli/land_test.go`
- `internal/tui/land.go`
- `internal/tui/land_test.go`
- `internal/tui/tui_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, task-3
- Verify: verify passed: docs 500ms; skipped: lint (no matching files), test (no matching files), mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
