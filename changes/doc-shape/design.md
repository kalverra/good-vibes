# Design: Give the flow's document shape one leaf module

## Context

This design assumes `change-record` and `deep-lens` have landed. After them, the shape of the flow's files lives here:

- `change` holds `change-record`'s heading constants (`SectionContext`, `SectionGoals`, `SectionGoalsAlias`,
  `SectionDecision`, `SectionOverview`, `SectionConsequences`, `SummaryPhasesHeading`, `SummaryDocsHeading`), plus
  `ProposalSections` and `CloseoutSections` built from them. `renderADR` and `isStandardProposalSection` use them.
- `check` holds `DesignSections` and spells the "Goals" alias again in `proposalFindings`.
- `docs/lint.go` `lintSections` spells the alias for the decision doc type. `docs` sits below `change`.
- `config` holds `builtinSectionTitles`, 15 names. `TestBuiltinLensTitlesCoverFlowSections` imports `change` and `check`
  to catch drift.
- `orchestrate/summary.go` writes `## Phases`, `#### Done`, and `## Docs checked` as literals and keeps its own
  `summaryDoneHeading`. `change/handoff.go` (four sites) and `orchestrate/lane.go` read the handoff's `Done` by literal.
- The hint rule has two forms. `lens` (moved there by `deep-lens`) drops closed comments and cuts at an unclosed `<!--`.
  `change` keeps `htmlComment` for `Closeout.Sections` and the PR renderer, and drops only closed comments. `lens` also
  rejects guidance that contains `-->`.
- `renderADR` copies proposal sections, lens sections included, without stripping hints. A lens guidance comment left
  above the prose reaches the ADR.

```mermaid
flowchart BT
  MD[markdown] --> DOCS[docs]
  CFG[config] --> DOCS
  DOCS --> CH[change]
  CFG --> LENS[lens]
  CH --> CK[check]
  LENS --> CK
  CH --> OR[orchestrate]
  LENS --> OR
  CFG -. "can't import; keeps a copy" .-> CH
  DOCS -. "can't import; keeps the alias" .-> CH
```

Constraints:

- The leaf imports only the standard library. `config` and `docs` must be able to import it.
- Check findings, scaffolds, PR bodies, PR titles, and run summaries stay byte-identical.
- The set of titles config rejects for a lens stays exactly the 15 names it rejects today. `Phases` and `Done` are not
  lens-reserved.
- `markdown` stays the generic parser. The leaf names headings. It does not parse them.

## Approach

### Interface

New package `internal/docshape`:

```go
// Section headings the flow writes and reads.
const (
    Context = "Context"; Goals = "Goals and non-goals"; GoalsAlias = "Goals"; Decision = "Decision"
    Approach = "Approach"; Verification = "Verification"; Risks = "Risks"; TODO = "TODO"; Reviews = "Reviews"
    Overview = "Overview"; Consequences = "Consequences"; Alternatives = "Alternatives considered"
    ImplementationNotes = "Implementation notes"; FollowUps = "Follow-ups"
    SummaryPhases = "Phases"; SummaryDocsChecked = "Docs checked"; HandoffDone = "Done"
)

func ProposalSections() []string // fresh copy, in order
func DesignSections() []string
func CloseoutSections() []string

// Headings returns the headings that satisfy a section: Goals gives
// {Goals, GoalsAlias}; any other name gives {name}.
func Headings(section string) []string
// IsStandardProposal reports whether a heading is a proposal section or its alias.
func IsStandardProposal(heading string) bool
// IsLensReserved reports whether a lens title collides with a flow heading,
// ignoring case: proposal, design, and close-out sections, GoalsAlias, Reviews,
// SummaryDocsChecked.
func IsLensReserved(title string) bool

// StripHints drops every closed HTML comment and cuts at an unclosed "<!--".
// It does not trim.
func StripHints(body string) string
// FitsInHint reports whether text can sit inside a hint comment (no "-->").
func FitsInHint(text string) bool
```

The lists are functions so no caller can change them. `change.ProposalSections` and `change.CloseoutSections`,
`check.DesignSections`, `change-record`'s heading constants, and `config.builtinSectionTitles` are deleted, and their
callers use the leaf.

```mermaid
flowchart BT
  LEAF[docshape: names, Headings, IsLensReserved, StripHints, FitsInHint]:::new
  LEAF --> CFG[config: lens title check]
  LEAF --> DOCS[docs: lintSections]
  LEAF --> CH[change: record, ADR, close-out, PR body, handoff]
  LEAF --> CK[check: proposal and design sections]
  LEAF --> LENS[lens: Unfilled, guidance check]
  LEAF --> OR[orchestrate: summary writer, lane]
  classDef new stroke-width:3px
```

### One hint rule

The rule is `lens`'s: closed comments go, and an unclosed `<!--` runs to the end of the body. It is the safer reading:
an unclosed hint is still a hint, so its text never counts as content or reaches a reader.

Check output does not change. The only check path that strips hints is the lens filled check, and it already uses this
rule. `deep-lens`'s `stripComments` becomes `strings.TrimSpace(docshape.StripHints(body))`.

The other callers only differ on a body with an unclosed comment, which today's templates never produce:

| Caller | Today, unclosed `<!--` | After |
| --- | --- | --- |
| `lens` filled check (`check`) | cut at `<!--` | same |
| `Closeout.Sections` (`done`, run close) | text kept, section counts as filled | cut; an empty section fails |
| PR renderer | `<!--` text reaches the PR | cut |
| `renderADR` | everything copied | cut, and closed comments dropped |

A test pins each "After" cell.

### ADR leak fix

`renderADR` passes each copied proposal section through `StripHints` before it builds `docs.Section`. Close-out bodies
already arrive stripped from `Closeout.Sections`, and `Docs checked` is binary-written with no hints. The heading is
kept even when stripping leaves it empty, as it is today for an empty section.

```mermaid
sequenceDiagram
  participant D as done
  participant R as renderADR
  participant S as docshape.StripHints
  D->>R: proposal body (lens section: guidance comment + prose)
  loop each proposal section, standard then extra
    R->>S: section body
    S-->>R: body without hints
  end
  R->>R: append close-out sections, Docs checked
  R-->>D: ADR bytes, no guidance comment
```

### Summary and handoff headings

`orchestrate/summary.go` writes `"## " + docshape.SummaryPhases`, `"#### " + docshape.HandoffDone`, and
`"## " + docshape.SummaryDocsChecked`, and drops `summaryDoneHeading`. `change`'s PR renderer reads `Phases` and `Done`
through the same constants, as do `handoff.go` and `lane.go`. A summary round-trip test builds a summary and reads its
phases back through the PR renderer.

### Rejected

- **Leave the names in `change` and export them for config through a callback.** Config validates at load, before any
  caller could register names.
- **Put the names in `markdown`.** That mixes flow policy into a generic parser.
- **Keep two strip rules, named `StripClosed` and `StripHints`.** That keeps the split this change exists to remove, and
  the only difference is a malformed edge case.
- **Spare `good-vibes:` markers from `StripHints`.** It would change the lens filled check for a section that holds only
  a marker. Proposals do not use generated regions.

## Verification

- `docshape` unit tests: each list's order and contents, that each list call returns a fresh copy, `Headings` for Goals
  and a plain section, `IsLensReserved` true for exactly today's 15 names in any case and false for `Phases` and `Done`,
  `StripHints` on no comment, closed, several, multi-line, unclosed, and closed then unclosed, and `FitsInHint`.
- Config lens title tests pass unchanged. The drift test is replaced by the `IsLensReserved` table test.
- `renderADR` test: a proposal whose lens section holds the guidance comment and prose gives an ADR with the prose and
  no `<!--`. A proposal hint left in Context is dropped too.
- Unclosed-comment tests for `Closeout.Sections` (fails as empty) and the PR renderer (cut).
- Summary round-trip test: `BuildSummary` output read back by the PR renderer yields the same phases and Done text.
- Existing check, scaffold golden, PR body, publish, summary, and done tests pass with unchanged expected output.
- `mise run test`, `mise run lint`, `good-vibes docs lint`, and `good-vibes check` on this repo pass.

## Risks

- **A name typo in the move.** A wrong constant changes a heading the flow writes or reads. Golden, check-message, and
  summary tests compare full text, so drift fails loudly.
- **Lens-reserved set grows.** Building it from all the leaf's constants would reject `Phases` or `Done` as lens titles.
  The table test pins exactly 15.
- **ADR output change.** Some repo may rely on hints in ADRs. That is unlikely, since hints are scaffold guidance, and
  the change-lifecycle doc states the new rule.
- **Ordering with the dependencies.** If `change-record` or `deep-lens` changes its constants or strip function before
  landing, Phase 1 or Phase 2 starts from different names. `depends_on` holds this change until both are done.

## TODO

### Phase 1: Move the flow's headings into one leaf

Complexity: low (moves named constants into a new package and repoints known callers, with no state or new behavior)
Risk: low (compiler plus full-text check, golden, PR body, and summary tests catch any renamed heading)

- [x] Add `internal/docshape` with the heading constants, the section lists, `Headings`, `IsStandardProposal`, and
      `IsLensReserved`. Move `change-record`'s heading constants and `ProposalSections`, `CloseoutSections`, and
      `check.DesignSections` into it, and repoint `change`, `check`, and `docs/lint.go` (Goals alias through
      `Headings`), with `docshape` unit tests
- [x] Replace `config.builtinSectionTitles` with `docshape.IsLensReserved` and replace
      `TestBuiltinLensTitlesCoverFlowSections` with the exact-15 table test, so `config_test` no longer imports `change`
      or `check`
- [x] Switch `orchestrate/summary.go`, `orchestrate/lane.go`, and `change/handoff.go` to the summary and handoff
      constants, drop `summaryDoneHeading`, and add the summary round-trip test

### Phase 2: One hint rule, applied to ADRs

Complexity: low (one regex rule moves and is applied at four known call sites, with the behavior table above as the
spec) Risk: low (check output is pinned unchanged, and new tests pin each changed edge case and the ADR fix)

- [x] Add `StripHints` and `FitsInHint`. Move `lens`'s strip rule and `-->` guidance check onto them, and switch
      `Closeout.Sections` and the PR renderer from `change`'s `htmlComment` to `StripHints`, deleting both regexes, with
      the unclosed-comment tests
- [x] Strip hints from every proposal section `renderADR` copies, with a test that a lens guidance comment and a left
      proposal hint never reach the ADR. Update `docs/concepts/change-lifecycle.md` "Decisions" to say `done` drops hint
      comments from copied sections
- [x] Update ARCHITECTURE.md `### Storage and read models`: add the `docshape` box (flow headings and hint rule) with
      edges to config, docs, change, check, lens, and orchestrate

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
