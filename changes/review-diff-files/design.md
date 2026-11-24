# Design: Hand reviewers the diff as files, not prompt text

## Context

Three reviewer turns carry a diff today, all in `internal/orchestrate`:

- **Task and phase review** (`lane.review` in `lane.go`). It calls `Worktree.DiffSince(base)` and passes the whole text
  as `reviewerPrompt.Diff`. There is no size cap.
- **Final review** (`lane.finalReview` in `final.go`). It writes the diff to `.good-vibes/runs/<id>/final.diff` in the
  run worktree. If the diff is at most `finalDiffInlineLimit` (200 KB), it goes inline. Above that, the prompt carries
  `DiffStatSince` output and the file path (`LargeDiff`, `DiffStat`, `DiffPath`).
- **Doc re-ask** (`reaskDocVerdicts`). It points at the same `final.diff`.

The templates are `prompts/reviewer.md` and `prompts/final-reviewer.md`. Each has the same layout: rules, verify, diff,
proposal, design, and `## Verdict` last. The verdict path and format sit at the very end of the longest prompt the
binary sends. Users can replace both templates (`implement.prompts.reviewer`, `implement.prompts.final_reviewer`), so
the field names are a public surface. The project is a PoC, so this design breaks them.

`shouldSkipReview` in `session.go` parses the same diff text with `diffPaths` to decide whether a diff touches only
tests and docs.

Every harness gets the prompt as one argv string. Herdr runs `hc send <name> <text>`, then pastes the text into the
agent's TUI. Linux rejects any single argv string over 128 KiB, and a TUI can cut a long paste.

The run folder `.good-vibes/runs/<id>/` inside the worktree is already safe to write during a review: `final.diff` lives
there, and `checkReviewTree` compares staged trees, which exclude it.

Nothing in the binary knows which files are generated. `docs.generated` and the glossary's **Generated region** are a
different thing: marked regions inside living docs. This design calls the new idea a **generated file** to keep them
apart.

```mermaid
flowchart LR
  WT[Worktree.DiffSince] -->|text| LR[lane.review]
  WT -->|text| FR[lane.finalReview]
  FR -->|write| FD[runs/id/final.diff]
  FR -->|"len > 200 KB"| STAT[DiffStatSince]
  LR -->|Diff, no cap| T1[reviewer.md]
  FR -->|Diff or DiffStat+DiffPath| T2[final-reviewer.md]
  FD --> T3[final-reviewer-docs.md]
  T1 & T2 -->|verdict contract last| SEND[argv, hc send, TUI paste]
```

## Approach

### Diff packet

Add a small package, `internal/diffpacket`. Packet is the glossary term **diff packet**. It takes the diff text the
binary already has, sorts each file into source or generated, and writes it to a directory:

```text
.good-vibes/runs/<id>/diffs/<stem>/
  index.md                       # every file, one line each; generated files marked with a reason
  source.diff                    # the source files' patches, in git order
  generated.diff                 # the generated files' patches, in git order (absent when none)
  files/<repo path>.patch        # one whole patch per source file, mirroring the repo path
```

`<stem>` names the review step, so every round has its own packet and an old round's files never change under a resumed
reviewer:

| Turn               | Stem                    |
| ------------------ | ----------------------- |
| Task review        | `review-t<task>-a<n>`   |
| Phase review       | `review-p<phase>-a<n>`  |
| Final review       | `final-r<round>`        |
| Doc re-ask (final) | reuses its round's stem |

Task and phase review stems match the verdict file names, so a verdict and its packet line up by name. The final
review keeps its `final-review-<n>.md` verdict names and pairs them with `final-r<round>-<n>.prompt.md`, so a resumed
round can still find its own prompt.

The package parses the patch text, not git. It splits the diff at each `diff --git` line. For each file it reads the
path from `+++ b/`, `--- a/` (for deletes), or `rename from`/`rename to`. It takes the status from `new file mode`,
`deleted file mode`, `rename from`, `Binary files … differ`, or a mode-only change, and counts `+`/`-` lines after the
first `@@`. `diffPaths` in `session.go` moves here as `Packet.Paths()`, so the skip rule and the packet share one
parser. A per-file patch is always the whole patch; the package never cuts one.

```go
type File struct {
    Path, OldPath  string // OldPath is set only for a rename
    Status         Status // Added, Modified, Deleted, Renamed, Binary, Mode
    Added, Removed int
    Patch          string // the whole per-file patch
    Generated      Reason // "" for source; else why it is generated
}

type Packet struct{ Files []File }

func Parse(diff string) Packet
func (p Packet) Paths() []string
func (p *Packet) Classify(c Classifier)
func (p Packet) Index() []string                  // one line per file
func (p Packet) Write(dir string) (Layout, error)

type Layout struct{ Dir, Index, Source, Generated, Files string }
```

An index line is short and fixed in shape, so a reviewer can scan it and find the patch:

```text
M   +12  -3    internal/web/home.go
A   +240 -0    internal/web/home_test.go
R   +4   -4    internal/old.go -> internal/new.go
D   +0   -88   internal/legacy.go
B   bin        assets/logo.png
M   +310 -42   go.sum                          generated: lockfile
A   +900 -0    internal/db/queries.sql.go      generated: header
```

A patch file mirrors the new path (the old path for a delete) under `files/`, with `.patch` appended. Mirroring needs no
escaping and reads like the repo tree. `Write` rejects any path that is absolute or has a `..` segment, so a hostile
path cannot write outside the packet.

### Generated files

A file is generated when the first rule that has an opinion says so, in this order:

```mermaid
flowchart TD
  F[changed file] --> A{git attribute linguist-generated, linguist-vendored, or gitlab-generated}
  A -->|set or true| G[generated: attribute]
  A -->|unset or false| S[source]
  A -->|unspecified| C{matches implement.review_generated?}
  C -->|yes| GC[generated: config]
  C -->|no| B{matches built-in list?}
  B -->|yes| GB[generated: lockfile or vendored or build]
  B -->|no| H{"header marker in first 1 KiB?"}
  H -->|yes| GH[generated: header]
  H -->|no| S
```

- **Git attributes.** One `git check-attr -z --stdin linguist-generated linguist-vendored gitlab-generated` call per
  packet covers every path. It reads `.gitattributes`, `.git/info/attributes`, and `core.attributesFile`, so it honors
  whatever the project or the user's git config says. A new `Worktree.Attributes(paths, names)` in `gitx` wraps it.
  `false` or `unset` on any of the three makes the file source, even if a later rule would match. That is the escape
  hatch for a project that wants a lockfile reviewed.

- **Project list.** `implement.review_generated` is a list of path globs (the same glob style `covers` uses). It adds to
  the built-in list; it does not replace it.

- **Built-in list.** A short, visible list in `diffpacket`:
  - Lockfiles: `go.sum`, `package-lock.json`, `npm-shrinkwrap.json`, `yarn.lock`, `pnpm-lock.yaml`, `bun.lock`,
    `bun.lockb`, `Cargo.lock`, `poetry.lock`, `uv.lock`, `Pipfile.lock`, `Gemfile.lock`, `composer.lock`, `flake.lock`.
  - Vendored folders: `vendor/`, `node_modules/`, `third_party/` at any depth.
  - Build output by extension: `*.min.js`, `*.min.css`, `*.map`, `*.pb.go`, `*_pb2.py`, `*_pb2_grpc.py`, `*.pb.ts`.

  `dist/` and `build/` are left out. Too many repos keep real source or committed action bundles there, and the
  attribute or project list covers them.

- **Header marker.** For a file the worktree still has, read its first 1 KiB. For a deleted file, use the removed lines
  of its first hunk when that hunk starts at line 1. Match a line that is only a comment holding
  `Code generated … DO NOT EDIT.` (Go's convention) or `@generated`. This catches `sqlc`, `protoc`, `stringer`, and
  similar tools without any list.

A rename is judged by its new path. `Classifier` holds the attribute answers, the project globs, and a file reader, so
the package stays testable without git.

### What the prompt carries

The prompt always carries the index and the packet paths, never patch text. There is no size cutoff. The index shows up
to 250 lines (about 15 KiB). A change with more files shows the first 250 and "N more in index.md". Source files come
first in the index, then generated ones, so the cap cuts generated lines before source lines.

`renderPrompt` gets one value for all three diff templates in place of `Diff`, `DiffStat`, `DiffPath`, and `LargeDiff`:

```go
type diffView struct {
    Index         string // index lines shown in the prompt
    More          int    // files left out of Index
    Files         int
    Generated     int    // files marked generated
    Dir           string // packet directory
    SourcePath    string
    GeneratedPath string // "" when no file is generated
    IndexPath     string
    PromptPath    string // the saved copy of this prompt
}
```

`reviewerPrompt`, `finalReviewerPrompt`, and `finalReviewerDocsPrompt` each get a `Diff diffView`.
`finalDiffInlineLimit` and `DiffStatSince` go away: the index replaces the stat. `DiffStatSince` has no other caller, so
it is deleted.

### Prompt layout

The two review templates are reordered so the contract comes first and is repeated last:

```mermaid
flowchart TD
  H[header: role, change, rules] --> V["## Verdict: path, front matter, sections (moved up)"]
  V --> S[review standards]
  S --> VER[verify]
  VER --> DF["## Diff: index + where the patches are"]
  DF --> DOCS[docs to check, docs map, handoffs, proposal, design]
  DOCS --> R["## Before you stop: verdict path and front matter, one short block (new)"]
```

The header gains three lines:

- "This prompt is saved in full at `{{.Diff.PromptPath}}`. If any part of it looks cut, read it there."
- "Read every source patch under `{{.Diff.Dir}}/files/`, or all of them at once in `{{.Diff.SourcePath}}`. Do not run
  git diff, git log, or git status."
- When `Generated > 0`: "`{{.Diff.Generated}}` generated files are marked in the index and left out of the patches.
  Their diff is in `{{.Diff.GeneratedPath}}`. Open it when a source change should have regenerated them, or a dependency
  change looks wrong."

The closing block repeats the verdict path, the two front matter keys, and the rule to stop after writing. It also says
a cut prompt is never a reason to skip the verdict. That is the parlay-club failure, made a rule.

The binary writes each rendered prompt to `<stem>-<n>.prompt.md` beside its verdict file before it sends the turn. The
saved copy is the fallback for any long section, not just the diff, and it costs one file write. The archive step that
already copies verdicts copies the prompt too, so a stalled run can be debugged from the run folder.

```mermaid
sequenceDiagram
  participant B as binary
  participant G as git
  participant FS as run folder
  participant H as harness / hc send
  participant R as reviewer
  B->>G: diff --cached base (as today)
  B->>G: check-attr --stdin (new, one call)
  B->>B: Parse, Classify
  B->>FS: Write (index.md, source.diff, generated.diff, files/)
  B->>B: render prompt (diffView)
  B->>FS: write <stem>-n.prompt.md
  B->>H: prompt (small)
  H->>R: paste
  R->>FS: read files/*.patch; generated.diff if needed
  R->>FS: write <stem>-n.md verdict
  B->>FS: read verdict, archive verdict and prompt
```

### Rejected options

- **Inline small diffs.** It saves one read on a tiny change. It costs a second template path, edge tests at the cutoff,
  and a size guess like the one that failed. Every reviewer harness can read files.
- **Let reviewers run `git diff <base>` themselves.** Codex and Claude Code work this way. Here it would hand the base
  to the agent. A worker's fix round or a landing changes what "base" means, and the binary already owns it. The same
  reason rules out telling the reviewer to run git for generated files.
- **Exclude generated files with a pathspec** (`':(exclude,attr:linguist-generated)'`). It needs one diff call per rule,
  cannot express "false wins", and gives the reviewer no record that the files changed.
- **Per-file patches from `git diff -- <path>`.** That is one git process per file. It breaks the git process budget and
  can drift from the full diff if rename detection differs. Splitting the one diff we already have is exact.
- **Pass the prompt on stdin or as a file.** That would need different flags for each harness, and `hc send` has no file
  input. A small prompt removes the need. The proposal lists this as a non-goal.
- **Keep `final.diff` at its old path.** It is overwritten every round, and a resumed reviewer can read a stale copy. A
  packet per stem is clearer, and the old path has no outside users.

## Verification

- **Reproduce the stall shape.** Add a run test where the worker writes a 300 KB source file, a 100 KB `go.sum` edit,
  and a few small edits. Assert each reviewer prompt (task, phase, final, doc re-ask) is under 32 KiB and holds no patch
  text. Assert `## Verdict` comes before `## Diff` and the closing block is last. Assert the packet holds `index.md`,
  `source.diff`, `generated.diff`, and one `.patch` per source file, and that `go.sum` is in `generated.diff` only.
- **Tiny diff.** A one-line change still goes to the packet, and its prompt carries the index, not the patch.
- **Packet matches git.** For a fixture repo with an add, modify, delete, rename, mode-only change, binary file, a path
  with spaces, and a nested path, assert each `files/<path>.patch` equals `git diff --cached <base> -- <path>`, and that
  merging `source.diff` and `generated.diff` back into git order equals the full diff.
- **Index line counts** match `git diff --numstat` for the same fixture.
- **Generated precedence.** In a fixture repo:
  - `linguist-generated` on `gen/**` makes `gen/a.go` generated (attribute).
  - `go.sum linguist-generated=false` keeps `go.sum` as source despite the built-in list.
  - `-linguist-vendored` on `vendor/keep.go` keeps it as source.
  - `core.attributesFile` and `.git/info/attributes` entries are honored.
  - A glob in `implement.review_generated` marks a file (config).
  - A new file whose first line is `// Code generated by sqlc. DO NOT EDIT.` is generated (header). A deleted one is
    too. A file that only mentions the phrase deep in its body is not.
  - A renamed file is judged by its new path.
- **Index cap.** A diff with 300 files shows 250 index lines and "50 more", with source lines before generated ones.
- **Git budget.** `TestGitProcessBudgets` pins building a packet at one extra git process (`check-attr`), and zero when
  the diff is empty.
- **Skip rule unchanged.** The existing `shouldSkipReview` tests pass on `Packet.Paths()`.
- **Path safety.** `Write` refuses `../x` and `/abs` paths and writes nothing.
- **Saved prompt.** Each reviewer turn leaves a `<stem>-<n>.prompt.md` equal to the prompt sent, and the archive holds
  it.
- **Real run.** Install the binary, then resume the stalled parlay-club run
  (`good-vibes implement dynamic-nfl-schedule-slips --resume`). The Antigravity final reviewer should write a verdict.
- The checks in `good-vibes.toml` `[implement.verify]` and `good-vibes docs lint` pass.

## Risks

- **Reviewers skim instead of reading.** With no patch text in the prompt, a lazy reviewer may read the index and a few
  patches. We would see it as shorter verdicts and fewer findings. The prompt tells it to read every source patch, and
  `source.diff` makes that one read. Fanning out per file group is the follow-up if this shows up.
- **A real source file is marked generated.** A wrong built-in entry or a broad project glob hides source from review.
  The index still lists it with the reason, so a reviewer or a person can spot it, and an attribute set to `false` pulls
  it back. The built-in list stays short for this reason.
- **A generated file goes unmarked.** It is reviewed like source, which is today's behavior. No harm beyond cost.
- **Some harness cannot read files.** Every supported harness can, and reviewers already read the design by path. A
  harness without file access would review only the index. We would see verdicts that cite no lines.
- **Parser drift from git output.** A diff shape the parser does not know (submodule, combined diff, odd quoting) could
  put one file's lines into another's patch. The round-trip test catches loss. An unknown header keeps the file under
  status `M` rather than failing the review.
- **`check-attr` fails.** An old git or an odd repo state should not stop a review. On error, the packet treats every
  attribute as unspecified, the run reports one warning, and the other rules still apply.
- **Custom templates break.** Overrides that use `.Diff` as a string, `.DiffStat`, `.DiffPath`, or `.LargeDiff` fail to
  render. `renderPrompt` already turns a template error into a run stop with the message, so it fails loudly at the
  first review. `docs/reference/config.md` lists the new fields.
- **Disk.** One packet per review round roughly doubles each diff on disk inside the run folder. It is deleted with the
  worktree like the rest of the run folder.

## TODO

### Phase 1: Build diff packets

Complexity: medium (patch parsing has many header shapes, and the parser must stay byte-exact with git's output)

Risk: low (a pure package with a git-backed round-trip test; no caller changes behavior yet)

- [x] Add `internal/diffpacket` with `Parse`, `Paths`, `Index`, and `Write` (index.md, source.diff, files/), covering
      add, modify, delete, rename, mode-only, binary, spaced and nested paths, plus path-safety refusal. Test it against
      real `git diff` output in a temp repo: each patch equals `git diff -- <path>`, joined patches equal the full diff,
      and counts match `--numstat`. Add **Diff packet** to `GLOSSARY.md` near `Reviewer`.
- [x] Move `diffPaths` from `internal/orchestrate/session.go` to `Packet.Paths()` and make `shouldSkipReview` use it;
      the existing skip-rule tests pass unchanged.

### Phase 2: Mark generated files

Complexity: medium (a four-rule precedence order where an explicit false must beat later rules, across git config
sources)

Risk: medium (a wrong rule silently hides source from review; tests cover the rules but not every repo's layout)

- [x] Add `Worktree.Attributes` in `gitx` (one `check-attr -z --stdin` call), `Classifier` and `Packet.Classify` in
      `diffpacket` with the attribute, `implement.review_generated`, built-in list, and header rules in that order, and
      write `generated.diff` with generated files marked in the index. Cover the precedence fixture from Verification,
      the `check-attr` failure fallback, and the git process budget. Add **Generated file** to `GLOSSARY.md`, saying how
      it differs from **Generated region**.
- [x] Docs: add `implement.review_generated` and the built-in list to `docs/reference/config.md`, and say how to pull a
      file back into review with `linguist-generated=false`.

### Phase 3: Send reviewers the packet

Complexity: medium (three prompt kinds, two templates, resumed sessions, and the doc re-ask must agree on stems and
paths)

Risk: medium (prompt layout is checked by tests only as text; a mistake lowers review quality or stalls a run without
failing a build)

- [x] Final review: write a classified packet per round under `diffs/final-r<round>/`, render `final-reviewer.md` from
      `diffView` with the verdict section moved up and the closing block added, save each prompt beside its verdict and
      archive it, point the doc re-ask at the same packet, and delete `finalDiffInlineLimit` and `DiffStatSince`.
      Replace `TestRunFinalReviewLargeDiffPointsAtFile` with the stall scenario from Verification.
- [x] Task and phase review: write a classified packet per review stem, render `reviewer.md` from `diffView` with the
      same layout, and save the prompt. Cover the tiny-diff case and the 250-line index cap in tests.
- [x] Docs: update `docs/concepts/orchestrated-runs.md` (whole-change diff paragraph and task/phase review) and
      `docs/reference/config.md` (final gate paragraph and the `implement.prompts.*` template fields) to describe the
      diff packet, the generated split, and the saved prompt. Run `good-vibes docs lint`.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
