# Design: One decision-record module for ADR front matter

## Context

- **Import direction.** `change`, `check`, `closing`, and `cli` import `docs`. `docs` imports `config`, `docshape`,
  `frontmatter`, `fsx`, and `markdown`, never `change`, `check`, or `gitx`. `gitx` imports no internal package. So a
  module inside `docs` sits below every caller, and `docs` must not grow a `gitx` import to plan dates.
- **Field set.** `docs.FrontMatter` (`internal/docs/doc.go`) carries `Area`, `Replaces`, `Closed`, `Tickets`,
  `BuildsOn`, and `Summary`. `docs.Decision` and `RenderDecision` (`internal/docs/decision.go`) write them at close.
  `change.Meta` holds the proposal's copies (`Area`, `Replaces`, `Tickets`, `Summary`, `Created`).
- **Area rule, three copies.**
  - `check.go` (proposal, ~485): `proposal has no area; declare one of … in docs.areas` /
    `area "x" is not declared in docs.areas; declared areas: …`.
  - `change/done.go` (close plan, ~104, `CheckArea`, skipped by `--force`):
    `change "s" has no area; set one of … in the proposal or pass --force` / `change "s" names undeclared area "x"; …`.
    It gets names as `DoneOptions.Areas` from `closing/prepare.go`, not a config.
  - `docs/areas.go` `lintArea` (lint): `missing area; declare one of … in docs.areas` / same undeclared text as check.
- **Date layout, three parses.** `change.DateLayout` + `change.ValidDate` (`proposal.go:19,182`; used by `check.go:459`,
  `cli/change_cmds.go:85`, `change/done.go:406`). `docs.CloseDateLayout` + `validCloseDate` (`decisionmeta.go`; used by
  lint and `SetClosedDates`). `cli/docs_cmds.go` `parseSince` and `closedOnOrAfter` parse it again.
- **CLI-held ADR logic** in `internal/cli/docs_cmds.go`: the `docs list` filter loop and `ticketMatches` (~96–170), the
  `docs dates` planning loop over `scan.MissingClosed()` and `gitx.FirstAddedDate` (~313–395), and
  `appendGitHistoryMatches` (~1009–1061), which builds a slug map of ADRs and merges `gitx.DecisionSlugsForPaths` hits.
- **Type literal.** `"decision"` appears 32 times in non-test code. The guard `NoFrontMatter || Type != "decision"`
  repeats in `areaops.go`, `closedate.go`, `lookup.go`, and `appendGitHistoryMatches`. `config.go` holds 2 literals, and
  `config` sits below `docs`, so it cannot use a `docs` constant.
- **Tests today.** `internal/cli/docs_dates_test.go` builds a real git repo to test planning. `gitx/history_test.go`
  `TestFirstAddedDate` already covers the git lookup, renames, and a non-repo.

```mermaid
flowchart TD
  CHECK[check: proposal area rule, change.ValidDate] --> CHANGE
  CHECK --> DOCS
  CHANGE[change: close-plan area rule, DateLayout] --> DOCS
  CLOSING[closing: Areas names] --> CHANGE
  CLI[cli: list filters, ticketMatches, dates plan, git history merge] --> DOCS
  CLI --> GITX[gitx: FirstAddedDate, DecisionSlugsForPaths]
  DOCS[docs: lint area rule, CloseDateLayout, MissingClosed, SetClosedDates] --> CONFIG[config]
```

## Approach

Add `internal/docs/adr.go`: the ADR record module. Its interface is a handful of plain functions over values the callers
already hold; its implementation holds every rule for the six fields. It lives in `docs` because the `Doc` and `Scan`
types and lint live there, and every caller already imports `docs`.

```go
const DecisionType = "decision" // the doc type an ADR carries
const DateLayout = "2006-01-02" // closed and created dates

func IsADR(doc *Doc) bool                          // front matter present and type decision
func (s Scan) ADRs() []*Doc                        // scan order
func ParseDate(value string) (time.Time, error)    // trims; error: `%q is not a YYYY-MM-DD date`
func ValidDate(value string) bool
func AreaProblem(area string, declared []string) string // "" when fine or none declared
func TicketMatches(tickets []string, key string) bool   // exact or `<system>:key`

type ListFilter struct{ Type, Tag, Area, Ticket string; Since time.Time }
func (f ListFilter) Match(doc *Doc) bool
func (s Scan) List(f ListFilter) []*Doc

type FirstAdded func(rel string) (time.Time, bool, error)
type DatePlan struct{ Dates []CloseDate; Skipped []string } // CloseDate gains Rel
func (s Scan) PlanDates(first FirstAdded) (DatePlan, error)

type HistorySlugs func(known []string) ([]string, error)
func (s Scan) AddHistoryMatches(result *LookupResult, slugs HistorySlugs) error
```

`FirstAdded` and `HistorySlugs` are the seams: the CLI passes adapters over `gitx.Repo` (`repo.FirstAddedDate` and a
closure over `repo.DecisionSlugsForPaths(relPaths, decisionsRel, known)`), and a test passes a map. `docs` never imports
`gitx`.

### One area message

`AreaProblem` returns the one sentence every site shows; each site adds only its rule label.

| Case | Message |
| --- | --- |
| missing | `no area; set one of api, docs` |
| undeclared | `area "tools" is not declared; set one of api, docs` |

- `check`: `add("area", msg)`, so the line reads `area: no area; set one of api, docs`.
- lint: `add("area", msg)` on the decision doc, same text.
- close plan: `add(CheckArea, msg + "; --force skips this check")`, so the area line carries the same sentence plus the
  close's skip note. `printDoneProblems` already groups lines by slug, so the slug prefix goes.

Proposal check passes `cfg.Docs.AreaNames()`, lint passes `cfg.AreaNames()`, and the close plan passes
`DoneOptions.Areas`, which already holds the same sorted names.

```mermaid
flowchart LR
  CHECK[check: proposal] -->|area, AreaNames| AP[docs.AreaProblem]:::new
  CLOSE[change: close plan] -->|area, DoneOptions.Areas| AP
  LINT[docs lint] -->|area, AreaNames| AP
  AP --> MSG[one sentence]
  classDef new stroke-width:3px
```

### Dates and the type literal

`change.DateLayout`, `change.ValidDate`, `docs.CloseDateLayout`, and `validCloseDate` go. `check` uses `docs.ValidDate`
for `created`; `change_cmds.go`, `done.go`, and the templates comment use `docs.DateLayout`; `parseSince` calls
`docs.ParseDate` and keeps its `--since` error text. Inside `docs`, every `"decision"` literal becomes `DecisionType` or
`IsADR`; `change/provenance.go`, `closing/prepare.go`, and `cli` use `docs.DecisionType` or `docs.IsADR`. `config` keeps
its two literals.

### CLI becomes flags in, rows out

```mermaid
sequenceDiagram
  participant CLI as cli docs dates
  participant S as docs.Scan
  participant G as gitx.Repo
  CLI->>S: PlanDates(repo.FirstAddedDate)
  loop each ADR with no closed date
    S->>G: FirstAdded(rel)
    G-->>S: date, ok, err
  end
  S-->>CLI: DatePlan{Dates, Skipped}
  alt --check
    CLI->>CLI: print would-date lines, exit 1 when any
  else write
    CLI->>S: SetClosedDates(plan.Dates)
  end
```

`docs list` builds a `ListFilter` from flags and prints `scan.List(filter)`. `docs for` calls
`scan.AddHistoryMatches(&result, slugs)`. `MissingClosed` stays as the planner's input.

Rejected: a separate `internal/adr` package. It needs `Doc` and `Scan`, and lint needs its rules, so it either imports
`docs` and is unreachable from lint, or forces the scan types out of `docs`. Also rejected: a method set on
`FrontMatter` alone, which cannot answer scan-level questions (list, plan, history).

## Verification

- `internal/docs/adr_test.go` table tests on plain values: `IsADR` (no front matter, living doc, ADR); `ParseDate` and
  `ValidDate` (valid, padded, `2026-13-01`, empty); `AreaProblem` (none declared, empty, whitespace, undeclared,
  declared); `TicketMatches` (exact, `jira:KEY` by `KEY`, partial key does not match, blank key); `ListFilter.Match` on
  each flag and combinations, including a malformed `closed` dropped under `--since`.
- Planner test with a stubbed `FirstAdded`: dated, skipped (`ok=false`), an error carrying the doc path, ADRs that
  already have a date left out, living docs ignored.
- `AddHistoryMatches` test with a stubbed `HistorySlugs`: new match labeled `git history`, existing match not repeated,
  unknown slug ignored, result sorted.
- The three area sites assert the same sentence: `check_test.go`, `done_test.go`, and `areas_test.go` share the table
  cases above. A grep in review: no `not declared in docs.areas` or `has no area` text left outside `adr.go`.
- `cli/docs_dates_test.go` shrinks to one wiring test (outside a git repo, every ADR is skipped, `--check` prints and
  exits 0); `gitx` `TestFirstAddedDate` stays the real-git test. `docs_for_test.go` list, since, ticket, and history
  tests keep passing unchanged.
- `go test ./...`, `golangci-lint run`, `good-vibes check`, and `good-vibes docs lint` pass.

## Risks

- **Message change breaks a script that matched the old text.** Only tests match it today; the three test files catch
  any drift between sites.
- **Close plan loses the slug in a multi-slug `done`.** `printDoneProblems` groups by slug, so the slug still shows; a
  `done_test` case with two slugs confirms it.
- **A filter moves and changes meaning** (trimming, the `:` suffix rule, malformed dates). The existing
  `TestDocsListSinceTicketAndForOrder` still runs end to end and fails on drift.
- **Parallel phases collide in `cli`.** Phase 2 edits `change_cmds.go` and Phase 3 edits `docs_cmds.go`; no shared file,
  and the combined verify proves the merge.

## TODO

### Phase 1: Add the ADR record module and move lint onto it

Complexity: medium (touches every ADR site inside docs and must keep lint, area moves, lookup, and dates behavior
identical while folding three copies)

Risk: low (pure functions with table tests, and the existing lint, area, and lookup tests fail loudly on drift)

- [x] Add `internal/docs/adr.go` with `DecisionType`, `IsADR`, `Scan.ADRs`, `DateLayout`, `ParseDate`, `ValidDate`, and
      `AreaProblem`, with plain-value table tests. Replace every `"decision"` literal and `NoFrontMatter || Type` guard
      in `docs` with them, drop `CloseDateLayout` and `validCloseDate`, and have `lintArea` report `AreaProblem`'s
      sentence; update `areas_test.go` to the new wording.

### Phase 2: Point the proposal check and close plan at the record

Parallel: callers

Complexity: medium (spans check, change, closing, and cli change commands, and must keep the close plan's `--force` skip
and per-slug grouping intact)

Risk: low (message and constant moves that check_test and done_test assert directly)

- [x] Make the proposal area check in `check` and `CheckArea` in the close plan call `docs.AreaProblem`, the close plan
      appending `; --force skips this check`; assert the same sentence in `check_test.go` and `done_test.go`.
- [x] Remove `change.DateLayout` and `change.ValidDate`; use `docs.DateLayout` and `docs.ValidDate` in `check`,
      `change/done.go`, `cli/change_cmds.go`, and the templates comment, and `docs.DecisionType` in
      `change/provenance.go` and `closing/prepare.go`.

### Phase 3: Move the CLI's ADR logic into the record

Parallel: callers

Complexity: medium (moves three command bodies behind two function seams and must keep each command's output and exit
codes byte for byte)

Risk: low (the docs list, for, and dates command tests run end to end, and the new planner and history tests use stubs)

- [x] Add `ListFilter`, `Scan.List`, and `TicketMatches` with table tests; `docs list` builds the filter from flags and
      `parseSince` uses `docs.ParseDate`. Delete `ticketMatches` and `closedOnOrAfter` from `cli`.
- [x] Add `Scan.PlanDates` over a `FirstAdded` function and `Scan.AddHistoryMatches` over a `HistorySlugs` function,
      with stubbed tests; `docs dates` and `docs for` pass `gitx` adapters. Shrink `cli/docs_dates_test.go` to one
      wiring test and delete `appendGitHistoryMatches`.
- [x] Docs: amend `ARCHITECTURE.md` (code map `docs` node and its paragraph) to say `docs` owns the ADR record that
      `check`, `change`, and `cli` ask; re-check `docs/reference/doc-front-matter.md` and `docs/reference/commands.md`
      for the area message and list filters.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
