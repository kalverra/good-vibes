---
slug: change-record
status: implementing
created: "2026-11-23"
accepted_by:
    - adam
accepted_at: "2026-11-24T00:48:42Z"
complexity: medium
risk: low
---

# Read a change's record through one module

## Context

A change says what it did in two places over its life. While active, the story lives in the proposal, the close-out, and
the run summary. After `good-vibes done`, it lives in the ADR, which `done` assembles from those same files. Two readers
need that story: `pr-body` and `publish`, which both draft a pull request.

Nothing owns the question "what is this change's record?" Each part is spelled by hand where it is used:

- **Where the files are.** The CLI's PR-body loader builds the ADR, proposal, close-out, and summary paths itself, and
  reads them from disk or from a git revision through its own helper.
- **Which section comes from which file.** The ADR assembly in `change` copies Context and Decision from the proposal
  and Overview and Consequences from the close-out. The PR-body parser repeats that mapping for an active change, and
  reads the same headings again from an ADR for a closed one. The two lists agree today only because someone kept them
  in step.
- **Where the ADR lives.** The path "decisions dir, then slug plus `.md`" is written out in the PR-body loader, in
  `done` (twice), in the dependency resolver, and in two places in the orchestrator.

The renderer's input shows the cost. It takes four raw file bodies (ADR, proposal, close-out, summary) and decides on
its own which one wins. So the renderer, a formatting module, also knows the change lifecycle.

```mermaid
flowchart LR
  subgraph today[Today]
    CLI[cli: pr-body and publish loader] -->|builds paths, reads disk or git| RAW[four raw file bodies]
    RAW --> RENDER[change: PR renderer]
    RENDER -->|re-derives section mapping| OUT[PR body]
    DONE[change: ADR assembly] -->|owns section mapping| ADR[ADR]
    DEPS[change: dependency resolver] -->|spells ADR path| ADR
    DONECLI[cli: done] -->|spells ADR path| ADR
  end
```

There is no known bug here. The cost is locality: a new close-out section, a renamed heading, or a moved ADR needs edits
in several packages, and the PR-body tests can only reach the mapping through the CLI.

## Goals and non-goals

**Why now:** two later changes lean on this. `github-host-port` reworks the same CLI PR-body file, and `close-step`
wants one place for the ADR path. Giving the record a home first lets both build on it instead of on hand-copied code.

**Success looks like:**

- One module in `change` answers: given a slug and a file source (the working tree or a git revision), what is this
  change's record? The answer is the same set of parts whether the change is closed (read from its ADR) or active (read
  from its proposal, close-out, and summary).
- The section mapping lives once. ADR assembly and the record reader share the heading names and aliases, so adding or
  renaming a section is a one-place edit.
- The PR renderer takes a record, not raw files. It no longer knows that ADRs exist.
- The ADR location is spelled once, and every caller asks for it.
- PR bodies and titles come out byte-for-byte the same on today's fixtures, closed and active, disk and git revision.
- The record is tested through its interface with an in-memory file source, with no git and no CLI.

**Non-goals:**

- Changing what a PR body or an ADR says. This change moves code; it does not change output.
- GitHub base URL and permalink lookup. Link resolution stays where it is; `github-host-port` puts it behind a port.
- The close flow itself: check order, force, provenance, and status machines belong to `close-step`. This change only
  gives that work one ADR path to call.
- Lens sections. `deep-lens` owns which lens sections exist and whether they are filled; the record carries a repo's
  extra proposal sections into the ADR the same way it does now.
- Run state. Run records, checkpoints, and the run view are untouched.

## Decision

Add a change-record module to `change`. It takes a slug, the configured changes and decisions folders, and a read-file
source. `change` ships the working-tree adapter; the git-revision adapter wraps `gitx` outside `change`. It returns the
change's record: title, Context, Decision, Overview, Consequences, and Phases, plus where each source file lives so the
CLI can turn paths into links. The ADR assembly in `done` and the record reader use one shared table of section names
and aliases. The PR renderer takes the record. The ADR path becomes one function that every caller uses.

```mermaid
flowchart LR
  subgraph before[Before]
    CLI1[cli loader] -->|paths + reads| RAW1[four raw bodies]
    RAW1 --> R1[PR renderer: picks ADR or active files, maps sections]
    D1[ADR assembly: maps sections] --> ADR1[ADR]
    P1[ADR path spelled in five files]
  end
  subgraph after[After]
    SRC[file source: disk or git rev] --> REC[NEW change record: one mapping, ADR or active]
    MAP[NEW shared section table] --> REC
    MAP --> D2[ADR assembly]
    LOC[NEW one ADR location] --> REC
    LOC --> D2
    CLI2[cli: pr-body, publish] -->|slug + source| REC
    REC -->|record| R2[PR renderer: formats only]
  end
```

**Why this way:** the alternative, moving the CLI loader into `change` as is, would keep the renderer choosing between
four raw files. Making the record the interface puts the lifecycle knowledge (closed or active, which file holds which
section) behind one seam, and leaves the renderer a pure formatter. A file-source port instead of a git dependency keeps
`change` free of `gitx` and lets tests use plain maps.

**Complexity is medium:** the work spans `change`, `cli`, and the orchestrator's ADR path, and the worker must keep the
closed and active paths, the "Goals" alias, and git-revision reads exactly equivalent; there is no subtle concurrency or
worktree state.

**Risk is low:** a mistake changes PR text or an ADR section, which the existing renderer, `done`, and publish tests
catch as fixture diffs; nothing here touches run state, git history, or the network.

No high-level doc changes: the `change` package already owns the lifecycle, and no term is redefined.
