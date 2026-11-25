# Phase 2: Phase 2: Timetable and levers

## Done

### Task 3: Add the timetable to the digest: per task, phase, run, check, and review scope, with `other` derived and runs that lack timing counted in coverage only; print the verify-time table and task-time line in the text output

- Added `Digest.Timetable` with a run summary, a task summary, per-phase and per-task rows, per-check timing, and per-review-scope outcomes.
- Tasks and phases now carry wall, worker, verify, and derived `other` time; `other` is wall minus worker minus verify and is labeled review plus overhead.
- Verify logs are read through `gate.ParseLog`; task, phase, and final time is attributed by file name, and reused or skipped checks count as gates but contribute no time.
- The text output prints the verify-time table and the task-time line after the cluster table.
- The fixture gained worker role usage, a second verify log with a reused and a skipped check, and a timed stopped run.

### Task 4: Add the levers (`defer-check`, `order-checks`, `coarser-review-cadence`, `guard-cluster`) with their thresholds in the digest, `--min-count` and `--min-runs` flags, and the inventory of verify checks, configured lenses, and known guard files

- Added `Digest.Levers` with `defer-check`, `order-checks`, `coarser-review-cadence`, and `guard-cluster`. Each lever has a citable ID, a status, a summary, and structured evidence.
- `defer-check` emits one lever per check, with share of verify time, per-turn gate and failure counts, the failures it caught, phase-end coverage, final-gate coverage, and failures that reached the final gate.
- Added `Digest.Inventory` covering the per-turn and final gate checks, configured lenses with stages, guidance bytes, a short flag, and load errors, plus a presence table for known guard files.
- Added `--min-count` and `--min-runs`, rejected negative values, and printed a lever table with the fired count in the text view.
- Extended the fixture with a project config, a lens and guidance, guard files, and a final verify log with a failure; regenerated the goldens.

## Deviations

### Task 3

- A summary's `other` is the residual of the median wall, worker, and verify, clamped at zero, rather than a separate median. Four independent medians did not add and showed a misleading `other` of 2.4s next to a wall of 4m14s. Raw samples still keep the exact subtraction.
- Run totals exclude stopped runs, but per-task and per-phase samples include a stopped run's finished tasks. The design only says run totals are swamped by a stopped run's idle gap.
- The design context says reviewer turn time is not saved for any harness. Final checkpoints do record `reviewer-*` role time, so the final stage's `other` includes it; task and phase review time is still unrecorded. Worker time stays `usage.roles.worker` as designed.
- The fixture's stopped run now has a timed checkpoint, so coverage reports 4 of 4 runs with task timing. `TestBuildCoverage` was updated.

### Task 4

- `Inventory.Checks` lists checks from both the per-turn and final gate with a `gates` list, rather than only verify checks with a final boolean. The agent needs final-only checks such as `race` to avoid proposing them.
- `defer-check` and `guard-cluster` emit one lever per subject (`defer-check:<name>`, `guard-cluster:<cluster-id>`) so each ID is citable. The design names only the four rules.
- `coarser-review-cadence` uses readable task reviews as its denominator and maps a rejection's findings by review file, so two reviewers on one task round keep their own findings.
- The "short" lens bound is 1200 bytes and appears as `thresholds.lens_guidance_short_bytes`.
- `order-checks` evidence includes `fix` so a reader can see the gate's fix-first rule, but the suggested order is still a plain failure-rate sort as the design says.

## Open issues

### Task 3

- `CheckTiming` holds gates, pass, fail, skip, and reuse across every scope. `defer-check` will need per-task and per-phase gate counts and must extend it or carry the counts from `readVerifyLog`.
- Verify logs with names the parser does not know, such as `verify-rN.log` and `verify-integrate-panel-rN.log`, count in the check table and the run verify total but in no task, phase, or final sum.
- In real history some worker windows overlap the previous checkpoint, so a raw sample's `other` can be negative. Summaries clamp the residual instead of showing a negative bucket.
- A handoff verdict with `verdict: approve` and a nit is counted as a rejection because `ParseVerdict.Approved` requires no issues.

### Task 4

- `defer-check:test` fires on this repo: 52% of verify time and 11 failures in 269 per-turn gates (4.1%). Phase 3 must weigh those 11 catches and the final-gate coverage before advising it.
- `guard-cluster` savings are labeled estimates because per-round time is not recorded. The fixture's 40m figure assumes equal rounds.
- The guard-file table checks the project root. In a git worktree `.git` is a file, so hooks in the real git directory are not detected.
- Inventory merges checks by name and command, so a same-named check with a different command appears twice.

## Next-phase notes

### Task 3

- `Timetable.samples` holds unexported `timingSample` records with run, change, scope, phase, task, wall, worker, verify, other, and rounds. The `rounds` value is the highest review attempt from review file names.
- The fixture check table currently has test at 2 gates and 6.1s, lint with one reuse, and docs with one skip. A failing check that reaches the final gate still needs to be added for `defer-check`.
- Real history builds in about 0.4s: 78 runs, 1706 gates, 27 KB digest, 76 done runs in the run summary.
- The text table's run count is `Coverage.RunsWithVerifyLogs`, so a legacy log with no `###` headers still counts as a run even though it adds no gates.

### Task 4

- The skill should read `digest.inventory` before proposing a guard and `digest.levers` before speed advice. Cite `defer-check:test`, `guard-cluster:cluster-01`, or a cluster ID; never a suggestion without an ID.
- Lever statuses are exactly `fires`, `does not fire`, `insufficient data`, and `not applicable`.
- `Thresholds` now holds every lever line and the lens short bound. `--min-count` and `--min-runs` move only the recurrence line.
- `analyze.Build` reads `Options.Config` and `Options.ProjectDir`; the CLI loads the merged config so `--set` and the user layer apply.
- The fixture has 2 runs with verify logs and 7 gates: `test` has 3 (one final failure), `race` has one final gate, and the lens `accessibility` is listed with a missing-guidance error.

## Files touched

- `internal/analyze/analyze.go`
- `internal/analyze/analyze_test.go`
- `internal/analyze/inventory.go`
- `internal/analyze/inventory_test.go`
- `internal/analyze/levers.go`
- `internal/analyze/levers_test.go`
- `internal/analyze/testdata/digest.golden.json`
- `internal/analyze/testdata/project/.golangci.yaml`
- `internal/analyze/testdata/project/.good-vibes/runs/20261101-090000-current-change/state.json`
- `internal/analyze/testdata/project/.good-vibes/runs/20261101-090000-current-change/verify-p1-t2-a1.log`
- `internal/analyze/testdata/project/.good-vibes/runs/20261102-090000-legacy-change/state.json`
- `internal/analyze/testdata/project/.good-vibes/runs/20261102-090000-legacy-change/verify-final-a1.log`
- `internal/analyze/testdata/project/.good-vibes/runs/20261103-090000-stopped-change/state.json`
- `internal/analyze/testdata/project/.good-vibes/runs/20261104-090000-corrupt-change/state.json`
- `internal/analyze/testdata/project/docs/lenses/threat-model.md`
- `internal/analyze/testdata/project/good-vibes.toml`
- `internal/analyze/testdata/project/rumdl.toml`
- `internal/analyze/testdata/text.golden.txt`
- `internal/analyze/text.go`
- `internal/analyze/timetable.go`
- `internal/analyze/timetable_test.go`
- `internal/cli/analyze.go`
- `internal/cli/analyze_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: lint 4.4s, test 58s; skipped: mod (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
