# Phase 3 handoff: run agents through herdr-core

## Done

- `internal/runner/core.go` adds the desktop-app host behind the existing `host` interface:
  - `probe` checks `hc get <terminal> --json`.
  - `get` reads `hc get <name> --json`, treats a missing or `finished` terminal as not found, takes `Kind` from the
    `gv.harness` label, and maps an `error` status to an inspect-and-resume turn error.
  - `start` runs
    `hc run --bg --json --name <n> --cwd <worktree> --label gv.run=<id> --label gv.harness=<harness> -- <cmd.Bin> <args...>`,
    sends no task, and reads the terminal again so a startup dialog shows as blocked.
  - `prompt` runs `hc send --wait --json --timeout <s> <name> <text>` and follows `ended: false` replies with more
    `hc wait` check-ins. `not_started` reads the status: blocked is a blocked turn; anything else is an error naming the
    agent. An `error` status is an inspect-and-resume turn error.
  - `wait` uses the same timeout loop; `read` runs `hc read <name> --lines N`; JSON decode errors name the `hc` command.
- `internal/runner/runner.go` picks the core host for `TargetCore` and keeps the legacy host as the default. Setup
  errors now name the actual CLI (`herdr-core CLI (hc)` or `herdr CLI`). `Options.CoreCommand` injects `hc` for tests.
- `internal/runner/core_test.go` adds a fake `hc` covering start, live-agent resume, wrong harness and worktree, startup
  dialog, blocked during settle (including resume-pending), `not_started` with blocked and other statuses, blocked send
  refusal, `error`, timeout check-ins, finished-agent replacement, and transcript reads.
- `internal/orchestrate/run.go` reports the core runner as sub-agents and keeps the split direction only for the
  multiplexer. `internal/orchestrate/report_test.go` covers both targets.
- Docs: `docs/guides/herdr.md` now describes desktop-app agents as sub-agents, how to find them, blocking and resume,
  and the different lifetime from multiplexer panes. `docs/reference/config.md` says `herdr_split` applies only to the
  multiplexer. `docs/concepts/orchestrated-runs.md` was also corrected because its pane-only runner description was
  invalidated. `docs/llms.txt` was regenerated for the guide's new summary.
- Verification: `go test -count=1 ./...`, `golangci-lint run ./internal/runner/... ./internal/orchestrate/...`, and
  `good-vibes docs lint` all pass. A temporary end-to-end check against live `hc` used a scripted agent that reported
  status on its terminal; start, prompt, wait, and transcript read all worked. The temporary test and its terminal were
  removed.

## Deviations

- A blocked `hc send` refusal is returned as an error, not as `agentInfo{Status: blocked}`. The prompt never reached the
  agent, so reporting a blocked turn would set `Pending` for a turn that never started. The error names the agent and
  says to answer it and resume, and the resume sends the prompt again.
- `start` reads the terminal with `hc get` after `hc run`. The `hc run --bg --json` reply has no status, and the design
  needs a startup dialog to surface as blocked before the prompt.
- The setup report moved into `runnerReport` so the core and multiplexer wording is testable without starting a full
  run.
- The core probe error says `herdr-core CLI (hc)` instead of the legacy `herdr CLI`; the shared `New` path needed to
  name the CLI it actually probed.
- `docs/concepts/orchestrated-runs.md` changed although the task named only the guide and config reference. Leaving its
  pane-only runner paragraph would have made `docs/` describe the old system.

## Open issues

- Core agents are children of the run's terminal and end with it. A resume then starts fresh agents, matching a missing
  pane. The guide says so; no orphan cleanup is needed.
- There is no automated live-`hc` integration test. The checked-in tests use the fake `hc`; the live check was manual
  because it needs a running desktop app and a real terminal.
- `Options.ParentPane`, `Options.Split`, and `agentInfo.Pane` remain legacy-only. The core host ignores the first two;
  `Pane` now carries the terminal address but nothing depends on it. `orchestrate` still passes `Split` to the runner,
  which is harmless.
- A blocked send refusal stops the run through the normal error path rather than `orchestrate.stopBlocked`, so the stop
  reason differs in wording and `Pending` stays clear. The resume re-prompts, which is the correct behavior for a prompt
  that never went in.
- The desktop-app status badge clears when good-vibes exits, including after `blocked` and `done`; the app's transition
  note is what remains. The guide states this.

## Files touched

- `internal/runner/core.go` (new)
- `internal/runner/core_test.go` (new)
- `internal/runner/runner.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/report_test.go` (new)
- `docs/guides/herdr.md`
- `docs/reference/config.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/llms.txt` (regenerated index)
- `changes/herdr-app/design.md` (Phase checkboxes, owned by the binary)

## Next-phase notes

- This is the last phase of the change; the work is ready for close-out.
- The close-out should mention the live `hc` check, the blocked-refusal error behavior, and that `herdr_split` now
  applies only to the multiplexer.
- If the desktop app's `hc` JSON changes, the decode errors name the failing command and the seam is
  `internal/runner/core.go`.

## Run log

- Mode: balanced
- Checkpoints: task-11, task-12, task-13, task-14
- Verify: passed
- Rounds used: 1 of 3
- Nits:
  - phase 3, task 11: the stop reason from a refused send names the agent twice — "prompt worker in gv-w-…: agent gv-w-…
    is blocked;

## Reviewer check

- Reviewer 1 (opencode:top): approved
  - nit: the run log's nit entry for task 11 is truncated mid-quote ("…agent gv-w-… is blocked;") — the recorded nit
