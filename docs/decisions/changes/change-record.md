---
id: adr-change-record
title: Read a change's record through one module
type: decision
summary: Add a change-record module so the change flow and PR renderer share one section table.
touched:
    - internal/change
    - internal/cli
    - internal/gitx
    - internal/orchestrate
related:
    - change-lifecycle
    - commands
    - orchestrated-runs
area: changes
closed: "2026-11-24"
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

## Overview

A change's record now has one owner. `change.ReadRecord` takes a `FileSource`, a `Layout`, and a slug, and returns a
`Record` whether the change is closed or active. The CLI no longer builds four raw bodies, and the PR renderer no longer
knows that ADRs exist.

```mermaid
flowchart LR
  subgraph before[Before]
    CLI1[cli: pr-body / publish] -->|builds four paths, reads disk or git| RAW[four raw bodies]
    RAW --> R1[PR renderer: picks ADR or active, maps sections]
    D1[ADR assembly] --> ADR1[ADR]
    P1[ADR path and headings spelled in several files]
  end
  subgraph after[After]
    SRC[FileSource: DirSource or gitx.FilesAt] --> REC[change.ReadRecord]
    MAP[sections.go: one heading table] --> REC
    MAP --> D2[ADR assembly and summary writer]
    LOC[change.ADRFile / ADRPath] --> REC
    LOC --> D2
    CLI2[cli: pr-body / publish] -->|slug + source| REC
    REC -->|Record| R2[PR renderer: formats only]
  end
```

## Consequences

- **Easier:** adding or renaming a close-out section is one edit in `sections.go`. The ADR assembly, record reader, and
  run-summary writer read the same constants, so they cannot drift.
- **Easier:** `pr-body` and `publish` share one reading path. Both call `ReadRecord`, one over `DirSource` and one over
  the pushed revision, so closed, active, and git-revision output stay equivalent.
- **Easier:** record reading is tested through its interface. `MemSource` fixtures cover every case without git or the
  CLI, and the `renderADR` round-trip test ties the ADR writer to the reader.
- **Easier:** the PR renderer is a pure formatter. `RenderPRBody` takes a `Record` and returns a string.
- **Easier:** the ADR location is one function. `ADRFile` is the only place that spells the `.md` suffix, and `ADRPath`
  is the only place that joins it to a decisions folder.
- **Harder:** the two `FileSource` adapters must stay equivalent. `DirSource` maps only `fs.ErrNotExist` to missing,
  while `gitx.RevFiles` inherits `ShowAt`'s empty-versus-missing behavior.
- **Harder:** `ReadRecord` is lenient by design. A malformed close-out or summary yields empty record fields rather than
  an error, so a broken PR body surfaces as missing text, not a failed command.
- **Revisit:** a present but empty ADR counts as closed. The old loader fell back to the proposal on empty ADR bytes;
  the record reader does not.
- **Revisit:** `config.builtinSectionTitles` still repeats the shared heading names by hand because `config` cannot
  import `change`.

## Alternatives considered

- **Move the CLI loader into `change` unchanged.** Rejected: the renderer would still choose among four raw bodies and
  re-derive the section mapping, so the lifecycle knowledge would stay split.
- **Pass a `*gitx.Repo` into `change`.** Rejected: `change` sits below `gitx`, and the import would invert the layering.
  A small `FileSource` port keeps `change` free of git and lets tests use a map.
- **Widen `Record` to carry lens sections and close-out follow-ups.** Rejected: no current reader needs them, and the
  wider interface would be a guess. `close-step` can add fields when it has a reader.
- **Keep `RenderPRBody`'s error return for signature stability.** Rejected at the final gate: it could never fail, so
  callers carried a dead branch. The function now returns only a string.

## Implementation notes

- The design gave `RenderPRBody` an error return. The final gate found it advertised a failure that could not happen, so
  it returns a string and both callers dropped the check.
- The run-summary writer outlived the first pass still writing `## Phases` and `## Docs checked` as literals. The final
  fix moved both onto the shared constants, so the reader, ADR renderer, and summary writer now agree.
- ADR paths built for Windows kept backslashes. `recordPaths` now normalizes the ADR path with `filepath.ToSlash`, and
  the slash join in the orchestrator uses `path.Join`.
- An empty ADR wins over a stale active folder, and an empty committed file is reported as missing because `ShowAt`
  returns nil for both. No valid record file is empty, but `close-step` should decide the status semantics before it
  relies on an empty ADR.
- `pr-body` no longer validates the slug itself; `ReadRecord` validates first, so the duplicate check is gone.
- Limit for maintainers: `Record` carries only Context, Decision, Overview, Consequences, and Phases. Extra proposal
  sections still reach the ADR, but nothing else reaches the PR path.

## Follow-ups

- The `github-host-port` change should put link resolution behind a port and reuse `recordLayout` in `internal/cli`,
  rather than rebuilding change paths in the link resolver.
- The `close-step` change should call `change.ADRPath` for every ADR location and decide whether an empty ADR counts as
  closed, then make `ReadRecord` and the close checks agree.
- Make `FileSource` distinguish a missing file from an empty one if a reader needs it, and bring `gitx.RevFiles` in line
  with `DirSource`.
- Remove the hand-kept duplicate of section titles in `config.builtinSectionTitles`, or generate it from `change` so a
  renamed heading cannot go stale.
- Extend `Record` with the close-out follow-ups and lens sections once a reader such as a richer PR body or the close
  flow needs them.

## Docs checked

- docs/concepts/orchestrated-runs.md — still true: the summary headings and ADR path are unchanged in output, and the
  close-out, auto-close, and `pr-body` permalink text still matches the code. (claude@claude-sonnet-5-5)
- docs/reference/commands.md — still true: the `pr` and `pr-body` text still matches (title from ADR or proposal H1,
  body at the pushed branch, same sections and footer). (claude@claude-sonnet-5-5)
