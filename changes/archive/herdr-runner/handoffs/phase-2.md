# Phase 2: Herdr runner

## Done

- Added `internal/runner` with `New` and `Wrap`. `New` requires `HERDR_ENV=1` and a parent pane, then probes
  `herdr agent list` so a broken CLI fails before the first task.
- A role's agent has a stable name from the run id (`gv-w-<hash>`, `gv-r1-<hash>`). A live agent is reused only
  when its kind and working directory match; otherwise the runner refuses to touch it.
- New agents get one `pane split --cwd <worktree> --no-focus` and one `agent start` with the adapter's
  interactive start arguments. A failed start closes the pane it made.
- Turns use `agent prompt --wait`, then read the agent state. `blocked` becomes `Result.Blocked`; `idle` and
  `done` succeed; `unknown` is an error. A previous turn that is still working or blocked is settled first.
- `ResumePending` never sends the prompt again. It returns blocked immediately, waits for working to settle, or
  starts a fresh agent when the pane is gone. Recent pane output is appended to the turn transcript.
- Tests drive every path through an injected command: pane creation, reuse, prompt arguments, blocked, resume,
  missing agent, foreign agent, unknown state, start failure, and stable names.

## Deviations

- `Options.Slug` was dropped. The run id already makes agent names unique, and errors name the role and agent.
- The transcript is a tail of the pane, not a byte-for-byte log. Herdr keeps the full pane; the run folder keeps
  the tail for each turn.
- Agent panes stay open when a run ends. They cost nothing and let a person read the last turn.

## Open issues

- A prompt rejected because the agent was already blocked returns an error, not a blocked result. Pending is not
  recorded, so the next resume settles the agent and sends the prompt. This avoids skipping a turn that never
  started.
- A timed-out prompt may still be running in the pane. The next resume sends the prompt again unless the turn
  had reported blocked first.

## Files touched

- `internal/runner/runner.go`
- `internal/runner/client.go`
- `internal/runner/runner_test.go`
- `changes/herdr-runner/design.md`

## Next-phase notes

- Orchestrate passes `Request.Role` and `Request.ResumePending`; the wrapper overwrites `Role` from the role it
  was built for.
- Pass `Stdout` for every turn: it receives the pane tail, which is the only transcript the runner writes.
