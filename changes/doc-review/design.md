# Design: Have agents review proposals and designs before people do

## Context

A run already knows how to ask agents to review: `lane.runReviewers` starts one harness turn per reviewer role in
parallel, gives each a prompt rendered from an embedded `text/template`, and reads a verdict file each one writes. The
pieces it uses sit in three places:

- `internal/orchestrate/prompt_templates.go` and `promptdata.go` load an embedded prompt or its `implement.prompts.*`
  override, read `implement.review_context` files, and enforce that an override renders `.Context`.
- `internal/orchestrate/roles.go` parses `harness`, `harness:tier`, and `harness@model` into a `Role`. `ParseRole` and
  `KnownHarnesses` are already exported; `harnessOptions` and `modelFor` are not.
- `internal/harness` hides each agent CLI behind one `Request`. `Lookup` builds the adapter. `cli.App.Harnesses` wraps
  it so tests inject fakes.

A run's reviewers work in a worktree, and `checkReviewTree` resets the tree if one changes it. Doc review has no
worktree. A proposal is usually uncommitted, so the worktree would not hold it, and the proposal says the review reads
the main checkout. The main checkout is the person's, and its index and edits are theirs, so the guard cannot stage or
reset it the way a run does.

```mermaid
flowchart TD
  CLI[cli] --> ORCH[orchestrate]
  ORCH --> PT[prompt_templates, promptdata<br/>unexported]
  ORCH --> RL[roles: ParseRole, KnownHarnesses<br/>exported]
  ORCH --> HX[harness: Lookup, Request]
  ORCH --> GX[gitx.Worktree.Tree<br/>stages the whole tree]
  CK[check.Change] --> CH[change: proposal, design, TODO]
```

`check.Change` already reports structure findings for one change. `change.ParseTodo` already yields phases, tasks,
efforts, and parallel groups. `docs/llms.txt` is the docs map the final reviewer reads; it lists every living doc and
ADR with a summary. `orchestrate.NewStore(dir).Unfinished(slug)` already says whether a run owns the design, and
`design` refuses to scaffold while one does.

## Approach

### Seams

Doc review is a new package, `internal/docreview`, that sits beside `orchestrate` and not inside it. It shares the run's
mechanisms and none of its state: no run record, no lanes, no checkpoints, no worktree.

```mermaid
flowchart TD
  CLI[cli: review] --> DR[docreview]
  DR --> PF[promptfile<br/>templates and context]:::new
  DR --> RL[orchestrate: Role, ParseRole,<br/>HarnessOptions, ModelFor]
  DR --> HX[harness: Request, Adapter]
  DR --> CK[check.Change: structure findings]
  DR --> CH[change: Store, TODO stats]
  DR --> GX[gitx.Repo.SnapshotTree<br/>temporary index]:::new
  ORCH[orchestrate] --> PF
  classDef new stroke-width:3px
```

- **`internal/promptfile`** takes the generic half of `prompt_templates.go` and `promptdata.go`: `ResolvePath` (the `~/`
  and project-relative rules), `LoadContext` (read files, drop front matter, join), `Load` (parse an embedded default or
  an override, `missingkey=error`, and return the source text), `RequireContext` (the `.Context` substring check), and
  `Render`. It takes an `fs.FS` of embedded defaults, so each caller keeps its own `prompts/` folder. `orchestrate`
  calls it with its folder; behavior and error text stay the same. A parse-tree walk for `.Context` stays a follow-up,
  as in the ADR.
- **`internal/orchestrate`** gains two exports, `HarnessOptions` and `ModelFor`, which are the existing unexported
  functions renamed. `docreview` imports `orchestrate` for `Role` and these four helpers, and never the reverse.
- **`internal/gitx`** gains `Repo.SnapshotTree` and `Repo.ChangedBetween`. `SnapshotTree` runs `git add -A` and
  `git write-tree` against a throwaway `GIT_INDEX_FILE`, so the person's index is untouched. Ignored paths, including
  `.good-vibes/`, never enter the tree.
- **`internal/docreview`** owns the stage, the prompt data, the reviewer turns, the guard, the findings parse, and the
  merged findings file.

### Types

```go
type Stage string // "proposal" or "design"

type Options struct {
    Dir      string
    Slug     string
    Stage    Stage // empty infers from status
    Config   config.Config
    Harness  func(string, harness.Options) (harness.Adapter, error)
    Now      func() time.Time
    Progress io.Writer
}

type Result struct {
    Path      string     // changes/<slug>/reviews/<stage>.md
    Reviewers []Reviewer // one per configured role, in config order
}

type Reviewer struct {
    Role      orchestrate.Role
    Findings  int
    Questions int
    Err       error // the turn failed, or its file was missing or unreadable
}
```

### Stage and guards

```mermaid
flowchart TD
  S[review slug] --> L[load change]
  L --> U{unfinished run?}
  U -->|yes, design stage| E1[refuse: the worktree copy is the truth]
  U -->|no| ST{--stage given?}
  ST -->|yes| V
  ST -->|no| I{status designed?}
  I -->|yes| D[stage design]
  I -->|no| P[stage proposal]
  D --> V{document exists?}
  P --> V
  V -->|no| E2[refuse: name the missing file]
  V -->|yes| R{doc_review.reviewers set?}
  R -->|no| E3[refuse: name the config key]
  R -->|yes| GO[review]
```

Status picks the stage because a scaffolded `design.md` exists from `design` on and holds only template comments until
an agent fills it. `--stage` is the escape hatch, for example a proposal review after the design exists. A proposal
stage is allowed during a run, since the proposal never changes in one; only the design stage checks `Unfinished`.

### One review

```mermaid
sequenceDiagram
  participant CLI
  participant DR as docreview
  participant GX as gitx
  participant A as reviewer turn (xN)
  participant FS as changes/slug/reviews
  CLI->>DR: Run(options)
  DR->>DR: resolve roles, load prompts and context
  DR->>DR: build prompt data: doc, check findings, open changes, docs map, stats
  DR->>GX: SnapshotTree (before)
  par each reviewer
    DR->>A: harness turn in main checkout, batch, read-only by prompt
    A-->>DR: writes .good-vibes/reviews/slug/stage/reviewer-N.md
  end
  DR->>GX: SnapshotTree (after)
  alt tree changed
    DR-->>CLI: error naming changed paths, no findings file
  else clean
    DR->>DR: parse each file, count findings and questions
    DR->>FS: write merged stage.md
    DR-->>CLI: Result
  end
```

Reviewers run in parallel with one fresh conversation each, in `Batch` mode and with `harness.Edit` permissions (or
`Yolo` when `implement.permissions = "yolo"`), because the only write they make is their own file. Each turn gets
`implement.call_timeout` and a transcript at `.good-vibes/reviews/<slug>/<stage>/reviewer-N.log`. Herdr hosting is not
supported; the turns run through the adapter directly.

The guard compares whole-tree snapshots before and after, which catches an edit anywhere, including to the document
under review. On a difference it reports the changed paths and writes no findings file. It does **not** reset the tree.
A run may reset a worktree it owns; the main checkout holds the person's own work, and a reset could destroy edits they
made while the reviewers ran. The message says so and tells the person to check `git diff`.

A reviewer that fails does not discard the others. The merged file marks that reviewer `did not finish: <reason>`, and
the command exits non-zero. Findings never change the exit code, so a skill can tell "a reviewer broke" from "reviewers
found things".

### Prompts and data

Two embedded templates, `internal/docreview/prompts/proposal.md` and `design.md`, share the run reviewers' shape: who
you are, what you may read, a `## Review standards` block when `.Context` is set, the document, the material to check it
against, and the output file contract. The binary computes what code can and leaves judgment to the model.

| Data | Proposal | Design | Source |
|---|---|---|---|
| `.Document`, `.DocumentPath` | proposal | design | the change folder |
| `.Proposal` | | proposal | the change folder, for the design stage |
| `.Check` | yes | yes | `check.Change` findings, so reviewers skip what `check` already says |
| `.OpenChanges` | slug, status, title, path of every other change | | `change.Store.List` |
| `.DocsMap` | yes | yes | `docs/llms.txt`, which lists ADRs and living docs |
| `.Stats` | | phases, tasks per phase, effort, parallel group, characters per task | `change.ParseTodo` |
| `.Context` | yes | yes | `doc_review.context` files |
| `.OutputPath`, `.Reviewer`, `.Number`, `.Slug` | yes | yes | run by the command |

The proposal prompt asks about scope against the goals, overlap with open changes and ADRs (and tells the reviewer to
open any whose title or summary looks close), whether the alternatives name the obvious option, and whether the effort
rating fits its criteria. The design prompt tells reviewers to verify every package, function, type, file, and config
key the design names with `rg` against the checkout, to judge task size against one turn, to check order and parallel
groups, and to ask what docs the change will need. Both tell reviewers to leave the checkout alone except for their own
file, and to treat every finding as advice a person may reject.

### Findings files

Each reviewer writes `reviewer-N.md` under `.good-vibes/reviews/<slug>/<stage>/` in this shape:

```markdown
---
reviewer: claude:top
stage: design
---

## Summary

One or two sentences: what the document does and whether it holds together.

## Findings

- [Code] internal/foo/bar.go — The design calls `Foo.Bar`, which does not exist. Suggest: name `Baz.Bar`.

## Questions for people

- Is this ours to build, or does the platform team own it?
```

The categories are `Scope`, `Overlap`, `Decisions`, `Alternatives`, `Effort`, and `Clarity` for a proposal, and `Code`,
`Tasks`, `Order`, `Parallel`, `Docs`, `Verification`, and `Effort` for a design. `Findings` are things an authoring
agent can fix. `Questions for people` are the calls only a person can make, which is the split the proposal asks for.
The parser reads the front matter and counts bullets under those two headings, ignoring `none`. It is looser than the
run verdict parser on purpose: nothing branches on the contents.

The binary merges the files into `changes/<slug>/reviews/<stage>.md`, replacing the last review of that stage:

```markdown
---
stage: design
reviewed_at: 2026-11-15T10:04:00Z
document_sha: 4b1c...
reviewers: [claude:top, opencode:top]
findings: 3
questions: 1
---

# Design review: doc-review

## Reviewer 1: claude:top
...
```

`document_sha` is the SHA-256 of the reviewed file, so a reader can tell the review is stale after an edit. Nothing
reads it yet. The folder is part of the change folder, so `good-vibes done` deletes it with the rest, and the ADR never
sees it.

### Config

```toml
[doc_review]
# Reviewer roles, the same spelling as implement.reviewers. A bare tier uses
# default_harness. Pick a different model than the one that writes your docs.
reviewers = ["top"]
# Files whose contents every doc review prompt includes.
context = []

[doc_review.prompts]
# Replacement templates. Empty uses the embedded prompt.
proposal = ""
design = ""
```

`config show` and `--origin` cover the keys. A role names a harness exactly as in a run, so `doc_review.reviewers` takes
`claude:top`, `opencode@glm-5.3`, or a bare tier. Unlike `implement.review_context`, `doc_review.context` is separate:
coding standards say little about a proposal. A project that wants both repeats the file. An override that omits
`.Context` while `context` is set is refused, the same rule runs apply. Unlike a run, a missing context file fails the
command before any agent starts. The config default is `["top"]`, mirroring `implement.reviewers`, so the feature works
after `init` with no setup.

### The command

`good-vibes review <slug> [--stage proposal|design]` prints one line per reviewer (`claude:top: 3 findings, 1 question`)
and the findings path, then exits. It sits in the flow group with `propose` and `design`. `accept` does not read the
findings file, so findings can never block it.

```mermaid
flowchart LR
  W[agent writes doc] --> C[check]
  C --> R[good-vibes review]:::new
  R --> F[reviews/stage.md]:::new
  F --> A[authoring agent fixes<br/>what it can]:::new
  F --> H[people read what's left]
  A --> H
  classDef new stroke-width:3px
```

### The skills

The `propose` and `design` skills gain one step after `check`: run `good-vibes review <slug>`, read the findings file,
fix the findings that are mistakes, and leave the questions and any disputed finding for the person. They run it once. A
second pass is a person's call, which keeps the proposal's no-rewrite-loop non-goal. A skill that finds `doc_review` has
no reviewers, or a missing harness, says so and goes on. The skills live in `internal/templates/files/skills/` and in
this repo's `.agents/skills/`, and a golden test keeps the embedded copies stable.

### Rejected

- **Put doc review inside `orchestrate`.** It would borrow every helper for free, but it would put a non-run caller in
  the package that owns run state, and the proposal wants it independent of that state.
- **Export the prompt helpers from `orchestrate` instead of extracting `promptfile`.** Fewer files touched, but
  `docreview` would reach into the run loop's package for template loading, and the exports would be a grab bag.
- **Run reviewers in a throwaway worktree.** The guard would then be a simple reset, but an uncommitted proposal would
  have to be copied in, and the reviewers would read a copy of the code that can drift.
- **Reset the main checkout when a reviewer edits it.** A reset can destroy the person's concurrent edits. Reporting the
  paths is safer.
- **One shared findings file per reviewer written straight into the change folder.** It would skip the scratch folder,
  but a half-written file or a failed reviewer would leave junk beside the document. The binary writes the merged file
  once, after the guard.
- **Reuse `ParseVerdict` and approve/changes.** Doc review has no approval to give and no loop to feed, so a verdict
  would imply a gate the proposal rules out.

## Verification

- `go test ./...` and `golangci-lint run ./...` pass, including the moved `promptfile` tests and an unchanged
  `orchestrate` prompt test suite (same text, same errors).
- **Proposal end to end** with a fake adapter that writes a canned `reviewer-N.md`: `review <slug>` on a proposed change
  writes `changes/<slug>/reviews/proposal.md` with the right counts, the front matter fields, and one section per
  reviewer in config order. A second run replaces the file.
- **Prompt data:** the proposal prompt lists every other change and omits the reviewed one; the docs map and `check`
  findings appear; a design prompt carries the proposal, the per-phase stats, and the parallel groups.
- **Stage:** a `designed` change reviews the design; `proposed` and `accepted` review the proposal; `--stage` overrides;
  an unknown stage, a missing document, and an empty `doc_review.reviewers` each fail with a message naming the fix.
- **Unfinished run:** a design review is refused and a proposal review is allowed.
- **Guard:** a fake reviewer that edits `design.md`, adds a file, or edits a tracked file makes the command fail, name
  the paths, and write no findings file. The person's index (staged files before and after) is byte for byte the same. A
  dirty main checkout with unrelated edits before the review passes.
- **Partial failure:** with two reviewers, one that errors and one that succeeds give a merged file with one real
  section and one `did not finish` section, and a non-zero exit. A reviewer that writes no file counts as failed.
- **Context and overrides:** a context file lands in the prompt as data (a `{{` in it does not change the template); an
  override missing `.Context` is refused when context is set; a missing context file fails before any turn starts.
- **Skills:** the `propose` and `design` skills mention the command in both copies, and the skill golden tests pass.
- **Accept is unaffected:** `good-vibes accept` succeeds with a findings file full of findings and with none.
- **`done` cleanup:** closing a change that has a `reviews/` folder deletes it with the change folder.
- This repo: run `good-vibes review doc-review` against this change with a real harness once, read the file, and tune
  the prompts if the findings are noise or miss the planted problem (a design that names a function that does not
  exist).

## Risks

- **Findings noise.** Reviewers with no ground truth can pad findings, and people learn to skip them, which is what the
  stale-date warnings taught. Mitigations: the binary hands over `check` output and the stats so models skip what code
  knows, the prompts say to omit a finding unless it would change the document, and the two sections split fixes from
  decisions. The first real run in this repo is the calibration.
- **A reviewer edits the checkout.** The guard catches it, but only after the fact and without a reset. A reviewer that
  rewrites the design is the worst case, and the person must restore it with git. A person who edits files while a
  review runs trips the guard too, and the message says that could be the cause.
- **`SnapshotTree` cost and correctness.** It adds every untracked file to a throwaway index, which is slow in a huge
  checkout and wrong if `.gitignore` is missing `.good-vibes/`. `init` writes the ignore entry; the test pins it. With
  no git repository, the guard is skipped and the command warns.
- **Prompt context size.** The docs map and open-change list grow with the project. A project with thousands of docs
  pays for them on every review, as the final reviewer does.
- **Markdown lint.** The merged file sits under `changes/`, which the project's lint check may cover. Reviewers are told
  to wrap at 120 columns, but a model can miss. A lint failure in a findings file is noise, so the first run decides
  whether the binary should normalize the file.
- **Findings ride along a run.** A run copies the change folder into its worktree and may land it in the main branch
  before `done` deletes it. That is harmless but visible in the diff.
- **Extraction regressions.** Moving the template loader touches the run's reviewer prompts. The unchanged `orchestrate`
  prompt tests are the net, and phase 1 does the move before anything uses it.
- **No architecture amendment.** The change adds a package and a call from `cli` and leaves every module's
  responsibility and every invariant alone: the agent still writes prose and the binary still owns structure. If the
  implementer finds the code map must change, stop and ask for an `amends: [architecture]` edit; do not edit the guarded
  doc here.

## TODO

Effort: medium (adds a new caller of the reviewer, harness, and prompt seams outside a run, extracts a shared loader
without changing the run's behavior, and needs judgment on the guard around a checkout the person owns)

### Phase 1: Review a proposal

- [ ] Extract `internal/promptfile` from `orchestrate`'s template and context loading, point `orchestrate` at it, export
      `HarnessOptions` and `ModelFor`, and keep the run's prompt tests and error text unchanged
- [ ] Add `good-vibes review <slug>` for the proposal stage: the `doc_review` config keys with the embedded defaults and
      golden, `internal/docreview` with one reviewer turn per role, the proposal prompt, the findings parse, the merged
      `reviews/proposal.md`, the `gitx.Repo.SnapshotTree` guard, and partial-failure handling; update
      `docs/reference/config.md`, `docs/reference/commands.md`, and `docs/concepts/change-lifecycle.md`, and add the
      **Doc review** and **Findings file** terms to `GLOSSARY.md`

### Phase 2: Review a design

Effort: easy (adds a second prompt and stage to the package phase 1 built, following its pattern, and computes TODO
stats from the existing parser)

- [ ] Add the design stage: infer it from `designed` status, build the design prompt data from the proposal, the TODO
      stats, and the parallel groups, refuse it while a run is unfinished, and honor `doc_review.prompts.design`; update
      `docs/reference/config.md` and `docs/reference/commands.md`

### Phase 3: Wire it into the flow

Effort: easy (edits skill text and this repo's config, and checks the output against a real run)

- [ ] Add the review step to the `propose` and `design` skills in `internal/templates/files/skills/` and
      `.agents/skills/`, refresh the skill golden files, and set `doc_review` in this repo's `good-vibes.toml`
- [ ] Docs: describe doc review in `docs/concepts/change-lifecycle.md` and `docs/guides/getting-started.md`, and run
      `good-vibes docs lint`
