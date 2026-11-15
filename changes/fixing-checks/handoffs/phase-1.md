# Phase 1: Phase 1: Run and reuse fixing checks

## Done

### Task 1: Add `fix = true` to named checks and make the gate run fixing checks serially in config order before readers, including evolving path applicability, cancellation, stable result/progress indexes, and tests for ordering and fixer-produced paths.

- Added `CheckConfig.Fix` (`fix = true` in TOML and JSON) and copied it through `VerifyConfig.Clone`. Config decode and clone are covered by `TestLoadVerifyGateLayers`.
- `gate.Run` now runs every `fix = true` check one at a time in config order before any reading check. Results and progress callbacks keep config indexes; a skipped reader is reported when the reader phase starts, and a skipped fixer at its own turn.
- Applicability evolves with the tree: the gate copies `Options.Changed` (keeping nil distinct from empty), takes a before/after snapshot around each live fixing check, and appends that check's writes before deciding the next fixer or reader. Fixer-produced paths activate later fixers and readers.
- A canceled context marks a fixing check that cannot start failed with `canceled`; a failed fixing check is gated but does not cancel later fixers or readers.
- Reader writes are now measured from the snapshot taken after the last fixing check, so `Result.Moved` holds only unmarked reader writes.
- Tests cover actual execution order for serial and parallel gates, fixer-produced path activation, skip on unrelated changes, nil `Changed`, result/progress index stability, failed fixers, cancellation, and the moved baseline.

### Task 2: Attribute each live fixing check's snapshot diff to its result and stored record; render named paths in the verify log, worker feedback, and reviewer summary, retain the warning only for unmarked writers, and test live and reused reporting.

- `gate.CheckResult.Changed` holds the sorted paths a live fixing check wrote or deleted. `runCheck` takes the dirty-tree snapshot immediately before and after that one command, so two fixers touching the same already-dirty file keep separate attribution.
- `gate.Record.Changed` stores those paths with the pass, and `runCheck` restores them from the record when it reuses a fixing check. `runFixingChecks` appends each fixer's `Changed` (live or restored) to the evolving applicability list.
- The verify log lists `Changed: <paths>` under the fixing check's ordinary section. `Result.Summary` names the writes (`lint changed: a.go, b.go`, or `lint reused, changed: ...` for a reused pass). Worker feedback replaces the anonymous `Fix changed` line with one named line per fixing check, even when another check failed the gate.
- The moved-file warning stays tied to `Result.Moved` and now says `set fix = true for a check that may write`, so a marked fixer's writes never warn.
- Tests cover live attribution, per-fixer attribution to a shared dirty file, stored record contents, restored paths on reuse (without re-running the command), and the log, summary, and feedback text.

### Task 3: Record successful fixing checks under their post-run covered-input digest, preserve the reader pre/post equality rule, make CLI selection config-ordered, and cover worker-to-task-gate reuse, staleness, failed-fixer retry, and fresh final gates.

- `recordPass` records a passing fixing check under the key it computes from the **post-run** covered-input digest, so a fixer that rewrites its own `paths` no longer loses its pass. The record keeps `Changed`, the output tail, duration, source, and finish time. An unmarked check keeps the pre/post equality rule, and neither a failure nor a canceled command is stored.
- `good-vibes verify` now selects checks in config order instead of argument order: a requested fixing check runs before selected readers even when it is named last, and each configured name appears once. Unknown names still fail with the configured list.
- Gate tests cover post-run recording (a fixer writing inside its own `paths`, then reuse on the unchanged tree, reuse after an unrelated edit, and a miss after a covered input edit), failed-fixer retry (no record, retried on the unchanged tree, then reused), and a nil store running a fixer fresh every gate.
- CLI tests cover config-ordered selection (reader listed first in config, `verify generate test` logs `### test` before `### generate` and the reader sees the fixer's output), selecting one reader without pulling in the unrequested fixer, and a worker-run fixer (`verify generate`, source `agent p2 t3`) that a task gate then reuses with the same store and pinned environment.
- Updated the stale comment on `TestRunReusedFixingCheckKeepsItsChangedFiles`, which no longer needs its writes to fall outside `paths` to be recordable.

## Deviations

None.

## Open issues

### Task 1

- `Result.Moved` no longer includes fixing-check writes, and task 1 has no other surface for them yet. Until task 2 adds `CheckResult.Changed`, a fixing check's paths are used only for applicability and appear nowhere in the log, feedback, or summary.
- A reused fixing check cannot contribute stored paths yet because `Record.Changed` arrives with task 3. This leaves no practical gap in task 1: a fixer that writes files still fails the pre/post digest equality rule, so it is never recorded.
- No run-level row test for delayed skip callbacks was added. Gate progress tests pin the indexes and statuses; the orchestrated end-to-end coverage in later tasks should assert queued rows settle to the real status.
- The installed `good-vibes` on PATH is stale and rejects the change's `amends` front matter. `go run ./cmd/good-vibes check fixing-checks` passes, as does `go run ./cmd/good-vibes docs lint`.

### Task 2

- A fixing check that writes one of its covered `paths` still cannot be recorded under the pre-run key, so its writes live only in the live result. Task 3's post-run recording rule closes that. The reused-reporting test therefore uses a fixer whose writes fall outside its `paths`, which keeps the pass recordable and exercises `Record.Changed` end to end.
- The old gate-level `fix` list still exists. Its paths remain in the log's `## Fix` section and the summary's `fix changed` suffix, but the removed anonymous `Fix changed` feedback line means worker feedback no longer names them. Phase 2 removes the gate-level list and those remaining surfaces.
- No test drives `lane.verifyCommands` far enough to assert the warning text. Gate tests pin that `Result.Moved` holds only unmarked writes; the wording is a literal change in `verifyCommands`.

### Task 3

- The installed `good-vibes` on PATH is stale and rejects the change's `amends` front matter; `go run ./cmd/good-vibes check fixing-checks` passes. This predates the task.
- The post-run key makes a fixer's own rewrites reusable, so a wrong `paths` list is now sharper: an edit to an uncovered output cannot invalidate the pass. The fresh final gate is still the backstop, and the config docs contract is still pending.
- Docs were left for Phase 2, whose docs task owns the config and command references, the `paths` cover-writes contract, the glossary, and the init template.

## Next-phase notes

### Task 1

- Task 2 should add `CheckResult.Changed` and fill it from the per-fixer before/after snapshots that `runFixingChecks` already takes; the diff currently lives only in the local `changed` append. Restoring it from a reused record belongs with the same field.
- Task 2 also owns named log sections, worker feedback lines, reviewer summary text, and the revised `lane.verifyCommands` warning wording.
- Task 3 should record a successful fixer under its post-run digest, append a reused fixer's stored `Changed` paths to the evolving list, and make `selectChecks` return configured order.
- The config docs must state that a fixing check's `paths` cover every file it reads and writes; without that, a stale output can keep a pass alive.

### Task 2

- Task 3 should record a fixing check under its post-run covered-input digest while keeping `Changed`, and make `selectChecks` return config order. The evolving `changed` list already receives a reused fixer's stored paths through `CheckResult.Changed`.
- Phase 2 can delete `Result.Fixed`, `Result.FixLog`, `runFixStep`, `runFixes`, `fixResultKey`, the `## Fix` log section, and the `fix changed` summary suffix once callers use the one check list.
- The config reference still needs the contract that a fixing check's `paths` cover every file it reads and writes.

### Task 3

- Phase 2 can delete `Result.Fixed`, `Result.FixLog`, `runFixStep`, `runFixes`, `fixResultKey`, the `## Fix` log section, and the `fix changed` summary suffix once callers use the one check list. `TestRunFixesBeforeChecks`, `TestRunGivesFixesAndChecksTheCallerEnv`, `TestRunRoutesFixesAndChecksThroughExec`, `TestRunFailingFixDoesNotFailGate`, `TestRunSkipsFixOnUnchangedTree`, and `TestRunFixSkipRecordsThePostFixTree` exercise that legacy path and go with it.
- Phase 2 should state in the config reference that a fixing check's `paths` cover every file it reads and writes, and that its pass is recorded under the tree it leaves, so the next gate on that tree reuses it.
- `selectChecks` now treats the requested names as a set: repeating a name runs it once. No caller depends on duplicates.

## Files touched

- `internal/cli/verify.go`
- `internal/cli/verify_test.go`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/gate/gate.go`
- `internal/gate/gate_test.go`
- `internal/gate/store.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/review.go`
- `internal/orchestrate/review_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, task-3
- Verify: verify passed: lint 8.6s, test 1m31.8s; skipped: mod (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
