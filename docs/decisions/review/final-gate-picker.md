---
id: adr-final-gate-picker
title: Make the final gate pickable, and make review plans readable
type: decision
summary: '**The final gate is one more lineup boundary.** When the gate begins and a role picker is set, the run asks for the gate''s lineup through the same picker the phases use, prefilled with the saved final lineup.'
area: review
closed: "2026-11-05"
---

# Make the final gate pickable, and make review plans readable

## Context

An orchestrated run asks for agents at every phase boundary when the picker is on (`--pick-phases`, or the dashboard
picker over a running run). Each phase gets a form with its worker and reviewers, prefilled from the roster, and the
answer is written back to the roster. Two things are wrong with how this looks and works today.

**The final gate has no picker.** When the last phase ends, the gate starts with the lineup saved at the start screen —
or resolved from config — and no picker ever opens for it. A person who watches the run reach the gate and wants a
different final reviewer (say a stronger model for the whole-change review, or a cheaper one because the diff turned out
small) has no way to say so. The only fixes are to stop the run and edit config, or to have predicted the right lineup
before the run started. The start screen's final gate row helps only before the run begins.

**The start screen implies reviews that do not happen.** The default review cadence is `change`: phases get no review of
their own, and the reviewers run once, in the final gate, over the whole change. But the screen does not say that.

- Every phase row reads `review at end`. Beside a phase, "end" sounds like the end of that phase.
- Selecting a phase opens a `Reviewers (1)` list on the right, full of agents that will never review that phase. They
  are saved only so they can come back if the person switches the phase to `phase` or `task` cadence.
- The final gate row reads `reviewers from run` and `[mid] + [top]`. It does not name the final reviewers, and it does
  not say which pill is the fixer and which is the reviewer. The one review that matters is the least clear thing on the
  screen.
- A run with no final reviewers and change cadence has no review at all. The row says `review none`, in the same muted
  tone as everything else.

Effort has a smaller version of the same problem. The header shows the change's rating and each phase row shows its own,
but the phase rating is a bare muted `med` with no label. A rating the phase inherits from the change looks the same as
one the phase set itself. A person cannot tell which phases were rated and which were not.

## Goals and non-goals

**Why now:** the picker already covers every other moment agents are chosen. The final gate is the one boundary where
the lineup is fixed at start time, and it is also the boundary where the choice matters most — the final reviewers judge
the whole change, not one phase. And the start screen is where people decide how much review a run gets. It should say
plainly what they are choosing.

**Success looks like:**

- When the run reaches the final gate and the picker is on, the same agent form opens for the gate's worker and
  reviewers, prefilled with the saved final lineup. Confirming or editing replaces the saved lineup; dismissing keeps
  it. A resume into the gate behaves the same way. `--no-pick` and non-terminal runs keep today's behavior exactly.
- A person looking at the start screen can answer three questions without opening a row: who builds each phase, who
  reviews, and when. In the default setup, the screen says that review happens once, at the final gate, and names the
  reviewers there.
- A phase reviewed at the end of the change shows its worker only, and says the final gate reviews it. Its detail pane
  does not list reviewers that will not run.
- The final gate row names its fixer and its reviewers, labeled as such.
- A run that reviews nothing says so in a warning tone.
- Effort shows with a label for the change and for each phase, and a phase marks whether the rating is its own or comes
  from the change.

**Non-goals:**

- Changing how the final lineup is resolved from config, or what the start screen's final gate row already does.
- Editing final verify commands or `final.max_rounds` in the picker; run settings own those, as with phases.
- Picking agents mid-gate (between fix rounds). The choice happens once, when the gate begins.
- Changing how cadence works, or what a `change`, `phase`, or `task` cadence runs. This is about what the screen says,
  not what the run does.
- Changing how effort is rated or mapped to profiles. The screen shows the rating; it does not set it.

## Decision

**The final gate is one more lineup boundary.** When the gate begins and a role picker is set, the run asks for the
gate's lineup through the same picker the phases use, prefilled with the saved final lineup. The answer replaces the
saved final worker and reviewers; a dismissed picker keeps them. The run then proceeds through verify, fix, and review
with whatever lineup it holds, unchanged.

**The screen shows what runs, and when.** The start screen and the pickers draw from one rule: show a role only where it
does work.

- *A run-level review line.* Above the phase rows, one line states the review plan in words:
  `Review: once, at the final gate — [top]`, or `Review: after every phase`, or `Review: none`. The default case becomes
  the first thing a person reads.
- *Phase rows by cadence.* A change-cadence phase shows its worker and `final review`. A phase or task cadence phase
  shows its worker, its reviewers, and `review per phase` or `review per task`. No row ever shows reviewers that will
  not run.
- *One vocabulary everywhere.* `final review` and `no review` replace `review at end` and `review none` on every
  surface: the start screen, the pickers, `--print`, `status`, the watch view, the feed, and the herdr board. A phase
  should read the same wherever a person looks at it.
- *The detail pane follows the row.* For a change-cadence phase the reviewer section becomes one line saying the final
  gate reviews this phase, with a pointer to the final gate row. The saved reviewers stay saved and come back when the
  cadence changes, as they do today.
- *The final gate row carries the weight.* It is the one place that names the final reviewers, with labeled pills for
  fixer and reviewer. When the reviewers come from the run, it says which ones, not just that they did. It is the
  visually strongest row after the phases, because it is the one review every run has.
- *No review is loud.* When nothing reviews, the run-level line and the gate row use the warning tone.

**Effort gets labels and a source.** The header keeps `Effort:` for the change. Each phase row says `effort med`, in
full tone when the phase carries its own rating and muted with `(from change)` when it inherits one. A phase with no
rating anywhere shows nothing, as now. This is the same data on screen, said so it can be read.

The alternative for the picker — a final row inside the phase-boundary form, like the start screen has — was rejected.
The start screen needs that row because it plans every boundary up front; the boundary picker answers one boundary at a
time, and the gate is simply the last one. Reusing the same picker keeps one form, one code path, and one mental model:
every time agents are chosen, the same screen appears.

The alternative for the review wording — keep every row as is and add a help line — was rejected. A help line explains a
screen that misleads; it does not fix it. The rows are what people scan, so the rows should be right.

The final gate picker and the start screen use the same labels. The gate picker opens with a short line saying the gate
reviews the whole change, so the choice reads the same at the boundary as it did at the start.

## Consequences

The final gate is now a picker boundary like every phase. With the picker on, an orchestrated run asks for the gate's
worker and reviewers once, after the gate saves its position. A confirmed answer becomes the gate's own lineup, a
dismissed or unchanged answer keeps what the run resolved, and a crash or resume reopens the same form without losing
the gate's stage. `--no-pick`, non-terminal runs, and explicit `--worker`/`--reviewer` flags keep the silent path.

Every surface now names review the same way. `final review` and `no review` replace `review at end` and `review none` at
their source, so the start screen, both pickers, `--print`, `status`, the watch view, the feed JSON, and the herdr board
agree. A change-cadence phase row no longer lists reviewers that will not run; the detail pane points at the final gate
and at `c` instead, and the saved reviewers return when the cadence changes.

The start screen states the review plan in one header line and shows a role only where it does work. The final gate row
names its fixer and reviewers with labeled pills, says `reviewers from run` when it inherits them, and warns when
nothing reviews. Effort carries a label per phase plus `(from change)` when the rating is inherited.

Harder: a phase row is three lines, so six phases plus the final row cost 21 lines. The phase window is sized from the
form height with a fixed allowance for the header, footer, and scroll notes, which is fine at 120 columns and at 80x24
but can clip if a very narrow terminal wraps the header past the estimate. Hiding change-cadence reviewers is deliberate
but surprising: a person who set reviewers on a phase no longer sees them until pressing `c`.

The feed's `review_label` value changed. The repo's own readers print it and never match on it, and PoC status allows
the break, but an outside script that compared the string would see a different value.

## Alternatives considered

- **A final row inside the phase-boundary form.** Rejected. The start screen plans every boundary up front, but a
  boundary picker answers one boundary at a time, and the gate is simply the last one. Reusing one picker keeps one
  form, one code path, and one mental model.
- **A separate `FinalRolePicker`.** Rejected. Two callbacks mean two wirings in the CLI, the dashboard, and the plain
  picker, which would drift. A `Final` flag on the existing request keeps one path.
- **Ask for the gate lineup before `beginFinalGate`.** Rejected. The crash case would lose the gate position; asking
  after the save makes a dismissed or crashed form resume into the gate and ask again.
- **Keep a help line above the old labels.** Rejected. A help line explains a screen that misleads; the rows are what
  people scan, so the rows should be right.
- **Keep the old labels on `status`, the feed, and the chip.** Rejected. One concept with two names is the confusion the
  change removes, and a second string table would have to be kept in step.
- **Drop change-cadence reviewers from the roster to hide them.** Rejected. They would not come back when the cadence
  changes.

## Implementation notes

- The gate ask validates the picked lineup before saving, which the design did not ask for. It keeps a bad answer from
  reaching the gate; the round budget is restored first so the run's setting is what gets checked. `sameReviewers` was
  split out of `sameAgents` so both checks compare reviewers the same way.
- `PlanReview` skips a phase with no reviewers, so a phase-cadence phase whose reviewers were cleared reads `no review`
  instead of being counted as reviewed. This came out of the final fixes, not the design.
- The design named one `lineupPills(lineup, labels)` helper. It takes the worker label and review text explicitly
  instead, because the final row labels its worker `fix` and a change row prints the final-review label with no reviewer
  pills. `effortTag`/`effortTagText` render the row tag while the existing `effortBadge` stays on the header.
- `phaseWindow` subtracts the resume header's lines (one, or two with a stop reason). Without it a resume at some
  heights spends the extra line on the pane and pushes the final gate off-screen.
- Cadence is inert in gate mode, and a boundary picker now allows `c` from the agents pane because it has no phase pane.
  Those are different forms and the gate form must not grow phase rows.
- A resumed run warns about an empty gate from its saved final verify commands, not today's config.
- Beyond the design, phase 1 raised `herdr checkTimeout` from 30s to 90s because `herdr-app check` opens a hidden window
  and can take over a minute on a loaded machine. The final fixes reverted it to 30s, and the full suite under parallel
  load still fails `TestCheckEmbeddedMod` there. The bound is a test-stability choice, not a picker behavior, and it is
  the one open thread from this change.

## Follow-ups

- Settle the `herdr checkTimeout` bound. The full suite under load exceeds 30s; either raise the bound again or make the
  check test tolerate a slow machine, and say which in `internal/herdr/install.go`.
- If very narrow terminals matter, compute the phase window's header and footer allowance from the rendered lines
  instead of a fixed count. Today only 120 columns and 80x24 are promised and tested.
- Picking agents between gate fix rounds was a non-goal. Propose it if people want to swap the final reviewer after
  seeing the first round's issues.
