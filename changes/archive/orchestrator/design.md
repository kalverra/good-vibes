# Design: Orchestrated implementation runs

## Context

By the end of milestone 3, `implement` prepares one interactive session for the next phase. The pieces a loop
needs exist: `change.Todo` parses and normalizes tasks, `change.LatestHandoff`, `harness` adapters with batch
mode and sessions, `orchestrate.Store` for run state, and `gitx` worktrees, snapshots, diffs, replay, and
`good-vibes commit`.

Nothing decides which mode to run, creates the worktree, re-reads the design between tasks, runs verify, calls
reviewers, or resumes. `change.branch_prefix` now has a reader in this change.

## Approach

### Modes and tiers

`orchestrate.Mode` is a worker role, a list of reviewer roles, and `max_rounds`. A role is `tier` or
`harness:tier`. Presets:

| Mode | Worker | Reviewers | Rounds |
|---|---|---|---|
| simple | mid | none (verify only) | 3 |
| balanced | mid | 1 top | 3 |
| intense | top | top, mid | 4 |
| extreme | top | top, mid, fast | 6 |

Tiers are abstract. `[harness.claude.tiers] mid = "sonnet"` maps them to models; an unmapped tier warns once
and the harness uses its own default. Reviewers inherit the worker harness unless a role names another, which
is how intense and extreme get different harnesses or models.

`[implement.modes.<name>]` extends one preset. `worker`, `reviewers`, and `max_rounds` replace the preset's
fields; an explicit empty `reviewers` list removes them. `implement.mode` makes orchestration the default;
`--mode` overrides it.

### Run setup

`orchestrate.Start` validates the change with `implement.Validate`, opens the run store, and creates the
worktree at `.good-vibes/worktrees/<slug>` on `<change.branch_prefix><slug>`. The worktree is the truth for
the run: `status` reads its change folder, and `design`/`done`/plain `implement` refuse while a run is
unfinished. The main change folder is copied into the worktree so an uncommitted proposal and design travel
with the run; uncommitted work outside that folder stays behind.

The run records its branch, worktree, base commit, position, sessions, and checkpoints in
`.good-vibes/runs/<id>/state.json`. `init` now writes `.good-vibes/` into `.gitignore`, and snapshots exclude
it, so run state never enters a checkpoint.

### The task loop

For each task:

1. Re-read `design.md` and match the task by normalized text. A changed text stops the run before anything
   else happens.
2. Run the worker in batch mode with the task, phase list, design, latest handoff, feedback, and the rules.
   The session is reused for the phase.
3. Reset forbidden actions: un-tick any box the worker ticked, and move a branch it moved back with
   `reset --mixed`, which keeps the working tree.
4. Run `implement.verify` commands in the worktree. A failure writes `feedback.md` and counts as a round.
5. Run reviewers in parallel on the diff since the last checkpoint. Each writes
   `review-t<task>-r<round>-<n>.md` with `verdict:` front matter and `blocker`/`nit` lines.
6. Blockers write one merged feedback file and send the task back. Nits are recorded for the handoff.
7. On approval, tick the box, snapshot `refs/good-vibes/<slug>/task-<n>`, and record the checkpoint. When
   `implement.commit` is `unsigned` or `sign`, replay the checkpoints as real commits immediately.

Reviewers are capability-limited by the prompt and enforced by the binary: after their turns it compares the
worktree tree with the tree before review, resets any change, and stops. `read-only` is therefore a policy the
binary enforces, not a harness flag; OpenCode cannot express it any other way.

### Phase end, stop, and resume

At a phase end the worker writes `handoffs/phase-<n>.md` and may correct the design where reality diverged.
The binary appends a run log (mode, checkpoints, verify, rounds, nits) and has reviewers check the handoff;
their notes are appended, not looped. The next phase clears worker and reviewer sessions.

A stop on `max_rounds`, a harness error, a call timeout, or `max_run_duration` saves `stopped` and a reason.
`--resume` reattaches the worktree, keeps the position and feedback, and gives the current task a fresh round
budget. `good-vibes commit` refuses while the run is running.

### Commands and observability

`implement` gains `--mode` and `--resume`. `--print` with a mode prints the resolved roles, rounds, and next
task without creating a run. Progress streams to the terminal; every worker and reviewer turn also writes a
transcript under `.good-vibes/runs/<id>/`. `status <slug>` shows the run id, mode, position, stop reason, and
worktree, and reads the design from the worktree while the run is unfinished.

There is no `internal/runner` package. Headless is the only runner, and the harness seam already owns process
startup; a second seam with one adapter would be a pass-through. Herdr adds a real runner seam in milestone 6.

## Risks

- A reviewer with edit permission can still run destructive shell commands. The tree check catches project
  file edits, not side effects outside the worktree.
- Only the change folder is copied into the worktree. Uncommitted source or docs edits in the main tree are
  absent, so a run should start from a clean tree apart from the change.
- There is no lock file. Two `implement --mode` processes could race on the same run; the state check blocks
  the common case, not a simultaneous start.
- A long diff goes into the reviewer prompt whole. Large changes should split before a run.
- Replay stamps commits with checkpoint times, so repeated commits are deterministic. A changed grouping still
  produces a new history by design.
- `max_rounds` counts verify failures and blockers together. A task that keeps failing verify uses the budget
  quickly; the stop message names the task and round.

## TODO

### Phase 1: Modes, tiers, and config

- [x] Add presets, role parsing, custom modes that extend a preset, and validation in `orchestrate`
- [x] Add `implement` config: mode, worker_harness, permissions, reviewer_session, commit, call_timeout, max_run_duration, verify, modes
- [x] Test presets, overrides, reviewers inheriting the worker harness, duplicates, and bad durations
- [x] Docs: none (user-facing docs land in phase 4)

### Phase 2: Run setup and main-tree guard

- [x] Add `orchestrate.Start` with worktree setup, change-folder copy, base capture, and run state
- [x] Refuse plain `implement`, `design`, and `done` while a run is unfinished
- [x] Make `status` read the worktree and show the run position and stop reason
- [x] Test setup, reuse, the stopped-run guard, and the status output
- [x] Docs: none (docs land in phase 4)

### Phase 3: Worker, verify, review, and resume

- [x] Add the per-task loop with worker prompts, design re-reads, and forbidden-action resets
- [x] Add verify execution, feedback, reviewer verdicts, parallel reviews, and checkpoint approval
- [x] Add phase-end handoffs with a run log and a reviewer check
- [x] Add stop reasons, resume, transcripts, and the commit materialization hook
- [x] Test approve, blocker-then-approve, nit-only, max rounds, verify failure, agent ticks/commits, reviewer edits, task text change, and resume
- [x] Docs: none (docs land in phase 4)

### Phase 4: Docs, dogfood, and close-out

- [x] Docs: add docs/concepts/orchestrated-runs.md and update the commands and config references
- [x] Docs: update the implement skill, README, and implement-sessions limits; regenerate docs/llms.txt
- [x] Run the full suite, lint, `check`, and `docs stale`
- [x] Dogfood a small change with `--mode balanced` through Claude Code and record what happened
- [x] Write the phase-4 handoff and finish with `good-vibes done orchestrator`
