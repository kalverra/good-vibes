# Task 3: Record fixing checks on the tree they leave and select CLI checks in config order

## Done

- `recordPass` records a passing fixing check under the key it computes from the **post-run** covered-input digest, so a fixer that rewrites its own `paths` no longer loses its pass. The record keeps `Changed`, the output tail, duration, source, and finish time. An unmarked check keeps the pre/post equality rule, and neither a failure nor a canceled command is stored.
- `good-vibes verify` now selects checks in config order instead of argument order: a requested fixing check runs before selected readers even when it is named last, and each configured name appears once. Unknown names still fail with the configured list.
- Gate tests cover post-run recording (a fixer writing inside its own `paths`, then reuse on the unchanged tree, reuse after an unrelated edit, and a miss after a covered input edit), failed-fixer retry (no record, retried on the unchanged tree, then reused), and a nil store running a fixer fresh every gate.
- CLI tests cover config-ordered selection (reader listed first in config, `verify generate test` logs `### test` before `### generate` and the reader sees the fixer's output), selecting one reader without pulling in the unrequested fixer, and a worker-run fixer (`verify generate`, source `agent p2 t3`) that a task gate then reuses with the same store and pinned environment.
- Updated the stale comment on `TestRunReusedFixingCheckKeepsItsChangedFiles`, which no longer needs its writes to fall outside `paths` to be recordable.

## Deviations

None.

## Open issues

- The installed `good-vibes` on PATH is stale and rejects the change's `amends` front matter; `go run ./cmd/good-vibes check fixing-checks` passes. This predates the task.
- The post-run key makes a fixer's own rewrites reusable, so a wrong `paths` list is now sharper: an edit to an uncovered output cannot invalidate the pass. The fresh final gate is still the backstop, and the config docs contract is still pending.
- Docs were left for Phase 2, whose docs task owns the config and command references, the `paths` cover-writes contract, the glossary, and the init template.

## Next-phase notes

- Phase 2 can delete `Result.Fixed`, `Result.FixLog`, `runFixStep`, `runFixes`, `fixResultKey`, the `## Fix` log section, and the `fix changed` summary suffix once callers use the one check list. `TestRunFixesBeforeChecks`, `TestRunGivesFixesAndChecksTheCallerEnv`, `TestRunRoutesFixesAndChecksThroughExec`, `TestRunFailingFixDoesNotFailGate`, `TestRunSkipsFixOnUnchangedTree`, and `TestRunFixSkipRecordsThePostFixTree` exercise that legacy path and go with it.
- Phase 2 should state in the config reference that a fixing check's `paths` cover every file it reads and writes, and that its pass is recorded under the tree it leaves, so the next gate on that tree reuses it.
- `selectChecks` now treats the requested names as a set: repeating a name runs it once. No caller depends on duplicates.
