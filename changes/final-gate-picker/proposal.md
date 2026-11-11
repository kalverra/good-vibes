---
slug: final-gate-picker
status: implementing
created: "2026-11-04"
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
  not say which pill is the fixer and which is the reviewer. The one review that matters is the least clear thing on
  the screen.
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

- *A run-level review line.* Above the phase rows, one line states the review plan in words: `Review: once, at the final
  gate — [top]`, or `Review: after every phase`, or `Review: none`. The default case becomes the first thing a person
  reads.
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
