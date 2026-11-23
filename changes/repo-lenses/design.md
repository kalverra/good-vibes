# Design: Let a repo add its own lenses to proposals, designs, and reviews

## Context

Four places decide what a change's documents hold and what reviewers read. None of them reads repo-specific input
except the review context.

```mermaid
flowchart TD
  CFG[config: FlowConfig, ImplementConfig.ReviewContext] --> CLI
  CLI[cli: propose, design] -->|templates.Render with Data| TPL[templates: proposal.md, design.md<br/>embedded]
  CHK[check: proposalFindings, designFindings] -->|fixed lists| SEC[change.ProposalSections<br/>check.DesignSections]
  ORCH[orchestrate: loadReviewPrompts] -->|loadReviewContext| CTX[.Context in reviewer,<br/>handoff-reviewer, final-reviewer]
  DONE[change: renderADR] -->|ProposalSections only| ADR[ADR]
```

- `templates.Render` fills `templates.Data` into the embedded `proposal.md` and `design.md`. `cli/change_cmds.go` calls
  it from `propose` and from `writeOrConfirmDesign`.
- `check.proposalFindings` and `check.designFindings` require fixed section lists and know nothing of config beyond
  `amends`, tickets, and `flow.require_accept`.
- `orchestrate.loadReviewPrompts` joins `implement.review_context` files into one `.Context` string and refuses a
  reviewer, handoff-reviewer, or final-reviewer override that does not render `.Context` when the string is non-empty.
  The run reads it once at start.
- `change.renderADR` copies only `ProposalSections` into the ADR, so any other proposal section is lost at `done`. It
  runs in the run worktree during auto-close and has no config in hand.
- Config tables keyed by name, such as `[tickets.<system>]`, merge across layers by key and validate in
  `Config.validate`.

## Approach

### The lens

A lens is a named table in config. Its guidance is a Markdown file the repo owns.

```toml
[lenses.threat-model]
title = "Threat model"                       # the ## heading; required
guidance = "docs/lenses/threat-model.md"     # project-relative or ~/; required
stages = ["proposal", "design", "review"]    # default: all three
```

```go
// config
type LensConfig struct {
    Title    string   `toml:"title"`
    Guidance string   `toml:"guidance"`
    Stages   []string `toml:"stages"`
}
// Config gains: Lenses map[string]LensConfig `toml:"lenses"`

// internal/lens
type Stage string // "proposal", "design", "review"

type Lens struct {
    Name     string
    Title    string
    Guidance string // file body, front matter dropped, trimmed
    Stages   []Stage
}

func Load(projectDir string, cfg config.Config) ([]Lens, error) // sorted by Name
func For(lenses []Lens, stage Stage) []Lens
```

`Config.validate` checks shape only: the name is a valid slug, `title` and `guidance` are set, every stage is known,
and no title collides with a built-in section name (`Context`, `Decision`, `TODO`, and the rest). `lens.Load` reads
the files, drops front matter with `frontmatter.Split`, and fails on a missing file, an empty body, or a body that holds
`-->`, which would end the scaffold's comment early. Order is by name, so every stage lists lenses the same way.

`internal/lens` imports `config` and `frontmatter`. `cli`, `check`, and `orchestrate` import it. It imports none of
them, so the layering in `ARCHITECTURE.md` holds.

```mermaid
flowchart TD
  CFG[config: Lenses map]:::new --> LENS[lens: Load, For]:::new
  FM[frontmatter.Split] --> LENS
  LENS --> CLI[cli: propose, design]
  LENS --> CHK[check: Change]
  LENS --> ORCH[orchestrate: loadReviewPrompts]
  CLI --> TPL[templates.Data.Lenses]
  classDef new stroke-width:3px
```

### Scaffold

`templates.Data` gains `Lenses []templates.LensSection` (`Title`, `Guidance`). Both templates range over it: the
proposal after `## Decision`, the design after `## Risks` and before `## TODO`, so the TODO stays last for the parser.
Each lens renders as:

```markdown
## Threat model

<!-- <guidance file body> -->
```

`propose` passes `lens.For(lenses, "proposal")`, and `writeOrConfirmDesign` passes `lens.For(lenses, "design")`. A
`lens.Load` error stops the command before anything is written. With no lenses, the rendered files are byte for byte
what they are today; the golden tests prove it.

### Check

`check.Change` already has the config. It loads lenses once per `check` run (`check.All` and `check.Changes` pass them
down) and adds `lens` findings. A lens's guidance file that fails to load is one error finding on `good-vibes.toml`, not
one per change.

```mermaid
stateDiagram-v2
  [*] --> proposed
  proposed --> accepted: proposal lens sections checked
  accepted --> designed: design lens sections checked
  designed --> implementing: design lens sections checked
  implementing --> closed: no lens findings
```

- The proposal must hold a filled `## <title>` for each proposal-stage lens while its status is `proposed`.
- The design, when it exists, must hold one for each design-stage lens while the status is `accepted` or `designed`.
- "Filled" means the section body has prose once HTML comments are removed. A one-line "Not relevant: why" passes.

Gating by status keeps a lens added mid-flight from failing changes already past that stage, and keeps `check` from
judging a design a run owns.

### Review

`loadReviewPrompts` appends review-stage lenses to the context it already builds, after the `review_context` files:

```markdown
### Lens: Threat model

Judge the change against this lens. A point it fails is a `## Bad` issue.

<guidance file body>
```

Because lenses ride inside `.Context`, the existing override rule covers them: a custom reviewer, handoff-reviewer, or
final-reviewer template that skips `.Context` fails at run start. The error message names lenses too. The run reads the
guidance once at start, like `review_context`.

```mermaid
sequenceDiagram
  participant Run as orchestrate run start
  participant L as lens.Load
  participant P as loadReviewPrompts
  participant R as reviewer turn
  Run->>L: config, project dir
  L-->>Run: lenses or error (run stops)
  Run->>P: review_context files + review lenses
  P-->>Run: .Context, or error if an override skips it
  Run->>R: prompt with Review standards + Lens blocks
```

### ADR

`renderADR` keeps every `##` section of the proposal that is not in `ProposalSections`, in document order, after the
three standard ones. This needs no config, so it works in the run worktree, and it keeps the threat model in the only
lasting record.

### Rejected options

- **A `lenses/` folder discovered by convention.** No config means no stage list and no title, and a second way to find
  repo settings. Config already layers and validates.
- **A separate `.Lenses` template field.** Every override would need a new rule. Riding in `.Context` reuses the guard
  that already exists.
- **Checking lens sections at every status.** Adding a lens would fail every open change and every running design.

## Verification

- The configured verify checks (lint, test, mod, docs) and `good-vibes check`.
- Golden tests: with no lenses, the proposal and design scaffolds and the reviewer prompts match today's goldens exactly.
- `lens.Load`: missing file, empty body, body with `-->`, front matter dropped, sorted order, `~/` and relative paths.
- Config validation: bad name, missing title or guidance, unknown stage, title equal to a built-in section.
- Scaffold: two lenses with different stages land in the right files, in name order, design lenses before `## TODO`,
  and `good-vibes design` still validates the TODO after scaffolding.
- Check: missing section, comment-only section, filled section, a lens added after acceptance (no proposal finding), a
  `designed` change missing a design lens (finding), an `implementing` change (no finding), and a broken guidance file
  (one finding).
- Review: rendered task, handoff, and final prompts carry each review lens; a custom template without `.Context` fails
  at start with lenses alone set.
- ADR: a proposal with a `## Threat model` section keeps it in the ADR after `done`; one without matches today's ADR.
- End to end in a scratch repo: add a threat-model lens, `propose`, see `check` fail, fill it, accept, `design`, see
  `check` fail on the design, fill it, `done`, and read the section in the ADR.

## Risks

- **A lens breaks existing changes.** Status gating limits findings to the stage being written; the check tests cover
  each status.
- **Guidance text breaks the scaffold.** A `-->` in the guidance would end the comment; `lens.Load` rejects it.
- **Prompt drift with no lenses.** The golden tests fail on any byte change.
- **Extra ADR sections fail docs lint.** The ADR test runs the decision type's lint over a rendered ADR with an extra
  section.
- **Long guidance bloats every reviewer prompt.** It is the repo's choice and visible in the file; the config docs say
  to keep guidance short.

## TODO

### Phase 1: Declare lenses and scaffold their sections

Complexity: medium (adds a config shape, a new package, and threads it through the CLI and templates while keeping the
no-lens output identical)
Risk: low (golden tests catch any scaffold change, and config errors fail loudly at load)

- [x] Add `[lenses.<name>]` to config with validation, add `internal/lens` with `Load` and `For`, and test both. Docs:
  add the `lenses` keys and a "Lenses" section to `docs/reference/config.md`, and a commented example to the embedded
  `config.toml` and its golden.
- [x] Render proposal-stage lenses in `propose` and design-stage lenses in `design` through `templates.Data.Lenses`,
  with golden tests for no lenses and two lenses. Docs: describe lens sections in `docs/reference/change-files.md`, add
  one line to the embedded `propose` and `design` skills telling the agent to fill every lens section from its
  comment, and add the "Lens" term to `GLOSSARY.md`.

### Phase 2: Enforce lens sections and keep them in the ADR

Parallel: surfaces
Complexity: low (follows the existing section checks in `check` and the section copy in `renderADR`)
Risk: low (unit tests cover each status gate, and docs lint covers the ADR shape)

- [x] Add `lens` findings to `check` for missing or comment-only lens sections, gated by status, with one finding for a
  guidance file that fails to load. Docs: add the lens rule to `docs/concepts/change-lifecycle.md`.
- [x] Keep extra proposal sections in the ADR in `renderADR`, with tests for a proposal with and without one. Docs:
  note it in `docs/concepts/change-lifecycle.md` where the ADR's contents are listed.

### Phase 3: Give reviewers the lens guidance

Parallel: surfaces
Complexity: medium (changes the shared review context seam used by three reviewer prompts and its override guard)
Risk: low (prompt goldens and the start-time override check fail loudly)

- [x] Append review-stage lenses to the review context in `loadReviewPrompts`, update the override error to name
  lenses, and test the rendered task, handoff, and final prompts. Docs: add lenses to "Reviewer standards and prompts"
  in `docs/reference/config.md` and to `docs/concepts/orchestrated-runs.md`.
- [x] Amend `ARCHITECTURE.md`: add a "Lenses" subsection under "Cross-cutting concerns" with a diagram of one lens
  feeding the scaffold, `check`, and reviewers, and add `lens` to the "Storage and read models" code map.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
