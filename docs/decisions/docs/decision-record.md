---
id: adr-decision-record
title: One decision-record module for ADR front matter
type: decision
summary: Give the ADR's front matter one module in `docs` that owns its fields and every rule about them.
area: docs
touched:
    - ARCHITECTURE.md
    - internal/change
    - internal/check
    - internal/cli
    - internal/closing
    - internal/docs
    - internal/templates
related:
    - architecture
    - change-lifecycle
    - commands
    - doc-front-matter
    - git-hooks
    - living-docs
    - reorganize-adr-areas
closed: "2026-12-01"
---

# One decision-record module for ADR front matter

## Context

An ADR's front matter has six fields of its own: `area`, `closed`, `replaces`, `builds_on`, `tickets`, and `summary`.
The rules about them are spread over five packages, and each copy has drifted a little.

- **The area check exists three times, with three wordings.** Same rule, same field, three messages for a missing area:
  - `check`: `proposal has no area; declare one of … in docs.areas`
  - `done`: `change "x" has no area; set one of … in the proposal or pass --force`
  - lint: `missing area; declare one of … in docs.areas`
- **The date layout exists twice.** `change` and `docs` each define `2006-01-02` with their own validator, and the
  `docs list --since` filter parses it a third time.
- **Decision logic lives in the CLI.** The `docs list` filters (area, since, ticket, including the rule that a ticket
  key matches with or without its `<system>:` prefix), the `docs dates` planning loop, and the git-history fallback for
  `docs for` all sit in command handlers. None of them can be tested without running a command, and `docs dates` is
  tested only against a real git repo.
- **"Is this an ADR?" is asked by hand.** The `"decision"` type literal appears 32 times in non-test code, and the
  `NoFrontMatter || Type != "decision"` guard repeats across the area, date, lookup, and CLI code.

The cost shows in history. Each ADR field added recently touched 8 to 29 files: carrying areas (22), rejecting
undeclared areas (8), close date and tickets (21), proposal summaries (29), and the dates backfill (8).

```mermaid
flowchart LR
  CHECK[check: proposal area rule] --> F[(ADR fields)]
  CHANGE[change: close-plan area rule, date layout] --> F
  LINT[docs lint: area and date rules, date layout] --> F
  CLI[cli: list filters, ticket match, date plan, history fallback] --> F
```

## Goals and non-goals

**Why now:** the ADR map, areas, dates, and tickets have all landed in the last week, and the next field (or a change to
an existing rule) would pay the same spread again. The pattern is clear enough now to fold.

Success looks like:

- One module owns the ADR field set and its rules: validate, parse a date, match a ticket, filter, plan missing dates,
  and find the ADRs in a scan.
- The proposal check, the close plan, lint, and `docs list`, `docs dates`, and `docs for` all ask that module.
- A user sees the same area message from `check`, `done`, and lint.
- A new ADR field means one edit to the module plus the callers that genuinely need it.
- The rules get plain-value table tests. `docs dates` keeps one real-git test in `gitx`, and its planning is tested with
  a stubbed date source.

Non-goals:

- No new ADR fields, and no change to what any field means.
- No change to the ADR file format or rendered output, other than the area message wording.
- No move of the general doc rules (summary floor, budgets, coverage) that apply to every doc type.
- No change to the ADR map or area moves (`docs area`), beyond asking the module whether a doc is an ADR.

## Decision

```mermaid
flowchart LR
  subgraph Before
    B1[check] -->|own area rule| BF[(ADR fields)]
    B2[change close plan] -->|own area rule, own date layout| BF
    B3[docs lint] -->|own area rule, own date layout| BF
    B4[cli docs list, dates, for] -->|own filters, ticket match, date plan| BF
  end
  subgraph After
    A1[check] --> REC[docs: ADR record module]:::new
    A2[change close plan] --> REC
    A3[docs lint] --> REC
    A4[cli docs list, dates, for] -->|flags in, rows out| REC
    REC --> AF[(ADR fields)]
  end
  classDef new stroke-width:3px
```

Add one ADR record module inside `docs`. It is deep: a small interface (check a field, parse a date, match a ticket,
filter a scan, plan missing dates, list ADRs) over every rule the six fields carry. `check`, `change`, and `cli` already
import `docs` and `docs` imports none of them, so the module lands below all its callers with no cycle. The CLI keeps
flag parsing and printing. Git stays behind a function the planner takes, so the planner never imports `gitx`.

Why this beats the alternatives:

- **A shared helper per rule** (one area-message function, one date constant) fixes today's drift but leaves the filters
  and planner in the CLI, and the next field still spreads.
- **A new package** for ADRs would need the `Doc` and `Scan` types from `docs`, and `docs` lint needs the rules back, so
  it either cycles or splits the scan type. The record belongs where the ADR is parsed.

**Complexity is medium:** the worker must hold four callers and the import direction in mind, and keep three message
sites in step, but each move is a known pattern with no state or concurrency. **Risk is low:** the blast radius is
check, lint, and list output, all covered by unit and command tests that fail loudly on a wrong message or filter.

The change amends `architecture` because the code map's `docs` node gains the ADR field rules that `check`, `change`,
and `cli` held, which is a change in module responsibility.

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
- The design's review grep for `not declared in docs.areas` outside `adr.go` conflicts with the non-goal for
  `docs area`. `areaops.requireDeclaredArea` keeps the command's own error, so the grep is clean only if that file is
  excluded.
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

## Docs checked

- docs/concepts/change-lifecycle.md — still true: it says the close area check and `check` both reject a missing or
  undeclared area, which still holds. It quotes no message wording. (claude@claude-sonnet-5-5)
- docs/concepts/living-docs.md — still true: it describes ADR maps, area maps, and git-history lookup, and none of that
  changed. It names no moved helper. (claude@claude-sonnet-5-5)
- docs/guides/git-hooks.md — still true: it covers hook snippets and what `check` runs, and does not quote area or date
  message text. (claude@claude-sonnet-5-5)
- docs/guides/reorganize-adr-areas.md — still true: it describes `docs area` reports and the `set` and `rename` flow.
  Area moves are unchanged and keep their own error text. (claude@claude-sonnet-5-5)
- docs/reference/doc-front-matter.md — still true: the lint rules (`area` declared, `closed` as a YYYY-MM-DD date,
  decision-only fields) match the new rules. It does not quote the old messages. (claude@claude-sonnet-5-5)
