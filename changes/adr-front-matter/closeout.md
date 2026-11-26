# Close-out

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
- Harder: close gained a clock seam and a scan lookup, so a caller that builds `DoneOptions` directly must set the
  clock and scan or the ADR renders without them.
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
  before the first write, so `builds_on` sees only ADRs already on disk. The design sentence was corrected, but the
  gap remains.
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
- Record same-batch dependencies in `builds_on`: render the whole batch's plans against a scan that includes the ADRs
  it is about to write.
- Decide whether `docs.lint.summary_min` at 40 is the right default. Sample the ADRs the floor named and either lower
  it or keep the warning and update the close skill to ask for a longer summary.
- Consider the staleness signal the proposal set aside: with `closed` and `touched` in hand, "this ADR is older than the
  code it touches" is now computable.
