---
slug: deep-lens
status: implementing
created: "2026-11-23"
accepted_by:
    - adam
accepted_at: "2026-11-24T00:48:42Z"
amends:
    - architecture
complexity: low
risk: low
---

# Make the lens package answer every stage's lens question

## Context

A lens is asked three questions, one per stage:

- **Scaffold:** what sections does this stage add, and with what guidance?
- **Check:** is each lens section in this document present and filled?
- **Review:** what guidance block do reviewers get?

The lens package answers none of them. It only loads the configured lenses and filters them by stage. Each caller then
works out its own answer:

- The CLI converts lenses into scaffold sections, the same way, in `propose` and in `design`.
- `check` holds the "filled" rule: find the section by title, drop HTML comments, an unclosed comment runs to the end,
  and what is left must not be blank. It also wraps a load error into a finding.
- The run's prompt loader formats the `### Lens:` reviewer block and its "A point it fails is a `## Bad` issue" line.

```mermaid
flowchart LR
  L[lens: Load, For] --> CLI[cli: lensSections x2]
  L --> CK[check: section filled?<br/>comment stripping]
  L --> OR[orchestrate: Lens block format]
```

So the lens rules are spread over three packages. The package's own tests cover only loading and filtering. The filled
rule is tested through `check`, the reviewer block through prompt tests, and the scaffold through CLI output. A change
to what "filled" means, or to the reviewer wording, has to find the right caller first. The package is shallow: its
interface is almost as big as what it hides.

## Goals and non-goals

**Why now:** lenses are new and have few callers. The review-analysis change is about to add one more reader (its
inventory of existing guards). Moving the rules now is cheap; after more readers copy them, it is not.

**Success looks like:**

- The lens package answers all three questions behind a small interface. Callers ask; they do not rebuild the answer.
- The filled rule, the scaffold sections, and the reviewer block are tested once, through that interface.
- `check`, `propose`, `design`, and reviewer prompts produce byte-identical output to today, with and without lenses.
- Each caller keeps what is truly its own: `check` keeps status gating and finding shape, the CLI keeps template
  rendering, the prompt loader keeps the `.Context` override guard.

**Non-goals:**

- No change to lens behavior or to the repo-lenses ADR. The binary still only places sections and checks they are filled.
- Lens title validation stays in config. It must fail at config load, and config cannot import the lens package.
- The ADR copy in `done` stays config-free. Keeping only lens sections, or carrying design-stage lens sections into the
  ADR (they vanish today when the change folder is deleted), is a policy question the repo-lenses ADR left to revisit.
  It needs its own proposal.
- Sharing the HTML-comment rule with `change` close-out and PR body code. That belongs with change-record.
- The other deepening changes (run-branch-materialize, run-policy, github-host-port, change-record, close-step). None
  touch lenses.

## Decision

Make the loaded lenses a value with three questions on it. The lens package keeps the rules; each stage asks.

```mermaid
flowchart LR
  subgraph Before
    BL[lens: Load, For] --> BC[cli: build scaffold sections]
    BL --> BK[check: filled rule]
    BL --> BO[orchestrate: reviewer block]
  end
  subgraph After
    AL[lens: Load]:::new
    AL -->|sections for a stage| AC[cli: render template]
    AL -->|unfilled sections in a body| AK[check: findings + status gate]
    AL -->|reviewer guidance| AO[orchestrate: .Context guard]
  end
  classDef new stroke-width:3px
```

**Why this way.** Leaving the rules in callers keeps three packages in step by hand. Moving the whole flow (status gates,
findings, template rendering) into lens would make it import `change`, `check`, and `templates`, and pull policy into a
mechanism. This split moves only the lens rules, so lens stays a leaf that the three stages read.

**Why `low` complexity.** It moves existing code behind a new interface in one leaf package, with a clear pattern and no
new state or cross-package invariant.

**Why `low` risk.** Output must stay byte-identical, and the existing check, prompt, and scaffold tests pin it. A slip
fails a unit test. Nothing touches git, runs, or persistent state.

**Why amend `architecture`.** The Lenses diagram names the package as "Load, For". The lens package now owns the
scaffold, filled, and reviewer rules, so that box and its edges change.
