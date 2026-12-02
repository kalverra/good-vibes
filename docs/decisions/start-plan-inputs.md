---
id: adr-start-plan-inputs
title: Give the start and resume plans one set of inputs
type: decision
summary: The orchestrator gathers the start plan's inputs in one function and reads the harness and model facts through one machine port, so the start screen, `--no-pick`, `--print`, and the resume preview share their inputs, not only their plan.
area: runs
touched:
    - GLOSSARY.md
    - internal/cli
    - internal/implement
    - internal/orchestrate
    - internal/tui
related:
    - commands
    - glossary
    - herdr
    - implement-sessions
    - orchestrated-runs
    - run-state
closed: "2026-12-01"
---

# Give the start and resume plans one set of inputs

## Context

The start-plan ADR made one pure function, `PlanStart`, the source of truth for a new run. The start screen,
`--no-pick`, `--print`, and the resume preview all show its answer. The plan is shared. Its inputs are not.

The implement command builds the start plan's input twice: once for the start screen and `--no-pick`, once for
`--print`. Each copy drops the rating brief when flags set the roles, builds the brief, opens the catalog, and passes
the catalog's facts in as three loose arguments: the probed harnesses, a model lookup, and the ranked candidates. Pair
warnings reach the same facts by a fourth route that runs through the screen's catalog type. Resume repeats the shape:
the resume preview and `--print --run` each load the resume plan, then read the run's gate stage, group integration
flag, and round straight off the run record to say where it stopped.

```mermaid
flowchart LR
  CAT[tui catalog] -->|harnesses| S1
  CAT -->|model lookup| S1
  CAT -->|candidates| S1
  CAT -->|harnesses, lookup, candidates| P1
  CAT -->|warnings| W[pair warnings]
  subgraph CLI[cli: implement command]
    S1[start screen and --no-pick: build input]
    P1[--print: build input again]
    R1[resume preview: load plan, read run fields]
    R2[--print --run: load plan, read run fields again]
  end
  S1 --> PS[orchestrate: PlanStart]
  P1 --> PS
  R1 --> RP[orchestrate: resume plan]
  R2 --> RP
  W --> ORCH[orchestrate: warning rules]
```

What this costs:

- **Every new input lands twice.** The pair-history change had to add the model lookup in both copies (`cf473c5`) and
  swap the installed-harness list for the probed one in both copies, plus the catalog (`6e7689c`). Nothing makes a third
  caller, or a missed copy, fail.
- **Run fields read outside their owner.** Where a resume stopped is a fact about the run record, which `orchestrate`
  owns. Today `cli` decodes it, using stage names that `tui` defines.
- **Tests go through the terminal.** The only proof that the screen and `--print` agree is a 1,120-line test that drives
  the whole CLI. A planning rule cannot be tested as a plain value with a stand-in for the machine, because there is no
  one thing to stand in for.

## Goals and non-goals

**Why now:** pair history just showed the cost. Every rule that reads the machine's harnesses or models, and every new
run setting, pays it again.

**Success looks like:**

- One orchestrator function turns config, the change, the flags, and the machine into the start plan, its brief, and its
  default pair's warnings. The start screen, `--no-pick`, and `--print` render that one result.
- The orchestrator reads harness and model facts through one small interface. The screen's catalog is one implementation
  and a test fake is the other, so a planning test needs no terminal and no discovery.
- Where a resume stopped is answered by `orchestrate`. The resume preview and `--print --run` render the same answer.
- The characterization test stays green through the move, then shrinks to "the preview prints the plan" once plain-value
  tests in `orchestrate` cover the rules it pinned.

**Non-goals:**

- Changing what any screen, `--print`, or run shows or does.
- Changing the start plan's rules, the pair sources, the history ranking, or the warning rules.
- Changing how discovery, pricing, or quality data is fetched, cached, or refreshed.
- Moving the start screen's resume brief (which copy of the change it shows) out of `cli`. That reads the run view,
  which sits above `orchestrate`.

## Decision

Give the orchestrator one **machine** port: the harnesses discovery probed, a role's exact model, and the ranked
candidates. Add one function that gathers a new run's inputs into a prepared start, and let the run record answer where
a resume stopped. The CLI's two paths become two renderings of one result.

```mermaid
flowchart LR
  subgraph Before
    direction LR
    CAT1[tui catalog] -->|3 loose facts, x2| CLI1[cli: screen path, print path]
    CAT1 -->|warnings route| ORCH1[orchestrate]
    CLI1 -->|PlanStart input x2| ORCH1
    CLI1 -->|reads gate, group, round x2| RUN1[run record]
  end
  subgraph After
    direction LR
    CAT2[tui catalog] -.->|implements| M[[machine port]]:::new
    FAKE[test fake]:::new -.->|implements| M
    CLI2[cli: render screen or print] -->|config, change, flags, machine| PREP[[orchestrate: prepare start]]:::new
    PREP --> M
    PREP --> PS2[PlanStart]
    CLI2 --> POS[[orchestrate: resume position]]:::new
  end
  classDef new fill:#d4f4dd,stroke:#2a7
```

The port holds facts only. Warnings stay an orchestrator rule that reads the port, so the catalog does not carry policy.
Two implementations, the catalog and a fake, make it a real seam rather than an indirection.

This beats adding a fifth field to the input struct, because the next machine fact would need it too and every caller
would still assemble it. It beats one function with a resume flag, because the start and resume paths share the machine,
not their steps, and a mode flag would only move the `if`. It beats moving the catalog into `orchestrate`, because the
catalog also carries prices, quality scores, and menu labels that only the screen uses.

`complexity: medium` fits because the work spans `cli`, `orchestrate`, and `tui` and must keep subtle input rules exact:
a missing machine trusts saved lineups, a harness never probed keeps its lineups, `--print` accepts a finished TODO
while the start path refuses it, and flags that set roles drop the rating brief. `risk: low` fits because nothing
persists or touches git, a wrong default shows on the start screen or in `--print` before a run spends anything, and the
characterization test plus existing resume-print tests pin every output the move could change.

No high-level doc needs an amendment: `ARCHITECTURE.md` already says `orchestrate` owns the start and resume plans, and
this change makes that true for their inputs. The glossary gains one new term, **Machine**, which needs no amendment.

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
- **Easier:** The start screen, `--no-pick`, and `--print` render one `PreparedStart`. Whether the screen opens is
  decided once, on `startInputs.opensScreen`, so profile loading and rendering cannot disagree.
- **Easier:** Planning rules are plain values in the `PrepareStart` table over `fakeMachine`, with no terminal, no
  discovery, and no CLI harness.
- **Easier:** Where a resume stopped is decoded once, by `Run.Position`, and `LoadResume` is the only loader. The resume
  preview and `--print --run` display the same answer.
- **Easier:** `TestStartPlanCharacterization` fell from 1,120 to 537 lines. It now pins printed text plus preview
  agreement, and the `PrepareStart` table owns the per-choice matrix.
- **Harder:** `PrepareStart` requires a non-nil `change.Store`. A caller that has only config and a directory builds one
  with `change.NewStore(cfg.ChangesDir(dir))`, which is what `prepareStart` does today even though `RunE` already holds
  a store for the same directory.
- **Harder:** A nil `Machine` is a real case, not an empty one: it trusts saved lineups and suggests nothing. Every new
  machine reader must go through `machineFacts` or it will drift from that behavior.
- **Harder:** `PrepareStart` reads the change before the dependency note prints, and `prepareStart` loads profiles
  first, so a broken profile now reports before a change error or an unready dependency.
- **Revisit:** `Run.Position` deliberately leaves phase and task on the run, so `positionLabel` still reads `run.Phase`
  and `run.Task` for the task form. The stage and round come from one decoded value, the task coordinates do not.

## Alternatives considered

- **Add a fifth loose machine field to `StartInput`.** Rejected: the next machine fact would need the same treatment,
  and both callers would keep assembling it. That is the duplication this change exists to remove.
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
- `PreparedStart.Brief` stays full when `Flags.SetsRoles` is set. Only `StartInput.Brief` is dropped, because an
  explicit lineup applies to every phase. The screen and the warning risk still need the ratings. Dropping the outer
  brief during a cleanup would silently remove the rating roster and the high-risk warning.
- Warnings derive a role's model from its candidate, not from `Machine.ModelFor`. `ModelFor` is planning-only; a warning
  that needs an exact model must add a machine fact rather than reach for that method, or its text will stop matching
  today's output.
- `--print` on a new run now reads the brief through `InspectResume`, the same reader a resume uses, so it reads the
  latest handoff where the old hand-built brief did not. An unreadable handoff now fails `--print`. The brief is read
  once, and `Brief.Todo()` hands back the parsed TODO instead of validating the design again.
- `AllowDone` only changes the brief source. The default `PrepareStart` still refuses a finished TODO with the same
  error `implement.Inspect` gives, so the start path keeps refusing what `--print` accepts.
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

## Docs checked

- docs/concepts/orchestrated-runs.md — still true: pair warning text, the `--print` resume wording (`final gate` and
  `integration` stages), and the catalog-with-no-data behavior are unchanged. (claude@claude-sonnet-5-5)
- docs/guides/herdr.md — still true: it covers Herdr setup and run telemetry, and the finished-change refusal still
  comes before the Herdr offer. (claude@claude-sonnet-5-5)
- docs/reference/commands.md — still true: flags, the dependency gate before the screen, and `--print` behavior are
  unchanged. (claude@claude-sonnet-5-5)
- docs/reference/run-state.md — still true: saved run fields are unchanged. `Run.Position` only decodes fields the doc
  already describes. (claude@claude-sonnet-5-5)
