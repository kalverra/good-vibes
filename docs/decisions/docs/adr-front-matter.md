---
id: adr-adr-front-matter
title: Carry dates, tickets, and better summaries into ADRs
type: decision
summary: 'Close writes three things the binary already knows into the ADR: the date it closed, the proposal''s tickets, and the ADRs the change built on.'
area: docs
closed: "2026-11-26"
touched:
    - .agents/skills/gv-close
    - .agents/skills/gv-propose
    - changes/review-doc-suggestions
    - internal/change
    - internal/check
    - internal/cli
    - internal/closing
    - internal/config
    - internal/docs
    - internal/gitx
    - internal/templates/files
    - internal/templates/files/skills/close
    - internal/templates/files/skills/propose
    - internal/templates/testdata
related:
    - agent-access
    - change-files
    - change-lifecycle
    - commands
    - config
    - doc-front-matter
    - git-hooks
    - living-docs
    - orchestrated-runs
---

# Carry dates, tickets, and better summaries into ADRs

## Context

An ADR's front matter is how a reader decides whether to open it. Today it is thin, and it throws away facts the change
already had.

- **No date.** The ADR says nothing about when it was decided. The only way to order ADRs is the file name, so the maps
  list them alphabetically, and nobody can ask "what was decided this week." The date exists in git, one lookup away.
- **Lost links.** A proposal can carry `tickets` and `depends_on`. `good-vibes done` drops both when it renders the ADR.
  A person who searches by ticket finds nothing, and "what did this build on" has no answer.
- **Weak summaries.** The summary is the first sentence of the Decision section, and it is the only text on a map line.
  Of 117 ADRs, 4 are cut off at a list marker, such as `…and automatic historical provenance on ADRs: 1.`, and 11 more
  are under 40 characters, such as `Replace modes with profiles.` and `Make --in optional.` The splitter treats `1.` as
  the end of a sentence, and nothing checks whether a sentence says anything.

Provenance is not on this list. Close already records `touched` paths and `related` living docs for every ADR since
2026-11-19, 22 of 22. The 95 older ones predate that feature, and git traces only some of them by slug (`run-lock` and
`tui-run-view` have no commit that names them), so a backfill cannot be both automatic and right.

```mermaid
flowchart LR
  PROP["proposal: tickets, depends_on, no summary field"] -->|good-vibes done| ADR["ADR: id, title, summary, touched, related"]
  ADR -->|"first sentence, split at 1."| MAP["map line: title + summary"]
  ADR -.->|"no date: sort by file name"| MAP
  GIT[git history] -.->|"has the date, unused"| ADR
```

## Goals and non-goals

Goals:

- A reader can see when an ADR was decided and read the newest first.
- A reader can find the ADRs for a ticket and see what an ADR built on.
- Every map line says what the ADR changed, in one whole sentence, and lint reports one that does not.
- Existing ADRs get a date from git in one deterministic step, and the cut-off and thin summaries are fixed once.

Non-goals:

- No backfill of `touched`, `related`, `tickets`, or `depends_on` on older ADRs. Git cannot recover them reliably, and
  the date is the one fact it can.
- No renaming of ADR files or ids, and no date in the file name.
- No second grouping axis, such as tags. Areas already group ADRs.
- No staleness signal ("this ADR is older than the code it touches"). The date makes one possible later.

## Decision

Close writes three things the binary already knows into the ADR: the date it closed, the proposal's tickets, and the
ADRs the change built on. The proposal gains one optional field, `summary`, for the sentence a map line shows. The maps
and the lookup commands then sort by date and filter by it.

```mermaid
flowchart LR
  PROP["proposal: tickets, depends_on"] -->|good-vibes done| ADR["ADR: id, title, summary, touched, related"]
  ADR -->|"first sentence"| MAP["map line: title + summary, by file name"]
```

```mermaid
flowchart LR
  PROP["proposal: tickets, depends_on, summary NEW"] -->|good-vibes done| ADR["ADR: closed, tickets, builds_on NEW"]
  CLOCK["close date"] --> ADR
  GIT[git history] -->|"docs dates, once per repo NEW"| ADR
  ADR -->|"summary, else first whole sentence"| MAP["map line: date + title + summary, newest first"]
  LINT["lint: summary rules NEW"] -.-> ADR
  ADR --> LOOKUP["docs list --since, --ticket; docs for, newest first"]
```

The date is a front matter field, not a file name prefix. A file's path is its identity, and the change before this one
removes the need to browse by name. The proposal's summary is optional because the first sentence is right most of the
time, and an agent that writes the proposal knows best what is now true. Lint checks the result instead of trusting
either source: a summary that ends at a list marker, and one that is too short to say anything, both get a finding.

It beats the obvious alternatives. Deriving the date from git on every read is slow and fails outside a repo, so the
date is written once and stored. Fixing summaries only in lint would leave 15 map lines wrong until someone rewrites
them, so the splitter is fixed too, and a short pass rewrites the rest. A required `summary` on every proposal adds a
field for the 90% of changes where the first sentence is already fine.

`complexity` is `medium`. The change spans the proposal, the close recipe, lint, the map and lookup commands, and a git
reader, and the worker must keep the maps stable across the change before it. `risk` is `medium`. The close step runs at
the end of every orchestrated run, and the date command rewrites every ADR. Unit tests cover the renderer, lint, and the
sort well, and git reverts the rewrite; the part tests cover least is how the new map lines read to an agent.

## Overview

Close now writes the facts it already held into the ADR, and every read surface sorts and filters by the new date.

```mermaid
flowchart LR
  subgraph before[Before]
    P1["proposal: tickets, depends_on"] -->|done| A1["ADR: id, title, summary, touched, related"]
    A1 -->|"first sentence cut at '1.'"| M1["map: alphabetical, title + summary"]
  end
  subgraph after[After]
    P2["proposal: tickets, depends_on, summary?"] -->|done| A2["ADR: closed, tickets, builds_on, summary"]
    C["close clock (UTC)"] --> A2
    A2 -->|"summary, else first whole sentence"| M2["map: newest first, date + title + summary"]
    L["lint: closed, builds_on, summary, summary-short"] -.-> A2
    G["git first-add date"] -->|"docs dates, once per repo"| A2
    A2 --> Q["docs list --since / --ticket; docs for newest first"]
  end
```

## Consequences

- Easier: a reader sees when an ADR was decided, and every ADR map and `docs for` list reads newest first.
- Easier: ticket and dependency questions now have answers: `docs list --ticket` finds the ADRs for a key, and
  `builds_on` says what an ADR built on.
- Easier: map lines carry a whole sentence. The splitter no longer cuts at `1.`, and lint reports a summary that ends at
  a marker or falls under the length floor instead of rendering it silently.
- Easier: a repo with history can date its existing ADRs in one deterministic step, and `docs dates --check` fits a CI
  gate.
- Harder: every decision doc needs `closed`, so a hand-written ADR fails lint until it is dated, and an older binary
  rejects the field outright. The binary must roll out before the repo.
- Harder: close gained a clock seam and a scan lookup, so a caller that builds `DoneOptions` directly must set the clock
  and scan or the ADR renders without them.
- Harder: maps are generated, so any later doc edit needs another `docs index` before the gate passes.
- Revisit: the tree carries two `closed` shapes — 119 backfilled values are quoted (`"2026-10-29"`) and a new close
  writes the value bare (`2026-11-25`). Both parse, but a reader sees two forms for one field.
- Revisit: the 40-character floor flags terse but complete decisions, and ten of 117 ADRs needed a hand rewrite to clear
  it.
- Revisit: `builds_on` records only dependencies whose ADRs are already on disk, so a batch close leaves the links a
  batch short.

## Alternatives considered

- **Derive the date from git on every read.** Slow, and it fails outside a repo or in a shallow clone. The date is
  written once at close and stored instead.
- **Require `summary` on every proposal.** Most first sentences are already right, so a required field would be busywork
  for roughly nine in ten changes. Lint catches the rest.
- **Fix summaries only in lint.** The 15 broken map lines would stay wrong until someone rewrote them. The splitter is
  fixed too, and one pass rewrote the rest.
- **Backfill `touched`, `related`, `tickets`, or `depends_on` on older ADRs.** Git names only some slugs, so a backfill
  would guess. A guessed link is worse than none.
- **Put the length floor inside `summaryProblem`.** The renderer would swap a short but correct first sentence for the
  title, and `--fix` would keep rewriting it. `summary-short` is a separate warning-only rule.
- **Date in the file name.** A file's path is its id, and the change before this one removed the need to browse by name.
- **Reject any summary that ends in a number.** The first pass did, and `--fix` replaced valid summaries such as
  `Cap retries at 3.`. A marker now counts only when it follows a colon or is the whole summary.
- **Make `docs dates --check` fail on an ADR git cannot date.** No command can supply that date, so the check would stay
  red forever. Undatable ADRs print as skipped and the check exits `0`.

## Implementation notes

- The design said a batch close records dependencies that close in the same batch. It cannot: every plan is rendered
  before the first write, so `builds_on` sees only ADRs already on disk. The design sentence was corrected, but the gap
  remains.
- The design said `--check` exits `1` whenever an ADR lacks `closed`. It exits `1` only when a date is available;
  undatable ADRs are printed as skipped in both modes.
- `git log --diff-filter=A` hides merge diffs. One ADR first appeared in a merge commit that neither parent carried, so
  the first-add lookup now asks for `--diff-merges=first-parent --no-patch` and dates the file from that merge.
- `docs lint --fix` repairs a failing summary, but the result does not always read as a sentence. Three repaired
  summaries had to be rewritten by hand, as did the ten the short rule named. Expect the fixer to need a human pass.
- `docs dates` writes ADR files only. It never refreshes the generated maps, so `docs index` must follow it.
- Backfilled dates are the author date of the commit that first added the file. For an old ADR that is the day the file
  entered git, which can differ from the day the decision was made.

## Follow-ups

- Normalize the `closed` scalar: make `docs dates` write the same shape the renderer writes, or quote in both, so one
  field has one form.
- Have `docs dates` refresh the decision maps itself, so the ordered pair is one command and a partially indexed repo
  cannot pass lint while showing a stale map.
- Record same-batch dependencies in `builds_on`: render the whole batch's plans against a scan that includes the ADRs it
  is about to write.
- Decide whether `docs.lint.summary_min` at 40 is the right default. Sample the ADRs the floor named and either lower it
  or keep the warning and update the close skill to ask for a longer summary.
- Consider the staleness signal the proposal set aside: with `closed` and `touched` in hand, "this ADR is older than the
  code it touches" is now computable.

## Docs checked

- docs/concepts/change-lifecycle.md — updated
- docs/concepts/orchestrated-runs.md — still true: the only `internal/gitx` change is `FirstAddedDate`, used by
  `docs dates`, and the doc makes no claim about it. (claude@claude-sonnet-5-5)
- docs/guides/agent-access.md — still true: the propose and close skills only gain a `summary` note; the guide's `guide`
  command, stub, and skill-name claims are unchanged. (claude@claude-sonnet-5-5)
- docs/guides/git-hooks.md — still true: pre-commit and pre-push still run the same `check`; the new `summary` finding
  is one more proposal check, and the guide claims nothing about individual rules. (claude@claude-sonnet-5-5)
