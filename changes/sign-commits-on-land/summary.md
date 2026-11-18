---
slug: sign-commits-on-land
run: 20261118-214855-sign-commits-on-land
outcome: done
generated: 2026-11-18T22:10:46Z
---

# Run summary: sign-commits-on-land

## Outcome

- Status: done
- Branch: sign-commits-on-land
- Close-out: written
- Final verdict: agy@gemini-4-hydrogen-high approved (issues: 0)

## Totals

- Tasks: 3 of 3
- Phases: 1
- Checkpoints: 4
- Duration: 13m25s
- Cost: $0.16
- Fresh input tokens: 327842
- Cache read tokens: 8567046
- Cache write tokens: 0
- Output tokens: 68482

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 7509890 | $0.16 |
| gemini-4-hydrogen-medium | 1453480 | $— |

## Phases

### Phase 1: Add commit signing to the landing flow

Tasks:

- [x] Add `Signed` and `Sign` to `tui.LandOptions` and implement `landSession.sign` (removing any worktree before replay and preserving `s.signed` in `landSession.cycle`) in `internal/cli/land.go`, with tests in `internal/cli/land_test.go`.
- [x] Add the `signed`/`unsigned` status indicator, `LandSign` option (`s` in ready view), and signing confirmation/execution screen using `tea.Exec` in `internal/tui/land.go`, with tests in `internal/tui/land_test.go` covering signing, cancellation, errors, and recovery-view `s` isolation.
- [x] Docs: update `docs/concepts/orchestrated-runs.md` (`The landing screen` section) to document the sign option and commit status indicator.

Phase totals: 4 checkpoints, 12m39s, $0.16, 7459692 input / 50198 output / 7282522 cache read / 0 cache write tokens

Checkpoints: task-1, task-2, task-3, final Review fixes: 0 Integration checks: 0

#### Done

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

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Docs checked

- docs/concepts/implement-sessions.md — still true: covers single-session `implement` runs, the start screen, and harness adapters, leaving landing and commit signing to `docs/concepts/orchestrated-runs.md`. (agy@gemini-4-hydrogen-high)
- docs/guides/herdr.md — still true: covers Herdr setup, OSC progress reporting, the panel, and the agent wall without describing the landing screen or commit signing. (agy@gemini-4-hydrogen-high)
