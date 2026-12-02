# Design: File ADRs in area folders

## Context

The decisions root comes from one place, `config.Config.DecisionsDir(projectDir)`, which joins the docs root and the
`decision` type's `dir`. Every caller then builds an ADR path with `change.ADRPath(decisionsDir, slug)` or
`change.ADRFile(slug)`, so "an ADR is `<root>/<slug>.md`" is an assumption spread across the code:

| Site | What it does with the path |
|---|---|
| `internal/closing/prepare.go` | `Prepare` picks the write path; `docIDProblem` compares it with the scan |
| `internal/closing/state.go`, `internal/cli/done.go` | only ask whether a decisions root exists |
| `internal/change/depends.go` | `resolve` and `Problems` `os.Stat` the flat path to say a slug is closed or replaceable |
| `internal/check/check.go`, `internal/cli/check.go`, `internal/cli/change_cmds.go`, `internal/feed/feed.go`, `internal/implement/depends.go` | build `change.NewDependencies(store, decisionsDir)` |
| `internal/change/record.go`, `internal/cli/prbody.go`, `internal/cli/publish.go` | `recordPaths` builds the ADR path; `ReadRecord` reads it from the working tree or from a git revision (`gitx.RevFiles`) |
| `internal/orchestrate/run.go` | `snapshotRunMetadata` predicts `run.ADRPath` before the close, for commit trailers |
| `internal/cli/docs_cmds.go`, `internal/gitx/history.go` | `docs for --git` scans `git log --name-only` under the root and takes `path.Base` as the slug |

The docs side already copes with depth. `docs.Tree.Scan` walks the whole docs root, so an ADR in a subfolder is still a
doc. The lint `type` rule only checks the type's prefix. The maps link by `DocsRel`, and `Scan.AddHistoryMatches` keys
ADRs by the file's base name. Three things do assume a flat folder: generated area maps live in `<root>/areas/*.txt`,
ADR bodies link out with a fixed depth (`../../GLOSSARY.md`, `../guides/markdown.md`, seven in this repo), and nothing
in the repo parses Markdown links.

```mermaid
flowchart LR
  CFG["config.DecisionsDir"] --> ROOT["decisions root"]
  ROOT --> BUILD["change.ADRPath: root/slug.md"]
  BUILD --> CLOSE[closing.Prepare]
  BUILD --> DEPS[change.Dependencies]
  BUILD --> REC[change.ReadRecord]
  ROOT --> RUN["orchestrate snapshot: root/slug.md"]
  ROOT --> HIST["gitx.DecisionSlugsForPaths: basename under root"]
  SCAN[docs.Tree.Scan] -->|walks recursively| ROOT
  SCAN --> MAPS["root/llms.txt, root/areas/*.txt"]
```

Constraints the design keeps:

- `docs` owns the ADR record, and `change` already imports `docs`, so the resolver lives in `docs`. `config` cannot
  import `docs`.
- The binary is the only thing that moves an ADR. An area is a declared slug (`config.ValidAreaName`).
- `docs area set` and `rename` read every target before they write, and they are not transactions. The ADR records that.
- Sibling `trial-mode` redirects the decisions root, so nothing below may rebuild the root from config on its own.
  Sibling `release-notes-from-adrs` walks the tree recursively and needs no help from here.

## Approach

### One resolver, rooted where the caller says

Add `docs.Decisions`, a value that holds the root and the declared areas. It answers two questions: where is this slug's
ADR, and where should it be. Every site in the table above takes one instead of a root string.

```go
// Decisions is the decisions folder and its layout. Root is absolute for a
// working tree and project-relative slash for a git listing.
type Decisions struct {
    Root  string
    Areas []string // declared area names; empty means the flat layout
}

// DecisionsFor builds the resolver from config. ok is false with no decision type.
func DecisionsFor(cfg config.Config, projectDir string) (Decisions, bool)

// Find walks Root for <slug>.md. Two files with one slug are an error.
func (d Decisions) Find(slug string) (path string, ok bool, err error)

// FindIn does the same over a listing, such as `git ls-tree` at a revision.
func (d Decisions) FindIn(files []string, slug string) (path string, ok bool, err error)

// Place returns where an ADR belongs: Root/slug.md when flat, otherwise
// Root/<area or unsorted>/[replaced/]slug.md.
func (d Decisions) Place(slug, area string, replaced bool) string
```

`Find` skips hidden folders and the map folder `areas/`, and matches `.md` files by base name only. A slug in two places
is a hard error, not the first match, so a half-finished move never hides. `DecisionsFor` is the only constructor that
reads config, so trial mode can redirect the root there or build the value itself.

```mermaid
flowchart LR
  CFG[config] --> DF["docs.DecisionsFor"]
  TRIAL["trial mode: private root"] -.->|same type| DEC
  DF --> DEC["docs.Decisions: Root, Areas"]:::new
  DEC -->|Find| CLOSE["closing.Prepare: id clash"]
  DEC -->|Place| CLOSE2["closing.Prepare: write path"]
  DEC -->|Find| DEPS["change.Dependencies: closed, replaceable"]
  DEC -->|FindIn over ls-tree| REC["change.ReadRecord at a revision"]
  DEC -->|Find| REC2["change.ReadRecord in the working tree"]
  DEC -->|Place| RUN["orchestrate: predicted run.ADRPath"]
  classDef new stroke-width:3px
```

`change.ADRPath` and `change.ADRFile` go away, so a missed caller fails to compile. `change.NewDependencies` takes a
`docs.Decisions`, with a zero value meaning no decision type. `change.Layout` swaps `DecisionsDir string` for a
`Decisions docs.Decisions`. `change.FileSource` gains `List(dirRel string) ([]string, error)`. `DirSource` walks, and
`gitx.RevFiles` runs `git ls-tree -r --name-only <rev> -- <dir>`, so `ReadRecord` resolves the ADR the same way in both
places. `recordPaths` sets `ADR` from the resolved path when the ADR exists and from `Place` when it does not.
`snapshotRunMetadata` predicts with `Place(slug, proposal.Meta.Area, false)`, and `autoClose` overwrites `run.ADRPath`
with the path the close actually wrote.

### History lookup follows moves

`decisionCommits` already keys on the base name, so an ADR found under any subfolder still maps to its slug. The risk is
the move commit. It touches every ADR and would tie each slug to whatever else that commit changed. Switch the log to
`--name-status -M` and ignore `R100` (pure rename) entries, plus `R` entries whose only edit is the link rewrite
(similarity at or above 90). Commits that really changed an ADR still count at either path, because both sit under the
root.

```mermaid
sequenceDiagram
  participant CLI as docs for --git
  participant G as gitx.decisionCommits
  participant Git as git log --name-status -M
  CLI->>G: paths, root, known slugs
  G->>Git: log under root
  Git-->>G: A/M root/x.md, R100 root/x.md -> root/docs/x.md
  G->>G: keep A/M by basename, drop renames
  G-->>CLI: commit -> slugs
```

### Layout

A repo with no declared areas keeps the flat layout, and `Place` returns `Root/slug.md`. A repo that declares areas uses
folders:

```text
docs/decisions/
  llms.txt              top map (unchanged)
  areas/<area>.txt      area maps (unchanged)
  <area>/<slug>.md      live ADR
  <area>/replaced/<slug>.md
  unsorted/<slug>.md    no area, or an undeclared one
```

An ADR is replaced when another ADR names it in `replaces`, the same rule `Scan.ReplacedBy` gives the maps.
`validateAreas` rejects three reserved names: `areas` (the map folder), `replaced`, and `unsorted`. This also settles
the `decision-areas` follow-up about reserving `unsorted`.

```mermaid
stateDiagram-v2
  [*] --> Live: done writes Place(area, false)
  Live --> Live: area set/rename moves to new area folder
  Live --> Replaced: a later done names it in replaces
  Replaced --> Replaced: area set/rename moves to new area/replaced
  Live --> Unsorted: area removed from config, then sync
  Unsorted --> Live: area set, sync
```

### Relocation: the one mover

Add `docs.Relocate`, which every move goes through: `docs area sync`, `set`, `rename`, and close.

```go
// Move is one ADR going from its current path to Place.
type Move struct{ ID, From, To string } // project-relative slash paths

// PlanMoves compares each ADR in the scan (or only ids, when given) with Place.
func (s Scan) PlanMoves(d Decisions, ids []string) []Move

// Relocate rewrites links, writes moved files at their new path, removes the
// old ones and any folder left empty, and returns every path it wrote or removed.
func Relocate(projectDir string, sources []string, moves []Move) ([]string, error)
```

Links are Markdown inline links and reference definitions whose destination is a relative path. Code spans, fences, URLs
with a scheme, and bare `#fragment` links are left alone. A new `markdown.Links(body)` returns each destination's byte
span, and the rewrite keeps any `#fragment`. Two kinds change:

- **Outbound**, in a moved file: each relative link is resolved from the old folder and rewritten from the new one.
- **Inbound**, in every source file: a link that resolves to a moved file's old path is pointed at its new path.

Sources are the docs scan's files, the configured high-level docs, every `*.md` under the changes folder, and root-level
`*.md` files. Path mentions in prose or code spans (``docs/decisions/foo.md``) are not links and stay as written. ADRs
record history, and `docs.names` already excludes `docs/decisions/**`.

`Relocate` computes every new body first, then writes, then removes, as `writeArea` does. A failure partway leaves a
slug in two places. `Find` then fails loudly, and rerunning `sync` finishes the job, because `PlanMoves` skips files
already in place and drops a stale duplicate whose content matches the placed one.

```mermaid
sequenceDiagram
  participant U as person or close
  participant C as cli docs area sync
  participant S as docs.Scan
  participant R as docs.Relocate
  participant FS as files
  U->>C: sync
  C->>S: Scan, ReplacedBy
  S->>S: PlanMoves(Decisions)
  S-->>C: moves
  alt no moves
    C-->>U: nothing to move
  else moves
    C->>R: moves, sources
    R->>FS: read every source and moved file
    R->>R: rewrite outbound and inbound links
    R->>FS: write new files, rewrite sources
    R->>FS: remove old paths and empty folders
    R-->>C: changed paths
    C->>FS: WriteIndex (maps link new paths)
    C-->>U: moved N, rewrote M links
  end
```

### Who calls the mover

- **`docs area sync`** (new) plans moves for the whole tree. It is the migration from a flat folder, and the repair
  after a hand edit. `--dry-run` prints the plan.
- **`docs area set` and `rename`** rewrite the `area` line as today, rescan, then relocate the ADRs they changed.
- **Close** (`closing.Prepare` and `Plan.Apply`) writes the new ADR at `Place(slug, area, false)`, then relocates the
  ADRs its `replaces` names into their `replaced/` folders. `Apply` already rolls a worktree back to the pre-close tree
  on failure, and that covers the moves too. `Result` gains `Moved []string` so the `done` output and the close commit
  body name them.

### The check rule

A new lint rule, `adr-folder`, runs inside `docs lint` and so inside `check`. For each ADR it compares `doc.Rel` with
`Place(slug, area, replaced)` and reports `belongs at <path>; run good-vibes docs area sync`. A wrong folder is an
error. A flat ADR in a repo with declared areas is the pre-migration state, so it reports at the existing level until
`docs area sync` files it. In a repo with no areas the rule checks the file sits directly under the root.

```mermaid
flowchart TD
  ADR[ADR in scan] --> P{"Rel == Place(slug, area, replaced)?"}
  P -->|yes| OK[no finding]
  P -->|no| F["adr-folder error: belongs at path; run docs area sync"]
  DUP["slug found twice"] --> F2["id lint: id used by two paths"]
```

### Rejected options

- **Keep `ADRPath` and teach it the area.** Callers such as `Dependencies` do not know an ADR's area, so they would have
  to parse front matter. A walk by base name is cheaper and needs no area.
- **An index file mapping slug to path.** One more generated file to drift. The tree is the index.
- **`git mv` for moves.** It needs a repo and a clean index. A plain rename plus rewrite lets git detect the move by
  similarity, and it works in a plain folder and inside a run worktree.
- **Move the area maps into each area folder.** That is nicer to browse, but it changes the map contract that agents
  read. It is left as an open question.

## Verification

- `go test ./...`, `golangci-lint run ./...`, `rumdl check .`, and `good-vibes docs lint` pass after every phase.
- Resolver: `Find` and `FindIn` find a flat ADR, a nested ADR, and a `replaced/` ADR. They skip `areas/*.txt`. They
  error on a slug in two folders.
- Dependencies: a `depends_on` and a `replaces` naming a nested ADR resolve as closed. An active folder still wins over
  an ADR.
- Record: `pr-body` and `publish` read a nested ADR from the working tree and from a revision (`FilesAt`), and the link
  points at the nested path.
- History: in a fixture repo, commit a code change with its ADR, then move the ADR in a second commit.
  `docs for <code path> --git` still lists it. A code path changed only alongside the move commit does not pick up every
  ADR.
- Layout: `Place` returns flat paths with no areas, `<area>/slug.md` and `<area>/replaced/slug.md` with areas, and
  `unsorted/` for an empty or undeclared area. Config rejects `areas`, `replaced`, and `unsorted` as area names.
- Relocate: an ADR with `../../GLOSSARY.md#turn` keeps a working link after the move. A living doc and another ADR
  linking to it are rewritten. Code spans, fenced samples, and `https://` links are untouched. A rerun after a simulated
  partial failure finishes, and a second sync is a no-op.
- Close: `done` on a change with `area: docs` and `replaces: [x]` writes `docs/<slug>.md`, moves `x` into
  `<its area>/replaced/`, prints both, and leaves `check` green. An auto-close in a run records the real `ADRPath` in
  the trailer.
- Area commands: `set` and `rename` move files and fix links. `adr-folder` fires on a hand-moved ADR and clears after
  `sync`.
- Full flow on a migrated copy of this repo: `docs area sync`, `docs index`, `check`, `status`,
  `docs for internal/change --git`, and `pr-body` on a closed slug all succeed. `git log --follow` on a moved ADR shows
  its history.

## Risks

- **A missed path reader.** A site that still builds `root/slug.md` reports a closed dependency as missing, or close
  misses an id clash. Removing `change.ADRPath` and `ADRFile` turns most misses into compile errors. A repo-wide
  `rg 'decisions.*\.md'` over `internal/` in phase 1 catches string-built paths.
- **Link rewrite damage.** A wrong rewrite breaks links across living docs. It only touches link destinations that
  resolve to a moved file or sit inside one, and the full-flow test diffs the migrated repo's links. Git shows every
  rewrite in one reviewable commit.
- **Partial moves.** An I/O failure mid-sync leaves a slug in two places. `Find` errors, `adr-folder` and the `id` lint
  fire, and rerunning `sync` finishes. Close rolls back through the worktree tree it already snapshots.
- **History lookups go quiet.** If rename filtering is wrong, `docs for --git` either loses matches or ties every ADR to
  the move commit. The fixture test covers both directions.
- **Site starters.** The Hugo starter's `decisions` section now has subfolders. Hugo renders nested sections, but the
  sidebar may list area folders as sections. This is checked by eye, not by tests.
- **Concurrent sibling changes.** `trial-mode` changes where the root comes from. This design keeps `DecisionsFor` as
  the one constructor so the two meet at one function.

## TODO

### Phase 1: Find ADRs through one resolver

Complexity: medium (touches thirteen callers across change, closing, cli, feed, implement, orchestrate, and gitx, and
must keep the record lookup working at a git revision)

Risk: medium (a missed caller misreports closed dependencies or close clashes; removing ADRPath makes most misses
compile errors, and existing close, check, and depends tests cover the rest)

- [x] Add `docs.Decisions` with `DecisionsFor`, `Find`, `FindIn`, and a flat-only `Place`. Remove `change.ADRPath` and
      `change.ADRFile`, and switch `closing.Prepare`, `change.Dependencies` (`resolve`, `Problems`), and every
      `NewDependencies` caller (`check`, `cli/check`, `cli/change_cmds`, `feed`, `implement`) to it, with tests for
      nested and duplicate ADRs.
- [x] Give `change.FileSource` a `List`, implement it on `DirSource` and `gitx.RevFiles` (`git ls-tree`), make
      `change.Layout` carry `docs.Decisions`, and resolve the ADR in `ReadRecord` and `recordPaths`. Switch
      `cli/prbody`, `cli/publish`, and `orchestrate.snapshotRunMetadata` to it, and have `autoClose` store the path the
      close wrote.
- [x] Make `gitx.decisionCommits` read `--name-status -M`, drop rename-only entries, and keep the base-name slug, so
      `docs for --git` finds an ADR after it moves and does not tie every ADR to a move commit. Fixture-repo test for
      both.

### Phase 2: Lay out ADRs by area and migrate a flat folder

Complexity: high (link rewriting must resolve relative paths from two folders at once, skip code, and stay idempotent
across a partial failure)

Risk: medium (a bad rewrite breaks links across docs; unit tests and a fixture migration cover it, and the result is one
reviewable git diff)

- [x] Make `Place` return `<area>/slug.md`, `<area>/replaced/slug.md`, or `unsorted/slug.md` when areas are declared,
      and reject `areas`, `replaced`, and `unsorted` in `validateAreas`. Have close write the new ADR at
      `Place(slug, area, false)`.
- [x] Add `markdown.Links`, `Scan.PlanMoves`, and `docs.Relocate` (outbound and inbound link rewrite, write-then-remove,
      empty-folder cleanup), and expose them as `good-vibes docs area sync [--dry-run]`, which regenerates the indexes
      after moving.
- [x] Docs: document `docs area sync` and the folder layout in `docs/reference/commands.md`,
  `docs/reference/doc-front-matter.md`, and `docs/reference/config.md` (reserved area names), and add sync as the
  migration step in `docs/guides/reorganize-adr-areas.md`.

### Phase 3: Keep folders in step with the area field

Complexity: medium (close, the area commands, and lint must share one placement rule, and close must move replaced ADRs
inside its existing rollback)

Risk: medium (close runs at the end of every run, so a mover bug stops runs from closing; closing tests and the worktree
rollback limit the damage)

- [x] Have `docs area set` and `rename` relocate the ADRs they rewrite, and have close relocate each ADR its `replaces`
  names into `replaced/`, reporting moved paths in `closing.Result`, the `done` output, and the close commit body.
- [x] Add the `adr-folder` lint rule (error, names the expected path and `docs area sync`), so `check` fails when a
  folder and an `area` field disagree.
- [x] Docs: update `docs/concepts/change-lifecycle.md`, `docs/concepts/orchestrated-runs.md`, `docs/reference/config.md`
      (`auto_close`), and `docs/reference/commands.md` (`done`) where they say the ADR lands at
      `docs/decisions/<slug>.md`, and add `adr-folder` to the lint rules in `docs/reference/doc-front-matter.md`.

### Phase 4: Migrate this repo

Complexity: low (runs the phase 2 command on this repo and reviews the result)

Risk: medium (moves about 130 files and rewrites their links in one commit; `check`, `docs lint`, and the full-flow
commands verify it, and git reverts it)

- [x] Run `good-vibes docs area sync` on this repo, then `docs index`, and confirm `check`, `status`,
      `docs for internal/change --git`, and `pr-body` on a closed slug still work. Commit the move as its own commit.
- [x] Docs: amend the glossary entries **Area** (drop "a field, not a folder, so an ADR keeps one path") and **ADR** (an
      ADR lives in its area's folder under `docs/decisions/`), pending `amends: [glossary]` on the proposal, and update
      the `docs/guides/reorganize-adr-areas.md` steps to say `set` and `rename` move files.

## Reviews

- [x] Final review: claude@claude-opus-5-5
