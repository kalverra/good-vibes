---
slug: decision-record
status: implementing
created: "2026-11-30"
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-01T01:01:12Z"
summary: Give the ADR's front matter one module in `docs` that owns its fields and every rule about them.
area: docs
amends:
    - architecture
complexity: medium
risk: low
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
