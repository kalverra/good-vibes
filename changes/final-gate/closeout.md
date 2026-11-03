# Close-out

## Consequences

A run now ends with one answer instead of a handoff. The final verify and the final review judge the whole change, the
summary says what the run did and cost, and landing is a step the run can take itself. Before, the last phase's handoff
was the end, and a person had to remember `commit --merge` and then clear the untracked change folder before the merge
would work.

Easier: a project can keep the per-phase loop cheap and spend its slow verify and strongest reviewer once, at the end.
The final roles live beside the phase roles, so a profile can set them without a second mechanism. A finished run leaves
`summary.md` for the close-out and for `status`, so nobody reconstructs the story from `state.json` and every handoff.

Harder: runs can take much longer, because final verify runs on the whole tree and a fix round runs it again. The final
worker sees every file and can undo an earlier phase, so the whole-change review and the separate `final` checkpoint
carry more weight. Landing now moves files in the main tree and leaves a backup, which a person should not have to
discover after the fact. Two new surfaces, `summary.md` and the gate state, have to stay in step with the checkpoints
they report.

Revisit: the 200 KB diff cap, the rule that any landing mismatch stops the merge, and whether a resume should keep the
fix-round count it already spent instead of starting a fresh budget.

## Alternatives considered

- **A final phase in the design.** Rejected: a phase needs tasks, ticked boxes, and a handoff, so the gate would land as
  work and appear in the roster. The gate has none of those.
- **An agent-written summary.** Rejected: it costs tokens and can invent results. The binary renders the summary from
  the run state and handoffs, so the same run always gives the same file.
- **Leaving landing as a separate command.** Rejected: the end of a run had no single next step, and the untracked
  change folder made the merge fail on the first try.
- **Comparing the branch with `HEAD..branch` to find landing blockers.** Rejected during implementation: it listed files
  only the main checkout changed and refused merges that would have been clean. The merge base is the right comparison.
- **Saving the gate as another cursor field.** Rejected: the gate has its own stage, round, feedback, and verdicts, and
  a crash in the middle must resume at that stage without redoing the last handoff.

## Implementation notes

- A resume gives the gate a fresh fix budget. `GateState.Round` counts fix turns in the current invocation, so a run
  that fixes, stops, and resumes can spend more rounds than one uninterrupted run, and the `final` checkpoint covers
  only the last invocation's usage.
- The summary's `generated` time is the last save before `finish`. The save that marks the run done does not rewrite it.
- The generated summary must match the docs linter's paragraph shape. `rumdl` joins consecutive metric lines and drops
  the trailing blank line, so `BuildSummary` emits the joined line and ends with one newline. A layout change must move
  the golden files and the generator together.
- A done run's `status` reads the run through its worktree. Once a real-commit run or landing removes the worktree, the
  gate stage and summary path lines may not print, even though `summary.md` stays in the change folder.
- Checkout does not run the landing backup move; only merge protects a matching main-tree change folder.
- A run saved before this change has no `Gate`, `Final`, or `ChangeCopy`. It finishes as before, and landing falls back
  to comparing against the branch blob.

## Follow-ups

- Persist the gate's fix rounds across resumes, so the round budget and the `final` checkpoint cover the whole gate.
- Make `status` find a finished run without its worktree, for example by saving the gate stage and summary path on the
  change record.
- Print the configured landing mode for a stopped run, and show a planned summary path only once the file exists.
- Add a timeout for verify commands, separate from `call_timeout`, so a stuck final suite does not hold the run until
  `max_run_duration`.
- Make `change.HandoffSection` check the heading level, or correct its comment, so a nested `#### Done` cannot be read
  as the `## Done` section.
