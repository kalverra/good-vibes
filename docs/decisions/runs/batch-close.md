---
id: adr-batch-close
title: Draft close-outs during the run and close changes together
type: decision
summary: Add one agent turn after the final gate approves.
area: runs
closed: "2026-11-17"
---

# Draft close-outs during the run and close changes together

## Context

After a batch lands, each change still needs its close-out. Today that is a separate agent session per change: run the
`close` skill, which reads the proposal, design, summary, and every handoff, then writes `closeout.md`. A person reviews
it, then runs `good-vibes done <slug>`. For four changes that is four agent sessions, four reviews, and four `done`
commands, and `done` takes one slug.

The run already has everything a close-out needs. It wrote the handoffs and the summary, and its final gate reviewed the
whole change. Starting a fresh session later to re-read all of it costs time and money and needs a person to kick it
off.

The landing screen also points the wrong way. After landing it prints `next: good-vibes close <slug>`, but there is no
`close` command. `close` is a skill.

```mermaid
flowchart LR
  L[runs land] --> S1[close session A] --> R1[review A] --> D1[done A]
  L --> S2[close session B] --> R2[review B] --> D2[done B]
  L --> S3[close session C] --> R3[review C] --> D3[done C]
```

## Goals and non-goals

**Why now:** once runs and landing are batched, closing is the last per-change chore. It is also where a person's
attention is most worth saving: their time should go to reading close-outs, not starting sessions.

**Success looks like:**

- A finished run leaves a drafted `closeout.md` in the change folder, written by an agent at the end of the run.
- The person's job is to read and edit the drafts. No extra session is needed for a change that ran.
- `done` closes several changes in one command, in dependency order, and refuses the whole batch up front if any one is
  not ready, naming why.
- After landing, the next-step hint names a command or skill that exists.
- The `close` skill still works for a change that did not run, or to redo a draft.

**Non-goals:**

- Closing without a person. A person still reviews every close-out before `done`.
- Changing what a close-out contains or how `done` builds the ADR.
- Turning the `close` skill into a command.

## Decision

```mermaid
flowchart LR
  subgraph Before
    BL[run lands] --> BS[new close session]
    BS --> BR[person reviews] --> BD[done one slug]
  end
  subgraph After
    AR[run end:<br/>draft close-out]:::new --> AL[run lands]
    AL --> AP[person reviews drafts]
    AP --> AD[done several slugs]:::new
  end
  classDef new stroke-width:3px
```

Add one agent turn after the final gate approves. It follows the same rules as the `close` skill and writes the draft
into the change folder, so it lands with the branch. Config can turn the turn off or pick its model. `done` accepts
several slugs and checks every one before it touches any. The landing hint points at the review and `done`.

**Why this way.** Drafting in the run reuses context the run already paid for and needs no person to start it. Having
the binary write the close-out from templates would lose the judgment the close-out exists for. Leaving drafting to a
later session keeps today's cost. Batching `done` is cheap and removes repetition without changing its checks.

**Why `medium`.** It adds a step to the run loop after the final gate, with resume, usage, and checkpoint effects, and
changes `done` to validate a set before acting. The patterns exist; the implementer must keep resume and replay
deterministic across a new turn.

## Consequences

- Orchestrated runs now draft `closeout.md` automatically after the final gate approves, reusing the run's context and
  landing the draft with the branch.
- `good-vibes done` closes multiple changes in one command in dependency order, refusing the whole batch up front if any
  change is not ready.
- The landing screen now points to real next steps (`close` skill or `good-vibes done`) based on the close-out's state
  instead of a nonexistent `good-vibes close` command.
- Runs pay for one extra agent turn by default (`implement.closeout.draft = true`), though config can disable it or pick
  a cheaper worker.
- `change.CloseoutGuide` is shared verbatim between the draft prompt and both copies of the `close` skill, so guide
  edits must update the skill files and goldens together.
- `--force` on `good-vibes done` now also bypasses the `draft: true` check, printing every bypassed check in one notice
  line.

## Alternatives considered

- **A new checkpoint kind for the draft:** rejected because `CommitPlans`, phase grouping, task counts, and landing
  would all have to learn a new kind for a file that is not a task; folding into the last checkpoint matches
  `summary.md`.
- **Drafting after the run summary:** rejected because either the draft's spend would miss the summary totals or the
  summary would be written twice; passing the final reviewers' `Intent` and `Good` notes into the prompt supplies what
  the draft needs beforehand.
- **Drafting in a separate session or from binary templates:** a separate session keeps the manual per-change overhead,
  and templates would lose the judgment the close-out exists for.
- **Failing the run when the draft fails:** rejected because the code is already approved; a soft `failed` state with a
  saved reason lets the run finish `done` while leaving the `close` skill as a fallback.
- **No `draft: true` marker:** rejected because batch `done` would make it one keystroke to close unread drafts; the
  marker makes human review a recorded edit.
- **Requiring external `depends_on` targets to be closed before `OrderDone`:** rejected because `Dependencies.Met`
  already treats an active change at `done` as met, and requiring more would block valid batches.

## Implementation notes

- **Deviations from design:**
  - The decision doc type check stayed a single CLI check before the `PlanDone` loop (it is project-level, not per
    change), and `PlanDone` receives CLI-level checks (`unfinished-run`, `final-gate`, ADR id clash) via
    `DoneOptions.Checks` because `internal/change` cannot import `internal/orchestrate`.
  - When a draft turn fails, the worktree is reset to the pre-turn snapshot so no half-written `closeout.md` survives.
  - `lane.endPhase` preserves a `Pending: worker` marker when the saved step is `StepCloseout` so runs without a final
    gate can still resume a blocked close-out turn; when `implement.closeout.worker` is empty and there is no final
    gate, the worker falls back to the last phase's worker.
  - `--force` prints one fixed `forced: skipped ...` line listing every check it bypassed rather than running each check
    twice to report only what would have failed.
  - `docs/reference/config.md` had its `budget.max_lines` raised from 760 to 800 to fit the new close-out config section
    without splitting the key tables.
- **Limits:**
  - A run with no checkpoints (such as an all-ticked design) has nothing to fold `closeout.md` into, so the draft stays
    in the worktree and does not land on the branch.
  - The repair prompt for an invalid draft is plain text in `internal/orchestrate/closeout.go`, so overriding
    `implement.prompts.closeout` does not change the repair wording.
  - `OrderDone` loads each change's proposal a second time after `PlanDone` rather than taking the plans directly.
  - Non-interactive landing paths (`good-vibes commit --merge|--checkout`, or configured `merge`/`checkout` without the
    landing screen) still print no `next:` hint; only `landSession` uses `closeHint`.
  - `docs/concepts/change-lifecycle.md` still describes `done`'s close-out refusal without mentioning the `draft: true`
    marker.

## Follow-ups

- Update `docs/concepts/change-lifecycle.md` to document that `good-vibes done` refuses close-outs carrying
  `draft: true`.
- Reuse `closeHint` in `land-batch` and consider printing `next:` hints on non-interactive
  `good-vibes commit --merge|--checkout` landing paths.

## Docs checked

- docs/concepts/living-docs.md — still true: the only change in `internal/docs` is the timing of one fence test, and the
  doc's fence rules and checks are unchanged. (claude@claude-sonnet-5-5)
- docs/guides/agent-access.md — still true: it describes `guide` output and the `init`-written overview as the same
  text, which holds because the template and the root `AGENTS.md` block changed together. It only names the close step.
  (claude@claude-sonnet-5-5)
- docs/reference/doc-front-matter.md — still true: it documents fence lint rules and markers, and the test edit changes
  none of that behavior. (claude@claude-sonnet-5-5)
