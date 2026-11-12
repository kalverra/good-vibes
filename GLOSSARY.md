# Glossary

The words good-vibes uses for its own domain. Code, docs, and change folders should use these names.

## Change lifecycle

- **Change** — one unit of work, kept in `changes/<slug>/` while it is active. It moves through proposed, accepted,
  designed, implementing, and done.
- **Proposal** — `proposal.md`. Says why a change is worth making, its goals and non-goals, and the chosen direction.
- **Design** — `design.md`. Says how the change works. Its `## TODO` section is the plan a run follows.
- **Handoff** — `changes/<slug>/handoffs/phase-<n>.md`, the Markdown note written at the end of a phase for whoever
  picks up the next one. Later prompts, checkpoints, and close-out read this note.
- **Close-out** — `closeout.md`. Written when every phase is done. `good-vibes done` folds it into an ADR.
- **ADR** — a decision record in `docs/decisions/`. The lasting record of a closed change.
- **Living docs** — `docs/`. They describe the system as it is now, not its history.

## Runs

- **Run** — one orchestrated pass of `good-vibes implement` over a change. Its record is `state.json` in the run folder.
- **Phase** — a `### Phase N` heading in the TODO. Runs in order unless it shares a parallel group.
- **Task** — one checkbox in a phase. The worker does one task per turn loop, and reviewers approve it.
- **Parallel group** — next-door phases marked with the same `Parallel:` name. Their phases can run at the same time.
- **Team count** — how many phases of a parallel group run at once (`implement.teams`).
- **Lane** — where one phase runs. The run lane runs sequential phases, integration, and the final gate in the run's
  worktree. A group lane runs one grouped phase in its own worktree and saves its progress in its own lane record.
- **Landing** — merging a finished group lane back into the run's tree, in design order.
- **Integration** — the round that fixes conflicts or a failed verify after lanes land.
- **Final gate** — the optional last step after every phase: verify commands plus final reviewers.
- **Checkpoint** — a saved record of one finished task or handoff, with its commit and usage.
- **Transcript** — the complete terminal output of one harness turn, saved under `.good-vibes/runs/<id>/`, for
  diagnosing that turn. The phase handoff has no transcript: the binary assembles it into the Markdown note from the
  task notes.
- **In-flight** — usage from turns that have run but are not yet in a checkpoint.
- **Worktree** — the git worktree a run or lane works in. The main tree holds the main copy of the change.

## Roles

- **Role** — a slot in a run: the worker, or reviewer N. Each role runs one harness agent.
- **Worker** — the role that writes code for a task.
- **Reviewer** — a role that reviews a task or phase and writes a verdict.
- **Lineup** — the worker, reviewers, and round budget for one phase.
- **Roster** — the saved lineup for every phase of a run. Phase boundaries follow it.
- **Review cadence** — when a phase's reviewers run: `change` defers the phase to the final gate, `phase` reviews after
  the phase, and `task` reviews after every task.
- **Review plan** — where a run reviews, from the roster and the final gate: which phases review per phase or per task,
  and whether the final gate reviews. The start screen's `Review:` line says it in the same words as `status` and the
  feed: `final review`, `review per phase`, `review per task`, or `no review`.
- **Profile** — a saved set of run settings that `--profile` starts from.
- **Harness** — an agent CLI good-vibes drives, such as Claude, OpenCode, or agy, through a harness adapter.
- **Step** — what a harness turn is for: a task, a fix, a handoff, an integration, or a final turn. It travels on the
  harness request next to the role.

## Read models

- **Usage** — the spend of one or more turns: active time, cost (and whether cost is known), and input, output, and
  cached tokens, with a per-role split.
- **Usage rollup** — the one function that totals usage for a run, phase, lane, or task scope. It holds the rules for
  unknown cost, in-flight turns, and lanes that have or have not landed.
- **Run view** — the one read-only answer to "what is this run doing": run record, which copy of the change to show,
  task and phase progress including lane ticks, phase state, lane rows, latest reviews, and usage. Status, watch, the
  status feed, and the TUI dashboard all render it.
- **Phase state** — done, active, or queued. Decided by the run view.
- **Status feed** — the JSON from `good-vibes status --json`. A wire shape over the run view for the Herdr panel.
- **Resume plan** — what a resume will run: roles, roster, final gate lineup, and team count. The saved run sets its
  defaults. The preview shows it, the person can change any of it, and the run starts from it.
