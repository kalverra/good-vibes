# Design: Look up living docs and ADRs for any code path

## Context

The docs subsystem (`internal/docs/`) already models code-to-doc links in one direction via `FrontMatter.Covers` on
living docs:

- `internal/docs/doc.go` defines `FrontMatter` (`id`, `title`, `type`, `summary`, `covers`, `tags`, `related`, `budget`)
  with strict YAML decoding (`KnownFields(true)`).
- `internal/docs/coverage.go` enforces `covers` (plain project-relative paths, must exist, forbidden on `decision` docs)
  and implements `Scan.Impact(changed)` (changed paths -> unedited living docs) and `Scan.Coverage(tracked, cfg)`.
- `internal/docs/decision.go` renders ADRs via `RenderDecision(Decision)` with only `id`, `title`, `type`, and
  `summary`.
- `internal/change/done.go` plans ADR generation in `Store.PlanDone` without importing `gitx` or `orchestrate`;
  `internal/cli/done.go` already has `docs.Tree.Scan()`, `orchestrate.NewStore(dir)`, and `gitx.New(dir)` in scope.
- `internal/cli/docs_cmds.go` exposes `list`, `get`, `impact`, `coverage`, `lint`, `index`, `generate`, `names`,
  `fences`, and `template`.

```mermaid
flowchart LR
  CLI_DONE[internal/cli/done.go<br/>has docs, orchestrate, gitx] --> CH_DONE[internal/change/done.go<br/>PlanDone -> renderADR]
  CH_DONE --> DEC[internal/docs/decision.go<br/>RenderDecision: no paths/related]
  CLI_DOCS[internal/cli/docs_cmds.go] --> SCAN[internal/docs<br/>Impact + Coverage only]
```

## Approach

### 1. Historical provenance on ADR front matter (`internal/docs/`)

Extend `FrontMatter` and `Decision` with `Touched`, and pass `Related` through `Decision`:

```go
type FrontMatter struct {
	ID      string   `yaml:"id"`
	Title   string   `yaml:"title"`
	Type    string   `yaml:"type"`
	Summary string   `yaml:"summary"`
	Covers  []string `yaml:"covers,omitempty"`
	Touched []string `yaml:"touched,omitempty"`
	Tags    []string `yaml:"tags,omitempty"`
	Related []string `yaml:"related,omitempty"`
	Budget  *Budget  `yaml:"budget,omitempty"`
}

type Decision struct {
	ID       string
	Title    string
	Touched  []string
	Related  []string
	Sections []Section
}
```

Lint rules in `internal/docs/coverage.go` and `internal/docs/lint.go` keep live coverage and historical provenance
strictly separated:

- `touched` is allowed **only** on `decision` docs; on any other doc type, lint emits a `touched` finding telling the
  author to use `covers` instead.
- Each `touched` entry must be a clean, unique project-relative path (reusing `coversProblem`: no globs, no leading `/`,
  no `..` escape, no duplicates), but lint **never** checks `os.Stat`. Historical paths stay valid after code is renamed
  or deleted.
- `Scan.Impact` and `Scan.Coverage` continue to skip `decision` docs, so `touched` never puts an ADR on the impact list.
- For `decision` docs, `related` skips the missing-id lint error so an ADR stays valid if a living doc it once
  referenced is later retired or renamed.

### 2. Automatic provenance capture in `good-vibes done`

Keep package layering intact (`internal/change` does not import `gitx` or `orchestrate`): `internal/cli/done.go` gathers
provenance per slug and passes it via `change.DoneOptions.Provenance`.

```mermaid
sequenceDiagram
  participant CLI as cli/done.go
  participant RUN as orchestrate.Store + gitx
  participant CH as change.Store.PlanDone
  participant DOCS as docs.RenderDecision

  CLI->>RUN: collect changed paths (run base..HEAD/branch, else handoff Files touched)
  CLI->>CLI: collapse code paths to dirs -> Touched; match living doc IDs + Docs checked -> Related
  CLI->>CH: PlanDone(slug, DoneOptions{Provenance})
  CH->>DOCS: RenderDecision(ID, Title, Touched, Related, Sections)
```

- **Code paths (`Touched`)**:
  1. If `runStore.Latest(slug)` finds a run with a non-empty `Base`, ask `gitx.Repo` for the changed paths between
     `run.Base` and `run.Branch` (when the branch exists) or `HEAD` (when already merged/landed).
  2. Fallback when no run exists (session flow): extract project-relative paths from `**Files touched**` bullets in
     `changes/<slug>/handoffs/phase-*.md`.
  3. Exclude the change folder (`changes/<slug>/**`), `.good-vibes/**`, and `docs/**` (living docs belong in `Related`).
  4. Collapse each file path to its parent directory (`path.Dir`; top-level files stay as their filename), deduplicate,
     and sort. Storing package directories keeps ADR front matter compact (typically 2–8 entries) and resilient to file
     splits inside a package.
- **Living doc IDs (`Related`)**:
  - Match any non-decision `Doc` in `scan.Docs` (with a non-empty `Meta.ID`) whose `doc.Rel` appeared in the gathered
    changed paths or in `changes/<slug>/summary.md` under `## Docs checked`. Deduplicate and sort.
- Provenance gathering is best-effort: outside a git repo or when neither a run nor handoffs list files, `Touched` and
  `Related` stay empty and `done` still succeeds.

### 3. Reverse lookup (`Scan.ForPaths` and `good-vibes docs for <path...>`)

Add `internal/docs/lookup.go` with a pure lookup method on `Scan`:

```go
type LookupMatch struct {
	Doc   *Doc
	Match string // e.g. "covers internal/docs", "touched internal/docs", "related living-docs"
}

type LookupResult struct {
	Living    []LookupMatch
	Decisions []LookupMatch
}

func (s Scan) ForPaths(paths []string) LookupResult
```

```mermaid
flowchart LR
  IN[query paths<br/>files or dirs] --> NORM[normalize to project-relative<br/>slash paths]
  NORM --> LIVE[living docs<br/>covers overlaps query]
  NORM --> ADR_DIR[ADRs<br/>touched overlaps query]
  LIVE --> ADR_REL[ADRs<br/>related matches living doc ID]
  GIT[optional --git<br/>git log commits for paths] -.-> ADR_GIT[legacy ADRs<br/>by slug in history]
  LIVE --> OUT[LookupResult<br/>Living + Decisions]
  ADR_DIR --> OUT
  ADR_REL --> OUT
  ADR_GIT -.-> OUT
```

- **Path matching:** Two paths `query` and `entry` match when `pathUnder(query, entry) || pathUnder(entry, query)`.
  Querying a file (`internal/docs/lint.go`) hits directory entries (`internal/docs`), and querying a directory
  (`internal/docs`) hits file entries (`internal/docs/lint.go`).
- **Transitive ADR matching:** Any ADR whose `related` list contains the `ID` of a matched living doc is included (even
  if the ADR's `touched` paths were later moved), tagged `related <doc-id>`. Direct `touched` matches take precedence
  when both apply.
- **Optional `--git` fallback (`internal/gitx/history.go`):** Off by default so normal lookups stay instant and
  subprocess-free. When `--git` is passed, inspect recent commits touching the queried paths
  (`git log -n 200 --format=%s` and commits that also modified `docs/decisions/<slug>.md`) and add any matching scan ADR
  not already in `Decisions`, tagged `git history`.
- **CLI (`good-vibes docs for <path...>` in `internal/cli/docs_cmds.go`)**:
  - Accepts one or more files or directories (converting absolute paths inside the project root to project-relative
    paths; rejecting paths outside the project).
  - Flags: `--type <living|decision>` to filter output, `--git` for git-history ADR fallback, `--json` for structured
    machine output.
  - Default terminal output prints compact `Living docs` and `Decisions` tables (`ID`, `PATH`, `MATCH`, `SUMMARY`), or
    `no docs match` when empty.

**Trade-offs considered:**

- *Inline doc/ADR comments in source code* were rejected because they scatter maintenance across every source file and
  rot silently when docs or files move.
- *Allowing `covers` on ADRs* was rejected because `covers` is a live contract enforced by `os.Stat` and `docs impact`;
  mixing live coverage with immutable history would either break lint on every refactor or pollute the impact list.
- *Running `git log` by default* was rejected to keep `docs for` sub-10ms and usable outside git checkouts; `--git`
  keeps history discovery available for legacy ADRs without slowing the common path.

### 4. Agent guidance

Update `internal/templates/files/agents.md`, `AGENTS.md`, `internal/templates/files/skills/design/SKILL.md`, and
`internal/templates/files/skills/implement/SKILL.md` (plus `.agents/skills/` mirrors) to instruct agents to run
`good-vibes docs for <path>` before editing unfamiliar code.

## Verification

- Run `go test ./...`, `golangci-lint run ./...`, `good-vibes docs lint --all`, `good-vibes docs generate --check`, and
  `good-vibes check`.
- **ADR provenance lint:** `touched` on a `decision` doc passes even when paths do not exist on disk; `touched` on a
  `concept` or `reference` doc fails lint; globs, absolute paths, escapes, and duplicates in `touched` fail lint;
  `related` on a `decision` doc does not fail when a referenced living doc ID no longer exists; `Scan.Impact` and
  `Scan.Coverage` still exclude ADRs.
- **Provenance on `done`:** closing a change with a run stamps collapsed directory paths in `touched` and
  touched/checked living doc IDs in `related`, excluding `changes/<slug>` and `.good-vibes`; closing a session change
  falls back to handoff `Files touched`; closing with neither succeeds cleanly with empty provenance.
- **Reverse lookup (`docs for`):** querying a file matches a directory `covers` entry; querying a directory matches a
  file `covers` entry; ADRs match both directly via `touched` and transitively via `related`; `--type`, `--json`, and
  `--git` behave as specified; paths outside the project return a clear error.

## Risks

- **Large `touched` lists on repo-wide refactors:** collapsing to directories bounds the list in normal changes; if a
  refactor touches dozens of packages, `touched` is still plain sorted YAML strings and never slows `Scan.ForPaths`.
- **Stale `run.Branch` vs. landed `HEAD` at `done` time:** if the user already merged and deleted the run branch before
  running `good-vibes done`, falling back to `run.Base..HEAD` (or handoff `Files touched` when `run.Base` is
  unreachable) ensures provenance still populates without failing `done`.
- **Existing ADRs without `touched`:** ~95 existing ADRs in this repo lack `touched`; transitive `related` matching and
  `--git` let them surface without rewriting history.

## TODO

Effort: medium (coordinates ADR front matter, lint separation between live coverage and historical provenance,
git/handoff extraction in `done`, a new CLI lookup command, and agent instructions)

### Phase 1: Add historical provenance to ADRs and capture it in `done`

- [x] Add `Touched` to `docs.FrontMatter` (`internal/docs/doc.go`) and `Touched`/`Related` to `docs.Decision` and
      `RenderDecision` (`internal/docs/decision.go`); add `lintTouched` in `internal/docs/coverage.go` (decision-only,
      path shape only, no existence check) and skip missing-id errors on `related` for `decision` docs in
      `internal/docs/lint.go`, with unit tests.
- [x] Add `DoneProvenance` to `change.DoneOptions` (`internal/change/done.go`) and populate it in `internal/cli/done.go`
  from the run diff (`run.Base` to branch/`HEAD`) with fallback to handoff `Files touched`, collapsing code paths to
  directories and collecting touched/checked living doc IDs, with unit and CLI tests.
- [x] Docs: document `touched` and ADR provenance in `docs/reference/doc-front-matter.md` and
  `docs/concepts/living-docs.md`, and add a `Provenance` entry to `GLOSSARY.md` if coined.

### Phase 2: Add `good-vibes docs for` reverse lookup and agent guidance

- [x] Implement `Scan.ForPaths` in `internal/docs/lookup.go` (matching living docs via `covers` and ADRs via `touched`
      and transitive `related`), add optional git-history ADR lookup in `internal/gitx/`, and wire
      `good-vibes docs for <path...>` (`--type`, `--json`, `--git`) in `internal/cli/docs_cmds.go`, with unit and CLI
      tests.
- [x] Update `internal/templates/files/agents.md`, `AGENTS.md`, `internal/templates/files/skills/design/SKILL.md`,
      `internal/templates/files/skills/implement/SKILL.md`, and `.agents/skills/gv-{design,implement}/SKILL.md` to
      recommend `good-vibes docs for <path>` before editing unfamiliar code, with template tests passing.
- [x] Docs: regenerate `docs/reference/commands.md` via `good-vibes docs generate` and document `good-vibes docs for` in
  `docs/concepts/living-docs.md`.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
