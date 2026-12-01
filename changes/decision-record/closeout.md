# Close-out

## Overview

`internal/docs/adr.go` is now the ADR record: the one place that says what a decision doc is, which date layout its
fields use, what a bad area reads like, how a ticket key matches, how `docs list` filters, how `docs dates` plans, and
how `docs for` merges git-history hits. The five package-local copies are gone.

```mermaid
flowchart LR
  subgraph Before
    B1[check: own area rule] --> BF[(ADR fields)]
    B2[change: own area rule, own date layout] --> BF
    B3[docs lint: own area rule, own date layout] --> BF
    B4[cli: list filters, ticket match, date plan, history fallback] --> BF
  end
  subgraph After
    A1[check] --> REC[docs/adr.go: ADR record]:::new
    A2[change close plan] --> REC
    A3[docs lint] --> REC
    A4[cli: docs list, dates, for] -->|flags in, rows out| REC
    REC --> AF[(ADR fields)]
    GITX[gitx.Repo] -.->|FirstAdded, HistorySlugs adapters| A4
  end
  classDef new stroke-width:3px
```

## Consequences

- Easier: a new ADR field or a changed rule means one edit in `adr.go` plus the callers that genuinely need it. The
  previous spread of 8 to 29 files per field no longer has to repeat.
- Easier: `check`, `docs done`, and lint all print `docs.AreaProblem`'s sentence, so their area messages cannot drift
  apart again.
- Easier: the list filter, ticket match, date planner, and history merge are plain-value functions with table tests. The
  planner tests use a stubbed `FirstAdded`, so they need no git repo.
- Harder: `docs` may not import `gitx`, so date and history work arrives through the `FirstAdded` and `HistorySlugs`
  seams. A caller wiring a new git-backed feature must pass an adapter rather than call `gitx` directly.
- Harder: callers now hand the record the values it checks against — declared area names, the scan, the seams — instead
  of reading config or git themselves.
- Revisit: `docs area`'s own undeclared-area error is a separate sentence outside the record. The change's non-goal kept
  it, so the "one area sentence" rule holds for `check`, `done`, and lint but not for the area-move command.
- Revisit: `config` still holds two `"decision"` literals because it sits below `docs` and cannot use `DecisionType`.

## Alternatives considered

- **A shared helper per rule** (one area-message function, one date constant) was rejected. It fixes today's drift but
  leaves the list filters, the date planner, and the history fallback in command handlers, so the next ADR field still
  spreads across packages.
- **A separate `internal/adr` package** was rejected. It needs `Doc` and `Scan` from `docs`, and `docs` lint needs the
  rules back, so it either cycles or forces the scan types out of `docs`. The record belongs where the ADR is parsed.
- **A method set on `FrontMatter` alone** was rejected. It cannot answer scan-level questions such as listing, planning
  missing dates, or merging history matches.

## Implementation notes

- Phase 1 was meant to delete `CloseDateLayout`, but `cli/docs_cmds.go` still used it and belonged to Phase 3. The
  interim fix pointed those uses at `docs.DateLayout`; Phase 3 then moved `parseSince` onto `docs.ParseDate`.
- The design's review grep for `not declared in docs.areas` outside `adr.go` conflicts with the non-goal for `docs area`.
  `areaops.requireDeclaredArea` keeps the command's own error, so the grep is clean only if that file is excluded.
- The design did not name `docs.ErrNoDecisionType` or the `docs for --type` set. A final fix added the shared error and
  moved `cli/done.go` and `closing/prepare.go` onto it, so the missing-type sentence and the flag's doc-type set now
  also come from the record.
- `AreaProblem` returns an empty sentence when the project declares no areas, which keeps the rule switched off as
  before. A caller must not treat "no problem" as "area present" without checking the declared set.
- `parseSince` still wraps `docs.ParseDate`'s error with `invalid --since ...; use YYYY-MM-DD`, so that command keeps a
  second message for a bad date.
- `PlanDates` asks the seam only about ADRs with no `closed`, and a git lookup that finds no commit records the ADR as
  skipped rather than failing the run.

## Follow-ups

- Propose moving `docs area`'s undeclared-area error onto `docs.AreaProblem` with a command-specific label, so every
  area sentence has one home. If the separate wording is deliberate, record it as an exception in the architecture doc.
- Propose a doc-type constant below `docs` (or in `config`) so `config.go`'s two `"decision"` literals stop being the
  last hand-typed copies.
- Propose folding the `--since` error into the record, or documenting the wrapper, so a bad `--since` date has one
  message like the other date paths.
