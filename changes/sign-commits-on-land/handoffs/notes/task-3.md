# Task 3: Docs for the sign option and commit status indicator

## Done

- `docs/concepts/orchestrated-runs.md` (`The landing screen`) now gives the header's exact shape,
  `branch  ·  N commit(s)  ·  per task  ·  unsigned`, and says when it reads `signed`.
- The section documents the `s` option's limits (unsigned branch, checkpoints to replay), the confirmation screen's
  keys (`enter`/`s` to sign, `b`/`esc` back), and that it signs at the grouping on screen, so `p` comes first.
- It records that signing removes the run worktree, releases the terminal for GPG/SSH prompts, keeps the signatures
  through a later `p`, and stays on the confirmation screen after an error for a retry or `b`.
- The recovery view note still says `s` stays bound to the stash while a blocker is on screen.

## Deviations

- Task 2 had already written most of this section while adding the screen. This task kept that pass, checked it against
  `internal/tui/land.go` and `internal/cli/land.go`, and tightened it: the header example, the signing screen's keys, the
  grouping rule, and the worktree removal were missing or vague.

## Open issues

- None.

## Next-phase notes

- `docs/concepts/orchestrated-runs.md` has almost no room left in its 1200-line budget, so fold or trim nearby prose
  before adding a line to it.
- `docs/reference/commands.md` sits exactly at its 600-line budget, so trim elsewhere when adding landing prose there.
- Run `go run ./cmd/good-vibes docs lint` after any further doc change. `go` may need
  `~/.local/share/mise/installs/go/1.27.4/bin` on `PATH`.
