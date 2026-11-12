---
slug: faster-agent-switches
run: 20261112-010853-faster-agent-switches
outcome: done
generated: 2026-11-12T01:51:24Z
---

# Run summary: faster-agent-switches

## Outcome

- Status: done
- Branch: faster-agent-switches
- Final verdict: claude@claude-opus-5-5 approved (issues: 0)

## Totals

- Tasks: 5 of 5
- Phases: 2
- Checkpoints: 6
- Duration: 36m56s
- Cost: $0.74
- Fresh input tokens: 891373
- Cache read tokens: 34676300
- Cache write tokens: 0
- Output tokens: 219019

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 35786692 | $0.74 |

## Phases

### Phase 1: Settle on the harness's own turn-end record

Tasks:

- [x] Add `harness.TurnEnder` and an OpenCode implementation that confirms a turn from its `idle` record and final `finish: stop` after the prompt time. Teach `settleGuard` a per-agent confirmer and the 2s confirmed window, with the 15s window as fallback, and register the confirmer from `roleAdapter` before each prompt. Test the guard's windows, wakes, processes, and blocked states with fakes, and the OpenCode confirmer against fixture exports. Docs: the settle paragraph in `docs/concepts/orchestrated-runs.md`.
- [x] Add the Claude Code confirmer from the pinned session log's `end_turn` entry, and add Claude's self-wake tools to the disallowed list in the orchestrated start command. Test against a fixture log captured from a real session. Docs: the per-harness table in `docs/concepts/orchestrated-runs.md`.

Phase totals: 2 checkpoints, 13m47s, $0.28, 11925544 input / 79448 output / 11551760 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `harness.TurnEnder` and an OpenCode implementation that confirms a turn from its `idle` record and final `finish: stop` after the prompt time. Teach `settleGuard` a per-agent confirmer and the 2s confirmed window, with the 15s window as fallback, and register the confirmer from `roleAdapter` before each prompt. Test the guard's windows, wakes, processes, and blocked states with fakes, and the OpenCode confirmer against fixture exports. Docs: the settle paragraph in `docs/concepts/orchestrated-runs.md`.

- Added `harness.TurnEnder` and an OpenCode implementation that confirms a turn from the newest exported session: an
  `idle` message after the prompt time with `outcome: succeeded`, after an assistant message with `finish: stop`.
- Shared OpenCode's session lookup between `SessionUsage` and `TurnEnded`, and read both the older nested `info` export
  shape and the newer top-level shape.
- Taught `settleGuard` a per-agent confirmer, a 2s confirmed window, and the 15s fallback. A wake restarts the settle,
  new processes hold the turn in either window, and blocked returns at once. A record read error warns once and leaves
  that agent on the fallback window for the run.
- Registered the confirmer from `roleAdapter` before each prompt with the agent name, worktree, session pin, and send
  time.
- Tested the guard with fake hosts, confirmer, and process tables; tested registration through `roleAdapter`; tested the
  OpenCode confirmer against fixture exports.
- Added the settle paragraph to `docs/concepts/orchestrated-runs.md` and corrected the related Herdr guide section.

### Task 2: Add the Claude Code confirmer from the pinned session log's `end_turn` entry, and add Claude's self-wake tools to the disallowed list in the orchestrated start command. Test against a fixture log captured from a real session. Docs: the per-harness table in `docs/concepts/orchestrated-runs.md`.

- Added `claudeAdapter.TurnEnded`, which reads the pinned session log and confirms a turn only when the newest
  assistant or user entry after the prompt time is an assistant message with `stop_reason: end_turn`.
- Orchestrated `claude` starts now pass `--disallowedTools` for `CronCreate`, `CronDelete`, `CronList`, `Monitor`, and
  `ScheduleWakeup`, so an `end_turn` record is final.
- Added a fixture derived from a real Claude Code session log and tests for a confirming `end_turn`, a later `user`
  entry, a later `tool_use`, no entry after the prompt, and a missing or empty pin.
- Replaced the OpenCode-only settle sentence in `docs/concepts/orchestrated-runs.md` with a per-harness table and
  corrected the design's Claude row to say "newest conversational entry".

### Phase 2: Warm the next agent during verify

Tasks:

- [x] Add `Runner.Warm` and `Runner.Close`: a spare per role under the alternate name with `gv.warm=1`, adoption in `ensure` when harness, model, permissions, and start command match, background stop of the old agent, mismatch discard, a blocked spare reported as an unprompted block, and a startup sweep of leftover spares in `New`. Test each path with a fake `hc`.
- [x] Have the lane warm the next fresh worker after a settled worker turn, using the current lineup within a phase and the next phase's roster lineup at a phase's last task, and warm task-cadence reviewers the same way. Call `Close` on every way a run ends. Test with a fake warmer: warm points, fix rounds, the final gate, and stop paths. Docs: the runners section of `docs/concepts/orchestrated-runs.md`.
- [x] Hide `gv.warm=1` agents from the panel's role pills and note the spare pane in `docs/guides/herdr.md`. Validate with `herdr-app check internal/herdr/mod`.

Phase totals: 4 checkpoints, 23m9s, $0.46, 23642129 input / 139571 output / 23124540 cache read / 0 cache write tokens

Checkpoints: task-3, task-4, task-5, final Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add `Runner.Warm` and `Runner.Close`: a spare per role under the alternate name with `gv.warm=1`, adoption in `ensure` when harness, model, permissions, and start command match, background stop of the old agent, mismatch discard, a blocked spare reported as an unprompted block, and a startup sweep of leftover spares in `New`. Test each path with a fake `hc`.

- `Runner.Warm` starts one background spare per role under the role's alternate `-b` name, labeled `gv.warm=1`, bounded by the ready start limit and never failing the run.
- `roleAdapter.ensure` adopts a ready spare when harness, model, permissions, and the `Starter` command match, takes its pin, sets a fresh session token, resets the usage baseline, clears `gv.warm`, and stops the old agent in the background.
- A mismatched or failed spare is discarded and the turn starts fresh as before; a blocked spare is adopted and returns an unprompted block.
- `Runner.Close` cancels starts in flight and stops every spare; `runner.New` sweeps `hc ls --label gv.run=<id> --label gv.warm=1` and stops what a crash left behind.
- `fakeHC` now answers `ls` and `label`, tracks terminal labels, and can hold a `run` so the "awaited, not duplicated" path is tested.

### Task 4: Have the lane warm the next fresh worker after a settled worker turn, using the current lineup within a phase and the next phase's roster lineup at a phase's last task, and warm task-cadence reviewers the same way. Call `Close` on every way a run ends. Test with a fake warmer: warm points, fix rounds, the final gate, and stop paths. Docs: the runners section of `docs/concepts/orchestrated-runs.md`.

- The lane warms the next fresh worker after every settled, unblocked task turn. A later real task in the phase uses the
  current lineup; a phase's last real task uses the next sequential phase's roster lineup and phase role name.
- It warms task-cadence reviewers when the next review starts a new reviewer conversation, and a fix round that reuses a
  live reviewer conversation warms nothing.
- `orchestrate` now has the design's `warmer` seam, implemented by `*runner.Runner` in production, with a test-only
  `SetWarmer` hook. `Start` registers each lane's runner and defers `Close` with a fresh 15s context on every return
  path.
- Tests cover in-phase warm, the next phase's roster model, a `Docs: none` skip, a fix round that keeps the live worker,
  nothing before the final gate, and close on finish, a blocked stop, and context cancel.
- Docs: the runner warm-ahead paragraph in `docs/concepts/orchestrated-runs.md`.

### Task 5: Hide `gv.warm=1` agents from the panel's role pills and note the spare pane in `docs/guides/herdr.md`. Validate with `herdr-app check internal/herdr/mod`.

- `matchTerminal` in `internal/herdr/mod/panel.js` now skips a terminal labeled `gv.warm=1`, so the panel joins a role
  only to its live agent. Agent pills and the blocked-agent banner therefore never bind to a spare.
- `docs/guides/herdr.md` names the spare's alternate `-b` name, its `gv.warm=1` label, its temporary pane in the wall,
  and the label clearing on adoption.
- The mod check passes; `good-vibes docs lint` passes.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none
