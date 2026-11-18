# Task 1: Session-side signing state and replay

## Done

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

## Deviations

None.

## Open issues

- The TUI does not show `Signed` or call `Sign` yet; that is task 2. Until then the landing screen ignores both fields.
- `assertSignedHistory` checks for a `gpgsig` header rather than verifying trust, since the test repo has no
  `gpg.ssh.allowedSignersFile`.

## Next-phase notes

- `landModel` needs `m.signed` seeded from `opts.Signed` and updated to true when `opts.Sign` succeeds, or the ready
  view will keep offering `Sign every commit` after a successful signing.
- `opts.Sign` returns the commit count for the grouping it was given, matching `Cycle`; on success update `m.signed`,
  `m.commits`, and the note.
- `Sign` stays non-nil for checkpoint runs after signing, because `canSign` only knows the config mode. The screen must
  gate on `m.signed` to hide the option, as designed.
