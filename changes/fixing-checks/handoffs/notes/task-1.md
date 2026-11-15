# Task 1: Run and reuse fixing checks

## Done

- Added `CheckConfig.Fix` (`fix = true` in TOML and JSON) and copied it through `VerifyConfig.Clone`. Config decode and clone are covered by `TestLoadVerifyGateLayers`.
- `gate.Run` now runs every `fix = true` check one at a time in config order before any reading check. Results and progress callbacks keep config indexes; a skipped reader is reported when the reader phase starts, and a skipped fixer at its own turn.
- Applicability evolves with the tree: the gate copies `Options.Changed` (keeping nil distinct from empty), takes a before/after snapshot around each live fixing check, and appends that check's writes before deciding the next fixer or reader. Fixer-produced paths activate later fixers and readers.
- A canceled context marks a fixing check that cannot start failed with `canceled`; a failed fixing check is gated but does not cancel later fixers or readers.
- Reader writes are now measured from the snapshot taken after the last fixing check, so `Result.Moved` holds only unmarked reader writes.
- Tests cover actual execution order for serial and parallel gates, fixer-produced path activation, skip on unrelated changes, nil `Changed`, result/progress index stability, failed fixers, cancellation, and the moved baseline.

## Deviations

None.

## Open issues

- `Result.Moved` no longer includes fixing-check writes, and task 1 has no other surface for them yet. Until task 2 adds `CheckResult.Changed`, a fixing check's paths are used only for applicability and appear nowhere in the log, feedback, or summary.
- A reused fixing check cannot contribute stored paths yet because `Record.Changed` arrives with task 3. This leaves no practical gap in task 1: a fixer that writes files still fails the pre/post digest equality rule, so it is never recorded.
- No run-level row test for delayed skip callbacks was added. Gate progress tests pin the indexes and statuses; the orchestrated end-to-end coverage in later tasks should assert queued rows settle to the real status.
- The installed `good-vibes` on PATH is stale and rejects the change's `amends` front matter. `go run ./cmd/good-vibes check fixing-checks` passes, as does `go run ./cmd/good-vibes docs lint`.

## Next-phase notes

- Task 2 should add `CheckResult.Changed` and fill it from the per-fixer before/after snapshots that `runFixingChecks` already takes; the diff currently lives only in the local `changed` append. Restoring it from a reused record belongs with the same field.
- Task 2 also owns named log sections, worker feedback lines, reviewer summary text, and the revised `lane.verifyCommands` warning wording.
- Task 3 should record a successful fixer under its post-run digest, append a reused fixer's stored `Changed` paths to the evolving list, and make `selectChecks` return configured order.
- The config docs must state that a fixing check's `paths` cover every file it reads and writes; without that, a stale output can keep a pass alive.
