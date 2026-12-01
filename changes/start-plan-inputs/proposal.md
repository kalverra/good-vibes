---
slug: start-plan-inputs
status: implementing
created: "2026-11-30"
summary: The orchestrator gathers the start plan's inputs in one function and reads the harness and model facts through one machine port, so the start screen, `--no-pick`, `--print`, and the resume preview share their inputs, not only their plan.
area: runs
complexity: medium
risk: low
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
