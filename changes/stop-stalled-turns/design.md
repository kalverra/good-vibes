# Design: Stop implement runs that cannot make progress

## Context

Every worker turn in an orchestrated run goes through one of two seams:

- `runRounds` (`internal/orchestrate/round.go`) drives the `work -> verify -> review -> approve` loop for tasks, phase
  review fixes, group integration, and the final gate. `runRoundWork` calls the caller's `work`, and `runRoundVerify`
  runs the gate, records a failure with `Budgets.nextGateAttempt`, and hands the failure to a `feedbackSink`.
- `lane.workerAttempt` (`internal/orchestrate/lane.go`) is the one function every worker turn calls, including the
  one-time task-note ask. It wraps `runWorker`.

State that matters:

- `Budgets` (`state.go`) is embedded in every loop's cursor. `VerifyFails`, `LastFailure`, and `Repeats` drive
  `gateBudgetStop`, which `checkRoundEntry` calls at the top of each loop pass. `resetGateFailures` gives a resumed loop
  a fresh budget; `clearGateFailures` runs on a pass or a review rejection.
- `gate.Result.Fingerprint` already hashes the failing check names and `NormalizeOutput` of each output. It strips
  durations and `ok pkg 1.2s` timings, but it hashes lines in the order the tool printed them and keeps `(cached)`.
- `runRoundVerify` passes `spec.budgets.Repeats >= 1` to `verifyFailed` before `nextGateAttempt` runs. That reads "a
  failure came before", not "this failure matches the last one", so the "same failure as your last attempt" note shows
  on every second failure.
- Pre-checks run from `orchestrate.Start` and resume, through `implement.RunPreChecks`, from the project root. Checks
  with `each_turn` also run before every worker turn from the run worktree.
- The run folder (run record, transcripts, the blocker request file, the feedback file) lives under the main project's
  `.good-vibes/runs/`. The worktree is a separate checkout under `.good-vibes/worktrees/`, so none of those files show
  in the worktree's `git status`. The task, phase-fix, and integration notes do: they sit in the worktree's change
  folder.
- `gate.Snapshot` already maps each changed path to a status plus content digest, which catches a worker that
  rewrites a file that was already modified.

```mermaid
flowchart TD
  RR[runRounds] --> WORK[runRoundWork]
  WORK --> WA[workerAttempt]
  WA --> RW[runWorker]
  RR --> VER[runRoundVerify]
  VER --> NEXT[Budgets.nextGateAttempt]
  NEXT --> FP[Result.Fingerprint]
  VER --> FS[feedbackSink.verifyFailed]
  RR --> ENTRY[checkRoundEntry]
  ENTRY --> GBS[gateBudgetStop]
```

## Approach

Three guards, each at the seam that already owns the thing it checks.

### Failure fingerprint

`Result.Fingerprint` keeps its job and gains order-proofing. For each failed check it writes the check name, then the
lines of `NormalizeOutput(output)`, trimmed, with blanks dropped, deduplicated, and sorted. `NormalizeOutput` also
removes a `(cached)` marker. A tool that prints the same failures in a new order, with new timings, or with cached
passing lines now hashes the same. A new failing test, or one that disappears, changes the hash.

A pure method `Budgets.repeatsLast(result) bool` compares the result's fingerprint with `LastFailure`. `runRoundVerify`
passes that to `verifyFailed` in place of `Repeats >= 1`, so the note is true.

### Progress

`runRounds` snapshots the worktree around the work step of a fix turn, meaning a turn where `budgets.VerifyFails > 0`. A
turn after a review rejection is not a fix turn, because `clearGateFailures` zeroed the count; reviewers and the round
budget already bound that path. A task's first turn is never judged, so a task that is already satisfied still reaches
the gate.

```mermaid
flowchart TD
  ENTRY[checkRoundEntry] -->|NoChange at limit| STOP[Stop: worker made no changes]
  ENTRY --> FIXQ{"fix turn? VerifyFails > 0<br/>and a last failed result in memory"}
  FIXQ -->|no| WORK[work]
  FIXQ -->|yes| BEFORE[snapshot before]
  BEFORE --> WORK
  WORK --> AFTER[snapshot after]
  AFTER --> SAME{"same paths and digests?<br/>(notes folder ignored)"}
  SAME -->|no| RESET[NoChange = 0]
  RESET --> VERIFY[verify gate]
  SAME -->|yes| SKIP["NoChange++, Attempt++<br/>feedback: last failure plus 'you changed nothing'"]
  SKIP --> ENTRY
```

- `gate` exports `Snapshot(ctx, dir)` and `ChangedPaths(before, after)`, the two functions it already has. The caller
  drops paths under the worktree's change-folder `handoffs/` so a note alone is not progress.
- A snapshot error counts as a change and prints a warning. The guard never stops a run on uncertainty.
- The unchanged turn skips the gate and does not spend a verify failure: the tree is the one the gate already judged. It
  does spend an attempt so the next transcript gets a new name.
- The skip needs the last failed `gate.Result` in memory, which `runRounds` already holds in `lastVerify`. A resumed
  loop has none, so it runs the gate once and the guard applies from the next turn.
- `Budgets` gains `NoChange`. `gateBudgetStop` stops at the limit, a constant `noChangeLimit = 2` beside `repeatsLimit`.
  `resetGateFailures` and `clearGateFailures` both zero it, so a resume gets a fresh budget.
- `feedbackSink.verifyFailed` swaps its `repeated bool` for a `failureNote` (`none`, `repeated`, `unchanged`).
  `mergeFeedback` words each: `repeated` keeps today's sentence; `unchanged` says the last turn changed nothing and asks
  the worker to either change something or write the blocker request if it cannot. `gateFeedback` ignores the note as it
  does today.
- Stop text:
  `worker made no changes in 2 turns in a row for <label>; still failing: <checks>. The worker may be blocked by a host permission or gate. Check its transcript, fix the cause, then resume.`

### Environment

`PreCheckConfig` gains `each_turn` (bool, default false). `PreCheckOptions` gains `EachTurn bool`; when set,
`RunPreChecks` runs only the enabled checks with `each_turn = true`, and reuses the same executor, timeout, failure
report, and `next:` remedy. Start and resume still run every enabled check, unchanged.

A pre-check reads the state of the machine: a tool is present, auth is valid, a gate is open. It never reads or builds
the project's code, because the verify gate owns that. A per-turn check runs on every worker turn, so the config holds
it to that rule with two limits. Both apply only to `each_turn` checks, which are new, so no existing config changes
meaning.

- **A hard time cap.** `each_turn` checks default to `MaxEachTurnTimeout` (5s), and `validatePreChecks` rejects a larger
  `timeout`. A test suite or linter cannot fit, so the mistake shows at config load, not as a slow run. The error says
  to move heavy work to `implement.verify`.
- **No duplicates of a gate check.** `validatePreChecks` compares each `each_turn` command, with whitespace collapsed,
  to every command in `implement.verify` and the final gate's checks. An exact match is a config error that names both
  entries. The comparison is on the command string alone, never on tool names such as `go test`, so it stays harness-
  and language-agnostic. Validation runs on the merged config, so a user-wide check that collides with a project's
  verify check fails there too.

Every check, start-only or per-turn, also reports its own time. `RunPreChecks` takes an optional `Warn` func and calls
it for a check slower than two seconds, naming the check and its time. That keeps a slow check from looking like a
stall, and changes no pass or fail result. A nil `Warn` drops it.

`lane.workerAttempt` calls a new `lane.checkEnvironment(ctx)` first. It runs the per-turn set from the lane's worktree
directory and returns `Stop` with the report on a failure. The worktree, not the project root, is the right place to ask
"can the worker write here?", because that is what a write gate guards. The start pass keeps the project root. A
canceled context stops with `stopReason(ctx)`. The method reuses `Options.PreCheckExec`, so tests inject a fake.

```mermaid
sequenceDiagram
  participant RR as runRounds
  participant WA as workerAttempt
  participant ENV as checkEnvironment
  participant PC as RunPreChecks
  participant W as runWorker
  RR->>WA: worker turn
  WA->>ENV: before the turn
  ENV->>PC: EachTurn, Dir = worktree
  alt a check fails
    PC-->>ENV: report with output and remedy
    ENV-->>RR: Stop (stage stays work)
  else all pass or none opted in
    PC-->>ENV: nil
    WA->>W: run the turn
  end
```

Because the stop comes before the turn, the cursor stays at the work stage, with no pending prompt and no blocker. A
plain resume runs the start checks, then the same turn, and the per-turn check passes once the person has fixed the
cause.

Alternatives rejected:

- **Check in `runRoundWork` only.** It would miss the note-ask turn and any future caller of `workerAttempt`.
- **Run every pre-check per turn.** Proposal rejected it; see there.
- **Match "test" or "lint" in the command.** Keyword rules are brittle and tied to one language. A time cap and an
  exact-match rule need no knowledge of the project's tools.
- **Cap start-only checks too.** It would change what existing checks do, which the proposal rules out.
- **A `focus`-specific hook.** The pre-check already carries a command and a remedy for any host gate.
- **A `NoChange` budget that counts any turn.** It would stop a task whose first turn is already complete.

## Verification

Standard lint and `go test ./...` cover every unit below. Scenario checks, all with the fake harness and the injected
`PreCheckExec`:

- **Lapse mid-run (the incident).** An opted-in check passes on the start pass and the first turn, then fails. The run
  stops before the next worker turn with the check's output and remedy, and the fake harness shows no further turn.
  Resuming with the check passing runs the turn.
- **Check not opted in.** A failing check without `each_turn` runs only at start; no per-turn call occurs.
- **Check timeout and cancel.** A per-turn check that times out reports like a failure; a canceled context stops with
  `canceled`.
- **Config limits.** An `each_turn` check with `timeout = "30s"` fails config load, and with no `timeout` it runs with
  the 5s cap. An `each_turn` command equal to a verify or final-gate command, even with different spacing, fails load
  and names both entries. A start-only check with a long timeout or a verify duplicate still loads.
- **Slow check warning.** A fake executor that takes over two seconds triggers one `Warn` call naming the check; a fast
  one triggers none, and a nil `Warn` is safe.
- **No-op fix turns.** A worker that changes nothing after a failed gate gets feedback with the `unchanged` note and no
  second gate run, then the second unchanged turn stops the run. The gate ran once and the harness ran twice.
- **One read-only turn is fine.** An unchanged turn followed by a changed one resets `NoChange` and reaches the gate.
- **First turn already complete.** An unchanged first turn still runs the gate and can pass.
- **Note-only turn.** A turn that writes only the task note counts as unchanged.
- **Resume.** A run stopped for no changes resumes with `NoChange` zero and runs the gate first.
- **Fingerprint.** Two outputs with the same failing lines in a different order, with different durations, or with
  `(cached)` lines hash the same; a different failing line hashes differently. Three failures that differ only in order
  trip `the same verify failure came back 3 times`.
- **Honest note.** A second failure with a different fingerprint carries no "same failure" sentence; a matching one
  does.
- **Final and group loops.** The same guards fire in the phase-fix, integration, and final-gate loops, because they
  share `runRounds` and `workerAttempt`.

## Risks

- **A false "no changes" stop.** A worker that legitimately needs two read-only turns after a failed gate, such as a
  slow-to-diagnose flaky test, is stopped. The limit is two, the stop names the transcript, and a resume gives a fresh
  budget. Watch the stop's frequency in the run digest.
- **Snapshot blind spots.** `git status` ignores gitignored files. A worker that changes only an ignored file counts as
  unchanged, which is also true for the gate and the checkpoint, so it is not progress.
- **A slow or flaky per-turn check.** It adds up to 5s to every worker turn and can stop a healthy run. It is opt-in,
  capped, and the stop prints the check's output so the cause is visible.
- **A fast but wrong kind of check.** A 3s `go vet` passes both limits. Only the docs and review can guide that case, so
  the config reference says what a pre-check is for.
- **Per-turn checks run from the worktree.** A check written against the project root may behave differently. The config
  reference says where `each_turn` checks run.
- **Two different failures can look the same.** Sorting and deduplicating lines ignores output order and repetition, so
  two failures with the same line set but a different count of one line look the same. The three-in-a-row rule and the
  verify budget still bound the loop.
- **Older runs.** `LastFailure` hashes saved by an earlier build mismatch once, which only delays a stop by one attempt.

## TODO

### Phase 1: Order-proof failure fingerprint

Complexity: low (one pure function and one boolean, following the existing fingerprint pattern) Risk: low (unit tests
cover both outputs and a wrong match only delays or hastens a stop)

- [x] Make `Result.Fingerprint` hash sorted, deduplicated, normalized lines per failed check and drop `(cached)` markers
      in `NormalizeOutput`. Add `Budgets.repeatsLast` and use it in `runRoundVerify` for the "same failure" note instead
      of `Repeats >= 1`. Add the glossary term `Failure fingerprint`, and update `docs/concepts/orchestrated-runs.md`
      where it describes the repeat stop and the feedback note.

### Phase 2: Stop unchanged fix turns

Complexity: medium (adds a state counter and a loop transition that interacts with resume, stages, and every round loop)
Risk: medium (a wrong snapshot comparison stops a healthy run, and the loop paths are covered by fake-harness tests
only)

- [x] Export `gate.Snapshot` and `gate.ChangedPaths`. Add `Budgets.NoChange`, `noChangeLimit`, the unchanged-turn branch
      in `runRounds` that skips the gate and writes `unchanged` feedback, and the `gateBudgetStop` stop with its
      message. Replace the `repeated bool` on `feedbackSink.verifyFailed` with `failureNote`. Cover the scenarios under
      "No-op fix turns", "One read-only turn", "First turn already complete", "Note-only turn", and "Resume". Update
      `docs/concepts/orchestrated-runs.md` for the new stop and `docs/reference/run-state.md` for the saved counter.

### Phase 3: Re-check opted-in pre-checks before each worker turn

Complexity: medium (spans config, the pre-check runner, and the worker-turn seam, and must leave the cursor resumable)
Risk: medium (a bug stops runs early or lets a lapsed gate through, and the host gate is only exercised through a
configured command)

- [x] Add `each_turn` to `PreCheckConfig`, `PreCheckOptions.EachTurn`, and `lane.checkEnvironment`, called first in
  `workerAttempt` and run from the worktree. Cover the "Lapse mid-run", "Check not opted in", and "Check timeout and
  cancel" scenarios. Update `docs/reference/config.md`, `internal/config/defaults.toml`, and
  `docs/concepts/implement-sessions.md` (a session has no round loop, so `each_turn` has no effect there).
- [x] Add the `each_turn` limits to `validatePreChecks` (the 5s cap and the verify and final-gate duplicate check) and
      the `Warn` hook for a check slower than two seconds, wired to the run's report line and the session's output.
      Cover the "Config limits" and "Slow check warning" scenarios.
- [x] Docs: in `docs/reference/config.md` and the `defaults.toml` comment, replace the `lint` pre-check example (it runs
      `golangci-lint run ./...` with a 120s timeout, the pattern the limits forbid) with a focus-gate example and a
      tool-present example. Say that a pre-check reads machine state and never the project's code, that `each_turn`
      checks are capped at 5s and may not repeat a verify command, and that any check over two seconds prints a warning.
- [x] Amend `ARCHITECTURE.md`: in the orchestration paragraph under "Entry and flow", say `orchestrate` repeats opted-in
      pre-checks before each worker turn. Amend `GLOSSARY.md`: change the Pre-check definition so it runs before
      `implement` starts an agent, and again before each worker turn when its config sets `each_turn`. Run
      `good-vibes docs lint`.
- [x] Docs: update `docs/concepts/orchestrated-runs.md` with the per-turn check and its stop.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
