# Design: Build release notes from the ADRs

## Context

The pieces this change joins already exist, in separate packages:

- **`internal/docs`** owns the ADR record (`adr.go`): `IsADR`, `Scan.ADRs`, the date layout, and the `area`, `replaces`,
  `closed`, `tickets`, and `builds_on` rules. `FrontMatter` (`doc.go`) decodes strictly, so a new ADR field must be
  added there before any ADR can carry it. `decodeDoc` parses bytes but is unexported; `Load` only reads from disk.
- **`internal/change`** owns proposal front matter (`proposal.go`, also strict) and renders the ADR in `done.go` through
  `docs.RenderDecision(docs.Decision{...})`. Every proposal field that reaches the ADR is copied there by hand: `Area`,
  `Replaces` (slug to `adr-<slug>` id), `Tickets`, `Summary`.
- **`internal/check`** validates proposal fields (`proposalFindings`), and `docs` lint validates ADR-only fields in
  `lintDecisionFields` (`decisionmeta.go`).
- **`internal/gitx`** has the git reads: `RefHash`, `ShowAt(rev, path)`, `BlobAt`, `LastCommitWithPath`, and the
  project-prefix handling for a project that sits below the repo root. It has no tag lookup and no "list files at a
  rev".
- **`internal/publish`** answers forge link questions: `Links.RepoURL` and `Links.Permalink(base, rev, rel)`.
  `cli/prbody.go` already resolves ADR links this way, with a repo-relative fallback.
- **`.goreleaser.yaml`** builds the changelog from commit subjects with prefix filters this repo never uses.
  **`.github/workflows/release.yml`** runs on a `v*` tag push with `fetch-depth: 0`, so tags and full history are there.
- **Config** declares areas under `[docs.areas.<name>]`; `DocsConfig.AreaNames()` returns them sorted.

```mermaid
flowchart LR
  PROP[proposal.md front matter] -->|change.Meta| DONE[change/done.go]
  DONE -->|docs.Decision| ADR[docs/decisions/**/slug.md]
  ADR -->|docs.Scan| LINT[docs lint: ADR-only fields]
  TAG[v* tag push] --> WF[release.yml] --> GR[GoReleaser changelog from commit subjects]
```

Invariants to keep: `docs` never imports `gitx` (git reaches it through function seams, as `FirstAdded` and
`HistorySlugs` do); `cli` parses flags, calls one package, and prints; ADR ids and slugs stay stable across moves.

`adr-area-folders` is designed in parallel and will move ADRs into `docs/decisions/<area>/` and
`docs/decisions/<area>/replaced/`. Nothing here builds an ADR path: the notes walk the decisions tree recursively and
key ADRs by slug, so they work flat or nested and are not fooled by a move.

## Approach

Three parts: a `breaking` field that flows from proposal to ADR, a `good-vibes release notes` command, and the release
workflow wired to it.

### The `breaking` field

`breaking` is a string, not a bool. It holds the one sentence a user needs: what broke and what to do, for example
`breaking: "Rename [review] to [reviews] in good-vibes.toml, or run good-vibes update."`. Set means breaking; empty
means not. One field gives `release-cadence` both its "Breaking" signal and the "say what to do by hand" text.

```mermaid
flowchart LR
  FLAG["propose --breaking 'note'"]:::new --> META[change.Meta.Breaking]:::new
  HAND[hand edit] --> META
  META -->|check: one line, summary rule| CHECK[check proposal findings]:::new
  META -->|done.go copies it| DEC[docs.Decision.Breaking]:::new
  DEC --> FM[docs.FrontMatter.Breaking]:::new
  FM -->|lint: only decision docs carry it| LINT[lintDecisionFields]:::new
  FM --> NOTES[release notes: Breaking section]
  classDef new stroke-width:3px
```

- `change.Meta` gains `Breaking string \`yaml:"breaking,omitempty"\``; `propose` gains `--breaking <note>`.
- `check` reuses `docs.SummaryProblem` on a set value, so the note is one line under the summary cap, with the same
  message wording as `summary`.
- `docs.FrontMatter` and `docs.Decision` gain `Breaking`; `RenderDecision` writes it; `done.go` copies it trimmed.
- `lintDecisionFields` adds `breaking` to the decision-only list beside `closed`, `tickets`, and `builds_on`.
- Old ADRs need no backfill: an absent field means not breaking.

### Which ADRs a release holds

A release holds the ADRs present at `to` whose slug was not present at `from`. Comparing slug sets, not
`git diff --diff-filter=A`, keeps a file move (the area-folders migration, or a replace moving an ADR into `replaced/`)
from counting as new. It also needs no parse of the old tree: an ADR at an old tag may carry front matter the current
strict decoder rejects.

```mermaid
sequenceDiagram
  participant CLI as cli: release notes
  participant G as gitx.Repo
  participant D as docs
  CLI->>G: ResolveRange(from, to)
  G-->>CLI: from = previous tag of to^ (or none), to sha, to tag name
  CLI->>G: FilesAt(from, decisionsRel).List paths only
  CLI->>G: FilesAt(to, decisionsRel).ReadFiles paths and bytes
  G-->>CLI: map rel to bytes (ls-tree -r, one cat-file --batch)
  CLI->>D: PlanRelease(fromSlugs, toFiles, areas)
  D->>D: ParseDoc each .md, keep IsADR, drop slugs in fromSlugs
  D-->>CLI: ReleaseNotes (breaking, per-area entries, warnings)
  CLI->>CLI: link(rel) via publish.Links or repo-relative
  CLI->>D: notes.Markdown(link)
  D-->>CLI: Markdown text
  CLI-->>CLI: print to stdout, warnings to stderr
```

**gitx** gains `PreviousTag` on `Repo` and `ReadFiles` on `RevFiles`, both prefix-aware like the existing ones:

```go
// PreviousTag returns the nearest tag reachable from rev's first parent, via
// `git describe --tags --abbrev=0 <rev>^`. ok is false when none exists.
func (r *Repo) PreviousTag(rev string) (tag string, ok bool, err error)

// ReadFiles returns the files under dir at rev, recursively, keyed by
// project-relative path, through the RevFiles handle FilesAt(rev) returns.
func (f RevFiles) ReadFiles(dir string) (map[string][]byte, error)
```

**docs** gains `releasenotes.go`, pure and table-testable, plus an exported `ParseDoc(rel string, content []byte)` that
wraps `decodeDoc`:

```go
type ReleaseEntry struct {
  Doc      *Doc
  Replaced []*Doc // the ADRs at `to` that Doc.Meta.Replaces names; missing ids are skipped
}
type ReleaseArea struct {
  Name    string // "" is the unsorted bucket, rendered last as "Other"
  Entries []ReleaseEntry
}
type ReleaseNotes struct {
  Breaking []ReleaseEntry
  Areas    []ReleaseArea // declared order (sorted), then unsorted
  Warnings []string      // a .md under decisions that failed to parse
}

func PlanRelease(fromSlugs map[string]bool, toFiles map[string][]byte, areas []string) ReleaseNotes
func (n ReleaseNotes) Markdown(link func(rel string) string) string
```

A slug is the file basename without `.md`, which `adr-area-folders` keeps stable. A breaking entry appears only under
Breaking, so no entry prints twice. Entries sort by `closed`, then slug. A file that fails to parse becomes a warning,
not a failure, so one bad ADR never blocks a release.

### Output

Markdown on stdout, ready for a GitHub release body:

```markdown
## Breaking changes

- **Rename the review table** - Rename [review] to [reviews] in good-vibes.toml, or run good-vibes update.
  ([ADR](https://github.com/o/r/blob/v0.4.0/docs/decisions/review-table.md))

## docs

- **File ADRs in area folders** - One folder per area, replaced ADRs under replaced/. ([ADR](...))
  - Replaces: [Group ADRs by area](...)
```

An empty range prints one line, `No changes closed in this release.`, and exits 0.

### The command

`good-vibes release notes [--from <ref>] [--to <ref>]`, in the Docs help group. `--to` defaults to `HEAD`. `--from`
defaults to `PreviousTag(to)`; with no earlier tag, every ADR at `to` is listed. An unknown ref is an error. Links use
the configured publish remote and `publish.Links`: `Permalink(base, rev, rel)` with `rev` = the tag name when `to` is a
tag (readable and fixed), else the full sha. With no forge URL, links fall back to the repo-relative path. The command
builds on a new `release` parent so `release-cadence` can add siblings without a rename.

### Release workflow

```mermaid
flowchart LR
  TAG[v* tag push] --> CO[checkout fetch-depth 0]
  CO --> GO[setup-go]
  GO --> NOTES["go run ./cmd/good-vibes release notes --to $GITHUB_REF_NAME"]:::new
  NOTES -->|runner_temp/release-notes.md| GR["goreleaser release --clean --release-notes file"]:::new
  GR --> BODY[GitHub release body]
  GR --> BREW[Homebrew cask]
  NOTES -.->|fails| STOP[job fails before publishing]
  classDef new stroke-width:3px
```

The workflow runs the notes from source at the tag, so the release uses the code it ships. It writes the file under the
runner's temp dir, not the checkout, because an untracked file makes GoReleaser refuse a dirty tree. `.goreleaser.yaml`
drops the commit-prefix filters; `--release-notes` replaces the generated changelog. `release-cadence` owns the
scheduled workflow and calls the same command; this change owns the tag-triggered one.

Rejected options:

- **`git diff --diff-filter=A` between tags.** Simple, but a rename-detection miss or a bulk move turns old ADRs into
  "new" ones.
- **`closed` dates between tag dates.** A change closed on a branch and merged after the tag lands in the wrong release.
- **`breaking: true` plus a section in the ADR body.** Two places to keep in step, and the notes would have to parse
  prose.
- **`docs release-notes` under the docs command.** Works, but `release-cadence` will add release commands, and the
  proposal names `release notes`.

## Verification

- `go test ./...`, `golangci-lint run`, `good-vibes docs lint`, `good-vibes check release-notes-from-adrs`,
  `rumdl check`, and `actionlint` pass. `goreleaser check` still fails on the pre-existing
  `homebrew_casks.hooks.post.install` deprecation, which this change does not touch.
- `docs.PlanRelease` table tests: flat and nested (`<area>/` and `<area>/replaced/`) layouts give the same entries; a
  slug moved between folders is not new; a breaking ADR prints only under Breaking; `replaces` resolves titles and skips
  a missing id; undeclared or empty area goes to Other, last; a malformed file becomes a warning; empty range prints the
  one-line message; output is byte-stable for a fixed input (golden file).
- `gitx` real-repo tests: `FilesAt` walks nested folders and honors a project below the repo root; `PreviousTag` finds
  the earlier tag when `to` is itself tagged, and reports none on the first tag or a one-commit repo.
- CLI test on a fixture repo: tag `v0.1.0`, close two ADRs (one breaking, one replacing an older ADR), move an old ADR
  into a subfolder, tag `v0.2.0`; `release notes --to v0.2.0` lists exactly the two new ADRs with tag-pinned links when
  the remote is a GitHub URL, and repo-relative links when there is no remote.
- Breaking flow: `propose x --breaking "..."` writes the field; `check x` fails a multi-line or over-cap note; `done x`
  writes `breaking` into the ADR; lint fails `breaking` on a living doc.
- Strict decode: an ADR at `from` with a field the current decoder rejects does not break the command.
- Workflow: in this repo, `go run ./cmd/good-vibes release notes --to HEAD > "$TMPDIR/notes.md"`, then
  `goreleaser release --snapshot --clean --skip=publish --release-notes "$TMPDIR/notes.md"` succeeds. Snapshot mode
  skips publishing, so it proves the flag and config are accepted, not that the body is used; the first tagged release
  must be checked.

## Risks

- **The first release lists every ADR.** With no earlier tag, `v0.1.0`'s notes hold all ~130 ADRs. Readable, but long.
  Noticed by previewing the notes before tagging, which the runbook adds.
- **GoReleaser ignores the file.** If `--release-notes` and the changelog config interact differently than expected, the
  release body is empty or commit-based. Snapshot mode skips publishing and never reads the file, so the local proof
  cannot catch this; check the first tagged release's body, and edit the release page if it is wrong.
- **A notes failure blocks the release.** The step runs before GoReleaser, so a bug stops publishing instead of shipping
  a bad page. Parse errors are warnings, so only git or flag errors stop it.
- **Wrong range on a hand-cut patch from a branch.** `PreviousTag` follows `to`'s history, so a tag on a release branch
  picks the branch's previous tag. `--from` overrides it.
- **Release-cadence tag pushes.** A tag pushed with `GITHUB_TOKEN` does not trigger `release.yml`. That is
  `release-cadence`'s wiring to solve; the command contract here is fixed: `release notes --to <tag>` on stdout.
- **Forge lookup in CI.** `RepoURL` parses the `https://github.com/...` origin literally, so it needs no `gh` or SSH. A
  link that falls back to a relative path in a release body would be broken; the CLI test pins the GitHub case.

## TODO

### Phase 1: Carry a breaking note from proposal to ADR

Complexity: medium (one field must flow through change, check, docs render, and lint without missing a hand copy)

Risk: low (strict decoders and unit tests fail loudly on a missed copy, and an absent field keeps old ADRs valid)

- [x] Add `breaking` to proposal front matter with `propose --breaking`, a `check` finding that reuses the summary rule,
      and the `done.go` copy into a new `docs.Decision`/`FrontMatter` field that `RenderDecision` writes; lint rejects
      `breaking` on non-decision docs. Update `docs/reference/change-files.md` (new `### breaking` section and table
      row), `docs/reference/doc-front-matter.md` (field and lint rule), and the `propose` flags in
      `docs/reference/commands.md`.
- [x] Tell proposal authors when to set it: add one rule to the embedded `gv-propose` skill in
      `internal/templates/files/skills/propose` and refresh the repo's installed copy, and add a `Breaking change` term
      to `GLOSSARY.md` (an addition, no amendment needed).

### Phase 2: Print release notes for a tag range

Complexity: medium (joins git trees at two refs with the ADR record across the docs-never-imports-gitx seam, and must
hold for flat and nested layouts)

Risk: low (it only prints text, and pure planner tests plus a real-git fixture pin the output)

- [x] Add `good-vibes release notes --from --to` end to end: `gitx.FilesAt` and `gitx.PreviousTag`, `docs.ParseDoc`,
      `docs.PlanRelease` and `ReleaseNotes.Markdown` (entries by area with title, summary, and repo-relative link;
      slug-set difference so moves are not new; recursive walk), and the `release` parent command in `cli`. Add the
      command to `docs/reference/commands.md` and a `Release notes` term to `GLOSSARY.md`.
- [x] Add the Breaking section, `Replaces:` lines, forge permalinks pinned to the tag (or sha), parse warnings on
  stderr, and the empty-range line, with the fixture-repo CLI test.

### Phase 3: Use the notes as the GitHub release body

Complexity: low (a workflow step and a config edit that follow the existing release files)

Risk: medium (the workflow only runs on a real tag push; the snapshot check covers GoReleaser but not the Actions run)

- [x] Add the notes step to `.github/workflows/release.yml`, pass `--release-notes` to GoReleaser, drop the commit
  filters from `.goreleaser.yaml`, and prove it with a local `goreleaser release --snapshot --skip=publish` run.
- [x] Docs: update `docs/runbooks/release.md` with a preview step before tagging, where the notes come from, and how to
  fix a wrong note on the release page.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
