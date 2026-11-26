---
id: adr-review-gate-checks
title: Lock passing reviews into binary checks
type: decision
summary: Lock passing reviews into the binary's own checks alongside task completion.
area: review
closed: "2026-11-16"
---

# Lock passing reviews into binary checks

## Context

Today, the binary tracks TODO task completion with checkboxes in `design.md` and tracks run approval in `state.json`.
Those two signals can drift apart, and the binary's closing and check commands do not enforce that required reviews
passed:

- A run that stops in the final gate with open issues still has every TODO task checked off, so `implement` inspection
  thinks the change is ready for `good-vibes done`.
- `good-vibes commit` only prints a warning when the final gate has not approved a run.
- `good-vibes check` and `good-vibes done` check TODO boxes and close-out sections, not whether each configured reviewer
  approved the work.

If a run stops with unaddressed review feedback—or if review state is bypassed—nothing in the binary's core checks locks
the change from being treated as ready to close.

```mermaid
flowchart LR
  TASKS[all TODO tasks checked] --> CHECK[check and implement inspect]
  GATE[final gate stopped<br/>reviewers requested changes] -.->|not checked by| CHECK
  CHECK --> READY[reports all tasks done]
```

## Goals and non-goals

**Why now:** a failed review in the final gate leaves a change looking complete in `design.md` while the code still has
open reviewer issues. Passing reviews need the same binary enforcement as task checkboxes.

**Success looks like:**

- Each required reviewer's pass is recorded and checked by the binary—such as binary-owned review checkboxes or approval
  state—so unapproved reviews are visible in the change and run state.
- `good-vibes check` and `good-vibes done` refuse (unless `--force` is passed on `done`) when required reviews have not
  passed, naming which review or reviewer is still open.
- A run that ended without reviewer approval cannot be reported as ready to close.
- Single-session or `--no-reviewers` workflows where no review is configured continue to work according to config.

**Non-goals:**

- Letting agents tick review or task checkboxes themselves; the binary remains the only writer of record ticks.
- Changing how reviewers format their verdicts or how fix rounds work.
- Fixing interactive resume of a stopped final gate (covered by `resume-final-gate`).

## Decision

```mermaid
flowchart LR
  subgraph Before
    BR[reviewer approves] --> BS[saved in run state only]
    BD[done and check] --> BT[check TODO tasks only]
  end
  subgraph After
    AR[each reviewer approves] --> AT[binary records review pass]:::new
    AD[done and check] --> AC[verify tasks and required reviews passed]:::new
  end
  classDef new stroke-width:3px
```

Lock passing reviews into the binary's own checks alongside task completion. When reviewers are configured for a run or
final gate, each reviewer must record an approval (for example, binary-ticked review checkboxes or structured approval
state verified by `check` and `done`) before the change counts as complete. `good-vibes done` refuses to close an
unapproved change without `--force`, and `good-vibes check` reports missing or failed reviews clearly.

**Why this way.** Tying review approval into `check` and `done`—rather than relying only on `implement` or a warning in
`commit`—ensures no downstream step can treat an unapproved change as done. Keeping the binary as the sole writer of
review ticks preserves the invariant that agents cannot self-approve their own work.

**Why `medium`.** The change touches the change/design model or run-store validation, `check`, `done`, and the
orchestrator's review recording, while preserving compatibility for `--no-reviewers` configs and `--force` closes.

## Consequences

- Passing reviews are tracked in binary-owned `## Reviews` checkboxes in `design.md` and enforced by
  `change.Store.Done`, `check.Change`, `implement.Inspect`, and `cli.doneCmd` (alongside `run.Gate.Stage == approved` in
  `state.json`), preventing unapproved changes from being reported as ready to close.
- `RevertTicks` reverts agent edits to `## Reviews` alongside `## TODO`, preserving the invariant that only the binary
  records task and review ticks.
- `good-vibes check` emits a warning rather than an error when all TODO tasks are `[x]` and `## Reviews` has `[ ]` while
  `status != done`, so mid-run `verify` gates do not fail prematurely while `check` still surfaces open reviews.
- `good-vibes status` and `runview` expose open review counts (`reviews D/T`) and unapproved gate state
  (`gate: unapproved`).

## Alternatives considered

- **Checking only `state.json` without `design.md` checkboxes:** Rejected because `.good-vibes/runs/` is untracked and
  local to one checkout, and `internal/change` and `internal/check` do not import `internal/orchestrate`.
- **Letting reviewer agents edit `design.md` directly:** Rejected because it violates the `RevertTicks` invariant and
  risks corrupted checkboxes or self-approval without a valid verdict file.
- **Requiring `## Reviews` at `good-vibes design` time:** Rejected because reviewer lineups are chosen at `implement`
  time and `--no-reviewers` or single-session runs may have no reviewers.

## Implementation notes

- `ParseReviews` records syntax problems on `Reviews.Validate()` rather than failing `ParseReviews`, so `check.Change`
  can report every malformed line while `Store.Done` still inspects valid checkboxes.
- Approved reviewers are matched by their configured role index (`Roles[i].String()`) rather than only
  `Verdict.Reviewer`, because verdict front matter may omit the model or tier.
- `approveFinalGate` calls `foldSummary` when no `final` fix checkpoint was created, ensuring first-round final-gate
  approvals commit ticked `## Reviews` checkboxes onto the branch checkpoint.
- Changes without `## Reviews` (`0/0`), such as `--no-reviewers` or manual runs, do not block `done` unless an
  unapproved `run.Gate` exists in `state.json`.

## Follow-ups

None.
