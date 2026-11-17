# Task 3 note: make the draft step safe to leave and resume

## Done

- The draft turn is now a soft step. `draftCloseout` marks `CloseoutState` failed with a saved reason for a turn error,
  a per-call timeout, a file the turn never wrote, and a file that stays invalid after the repair turn; the run still
  finishes `done`. A blocked turn still stops the run, and a canceled run still stops through `stopContext`.
- One repair turn runs in the same session when the draft has missing or empty sections, with the problems listed in
  its prompt. A turn error or a missing file gets no repair: that is the design's flow chart, where only the section
  check loops back.
- The turn's spend is added to `CloseoutState.Usage` before any stop or failure returns, so the stop path keeps it.
  `RunScope` adds that field and no phase, lane, or task scope does, so the summary's totals and per-model rows and every
  view that reads the rollup count it once.
- `CloseoutLine` renders `drafted`, `pending`, or `not drafted (<reason>)`. The run summary prints it as
  `- Close-out: <line>` in Outcome, and `status <slug>` prints `close-out: <line>` after the gate stage.
- Resume behavior is pinned by tests: a stopped run with `pending` drafts again (a blocked turn settles instead), and a
  stopped run with `drafted`, `failed`, or no saved field starts no turn.

## Deviations

- A failed draft's tree is reset to the pre-turn snapshot, so no half-written `closeout.md` survives and the "not
  drafted" line is literally true. The design only described the guard for a successful turn. The same reset drops any
  other edit a failed turn made.
- `lane.endPhase` no longer clears a `Pending: worker` marker when the saved step is `StepCloseout`. Without it, a run
  with no final gate resumes through the phase end and forgets the blocked close-out turn, so the design's
  resume-settles-the-turn promise could not hold for those runs. A stopped handoff turn still clears as before.
- The `status` line reads `orchestrate.CloseoutLine` from the run record instead of a new `runview` field. Status already
  holds the run, and the helper keeps the summary and status from drifting.
- The test fake now streams its usage before a turn can fail or block, so a failed or blocked turn can report spend like
  a real harness does. No existing test combined `usage` with a failure or a block.

## Open issues

- The repair prompt is plain text inside `closeout.go`, not part of `prompts/closeout.md`, so
  `implement.prompts.closeout` does not change its wording. It only restates the section contract the binary enforces,
  but a person who rewrites the draft template should know the repair turn speaks in the binary's voice.
- On a blocked resume the lane's session map may be empty, because the closeout lineup has fewer reviewers than the last
  phase and `resolveRoles` clears sessions when the agents differ. Herdr drives the continuation from `ResumePending`,
  which is what a blocked turn is, so the real path works; a headless adapter has no session to continue, but a headless
  run cannot block either.
- A draft that fails leaves the worktree clean but keeps the checkpoint from the phase handoff, so the run still lands
  its code and summary. Nothing marks the change as needing a manual close-out beyond the summary and `status` line.

## Next-phase notes

- `CloseoutLine` is the one formatter: the next task's `done` refusal should name the marker line itself
  (`closeout.md is still a draft: read it, delete "draft: true", then close, or pass --force`) and join the problem list
  inside `PlanDone`, beside `closeoutSections`.
- `TestRunCloseoutTurnErrorFailsSoft`, `TestRunCloseoutMissingFileFailsSoft`, `TestRunCloseoutRepairsOnce`,
  `TestRunCloseoutInvalidTwiceFailsSoft`, `TestRunCloseoutBlockedTurnResumesTheSameTurn`,
  `TestRunCloseoutResumeSkipsADraftedCloseout`, `TestRunCloseoutResumeSkipsAFailedDraft`, and
  `TestRunResumeWithoutCloseoutStateDoesNotDraft` cover this task. `TestStatusShowsTheCloseoutState` in
  `internal/cli` pins the status line.
- The docs task still owns `docs/concepts/orchestrated-runs.md` and `docs/reference/config.md`. The Run summary section
  has no close-out bullet yet, and there is no section describing the draft step, its soft failure, or its repair turn.
- `TestRunDraftsCloseout` now asserts the rollup split (task and phase do not carry the draft, the run does) and the
  summary's per-model row, so a change to `RunScope` or the summary table breaks it on purpose.

## Files touched

- `internal/cli/change_cmds.go`
- `internal/cli/cli_test.go`
- `internal/orchestrate/closeout.go`
- `internal/orchestrate/closeout_test.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/rollup.go`
- `internal/orchestrate/run_test.go`
- `internal/orchestrate/summary.go`
