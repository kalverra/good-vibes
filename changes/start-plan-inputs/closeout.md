# Close-out

## Overview

The start plan now takes its machine facts through one port, and one function prepares everything the start screen,
`--no-pick`, and `--print` render. A resume's position is decoded by the run record that owns it.

```mermaid
flowchart LR
  subgraph Before
    CAT1[tui.Catalog] -->|harnesses, model lookup, candidates| CLI1[cli: screen path and print path, each builds StartInput]
    CLI1 --> PS1[orchestrate.PlanStart]
    CAT1 -->|Catalog.PairWarnings| W1[pair warnings]
    CLI1 -->|reads gate, group, round| RUN1[run record]
  end
  subgraph After
    CAT2[tui.Catalog] -.->|implements| M[[orchestrate.Machine]]
    FAKE[orchestrate fakeMachine] -.->|implements| M
    CLI2[cli: start, --no-pick, --print] -->|StartRequest| PREP[orchestrate.PrepareStart]
    PREP --> M
    PREP --> PS2[orchestrate.PlanStart]
    PREP -->|plan, brief, todo, warnings| CLI2
    CLI2 -->|LoadResume| RES[orchestrate.Resume]
    RES --> POS[Run.Position]
  end
```

## Consequences

- **Easier:** One machine seam. A new harness or model fact extends `Machine` and `machineFacts`, and every reader picks
  it up; a caller that misses it fails to compile instead of silently getting nil facts.
- **Easier:** The start screen, `--no-pick`, and `--print` render one `PreparedStart`. Whether the screen opens is decided
  once, on `startInputs.opensScreen`, so profile loading and rendering cannot disagree.
- **Easier:** Planning rules are plain values in the `PrepareStart` table over `fakeMachine`, with no terminal, no
  discovery, and no CLI harness.
- **Easier:** Where a resume stopped is decoded once, by `Run.Position`, and `LoadResume` is the only loader. The resume
  preview and `--print --run` display the same answer.
- **Easier:** `TestStartPlanCharacterization` fell from 1,120 to 537 lines. It now pins printed text plus preview
  agreement, and the `PrepareStart` table owns the per-choice matrix.
- **Harder:** `PrepareStart` requires a non-nil `change.Store`. A caller that has only config and a directory builds one
  with `change.NewStore(cfg.ChangesDir(dir))`, which is what `prepareStart` does today even though `RunE` already holds a
  store for the same directory.
- **Harder:** A nil `Machine` is a real case, not an empty one: it trusts saved lineups and suggests nothing. Every new
  machine reader must go through `machineFacts` or it will drift from that behavior.
- **Harder:** `PrepareStart` reads the change before the dependency note prints, and `prepareStart` loads profiles
  first, so a broken profile now reports before a change error or an unready dependency.
- **Revisit:** `Run.Position` deliberately leaves phase and task on the run, so `positionLabel` still reads `run.Phase`
  and `run.Task` for the task form. The stage and round come from one decoded value, the task coordinates do not.

## Alternatives considered

- **Add a fifth loose machine field to `StartInput`.** Rejected: the next machine fact would need the same treatment, and
  both callers would keep assembling it. That is the duplication this change exists to remove.
- **One `Prepare` function with a resume flag.** Rejected: start and resume share the machine and the renderings, not
  their steps. A mode flag would move the branch into `orchestrate` and leave each half-used input carrying the other
  path's fields.
- **Put `PairWarnings` on the port.** Rejected: the port would hold policy, and the test fake would have to reimplement
  the warning rules instead of supplying facts.
- **Move `tui.Catalog` into `orchestrate`.** Rejected: the catalog also carries prices, quality scores, labels, and the
  menu, which only the screen reads. The port keeps the three facts planning needs.
- **Move the resume brief into `orchestrate`.** Rejected: it needs `runview.ChangeCopy`, and `runview` imports
  `orchestrate`.
- **Keep decoding the resume position in `cli`.** Rejected: the gate, group, and round are run-record facts that
  `orchestrate` owns. Two decoders would drift, and the stage names lived in `tui` while the fields lived in
  `orchestrate`.

## Implementation notes

- The design assumed one screen decision. In practice `prepareStart` and `chooseStart` each computed it, and they
  disagreed on `--print`, which could open a screen with no profile choices. The round-1 fix moved the decision onto
  `startInputs.opensScreen`; the two functions can no longer disagree.
- The same round found `positionLabel` reading `run.Round` for the task form. `Run.Position` already carries that round,
  so the label now reads the decoded value and leaves `Run` only for phase and task.
- `PreparedStart.Brief` stays full when `Flags.SetsRoles` is set. Only `StartInput.Brief` is dropped, because an explicit
  lineup applies to every phase. The screen and the warning risk still need the ratings. Dropping the outer brief during
  a cleanup would silently remove the rating roster and the high-risk warning.
- Warnings derive a role's model from its candidate, not from `Machine.ModelFor`. `ModelFor` is planning-only; a warning
  that needs an exact model must add a machine fact rather than reach for that method, or its text will stop matching
  today's output.
- `--print` on a new run now reads the brief through `InspectResume`, the same reader a resume uses, so it reads the
  latest handoff where the old hand-built brief did not. An unreadable handoff now fails `--print`. The brief is read
  once, and `Brief.Todo()` hands back the parsed TODO instead of validating the design again.
- `AllowDone` only changes the brief source. The default `PrepareStart` still refuses a finished TODO with the same error
  `implement.Inspect` gives, so the start path keeps refusing what `--print` accepts.
- A finished or invalid change now fails in `prepareStart`, which runs before the Herdr setup offer. The ordering is in
  place but no test pins it.

## Follow-ups

- Add a test that a finished change with Herdr detected errors before the setup offer, pinning the ordering `RunE` now
  relies on.
- Fold phase and task into `ResumePosition` so `positionLabel` takes one value and `cli` stops reading `run.Phase` and
  `run.Task` for the task form.
- Pass the `change.Store` that `RunE` already builds into `prepareStart` instead of constructing a second one from
  `cfg.ChangesDir(dir)`, or record why the second store is safe to keep.
- Decide whether `prepareStart` should load profiles after `PrepareStart` reads the change, so a broken change still
  reports before a broken profile, or keep the current order and accept that profiles win.
