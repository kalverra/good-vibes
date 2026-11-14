# Design: Review doc impact at the final gate instead of dating sources

## Context

Two separate pieces are involved.

**Staleness today.** `docs.FrontMatter` in `internal/docs/doc.go` has `Sources` and `LastVerified`, decoded with
`KnownFields(true)`. `Scan.Stale` in `internal/docs/stale.go` compares `gitx.Repo.LastChangeDate` over the expanded
`sources` globs with `last_verified`. Callers: `check.Docs` (via `Options.LastChange`, skipped under `--fast`), the
CLI's `docs stale` command in `internal/cli/docs_cmds.go`, and the changed-files helper in `internal/cli/cli.go`. Lint
validates the date and that each glob matches. `docs.RenderDecision` writes `last_verified` into every ADR, and all five
doc templates in `internal/templates/files/docs` emit it.

**The final reviewer.** `lane.finalReview` in `internal/orchestrate/final.go` renders `finalReviewerPrompt` with the
full diff (or a stat and a path when large), the final verify, handoffs, proposal, and design. The proposal and design
go only to a fresh reviewer session. The template is `internal/orchestrate/prompts/final-reviewer.md`, and projects may
replace it with `implement.prompts.final_reviewer`. Findings under `## Bad` become issues for `finalWorkerTurn`.

```mermaid
flowchart LR
  subgraph today
    G[gitx.LastChangeDate] --> S[Scan.Stale]
    S --> CK[check.Docs]
    S --> DS[docs stale cmd]
    FR[finalReview] --> P[final-reviewer.md]
    P --> V[verdict ## Bad] --> FW[finalWorkerTurn]
  end
```

## Approach

### Docs context for the final reviewer

Add two fields to `finalReviewerPrompt`:

```go
// DocsMap is the docs map (llms.txt) as of the worktree, for a fresh session.
DocsMap string
// TouchedDocs are docs-root paths the run diff adds, edits, or deletes.
TouchedDocs []string
```

`finalReview` builds them once per round:

```mermaid
sequenceDiagram
  participant F as finalReview
  participant W as Worktree
  participant D as docs.Tree
  F->>W: ChangedSince(base)
  W-->>F: paths
  F->>F: TouchedDocs = paths under docs.root and each configured high-level doc
  F->>D: Scan() then LLMSTxt(project)
  D-->>F: map text
  F->>F: render prompt (DocsMap only when docs.Fresh)
```

The map is rendered from a fresh scan of the worktree, not read from `llms.txt`, so a run that forgot `docs index` still
gives reviewers the true map. A scan error drops the section with a log line instead of stopping the run; docs context
is advice. `gitx.Worktree.ChangedSince` already returns the staged paths since a base (`git diff --cached --name-only`),
so this change reuses it rather than adding a second method that does the same work.

The default template gains a section after the diff:

```markdown
## Docs

The docs map lists every living doc and its summary. This change touched: {{list or "no docs"}}.

For each doc whose summary covers behavior this diff changes, open it and check whether it is still true. A doc the
change makes wrong and does not update is a finding:

- [Docs] docs/concepts/x.md — Says <old behavior>; the change now <new behavior>. Fix: update <section>.

Do not ask for docs on internal refactors with no visible behavior change. ADRs under decisions/ are history; never
ask to edit them.
```

`[Docs]` joins the ranking between Tests and Performance. The final worker template needs no change: issues already
arrive as lines it must fix.

Projects with a custom final reviewer template keep working; the new fields are unused until they add them. The config
reference says so.

### Session-style changes

No gate runs in a session, so the skills carry the same question:

- `implement` skill: before writing the handoff, read `docs/llms.txt`, compare it with `git diff --name-only` for the
  phase, and update every doc the phase makes wrong.
- `docs` skill: its search step becomes "find the docs the change invalidates from the docs map and the diff,"
  replacing the `docs list` plus `rg` search; drop `sources` and `last_verified` from the front matter step and drop
  the `docs stale` rule.

### Retire the date-based machinery

```mermaid
flowchart LR
  subgraph removed
    LS[Scan.Stale]:::gone
    LC[LastChangeFunc]:::gone
    GD[gitx.LastChangeDate]:::gone
    DS[docs stale cmd]:::gone
  end
  FM[FrontMatter] -->|keeps parsing| R[retired keys]
  R --> LR[lint rule: retired]
  LR --> FX[docs lint --fix<br/>deletes them]
  classDef gone stroke-dasharray:5 5
```

- Delete `Scan.Stale`, `LastChangeFunc`, `check.Options.LastChange`, `gitx.Repo.LastChangeDate` (no other caller), the
  `docs stale` command, and the source-glob lint.
- Keep `sources` and `last_verified` in `FrontMatter` as retired fields so strict decoding still loads old docs. Lint
  adds a `retired` rule: "`last_verified` and `sources` are retired; run `good-vibes docs lint --fix`." It follows the
  usual levels, so changed docs fail and old docs warn.
- `docs lint --fix` deletes the retired keys from front matter in place, line-based so comments and key order survive.
  It touches nothing else.
- `RenderDecision` and every doc template stop writing `last_verified`. Remove `DateLayout` from `docs` if nothing else
  uses it.

A later change can drop the retired fields entirely once projects have run `--fix`.

### This repo

Run `good-vibes docs lint --fix` over `docs/`, including every ADR, and commit the result in the phase that adds it.

### Rejected

- **Hash sources instead of dating them.** Still fires on any edit to a glob; trades a date for a hash.
- **A separate doc-impact agent per phase.** More turns and cost for a question the final reviewer can answer with the
  diff it already holds.
- **Fold this into `doc-review`.** That change reviews proposals and designs before code exists; this reviews code
  against docs after.

## Verification

- `go test ./...` and `golangci-lint run ./...` pass.
- Final gate, with the fake harness: the rendered final reviewer prompt contains the docs map and the touched-docs list
  on a fresh session and omits the map on a resumed one; a verdict with a `[Docs]` finding starts a fix round; a docs
  scan failure still renders a prompt without the section.
- A custom `implement.prompts.final_reviewer` without the new fields renders and runs.
- Lint: a doc with `last_verified` gets a `retired` finding at the configured level; `docs lint --fix` removes both
  keys, keeps other keys and comments byte-for-byte, and a second run is a no-op.
- `good-vibes docs stale` is gone from help and the commands reference; `check` no longer prints stale warnings.
- `good-vibes done` on a test change writes an ADR with no `last_verified`.
- End to end in this repo: `good-vibes check` after the last phase reports no `stale` and no `retired` findings.

## Risks

- **Reviewers over-ask for doc edits.** Noise in the fix loop costs rounds. The prompt limits findings to visible
  behavior and excludes ADRs; watch final-gate rounds on the next few runs.
- **Reviewers miss docs.** The map has summaries only; a vague summary hides a doc. This pushes toward better summaries,
  which lint already requires.
- **Large maps.** `llms.txt` is one line per doc; at hundreds of docs it is still small next to the diff.
- **Strict decoding.** Removing the fields outright would break every old doc on load; keeping them as retired avoids
  that, at the cost of one more cleanup change later.

## TODO

Effort: medium (changes the final reviewer's prompt contract that projects can override, and removes a front matter
feature that lint, check, the CLI, templates, and the ADR writer all depend on)

### Phase 1: Give final reviewers the docs map

- [x] Add `Worktree.DiffNamesSince`, add `DocsMap` and `TouchedDocs` to the final reviewer prompt data, render the
  `## Docs` section and the `[Docs]` category in the default template, and degrade cleanly on a scan error; update
  `docs/concepts/orchestrated-runs.md` and the final reviewer prompt key in `docs/reference/config.md`
- [x] Update the `implement` and `docs` skills in `internal/templates/files/skills` and `.agents/skills` to check the
  docs map against the diff before the handoff

### Phase 2: Retire sources and last_verified

- [x] Remove `Scan.Stale`, `LastChangeFunc`, `check.Options.LastChange`, `gitx.Repo.LastChangeDate`, and the
  `docs stale` command; add the `retired` lint rule and `docs lint --fix`; stop templates and `RenderDecision` from
  writing `last_verified`; update `docs/reference/doc-front-matter.md`, `docs/reference/commands.md`, and
  `docs/concepts/living-docs.md`
- [x] Run `good-vibes docs lint --fix` over this repo's docs and ADRs, then `good-vibes docs index` and
  `good-vibes check`
