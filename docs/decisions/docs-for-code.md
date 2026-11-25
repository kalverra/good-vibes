---
id: adr-docs-for-code
title: Look up living docs and ADRs for any code path
type: decision
summary: 'Add a path-based doc lookup command and automatic historical provenance on ADRs: 1.'
area: docs
---

# Look up living docs and ADRs for any code path

## Context

`good-vibes` already links living docs to code through coverage entries, and uses that map in one direction: given a git
diff, find the living docs that need re-checking. It does not solve the reverse problem a person or agent hits every
day: reading an unfamiliar file or package and asking
*which living docs and past decisions explain why this code exists and how it fits together*.

Today, that lookup breaks down in two places:

1. **No path-based lookup for living docs.** Impact checks only inspect a git diff and skip docs already edited in that
   diff. An agent scanning a package has to read the full docs map and guess from summaries, or grep coverage lists by
   hand.
2. **ADRs have no code linkage.** Decision docs are forbidden from declaring live coverage (rightly, so history never
   lands on the impact list or breaks lint when files move). When a change closes, the binary knows which code paths and
   living docs the change touched, yet records none of that structure on the ADR. Once a repository has dozens of ADRs
   (`good-vibes` already has ~95), scanning the decision map to find why a specific package looks the way it does does
   not scale.

```mermaid
flowchart LR
  CODE[agent reads code path] -->|no direct lookup| GUESS[scan llms.txt +<br/>decisions/llms.txt]
  DIFF[git diff] -->|impact| LIVE[living docs via coverage]
  DONE[change closes] -->|drops touched paths| ADR[unlinked ADR]
```

## Goals and non-goals

**Why now:** As repositories accumulate dozens of ADRs and living docs, agents spend extra turns searching or miss
critical design constraints when modifying existing code. Capturing provenance at close time and exposing one lookup
command makes both living docs and historical decisions immediately reachable from any code path.

**Success looks like:**

- One read-only command takes one or more code paths (files or directories) and prints the matching living docs and
  relevant ADRs with their paths and one-line summaries.
- Closing a change automatically records lightweight historical provenance on the resulting ADR — the code paths or
  packages the change touched and the living docs it updated or checked — without requiring manual editing.
- Historical provenance on ADRs never triggers impact checks and never fails lint when files are later renamed or
  deleted.
- Lookup matches ADRs both directly (by recorded paths) and transitively (through the living docs covering the queried
  path), with optional git-history fallback for older ADRs or moved files.
- Agent instructions and skills tell agents to run the lookup before editing unfamiliar code.

**Non-goals:**

- Requiring source-code comments or annotations that point back to docs or ADRs.
- Retroactively rewriting existing ADRs (existing ADRs stay valid and can still surface through optional git fallback or
  manual links).
- Changing how live coverage or final-gate doc impact works for living docs.
- Building a full-text or vector search engine over documentation.

## Decision

```mermaid
flowchart LR
  subgraph Before
    BD[change closes] --> BADR[ADR: title + summary only]
    BA[agent scans code] -->|manual scan| BMAP[llms.txt + decisions map]
  end
  subgraph After
    AD[change closes] -->|stamp historical paths<br/>and related docs| AADR[ADR with provenance]:::new
    AA[agent scans code] -->|lookup by path| LOOK[path-to-docs lookup]:::new
    LOOK -->|live coverage| ALIVE[living docs]
    LOOK -->|historical provenance<br/>+ related docs| AADR
  end
  classDef new stroke-width:3px
```

Add a path-based doc lookup command and automatic historical provenance on ADRs:

1. **Reverse lookup by code path.** Given one or more files or directories, query the docs tree and return every living
   doc whose coverage includes those paths, plus every ADR linked to those paths or to those living docs. Keep output
   compact (id, path, type, summary) so agents can load only the docs they need.
2. **Automatic ADR provenance on close.** When a change closes into an ADR, record the code paths (or packages) the
   change touched and the living docs it updated or checked as informational historical metadata. Keep it strictly
   separate from live coverage: lint validates its shape, never path existence, and impact never includes ADRs.
3. **Teach agents to look before editing.** Update the generated agent instructions and implementation/design skills so
   agents run the lookup command when entering unfamiliar areas of the codebase.

**Why this way.** Putting doc pointers inside source files scatters maintenance across every file and rots as code
moves; building a separate database duplicates git and front matter. Keeping live coverage on living docs, stamping
immutable provenance on ADRs at close time, and querying both through one CLI command stays plain-text, deterministic,
and zero-maintenance.

**Why `medium`.** It coordinates across the CLI, docs index/lint rules, ADR rendering, git diff inspection at close
time, and embedded agent instructions while keeping live coverage invariants strictly separated from historical ADR
metadata.

## Consequences

- Finding the living docs and past decisions behind any file or package now takes one read-only command
  (`good-vibes docs for`) instead of scanning `llms.txt` maps by hand.
- Closing a change automatically stamps `touched` package directories and `related` living doc IDs onto the ADR without
  manual editing, while keeping ADRs out of `docs impact` and exempt from `os.Stat` lint failures when code moves.
- `good-vibes done` now scans `docs/` and inspects git diff or handoff files once per close, and agent instructions
  carry one more pre-edit lookup step.
- We would revisit collapsing `touched` to parent directories if large packages accumulate many unrelated ADRs, or if
  `--git` needs a configurable commit window beyond 200 commits.

## Alternatives considered

- **Inline doc or ADR comments in source files.** Rejected because they scatter maintenance across every source file and
  rot silently when docs or files move.
- **Separate lookup database or full-text/vector search.** Rejected because it duplicates git and YAML front matter when
  deterministic path matching over front matter suffices.
- **Allowing `covers` on ADRs instead of adding `touched`.** Rejected because `covers` is a live contract checked with
  `os.Stat` and `docs impact`. Mixing immutable history into `covers` would break lint on refactors or put ADRs on the
  impact list.
- **Running `git log` by default in `docs for`.** Rejected to keep normal lookups fast, subprocess-free, and usable
  outside git checkouts; `--git` makes history lookup opt-in for legacy ADRs.
- **Retroactively rewriting existing ADRs.** Rejected because older ADRs can still surface via transitive `related`
  links or `--git` without churning historical files.

## Implementation notes

- Implementation followed the design without deviations.
- Existing ADRs without `touched` front matter only surface in `docs for` through transitive `related` links or `--git`,
  and `--git` only inspects the most recent 200 commits touching the queried paths.
- Collapsing `touched` paths to parent directories keeps ADR front matter small, at the cost of matching all ADRs that
  touched any file in the same package directory.
- Provenance capture is best-effort: if neither a run diff nor handoff `Files touched` entries exist, `good-vibes done`
  succeeds with empty provenance.

## Follow-ups

None.

## Docs checked

- docs/concepts/change-lifecycle.md — updated
- docs/concepts/living-docs.md — updated
- docs/concepts/orchestrated-runs.md — still true: the additions in `internal/gitx` (`Repo.ChangedBetween` and
  `Repo.DecisionSlugsForPaths`) serve `done` provenance and `docs for --git` and do not change orchestrated run
  behavior. (agy@gemini-4-neon-medium)
- docs/guides/agent-access.md — still true: it documents how `good-vibes guide` and `skills install`/`remove` deliver
  embedded instructions and skills, which is unchanged by adding the `docs for` guidance inside `agents.md` and the
  design/implement skills. (agy@gemini-4-neon-medium)
- docs/reference/commands.md — updated
- docs/reference/doc-front-matter.md — updated
