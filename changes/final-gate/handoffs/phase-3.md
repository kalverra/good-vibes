# Phase 3: Run summary

## Done

- Added `orchestrate.BuildSummary(run, todo, handoffs)` as a pure, deterministic renderer. It has `slug`, `run`,
  `outcome`, and `generated` front matter and sections for Outcome, Totals, Phases, Final gate, and Open nits.
- Totals come from `Run.Checkpoints`: tasks done, phases, checkpoints, duration, cost, and input, output, and cache-read
  tokens. Cost shows `$—` when no checkpoint reported any.
- Each phase subsection lists its tasks with checkbox state, phase totals, checkpoint names, review-fix and integration
  counts, and the handoff's `## Done` body. A missing handoff or Done section is reported instead of treated as a
  failure.
- Added `change.HandoffSection(body, heading)` for reading a handoff section, plus `change.SummaryFile` and
  `Change.SummaryPath()`. `summary.md` is not a proposal, design, or handoff; the change validator accepts it.
- A completed run writes `changes/<slug>/summary.md` in the run worktree, re-snapshots the last checkpoint the way
  `checkpointHandoff` does so the summary lands with the branch, and copies it to `.good-vibes/runs/<id>/summary.md`.
- A run that stops inside the final gate writes the summary to the run folder only, with outcome `stopped`, the stop
  reason, and the open blockers.
- `implement` prints the summary body after `orchestrate.Start` returns and after the dashboard exits. `status <slug>`
  prints the gate stage and the summary path.
- Added `summary.md` to the close skill's inputs in the installed skill and the embedded template, and updated the
  template golden.
- Updated `docs/concepts/orchestrated-runs.md` with the summary's contents, location, checkpoint fold, stopped-gate
  behavior, and CLI/status output. Updated `docs/concepts/change-lifecycle.md` with the summary's place in the folder
  and the close skill's inputs.
- Added golden tests for a finished run and a stopped run with lanes, fix checkpoints, a missing handoff, no reported
  cost, and open blockers. Added tests that a done run writes and folds the summary, a stopped gate writes it only to
  the run folder, the CLI prints the body without front matter, status shows the gate and summary path, and the change
  validator accepts `summary.md`.

## Deviations

- The Final gate section reports the blockers still open, not a count of blockers that were fixed. `GateState` keeps the
  last review's open blockers; it does not save how many an earlier round resolved. The design's Approach was updated to
  match what the state can support.
- `generated` is `Run.Updated`, falling back to `Run.Started`, because `BuildSummary` is pure and takes no clock.
- The handoff Done body is copied under a `#### Done` heading inside each phase subsection rather than repeating the
  original `## Done` heading. The body itself is copied as written.
- The CLI prints the summary body without its YAML front matter. The file keeps the front matter for tooling.
- The change validator needed no new rule: `check.Change` already ignores files other than the proposal and design. The
  new `SummaryFile` and `SummaryPath` constants and a regression test make that acceptance explicit.
- The golden "run with lanes" fixture includes synthetic `GroupState` lane data. The summary reads only
  `Run.Checkpoints`, as the design requires, so lane-private checkpoints do not add separate totals; landed phase
  checkpoints carry them.

## Open issues

- `status` finds a finished run through its worktree. After a real-commit run removes the worktree, or after landing
  removes it, `changeForRun` can return no run, so the gate stage and summary path lines may not print even though the
  summary is in the change folder. The design's Risks section now records this.
- The summary cannot show how many blockers a fix round resolved, only whether any remain open.
- The summary's `generated` time is the last save before `finish`; the later save that marks the run done does not
  rewrite the file.
- Run totals come from the sequential replay list. Private lane checkpoints are excluded, and landed phase checkpoints
  carry the lanes' summed usage, so the totals are right for a fully landed group.
- A stopped gate's run-folder summary is overwritten when the run resumes and finishes. That is intentional: the done
  summary replaces the stopped snapshot.

## Files touched

- `internal/change/change.go`
- `internal/change/handoff.go`
- `internal/change/handoff_test.go`
- `internal/check/check_test.go`
- `internal/orchestrate/summary.go`
- `internal/orchestrate/summary_test.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/run_test.go`
- `internal/orchestrate/testdata/summary/done.md`
- `internal/orchestrate/testdata/summary/stopped.md`
- `internal/cli/summary.go`
- `internal/cli/implement.go`
- `internal/cli/change_cmds.go`
- `internal/cli/implement_internal_test.go`
- `internal/cli/implement_test.go`
- `.agents/skills/close/SKILL.md`
- `internal/templates/files/skills/close/SKILL.md`
- `internal/templates/testdata/golden/skills/close/SKILL.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/concepts/change-lifecycle.md`

## Next-phase notes

- Phase 4 adds landing to `runOrchestrated`. Keep the summary print and the landing step in one ordered flow after
  `orchestrate.Start` returns: close the dashboard, show the summary, then apply `final.land`.
- `internal/cli/summary.go` has the path helpers status and printing share. Landing can use the same change-folder path
  when it reports where the summary lives.
- `status` should grow the landing choice in Phase 4 alongside the gate stage and summary path. Reuse the existing final
  plan output rather than adding a second block.
- If landing fixes the status-after-worktree-removal gap, look at `changeForRun`: it can read the latest done run for
  gate and summary lines even when the worktree is gone.
- The `final` checkpoint is re-snapshotted after the summary is written, so `CommitPlans` needs no summary-specific
  handling in Phase 4.

## Run log

- Mode:
- Checkpoints: task-7, task-8
- Verify: passed
- Rounds used: 1 of 2
- Nits:
  - phase 1 review: internal/orchestrate/run.go:833-838 — `beginFinalGate()` already calls `r.save()` when it creates
    the gate, so the `r.save()` immediately after it in `loop` is a redundant write of the same state. Drop it, or move
    the save out of `beginFinalGate` so each call site owns its persistence (one idiom for one job).
  - phase 1 review: internal/orchestrate/commit.go `taskPlans` — the phase commit message is built for every checkpoint
    and then discarded when `checkpoint.Final` is set. An if/else on `checkpoint.Final` (guard clause) would put the
    special case first and skip the wasted `Sprintf`.
  - phase 2 review: internal/cli/implement.go:319 (chooseStart) still seeds `PickOptions.Final` with `initial.Final` on
    new runs, but `initFinal`/`changeStyle` now ignore `opts.final` unless resuming, so the value is dead on the new-run
    path. Harmless (it equals `styles[style].Final`), but dropping it or a one-line comment on `PickOptions.Final`
    saying it is the resume seed would save the next reader a trace.
  - phase 3 review: internal/change/handoff.go — `HandoffSection`'s comment says it returns "one level-two section", but
    `markdown.SectionBody` matches the first heading with that text at any level. A handoff with a `#### Done`
    subsection before `## Done` would copy the wrong body. Fix the comment, or assert the level in the lookup.
  - phase 3 review: internal/cli/change_cmds.go — when no summary file exists and the run has a gate, `printStatus`
    forces `ok = true` and prints `plannedSummaryPath`, so `status` shows a `summary:` line for a file that does not
    exist. For a run still inside the gate it points at the change folder, but a stop in the gate writes the summary to
    the run folder, so the shown path can be wrong. Consider printing the planned path only once it exists, or labeling
    it as planned.
