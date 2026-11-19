# Design: Keep living docs concise and non-duplicative

## Context

Living doc rules live in three layers today:

- **Lint and config (`internal/docs/`, `internal/config/`)**: `Scan.Lint` in `internal/docs/lint.go` checks each doc in
  isolation for front matter, required sections, diagrams, per-type budgets (`max_lines`, `max_spans_per_100_lines`,
  `allowed_fences`), `budget` overrides, `covers` path existence, code-span names, hand-written tables, and fence
  markers. `config.LintConfig` holds `existing`, `changed`, and `summary_max`.
- **Final-gate review (`internal/orchestrate/prompts/final-reviewer.md`)**: Receives `.ImpactDocs`, `.DocsMap`, and
  `.TouchedDocs`. Reviewers emit doc verdicts (`still true` or `stale`) for the impact list and flag unjustified
  `budget` overrides, but are not instructed to catch cross-doc duplication or local code-retelling.
- **Embedded skills (`internal/templates/files/skills/`, `.agents/skills/`)**: `templates.SkillNames()` discovers every
  `skills/<name>/SKILL.md` in `embed.FS` and exposes it as `gv-<name>` via `good-vibes init`, `good-vibes guide`, and
  `good-vibes skills install`. Today `skills/docs/SKILL.md` states five principles without a single-owner rule or a
  boundary between living docs and code comments, and no compaction skill exists.

```mermaid
flowchart TD
  CFG[internal/config<br/>LintConfig + defaults.toml] --> LINT[internal/docs/lint.go<br/>per-doc checks only]
  PROMPT[internal/orchestrate/prompts<br/>final-reviewer.md] --> REV[final reviewer<br/>staleness + overrides only]
  TPL[internal/templates/files/skills<br/>docs/SKILL.md] --> AGENT[writing agent<br/>no comment split or prune flow]
```

## Approach

### 1. Structural bloat signals in `internal/docs/`

Add two tree-wide checks to `Scan.Lint` after the per-doc loop, each gated by its own level in `config.LintConfig`:

```go
type LintConfig struct {
	Existing      string   `toml:"existing"`
	Changed       string   `toml:"changed"`
	SummaryMax    int      `toml:"summary_max"`
	CoversOverlap string   `toml:"covers_overlap"` // off | warn | error (default: "warn")
	RootDocs      string   `toml:"root_docs"`      // off | warn | error (default: "warn")
	RootDocIgnore []string `toml:"root_doc_ignore"`
}
```

```mermaid
flowchart LR
  SCAN[Scan.Lint] --> PERDOC[per-doc lintDoc]
  SCAN --> OVERLAP[lintCoversOverlap<br/>same-type or unlinked cross-type]
  SCAN --> ROOT[lintRootDocs<br/>top-level *.md outside docs/]
  OVERLAP -->|covers-overlap| FIND[Findings]
  ROOT -->|root-doc| FIND
```

- **`lintCoversOverlap` (`internal/docs/overlap.go`)**:
  - Inspects all non-ADR living docs that have `covers` entries.
  - Two entries `a` and `b` overlap when `pathUnder(a, b) || pathUnder(b, a)`.
  - **Same-type overlap** (for example, two `concept` docs or two `reference` docs covering the same package) always
    emits a `covers-overlap` finding.
  - **Cross-type overlap** (for example, a `concept` doc and a `reference` doc covering the same package) emits a
    `covers-overlap` finding only when neither doc names the other in `related`. Intentional pairs declare their split
    explicitly via `related`, which keeps legitimate concept-plus-reference pairs quiet while flagging accidental
    duplicates.
  - Emits one finding per overlapping pair on the lexicographically later doc (deterministic, no double-reporting), at
    `ParseSeverity(cfg.Lint.CoversOverlap)` (default `warn`).
- **`lintRootDocs` (`internal/docs/rootdocs.go`)**:
  - Reads top-level entries of `s.ProjectDir` (`os.ReadDir`, non-recursive) for `*.md` files.
  - Skips configured `docs.high_level.<name>.path` files, standard repository meta-files (`AGENTS.md`, `CLAUDE.md`,
    `CONTRIBUTING.md`, `CHANGELOG.md`, `CODE_OF_CONDUCT.md`, `SECURITY.md`, `LICENSE.md`, matched case-insensitively),
    and paths matching `cfg.Lint.RootDocIgnore` globs (reusing `excludedPath`).
  - Emits a `root-doc` finding at `ParseSeverity(cfg.Lint.RootDocs)` (default `warn`) telling the author to move the
    file under `docs/`, register it under `[docs.high_level]`, or add it to `docs.lint.root_doc_ignore`.

**Trade-offs considered:**

- *Tightening default `max_lines` caps* was rejected because smaller caps push agents to split one verbose doc into
  several smaller ones or add `budget` overrides without removing duplication.
- *Warning on every cross-type `covers` overlap unconditionally* was rejected because pairing a `concept` doc with a
  `reference` doc over the same package is valid Diátaxis when each links to the other and keeps its own lane.
- *LLM-based conciseness linting in `good-vibes check`* was rejected because `check` must stay fast, offline, and
  deterministic.

### 2. Reviewer prompt updates (`internal/orchestrate/prompts/final-reviewer.md`)

Extend the `## Docs` instructions in `final-reviewer.md` with three concise `[Docs]` checks alongside staleness and
budget overrides:

- **Duplication:** flag a touched doc that restates rules already owned by another living doc instead of linking to it.
- **Code-retelling:** flag local function-level invariants, constants, or branch-by-branch control flow in `docs/` that
  belong in code comments next to the code they protect.
- **Glossary scope:** flag internal helper or struct names added to `GLOSSARY.md` that are not domain vocabulary.

### 3. Writing and pruning skills (`internal/templates/files/skills/`)

- **Update `skills/docs/SKILL.md` (and `.agents/skills/gv-docs/SKILL.md`)**:
  - Add a **One home per fact** rule: every rule or contract lives in one living doc; other docs link to it instead of
    restating it. Keep `reference/` to external contracts (flags, schemas, outputs), not internal control flow.
  - Add a **Docs vs. code comments** table defining the three-way split:
    - **Code comment**: local *why* (invariants, edge-case guards, ordering constraints, performance bounds) scoped to
      one function or file. When a surprising constraint comes from an ADR, add a one-line comment pointing to the ADR
      instead of restating it.
    - **Living doc**: cross-cutting mental models, package contracts, workflows, runbooks, and external interfaces.
    - **ADR**: historical *why* (alternatives considered, trade-offs, consequences).
  - Tighten `GLOSSARY.md` guidance: domain terms shared across code and docs, not internal helper names.
- **Add `skills/docs-prune/SKILL.md` (and `.agents/skills/gv-docs-prune/SKILL.md`)**:
  - Automatically discovered by `templates.SkillNames()` as `gv-docs-prune` and available through `good-vibes guide`,
    `good-vibes init`, and `good-vibes skills install`.
  - Step-by-step whole-tree audit: run `good-vibes docs lint --all`, read `docs/llms.txt` and `GLOSSARY.md`, inspect
    `covers-overlap`, `root-doc`, and `budget` overrides, consolidate duplicated facts into one home, move local
    invariants into code comments, and run `good-vibes docs lint --all` plus `good-vibes docs index`.
  - Respects high-level doc guards: warns that removing or rewording `GLOSSARY.md` terms or editing `ARCHITECTURE.md` /
    `README.md` requires an accepted change listing them in `amends`.

```mermaid
flowchart LR
  PRUNE[gv-docs-prune skill] --> LINTALL[good-vibes docs lint --all]
  PRUNE --> MAP[read docs/llms.txt + GLOSSARY.md]
  LINTALL --> PLAN[identify overlaps, root manuals,<br/>local invariants, stale overrides]
  MAP --> PLAN
  PLAN --> EDIT[consolidate docs + move local<br/>invariants to code comments]
  EDIT --> VERIFY[docs lint --all + docs index]
```

## Verification

- Run `go test ./...` and `golangci-lint run ./...` plus `good-vibes docs lint --all`,
  `good-vibes docs generate --check`, and `good-vibes check`.
- **Overlap scenarios:** same-type docs with identical or nested `covers` emit `covers-overlap`; cross-type docs with
  overlapping `covers` emit `covers-overlap` when unlinked and stay silent when either lists the other in `related`;
  `covers_overlap = "off"` suppresses all overlap findings; `covers_overlap = "error"` promotes them to errors; ADRs
  never participate.
- **Root-doc scenarios:** stray `SCORING.md` at project root emits `root-doc`; `README.md`, `ARCHITECTURE.md`,
  `GLOSSARY.md`, `AGENTS.md`, `CLAUDE.md`, `CONTRIBUTING.md`, `CHANGELOG.md`, `LICENSE.md`, and paths matching
  `root_doc_ignore` are skipped; `root_docs = "off"` disables the check.
- **Skill discovery:** `templates.SkillNames()` includes `docs-prune`; `templates.StubSkill("docs-prune")` renders a
  valid `gv-docs-prune` stub; `internal/templates/lint_test.go` passes on all embedded skills.
- **Prompt rendering:** `internal/orchestrate/prompt_templates_test.go` confirms `final-reviewer.md` includes the
  duplication, code-retelling, and glossary-scope checks.

## Risks

- **Noisy overlap warnings on existing repos:** defaulting `covers_overlap` and `root_docs` to `warn` (never blocking
  `changed` unless configured to `error`) avoids breaking existing CI pipelines while still surfacing bloat during
  `docs lint` and `gv-docs-prune`.
- **Skill drift between embedded templates and `.agents/skills/`:** `internal/templates` tests verify embedded skills;
  updating `.agents/skills/` in the same task keeps this repo's checked-in skills aligned.
- **Over-aggressive pruning:** `gv-docs-prune` edits files only inside a normal change/diff reviewed by a person and
  respects high-level doc guards, so nothing is deleted silently.

## TODO

Effort: medium (coordinates lint rules, config schema, reviewer prompts, and embedded skills while calibrating overlap
detection to avoid false positives on intentional concept-reference pairs)

### Phase 1: Add coverage-overlap and root-doc signals to `docs lint`

- [x] Add `covers_overlap`, `root_docs`, and `root_doc_ignore` to `config.LintConfig` in `internal/config/config.go` and
  `internal/config/defaults.toml` (including `docgen:keys` rows and severity validation), and implement
  `lintCoversOverlap` (`internal/docs/overlap.go`) and `lintRootDocs` (`internal/docs/rootdocs.go`) wired into
  `Scan.Lint` in `internal/docs/lint.go`, with unit tests covering same-type overlap, linked vs. unlinked cross-type
  overlap, standard root meta-files, high-level docs, ignore globs, and severity levels.
- [x] Docs: regenerate `docs/reference/config.md` via `good-vibes docs generate`, document `covers-overlap` and
  `root-doc` in `docs/reference/doc-front-matter.md` and `docs/concepts/living-docs.md`, and add explicit `related`
  links on any intentional overlapping pairs in this repo so `good-vibes docs lint --all` has no new warnings.

### Phase 2: Teach conciseness, doc-vs-comment split, and doc pruning in prompts and skills

Effort: easy (focused prompt, skill, and doc edits following existing embedded template and prompt-test patterns)

- [x] Update `internal/orchestrate/prompts/final-reviewer.md` so final reviewers flag cross-doc duplication, local
  code-retelling in `docs/`, and internal helper names in `GLOSSARY.md` as `[Docs]` findings, and update
  `internal/orchestrate/prompt_templates_test.go` to verify the rendered prompt.
- [x] Update `internal/templates/files/skills/docs/SKILL.md` (and `.agents/skills/gv-docs/SKILL.md`) with the
  one-home-per-fact rule, the three-way code-comment vs. living-doc vs. ADR table, and glossary scope guidance; add
  `internal/templates/files/skills/docs-prune/SKILL.md` (and `.agents/skills/gv-docs-prune/SKILL.md`); and verify
  discovery and rendering in `internal/templates/templates_test.go`.
- [x] Docs: update `docs/concepts/living-docs.md` with the doc-vs-comment boundary and `gv-docs-prune`, and update
  `docs/guides/agent-access.md` if it enumerates embedded skills.

## Reviews

- [x] Final review: agy@gemini-4-neon-high
