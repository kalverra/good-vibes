# Design: Add a final gate to orchestrated runs

## Context

- `internal/orchestrate/run.go`: `runner.loop` walks phases and calls `runner.finish()` in three places: when the saved
  phase is gone from the design, after the last phase's `endPhase`, and from `runGroup` in `group.go` when a group is
  the last phase. `finish` marks the run `Done`, removes the worktree under `implement.commit = "unsigned"|"sign"`, and
  sends `EventDone`. Nothing runs between the last handoff and `Done`.
- `internal/orchestrate/integrate.go`: `integrateGroup` is the closest model for the gate. It runs worker → verify →
  reviewers on the run worktree in a round loop, keeps its problem in `GroupState.Problem` so a resume continues it,
  gets a fresh round budget on resume, and writes an `integrate-<group>` checkpoint when approved. The gate reuses
  `lane.workerAttempt`, `lane.verifyAttempt`, `lane.failAttempt`, and `lane.review` the same way.
- `internal/orchestrate/lane.go`: `runVerify` always runs `Implement.Verify`; the gate needs other commands. `verify()`
  already takes a command list. `review` diffs the worktree against a base, renders `reviewer.md`, and checks that
  reviewers left the tree unchanged. `checkpointHandoff` re-snapshots the last checkpoint so files written after it
  reach the branch. `endPhase` appends the binary's `## Run log` to each handoff.
- `internal/orchestrate/state.go`: `Run` embeds the sequential `Cursor`. `RunSettings` holds the config a resume keeps.
  `Checkpoint` carries phase, task, duration, cost, and tokens. `Run.Nits` collects non-blocking notes.
- `internal/orchestrate/commit.go`: `CommitPlans` groups checkpoints by phase and rejects a checkpoint whose phase is
  lower than the one before it.
- `internal/orchestrate/prompts/`: embedded `reviewer.md`, `handoff-reviewer.md`, and `integration.md` templates.
  `implement.prompts.*` overrides them per role.
- `internal/config/config.go`: `ImplementConfig` and `ProfileConfig`. A profile overlays the plain `[implement]` keys
  one by one. `defaults.toml` documents every key.
- `internal/cli/implement.go`: `runOrchestrated` calls `orchestrate.Start` and returns its error. The dashboard holds
  its final frame until a key is pressed, then the CLI returns. `chooseStart`/`chooseResume` build the start screen
  selection; `--print` writes the plan and roster.
- `internal/cli/commit.go`: `replayRun` removes the worktree, replays checkpoints onto the branch, then calls
  `gitx.Repo.MergeBranch` or `Checkout`. `MergeBranch` tries `--ff-only`, then `merge --no-edit`, and leaves a
  conflicted merge in the main tree when that fails.
- `setup` copies the main tree's `changes/<slug>/` into the worktree without committing it. The main tree keeps its
  copy, usually untracked. The branch's first checkpoint adds those paths, so `git merge` refuses with "untracked
  working tree files would be overwritten".
- `internal/tui/form.go`: `roleForm` is the start screen. Its roster has one row per phase; `tab` moves between rows.

## Approach

### Config

A new `[implement.final]` table, also allowed under each profile as `[implement.profiles.<name>.final]`:

```toml
[implement.final]
verify = ["go test -race ./..."]  # empty: no final verify
worker = ""                       # empty: the last phase's worker
reviewers = []                    # empty: no final review
max_rounds = 0                    # 0: implement.max_rounds
land = "ask"                      # ask | merge | checkout | none
```

`config.FinalConfig` holds these keys. `ImplementConfig.Final` and `ProfileConfig.Final` both use it, and the profile
overlay merges it key by key like the other profile keys. Validation: `land` must be one of the four values, and
`max_rounds` must be at least 0. Role strings use the same rules as `implement.worker` and `implement.reviewers`.

The gate is on when `final.verify` or `final.reviewers` is non-empty. With both empty, the run skips the gate. It still
writes the summary and applies `land`, both described below. `final.worker` alone does nothing: there is no failure to
send it.

Two new prompt overrides go in `implement.prompts`: `final_worker` and `final_reviewer`.

### Roles and run state

`orchestrate.FinalRoles{Worker Role; Reviewers []Role; MaxRounds int}` is resolved by
`ResolveFinalRoles(cfg, last Roles)`. An empty worker inherits the last phase's worker, and reviewers inherit the final
worker's harness. The resolved roles go in a new field, `Run.Final *FinalLineup`, at run start, so a resume uses the
same agents. `RunSettings` gains `FinalVerify []string` and `Land string` so a resume keeps the commands and the landing
choice even when config has changed.

The gate's position is a new `Run.Gate *GateState`:

```go
type GateState struct {
    Stage    string   `json:"stage"`    // verify | fix | review | approved
    Round    int      `json:"round"`
    Verify   string   `json:"verify,omitempty"`   // last failed final verify output
    Blockers []string `json:"blockers,omitempty"` // last review's blockers
    Verdicts []GateVerdict `json:"verdicts,omitempty"` // reviewer, approved, blocker and nit counts
}
```

The loop sets `Run.Gate = &GateState{Stage: "verify"}` and saves right after the last phase's `endPhase`. At the top of
`loop`, a run with `Gate != nil` goes straight to the gate, so a resume never repeats the last handoff. A resume resets
`Gate.Round` to 0, which gives a fresh budget the way integration does, and keeps `Stage`, `Verify`, and `Blockers`.

### The gate

The three `finish()` call sites become one `runner.complete(ctx)`, which runs `finalGate`, then `writeSummary`, then
`finish`. `finalGate` runs on the sequential lane (`r.lane()`), with adapters for the final roles swapped in the same
way `useLastGroupLineup` swaps a group's lineup:

1. **Verify.** Run `final.verify` through a `verifyAttempt` variant that takes the command list. The log is
   `verify-final-r<n>.log`. If it passes, go to review. If it fails, save the output in `Gate.Verify`, set the stage to
   `fix`, and continue.
2. **Fix.** The final worker gets `prompts/final-worker.md` with the failed output or the review blockers, every phase
   handoff, and the proposal and design on the first turn of its conversation. It uses the `workerAttempt` rules: no
   ticks, no commits. Then step 1 runs again. Each fix counts as one round, and running out of rounds stops the run with
   `max rounds (N) reached in the final gate`.
3. **Review.** When `final.reviewers` is empty, skip to approval. Otherwise each reviewer gets
   `prompts/final-reviewer.md` with the proposal, design, every handoff, review context, the final verify output, and
   the diff since `Run.Base`. The tests-and-docs skip rule does not apply here. The prompt asks whether the change as a
   whole meets the proposal's goals and calls out problems that cross phases. A verdict uses the existing verdict file
   and parser. Any blocker stores the blockers, sets the stage to `fix`, and loops. Nits go to `Run.Nits` with a
   `final review:` prefix.
4. **Approve.** If any fix round ran, write a checkpoint named `final`. Its `Phase` is the last phase, its `Task` is 0,
   and `Final: true` is set. Set the stage to `approved` and save.

Large diffs: the full diff since base is written to `.good-vibes/runs/<id>/final.diff` inside the worktree. The prompt
inlines it up to 200 KB. Above that, it inlines `git diff --stat` and points at the file. The review's tree check covers
the diff file, the same way it covers the verdict file.

Rejected: running the final checks as one more phase in the design. A phase needs tasks, ticks boxes, writes a handoff,
and would land in the roster as work. The gate has none of those.

`CommitPlans` gives a `Final` checkpoint its own commit, `Final gate fixes for <slug>`, under `--per task` and
`--per phase`. Under `--per squash` it folds into the single commit. It never breaks the phase-order check, because it
files under the last phase.

### Run summary

`orchestrate.BuildSummary(run *Run, todo *change.Todo, handoffs map[int]string) string` is a pure function that renders
`changes/<slug>/summary.md`. Its front matter is `slug`, `run`, `outcome`, and `generated`. It has these sections:

- **Outcome**: done or stopped, the final verdict per reviewer, and the branch.
- **Totals**: tasks, phases, checkpoints, duration, cost (`$—` when no harness reported any), and input, output, and
  cache tokens. Every number is summed from `run.Checkpoints`.
- **Phases**: one subsection per phase with its task list, the phase totals, its review fix and integration checkpoints
  (counted by name), and the `## Done` section of that phase's handoff, copied as written. A missing handoff or section
  says so.
- **Final gate**: rounds used, the final verify result, and the blockers still open. The gate state keeps the last
  review's open blockers, not a count of the blockers a fix round resolved, so an approved run reports none open.
- **Open nits**: `run.Nits`, grouped by prefix.

The summary comes only from the run state and the handoff files, so the same run always produces the same file. A
`## Done` extractor in `internal/change` reads a handoff section by heading. `writeSummary` writes the file in the run
worktree, re-snapshots the last checkpoint with the same method `checkpointHandoff` uses so the file lands with the
branch, and copies it to `.good-vibes/runs/<id>/summary.md`. A run that stops in the gate also writes the summary (to
the run folder only) with outcome `stopped` and the open blockers. The change validator accepts `summary.md` in a change
folder and does not lint its sections.

The CLI prints the summary after `Start` returns, once the dashboard has exited or the plain stream has ended.
`status <slug>` prints the gate stage and the summary path. The close skill's first step adds `summary.md` to the files
it reads.

### Landing

The landing logic moves out of `replayRun` into `cli.land(run, mode)`, which both `commit` and the end of `implement`
call.

After `Start` returns a done run, `runOrchestrated` reads `Settings.Land`:

- `merge` / `checkout`: run `land` with that mode.
- `ask`: on a terminal, prompt `Land <branch>? [m]erge / [c]heckout / [l]ater`. Without a terminal, or on `l`, print the
  `commit` command.
- `none`: print the `commit` command, as today.

A stopped run never lands automatically.

Change folder files in the main tree: at run start, `setup` records each copied file's blob hash in a new
`Run.ChangeCopy map[string]string`, keyed by repo-relative path, using `git hash-object`. Before a merge,
`gitx.Repo.LandBlockers(branch)` lists main-tree paths that would stop the merge: untracked files the branch adds, and
modified tracked files the branch changes. For each one:

- It matches when its hash equals the start copy in `ChangeCopy` or the branch's blob. A matching file is moved to
  `.good-vibes/runs/<id>/main-backup/` before the merge, not deleted.
- When any file does not match, the merge stops before it starts. The error names those files and says the person's own
  edits would be lost.

`MergeBranch` runs `git merge --abort` when a non-fast-forward merge conflicts, then returns the conflicted paths, so
the main tree is never left half merged. A conflict prints the files and suggests `commit --checkout`.

A run under `commit = "unsigned"|"sign"` already has real commits on the branch. `land` skips the replay for it and only
merges or checks out.

`commit` warns, but still proceeds, when the run stopped inside the gate: `final gate has not approved this run`.

### Start screen and print

When the gate is on, the roster gains one last row, `Final gate`, with the final worker and reviewers. It is edited the
same way as a phase row, and `A` does not copy into it. `--print` prints the final lineup, the final verify commands,
and `land`; `status` keeps its landing command for a done run. A resume shows the saved final lineup.

## Verification

Unit tests, `golangci-lint run ./...`, and `good-vibes docs lint` pass. Behavior to cover with fake harnesses in
`run_test.go` and the CLI tests:

- With no `[implement.final]` keys, a run ends in the same state with the same checkpoints as before, plus a
  `summary.md`.
- Final verify fails once, the final worker fixes it, verify passes, and the run writes a `final` checkpoint.
  `commit --per phase` puts it in its own commit.
- Final verify passes and there are no final reviewers: the run approves with no worker turn and no `final` checkpoint.
- A final reviewer blocker sends work to the final worker, verify runs again, the reviewer approves on round 2, and the
  nits are in `Run.Nits`.
- Running out of rounds stops the run with the gate reason. A resume starts at the saved stage with the saved feedback
  and does not redo the last handoff or any phase.
- A crash between the last `endPhase` and the gate start resumes into the gate.
- A run whose last phase is a parallel group reaches the gate after the combined verify.
- The final worker ticks a box or commits: the binary resets it and warns, as in a task.
- A final reviewer edits a file: the run resets it and stops.
- The diff is over 200 KB: the prompt carries the stat and the file path, not the inlined diff.
- `BuildSummary` golden test: a fixed run, and a run with lanes, fix checkpoints, missing handoffs, no cost reported,
  and a stopped gate. The same input gives the same bytes.
- Landing: an untracked main-tree change folder that matches the start copy merges cleanly and leaves a backup. One
  edited by hand stops with the file named. A diverged main branch that conflicts aborts the merge and leaves the main
  tree clean.
- `land = "ask"` with no terminal prints the command and does not merge. `land = "merge"` merges after an approved run
  and does nothing after a stopped one.
- A profile's `final.reviewers` overrides the plain value, and its omitted `final.verify` keeps the plain value.
- E2E dogfood: run this repo's own change with `final.verify = ["go test -race ./..."]` and one final reviewer, and
  confirm the summary and `land = "ask"`.

## Risks

- **Whole-change diffs can be large.** A reviewer may ignore part of it or run out of context. The 200 KB cap keeps the
  prompt bounded. We would notice reviewers approving without citing files; the tuning knob is the cap or a per-file
  stat.
- **Slow final verify hides a hang.** `call_timeout` bounds agent turns, not verify. A stuck `-race` suite stalls the
  run until `max_run_duration`. The verify log shows the last output, so the stall is visible.
- **The final worker can undo earlier phases.** It sees the whole tree. The final reviewers see the full diff since
  base, so a regression shows there. The `final` checkpoint is one separate commit, so a person can revert it alone.
- **Backup move surprises.** A person may not expect their main-tree change folder to move. The landing message prints
  the backup path, and files are moved, never deleted.
- **Summary drifts from the handoff format.** The `## Done` extractor depends on a heading the worker writes. A missing
  section is reported in the summary, not treated as an error, so drift shows up as "no Done section" lines.
- **Status loses the run after its worktree goes away.** `status` reads a finished run through its worktree. A
  real-commit run removes the worktree when it finishes, and landing removes it too, so the gate stage and summary path
  lines may stop appearing. The summary file itself stays in the change folder.
- **Resume state from older runs.** A run saved before this change has no `Gate`, `Final`, or `ChangeCopy`. It finishes
  as before. When a person enables the gate later, it resolves final roles from the current config. Landing without
  `ChangeCopy` falls back to comparing only against the branch blob.

## TODO

### Phase 1: Final verify and fix rounds

- [x] Add `[implement.final]` with `verify`, `worker`, and `max_rounds` to config, profiles, defaults, and validation.
      Resolve and save the final worker on the run and the final verify commands in `RunSettings`. Route the three
      `finish` call sites through `complete`. After the last handoff, run final verify, send failures to the final
      worker with `final-worker.md` until verify passes or rounds run out, then write the `final` checkpoint. Cover
      approval, a fix round, running out of rounds, and a run with no final settings.
- [x] Save `GateState` after the last handoff and resume a stopped gate at its saved stage with a fresh round budget,
      including a run whose last phase is a parallel group. Give a `Final` checkpoint its own commit in `CommitPlans`,
      and have `commit` warn when the gate has not approved.
- [x] Docs: update `docs/concepts/orchestrated-runs.md` and `docs/reference/config.md` for the final verify, final
  worker, and resume.

### Phase 2: Final review

- [x] Add `final.reviewers`, the `final-reviewer.md` template, and the `prompts.final_reviewer` and
      `prompts.final_worker` overrides. Review the diff since the run base with every handoff, send blockers into fix
      rounds, record nits, and inline or point at `final.diff` by size. Cover a blocker round, an approval, a reviewer
      that edits the tree, and a large diff.
- [x] Show the final lineup as the last roster row on the start screen, and in `--print`, `status`, and the resume
  preview. Save edits to it on the run.
- [x] Docs: update `docs/concepts/orchestrated-runs.md` and `docs/reference/config.md` for final review and the roster
  row.

### Phase 3: Run summary

Parallel: finish

- [x] Add `BuildSummary` and the handoff section reader. Write `summary.md` into the change folder at the end of a done
  run and fold it into the last checkpoint. Write it to the run folder for a run stopped in the gate. Let the change
  validator accept the file. Cover it with golden tests.
- [x] Print the summary when `implement` ends, show the gate stage and summary path in `status`, and add `summary.md` to
  the close skill's inputs. Update `docs/concepts/orchestrated-runs.md` and `docs/concepts/change-lifecycle.md`.

### Phase 4: Landing

Parallel: finish

- [x] Record the start copy of the change folder in `ChangeCopy`. Add `LandBlockers` and the backup move, and make
      `MergeBranch` abort a conflicted merge and return the conflicted paths. Move landing into one `land` helper used
      by `commit`. Cover a matching untracked folder, a hand-edited one, and a conflicting main branch.
- [x] Add `final.land` and apply it when `implement` ends: merge, checkout, ask on a terminal, or print the command.
      Skip the replay for real-commit runs and never land a stopped run. Update `docs/concepts/orchestrated-runs.md` and
      `docs/reference/config.md`.
