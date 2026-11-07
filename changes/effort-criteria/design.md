# Design: Ground effort ratings in agent reasoning and context needs

## Context

- Effort ratings (`easy`, `medium`, `hard`) live in three places: `effort:` in proposal front matter
  (`internal/change/proposal.go`), `Effort: <level> (<reason>)` under `## TODO` in `design.md`, and `Effort: <level>
  (<reason>)` under a `### Phase N:` heading (`internal/change/todo.go`).
- `implement.effort` maps a rating level to a profile (`internal/cli/implement.go`), which determines the worker model,
  reviewer models, and review cadence for the run and for each phase in the `by effort` roster.
- The instructions that teach agents how to choose and justify a rating live in:
  - `internal/templates/files/skills/propose/SKILL.md` (mirrored in `.agents/skills/propose/SKILL.md` and
    `internal/templates/testdata/golden/skills/propose/SKILL.md`).
  - `internal/templates/files/skills/design/SKILL.md` (mirrored in `.agents/skills/design/SKILL.md` and
    `internal/templates/testdata/golden/skills/design/SKILL.md`).
  - Scaffold comments in `internal/templates/files/proposal.md` and `internal/templates/files/design.md` (and their
    goldens under `internal/templates/testdata/golden/`).
  - Living documentation in `docs/concepts/change-lifecycle.md` and `docs/concepts/orchestrated-runs.md`.
- `internal/templates/templates_test.go` asserts that every rendered embedded template matches its golden file byte for
  byte, and `internal/templates/lint_test.go` runs the markdown linter over rendered templates.

```mermaid
flowchart LR
  subgraph Templates["internal/templates/files"]
    pskill["skills/propose/SKILL.md"]
    dskill["skills/design/SKILL.md"]
    ptmpl["proposal.md"]
    dtmpl["design.md"]
  end
  Templates -->|good-vibes init| RepoSkills[".agents/skills/*"]
  Templates -->|good-vibes propose / design| Scaffolds["changes/<slug>/*.md"]
  RepoSkills -->|rubric| Agent[Agent rating change & phases]
  Agent -->|writes level & reason| Scaffolds
  Scaffolds -->|implement.effort| Roster["Worker & reviewer model selection"]
```

## Approach

### The rubric

Define `easy`, `medium`, and `hard` by the model intelligence and context window required to understand, write, and
review the work—never by human hours, file count, or lines of code:

- **`easy` — narrow context, pattern-following.** Local, well-specified changes that follow an existing pattern in one
  or a few files, with straightforward verification and no subtle state or cross-package invariants. A fast or mid-tier
  model can execute and review it reliably.
- **`medium` — multi-seam context, moderate design judgment.** Changes that coordinate across several packages or
  interfaces, introduce a new seam or state transition, or require weighing trade-offs while holding multiple modules in
  context. Needs a capable model that tracks contracts across boundaries.
- **`hard` — deep reasoning, broad or subtle context.** Ambiguous requirements, tricky concurrency or state machines,
  security or git/worktree invariants, or architectural redesign where a surface-level fix causes hidden regressions.
  Requires a frontier reasoning model for both implementation and review.

### Skill and template updates

1. **`propose` skill (`internal/templates/files/skills/propose/SKILL.md` and `.agents/skills/propose/SKILL.md`):**
   - Expand step 2 with the three-level rubric above and state that `[implement.effort]` uses the rating to select
     worker and reviewer models.
   - In step 3 (`Decision`), require the one-sentence effort justification to name the reasoning depth and context
     breadth required, not how many files or lines the change touches or how long a person would take.
2. **`design` skill (`internal/templates/files/skills/design/SKILL.md` and `.agents/skills/design/SKILL.md`):**
   - Expand the `Effort: <easy|medium|hard> (<reason>)` instruction under step 3 with the same rubric.
   - Instruct the agent to give a phase its own `Effort:` override whenever that phase's cognitive load or context
     scope differs from the overall design (for example, an `easy` mechanical wiring phase inside a `medium` or `hard`
     design, or a `hard` concurrency phase inside a `medium` design), and to phrase every `<reason>` in terms of
     reasoning and context demands.
3. **Scaffold templates (`internal/templates/files/proposal.md` and `internal/templates/files/design.md`):**
   - Update the HTML comment in `proposal.md` and `design.md` to remind the author that effort reflects agent reasoning
     depth and context breadth (for model routing), not time or diff size.
4. **Goldens and docs:**
   - Update the matching files in `internal/templates/testdata/golden/`.
   - Update `docs/concepts/change-lifecycle.md` (`#effort-ratings`) and `docs/concepts/orchestrated-runs.md` so the
     examples and prose describe the reasoning/context rubric and replace volume-based example reasons (like
     `rewrites the run loop`) with reasoning/context reasons (like `subtle state-machine invariants across resume and
     lanes`).

## Verification

- `go test ./internal/templates/...` passes both the golden comparison test and the markdown lint test on all embedded
  templates and skills.
- Verify `.agents/skills/propose/SKILL.md` and `.agents/skills/design/SKILL.md` match the embedded skill templates via a
  fresh `good-vibes init` test or diff check.
- Run `good-vibes check`, `good-vibes docs lint`, `go test ./...`, and `golangci-lint run ./...`.

## Risks

- **Golden or markdown lint drift.** Editing embedded Markdown templates can trip `rumdl` line-length or list formatting
  rules in `internal/templates/lint_test.go`. Running `go test ./internal/templates/...` catches any mismatch
  immediately.
- **Repo skill copy out of sync with embedded template.** Updating `internal/templates/files/skills/` without updating
  `.agents/skills/` leaves this repository using the old instructions. Keeping both in the same task prevents drift.

## TODO

Effort: easy (updates skill text, template comments, goldens, and docs within existing seams, with no new control flow)

### Phase 1: Add the reasoning and context rubric to skills, templates, and docs

- [x] Update `internal/templates/files/skills/propose/SKILL.md`, `internal/templates/files/skills/design/SKILL.md`,
      `internal/templates/files/proposal.md`, `internal/templates/files/design.md`, their golden copies under
      `internal/templates/testdata/golden/`, and `.agents/skills/{propose,design}/SKILL.md` to define `easy`, `medium`,
      and `hard` by agent reasoning depth and context breadth rather than time or code volume, and verify with
      `go test ./internal/templates/...`.
- [x] Docs: update `docs/concepts/change-lifecycle.md` and `docs/concepts/orchestrated-runs.md` to document the effort
      rubric and replace volume-based rating examples with reasoning-and-context examples.
