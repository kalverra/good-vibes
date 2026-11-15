# Task 2: Attribute and report fixing-check writes

## Done

- `gate.CheckResult.Changed` holds the sorted paths a live fixing check wrote or deleted. `runCheck` takes the dirty-tree snapshot immediately before and after that one command, so two fixers touching the same already-dirty file keep separate attribution.
- `gate.Record.Changed` stores those paths with the pass, and `runCheck` restores them from the record when it reuses a fixing check. `runFixingChecks` appends each fixer's `Changed` (live or restored) to the evolving applicability list.
- The verify log lists `Changed: <paths>` under the fixing check's ordinary section. `Result.Summary` names the writes (`lint changed: a.go, b.go`, or `lint reused, changed: ...` for a reused pass). Worker feedback replaces the anonymous `Fix changed` line with one named line per fixing check, even when another check failed the gate.
- The moved-file warning stays tied to `Result.Moved` and now says `set fix = true for a check that may write`, so a marked fixer's writes never warn.
- Tests cover live attribution, per-fixer attribution to a shared dirty file, stored record contents, restored paths on reuse (without re-running the command), and the log, summary, and feedback text.

## Deviations

None.

## Open issues

- A fixing check that writes one of its covered `paths` still cannot be recorded under the pre-run key, so its writes live only in the live result. Task 3's post-run recording rule closes that. The reused-reporting test therefore uses a fixer whose writes fall outside its `paths`, which keeps the pass recordable and exercises `Record.Changed` end to end.
- The old gate-level `fix` list still exists. Its paths remain in the log's `## Fix` section and the summary's `fix changed` suffix, but the removed anonymous `Fix changed` feedback line means worker feedback no longer names them. Phase 2 removes the gate-level list and those remaining surfaces.
- No test drives `lane.verifyCommands` far enough to assert the warning text. Gate tests pin that `Result.Moved` holds only unmarked writes; the wording is a literal change in `verifyCommands`.

## Next-phase notes

- Task 3 should record a fixing check under its post-run covered-input digest while keeping `Changed`, and make `selectChecks` return config order. The evolving `changed` list already receives a reused fixer's stored paths through `CheckResult.Changed`.
- Phase 2 can delete `Result.Fixed`, `Result.FixLog`, `runFixStep`, `runFixes`, `fixResultKey`, the `## Fix` log section, and the `fix changed` summary suffix once callers use the one check list.
- The config reference still needs the contract that a fixing check's `paths` cover every file it reads and writes.
