# Design: Type the commits and pull requests good-vibes writes

## Context

This change builds on `commit-provenance`, which moves trailer writing into `internal/provenance`. Everything below
touches only the subject, the footer, and the pull request title.

- **Subjects are stored raw and shaped at replay.** `lane.checkpointText` calls `change.ParseCommitNote` on the task,
  phase-fix, integration, sync, or final note and saves the first `## Commit` line as `Checkpoint.CommitSubject` and the
  rest as `CommitBody`. The commit formatter shapes both only when `CommitPlans` runs. A typed subject therefore needs
  no new checkpoint field, and old runs get the new shaping on their next replay.
- **`normalizeSubject`** strips backticks, collapses whitespace, trims trailing `.;:`, capitalizes the first letter
  unless `conventionalPrefixRe` (`^[a-z][a-z0-9_-]*(?:\([^)]+\))?!?:`) matches, and caps the whole subject at 72 runes.
  Any lowercase word before a colon counts as a type.
- **`wrapBody`** reflows every paragraph, so a `BREAKING CHANGE:` line becomes prose.
- **`CommitPlans(run, per)` is pure.** It sees trees but not their diffs. `Materialize` calls it with a `Replayer`
  (`*gitx.Repo` or `*gitx.Worktree`), and `ship/session.go` calls it only to count commits. `Run.Base` is the commit the
  first checkpoint builds on, and every checkpoint tree builds on the one before it.
- **Synthesized subjects:** phase commits use `cleanPhaseName`, squash commits `run.Title`, close commits
  `Close <slug> into ADR` (or the close checkpoint's subject), and final commits
  `Address final gate findings for <slug>`.
- **Worker guidance** lives in three places: `commitNoteGuidance` in `orchestrate/prompt.go` for task and phase-fix
  notes, and the `## Commit note` blocks in `prompts/final-worker.md` and `prompts/integration.md`.
- **PR title** is `change.PRTitle(rec, run.Title)` in `cli/publish.go`, where the run and the repo are both in hand.

```mermaid
flowchart LR
  NOTE["## Commit note"] --> PARSE[ParseCommitNote] --> CP["Checkpoint<br/>CommitSubject, CommitBody"]
  CP --> PLANS["CommitPlans(run, per)<br/>pure, no diffs"]
  PLANS --> NORM[normalizeSubject<br/>any lowercase prefix passes]
  PLANS --> WRAP[wrapBody<br/>BREAKING CHANGE folded]
  RUN[run.Title] --> TITLE["PRTitle<br/>untyped"]
```

## Approach

### The header model

A new file in `orchestrate` owns the Conventional Commits header. It is pure.

```go
type CommitType string // feat, fix, perf, refactor, revert, build, ci, test, docs, chore

type Header struct {
    Type        CommitType // empty when untyped
    Scope       string
    Breaking    bool
    Description string
}

func ParseHeader(subject string) Header // unknown or malformed prefix: whole subject is Description
func (h Header) String() string          // "type(scope)!: description", or the description alone
```

`ParseHeader` accepts `^([A-Za-z]+)(\(([^()\s]+)\))?(!)?:\s+(.+)$` and keeps it only when the lowercased word is in the
vocabulary. `Feat:` becomes `feat:`. `wip: x` stays prose and is capitalized as `Wip: x`. The description keeps the
worker's case. `normalizeSubject` becomes: parse, clean the description as today, then cap the description so the whole
header fits in 72 runes. The type and scope are never cut. `conventionalPrefixRe` goes away.

### Breaking-change footer

Before wrapping, the formatter lifts any paragraph that starts with `BREAKING CHANGE:` or `BREAKING-CHANGE:` out of the
body. It sets `Breaking` on the header and writes each one as a footer line, joined to one line, just before the
provenance trailers in the same final block, as the spec requires. A `!` in the subject with no footer stays a `!` only.
Phase and squash commits carry every constituent's breaking footers, deduped.

### Changed-path classification

```mermaid
flowchart TD
  P[changed paths of one commit] --> E{empty?}
  E -->|yes| NONE[no path type]
  E -->|no| ALL{every path in one class?}
  ALL -->|docs: *.md, *.mdx, docs/**| DOCS[docs]
  ALL -->|test: *_test.*, *.test.*, *.spec.*, testdata/**, test/**, tests/**| TEST[test]
  ALL -->|ci: .github/workflows/**, .gitlab-ci.yml, .circleci/**| CI[ci]
  ALL -->|build: go.mod, go.sum, package.json, lockfiles, Cargo.*, pyproject.toml, requirements*.txt| BUILD[build]
  ALL -->|mixed| NONE
```

`ClassifyPaths(paths []string) CommitType` is pure and table-driven. A path in two classes, such as `docs/x_test.go`,
counts for the more specific one: test, then ci, then build, then docs.

`CommitPlans` gains a third input:

```go
// ChangedPaths lists the paths that differ between two trees.
type ChangedPaths func(fromTree, toTree string) ([]string, error)

func CommitPlans(run *Run, per string, changed ChangedPaths) ([]gitx.CommitPlan, error)
```

`gitx` adds `ChangedPaths(from, to)` on `Repo` and `Worktree`, using `git diff-tree -r --name-only --no-renames`, and
`Materialize` passes it with `Run.Base`'s tree as the first `from`. A nil `changed` (the commit count in `ship`) skips
classification. A diff error skips the path type for that commit and never fails the replay.

### Choosing the type

```mermaid
flowchart TD
  C[one commit] --> K{kind}
  K -->|task| T1{path type?}
  T1 -->|yes| PT[path type]
  T1 -->|no| T2{worker type?}
  T2 -->|yes| WT[worker type]
  T2 -->|no| U[untyped]
  K -->|close or final| CF{"own diff path type?"}
  CF -->|yes| PT
  CF -->|no| T2
  K -->|phase or squash| AG{every constituent typed?}
  AG -->|yes| MAX["most significant constituent type<br/>shared scope or none<br/>breaking if any is"]
  AG -->|no| U
```

The path type wins over the worker's type, because it is a fact about the diff and a worker's `feat` on a tests-only
diff is wrong. The one exception is `revert`, which the worker's type always keeps. Significance runs `feat`, `fix`,
`perf`, `refactor`, `revert`, `build`, `ci`, `test`, `docs`, `chore`.

Aggregation needs every constituent typed. One untyped task could be the feature, so the aggregate would understate it.
Once workers type their notes, this holds for nearly every run. A squash commit aggregates its tasks and final gate but
not the close checkpoint, which is always docs and would never raise the result.

When a synthesized subject gains a type, its description stays today's text: the phase name, the proposal title, or the
close and final defaults. Only `Close <slug> into ADR` changes, to `docs: close <slug> into ADR`.

### Worker guidance

All three guidance blocks gain the same rule:

```text
First line: `type(scope): description` when you know the type, from feat, fix, perf, refactor,
revert, build, ci, test, docs, chore. Scope is optional, a short area name. Add `!` before the colon,
and a `BREAKING CHANGE: <what breaks>` paragraph, only when users must change something. If unsure of
the type, write a plain imperative subject.
```

The rule asks; it never requires. `CheckTaskNote` and every note repair stay as they are.

### Typed pull request title

`cli/publish.go` computes `RunHeader(run, changed)`, the squash aggregate, and passes its type, scope, and breaking flag
to a new `change.PRTitleTyped(rec, fallback, header)`. The description stays the proposal H1. With no run, or no
aggregate, the title stays as today. Republishing updates the title through the existing `UpdatePR` path.

### Rejected options

- **Store the type on the checkpoint at write time.** It adds a record field and leaves old runs untyped. Parsing the
  stored subject at replay types both.
- **Let the worker's type win over the path type.** It trusts an opinion over a fact.
- **Aggregate the highest type even when some tasks are untyped.** It can label a feature `docs`.
- **Lowercase the description.** The spec does not require it, and rewording the worker's text loses nothing it gains.

## Verification

- `go test ./...`, `golangci-lint run`, `good-vibes docs lint`, and `good-vibes check`.
- `ParseHeader` table: each vocabulary word, uppercase types, scope, `!`, scope with spaces (prose), unknown type
  (prose), missing space after the colon (prose), empty description (prose), and `String` round trips.
- Subject capping: a long typed subject cuts the description only, on a word boundary, and stays at or under 72 runes.
- `ClassifyPaths` table: each class, mixed classes, overlapping paths, the empty list, and paths with a leading `./`.
- Formatter goldens for each commit grouping:
  - tasks typed by note, by path, by both disagreeing (path wins), and `revert` (worker wins);
  - a phase with all tasks typed (aggregate, shared scope kept, mixed scopes dropped) and one untyped (untyped);
  - close is `docs:`, final typed from its diff, then its note;
  - a `BREAKING CHANGE:` paragraph becomes a footer before the provenance trailers and sets `!`;
  - a checkpoint from an old run with an untyped subject replays to today's message, byte for byte, when no path type
    applies.
- Replay is deterministic: two `Materialize` calls on a fixture repo give identical messages and the same head.
- A `ChangedPaths` error on one commit leaves that commit untyped and the replay succeeds.
- `publish` with a fake provider: typed title for a typed run, unchanged title with no run or no aggregate.
- By hand: replay a finished run in this repo with `good-vibes commit <slug> --per task`, then `--per phase` and
  `--per squash`, and read `git log`.

## Risks

- **Wrong path class.** A file name convention outside the table, such as a test helper without `_test`, leaves the
  commit to the worker's type. That costs a missed type, not a wrong one, except where a class pattern is too broad. The
  table tests pin each pattern.
- **Workers ignore the rule.** Aggregates then stay untyped. Watch the share of typed subjects in `git log` after a few
  runs, and use `gv-analyze` if it stays low.
- **Golden churn.** Close commit subjects change for every run, so existing goldens update in the phase that changes
  them. Reviewers should check that only the subject line moved.
- **The 72-rune cap.** A long type and scope leave little room. The cap cuts the description, never the header.

## TODO

### Phase 1: Recognise the header and the breaking footer

Complexity: medium (replaces the subject normalizer and body wrapper rules that every commit grouping shares)

Risk: low (pure functions under table and golden tests; a mistake fails loudly in unit tests)

- [x] Add the `Header` model with `ParseHeader` and `String`, limited to the ten types, and make `normalizeSubject`
      normalize type case, treat an unknown prefix as prose, and cap only the description; remove
      `conventionalPrefixRe`.
- [x] Lift `BREAKING CHANGE:` paragraphs out of the body into a footer before the provenance trailers and set `!` on the
      header, deduped across phase and squash constituents.
- [x] Add the type, scope, and breaking rule to `commitNoteGuidance`, `prompts/final-worker.md`, and
  `prompts/integration.md`, and update the commit section of `docs/concepts/orchestrated-runs.md`.

### Phase 2: Type commits from their diff and their tasks

Complexity: medium (threads a diff seam through the pure planner, its two callers, and both gitx types)

Risk: low (the planner stays deterministic and table-tested; a diff error only leaves a commit untyped)

- [x] Add `ClassifyPaths`, `gitx.ChangedPaths` on `Repo` and `Worktree`, and the `ChangedPaths` input to `CommitPlans`,
      wired from `Materialize` and passed nil from the ship commit count; type task, close, and final commits by path,
      then by note, with `revert` kept from the note.
- [x] Aggregate phase and squash types when every constituent is typed, keeping a shared scope and any breaking flag,
  and change the close default subject to `docs: close <slug> into ADR`. Update the commit section of
  `docs/concepts/orchestrated-runs.md`.

### Phase 3: Type the pull request title

Complexity: low (one call site that reuses the squash aggregate)

Risk: low (unit tests with a fake provider cover typed, untyped, and no-run titles)

- [x] Add `RunHeader` and `change.PRTitleTyped`, and use them in `publish` so a typed run's pull request title carries
      the aggregate type, scope, and `!`; document the title rule in the publish section of
      `docs/reference/commands.md`.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
