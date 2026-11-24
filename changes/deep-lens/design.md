# Design: Make the lens package answer every stage's lens question

## Context

`internal/lens` is a leaf. It imports `config` and `frontmatter` and exposes `Load` (read config and guidance files)
and `For` (filter by stage). Three packages build the real answers on top:

```mermaid
flowchart LR
  CFG[config.Lenses] --> LOAD[lens.Load]
  LOAD --> FOR[lens.For]
  FOR --> CLI["cli/change_cmds.go<br/>lensSections: Lens -> templates.LensSection<br/>(propose, design)"]
  FOR --> CHK["check/check.go<br/>lensSectionFindings + stripComments<br/>LoadLenses: error -> finding"]
  FOR --> ORC["orchestrate/prompt_templates.go<br/>appendLensGuidance: ### Lens block<br/>reviewContextError: any review lens?"]
```

Constraints:

- `config` cannot import `lens` (lens imports config), so lens title validation (`builtinSectionTitles`) stays in
  config.
- `templates` imports only standard library, `frontmatter`, and yaml, so `lens` may import `templates` without a cycle.
  `markdown` has no internal imports, so `lens` may import it for `SectionBody`.
- `lens` must not import `change` or `check`. Status gating (proposal lenses only while `proposed`, design lenses while
  `accepted` or `designed`) and the `Finding` shape stay in `check`.
- Output is a contract: scaffolds, `check` messages, and reviewer `.Context` must stay byte-identical, including the
  no-lens case.
- The `htmlComment` regex also lives in `change` (close-out, PR body). This change moves only the copy in `check`.

## Approach

Replace the bare `[]Lens` with a `Set` value. `Load` returns a `Set`; three methods answer the three stage questions.
`For` becomes unexported (or goes away) once callers stop using it.

```go
// Set is the loaded lenses in name order.
type Set struct{ lenses []Lens }

func Load(projectDir string, cfg config.Config) (Set, error)
func New(lenses ...Lens) Set // tests and callers that build lenses by hand

// Sections returns the scaffold sections for proposal or design, in name order.
func (s Set) Sections(stage Stage) []templates.LensSection

// Unfilled returns each lens for stage whose section in body is missing or holds
// only comments. An unclosed comment runs to the end of the section.
func (s Set) Unfilled(stage Stage, body string) []Gap

type Gap struct {
	Lens    Lens
	Missing bool // false: present but empty
}

// ReviewGuidance returns the "### Lens:" blocks for review-stage lenses,
// joined by blank lines, or "" when none apply.
func (s Set) ReviewGuidance() string
```

```mermaid
flowchart LR
  LOAD[lens.Load -> Set] -->|"Sections(stage)"| CLI[cli: templates.Render]
  LOAD -->|"Unfilled(stage, body)"| CHK[check: status gate, Gap -> Finding]
  LOAD -->|"ReviewGuidance()"| ORC[orchestrate: join with review_context, .Context guard]
```

Caller changes:

- **cli:** `propose` and `design` call `set.Sections(lens.StageProposal|StageDesign)`. `lensSections` is deleted.
- **check:** `lensSectionFindings` keeps only the gate-free mapping from `Gap` to `Finding` with today's two messages.
  `stripComments` and `htmlComment` move into `lens`. `LoadLenses` keeps wrapping a load error as a config finding;
  that is check's finding policy. `Change` and `Changes` take a `lens.Set`.
- **orchestrate:** `loadReviewPrompts` joins `review_context` and `set.ReviewGuidance()` with a blank line, skipping
  empty parts, exactly as `appendLensGuidance` does today. `reviewContextError` tests `ReviewGuidance() != ""` instead of
  the lens count.

Rejected:

- **`Unfilled` returning `check.Finding`.** It would make lens import check and decide finding rules.
- **`templates.Data.Lenses` taking `[]lens.Lens`.** templates would then import lens and config, and become a consumer
  of the domain instead of a renderer.
- **Moving the status gate into lens.** It needs `change.Status`; the gate is check policy, not a lens rule.
- **Keeping `[]Lens` with free functions.** Works, but every caller still passes the slice and a stage; a `Set` lets
  tests build one with `New` and keeps the order invariant in one place.

## Verification

- `lens` tests cover the three answers directly: sections per stage and order; `Unfilled` for missing, comment-only,
  unclosed-comment, "Not relevant: why", and case-insensitive titles; `ReviewGuidance` text for zero, one, and two
  review lenses, and that proposal- or design-only lenses are left out.
- Existing `check` lens tests (`TestLensProposalSection`, the design-section test) pass with unchanged expected
  messages, building lenses with `lens.New`.
- Existing prompt tests in `orchestrate` pass unchanged, including the override-without-`.Context` errors and the
  design-only lens case.
- `propose` and `design` scaffold tests and `internal/templates/testdata` goldens pass unchanged.
- `good-vibes check` on this repo (no lenses) reports the same findings before and after.
- `go test ./...` and the repo's configured verify checks pass.

## Risks

- **Reviewer text drift.** A changed join or heading would silently change every reviewer prompt. The existing prompt
  tests pin the block; the new `ReviewGuidance` test pins it again at the source.
- **No-lens output change.** An empty `Set` must give no sections, no gaps, and `""`. A stray separator would change
  byte-identical output; golden and prompt tests catch it.
- **review-analysis overlap.** Its planned guard inventory reads `lens.Load`. If it lands first it uses `[]Lens`; the
  `Set` must still expose the lenses (an `All()` accessor) so that code ports with a one-line change.

## TODO

### Phase 1: Lens answers the scaffold and check questions

Complexity: low (moves existing code behind a new type in one leaf package, following the current rules exactly)
Risk: low (scaffold goldens and check message tests pin output; mistakes fail unit tests)

- [x] Add `lens.Set`, `New`, `All`, and `Sections`; make `Load` return a `Set`; switch `propose` and `design` to
      `Sections` and delete `cli.lensSections`, with lens tests for stage filtering and name order
- [x] Add `Set.Unfilled` and `Gap`, moving the filled rule and comment stripping from `check`; `check` maps gaps to
      today's findings behind its status gate, and its tests build lenses with `lens.New`

### Phase 2: Lens answers the reviewer question

Complexity: low (one formatter moves; the `.Context` guard logic stays and only its input changes)
Risk: low (prompt tests pin the reviewer block and the override errors)

- [x] Add `Set.ReviewGuidance` with the `### Lens:` block; `loadReviewPrompts` and `reviewContextError` use it, and
      `appendLensGuidance` is deleted; unexport or remove `For` once nothing outside lens calls it
- [x] Update the ARCHITECTURE.md `### Lenses` diagram: the `lens` box answers sections, unfilled sections, and reviewer
      guidance, and each stage edge names the question it asks

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
