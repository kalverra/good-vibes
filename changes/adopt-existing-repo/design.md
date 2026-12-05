# Design: Adopt good-vibes in an existing repo without a failing first check

## Context

Four seams decide the first hour in an existing repo.

**The high-level doc guard.** `docs.Guard` in `internal/docs/highlevel.go` compares a doc's `before` bytes with its
`after` bytes. With `guard = "file"` any difference is a violation unless an accepted change lists the doc in `amends`.
`docs.GuardOnDisk` reads the `after` side and is the one entry point for both callers: `highLevelFindings` in
`internal/check/check.go` (before is `HEAD`) and the final gate in `internal/orchestrate/final.go` (before is the run
base). `gitx.ShowAt` returns `nil` for a path missing at that revision, so a brand-new `ARCHITECTURE.md` also counts as
a full edit today. The glossary uses `guard = "entries"`; its starter holds its example term inside a code fence, so
`Entries` finds no terms and filling it is already free. The failing case is the file guard on `ARCHITECTURE.md`.

**The starter templates.** `init` renders `docs.high_level.<name>.template` through `templates.Render` with
`Data{ID: name, Title: titleFromSlug(name), Type: name}` (`writeHighLevelDocs` in `internal/cli/init.go`).
`titleFromSlug` lives in `internal/cli/change_cmds.go`. `templates` imports only `frontmatter`, and `lens` already
imports `templates`, so `docs` can import it without a cycle.

**Doc findings.** `docs.Load` fails a file with no front matter with `fmt.Errorf("%s has no YAML front matter", path)`,
where `path` is absolute. `Scan.Lint` turns that error into a `front-matter` finding, so the absolute path lands in the
message. Two printers render findings one line each: the loop in `internal/cli/check.go` and `printDocFindings` in
`internal/cli/docs_cmds.go` (used by `docs lint`, `names`, `fences`, and `generate`). Unchanged docs use
`docs.lint.existing` (default `warn`), so 200 old docs give 200 passing warning lines.

**Agent files.** `ensureAgents` owns the block between `<!-- good-vibes:begin -->` and `<!-- good-vibes:end -->` in
`AGENTS.md`; `mergeAgentsBlock` replaces, wraps, or appends it and names `AGENTS.md` in its error. `--harness claude`
only links `.agents/skills/gv-*` into `.claude/skills/`. Nothing touches `CLAUDE.md`.

**Project root.** `command.projectDir` returns `--dir` or the working directory as is. Run from `changes/`, every
command treats `changes/` as the project and looks for `changes/changes/<slug>`. `verifyRoots` in
`internal/cli/verify.go` already resolves the git root for `verify`.

```mermaid
flowchart LR
  INIT[cli init] -->|templates.Render| ARCH[ARCHITECTURE.md starter]
  ARCH -->|commit, then edit| CHECK[check.highLevelFindings]
  CHECK --> GOD[docs.GuardOnDisk]
  FINAL[orchestrate final gate] --> GOD
  GOD -->|before != after, no amends| ERR[error: is guarded]
  OLD[docs/*.md without front matter] --> LOAD[docs.Load]
  LOAD -->|abs path in error| LINT[Scan.Lint]
  LINT --> P1[cli check printer]
  LINT --> P2[cli printDocFindings]
  P1 --> WALL[one line per doc]
  P2 --> WALL
```

## Approach

### 1. A starter doc is unguarded until its first real fill

A **starter doc** is a high-level doc whose `before` side is absent or still matches the starter its configured template
renders. The guard skips it. Once a filled copy is committed, `before` no longer matches and the guard applies as today.
The rule lives inside `docs.GuardOnDisk`, so `check` and the final gate cannot disagree.

```go
// templates: one renderer for init and the guard.
func HighLevelStarter(name, template string) ([]byte, error) // Data{ID: name, Title: TitleFromSlug(name), Type: name}
func TitleFromSlug(slug string) string                       // moved from cli

// docs: a whitespace-insensitive match, so a rumdl reflow or CRLF does not end the exemption.
func IsStarter(before []byte, starter []byte) bool // len(before)==0 || fields(before)==fields(starter)
```

`GuardOnDisk` renders the starter from `cfg.Template` (no template means no starter, so the doc is always guarded) and
returns no violation when `IsStarter(before, starter)` holds. `Guard` keeps its pure signature for the tests that call
it. `init` calls `templates.HighLevelStarter` too, so the file it writes and the file the guard expects come from one
function.

```mermaid
stateDiagram-v2
  [*] --> Starter: init writes the template
  Starter --> Starter: edits before the first commit of a fill (free)
  Starter --> Filled: a commit whose copy differs from the starter
  Filled --> Filled: edit under an accepted change that amends it
  Filled --> Blocked: edit with no amends
  Blocked --> Filled: revert, or a proposal lists it in amends
```

```mermaid
flowchart TD
  G[GuardOnDisk name, cfg, before, afterPath, allowed] --> E{before == after?}
  E -->|yes| OK[no violation]
  E -->|no| T{cfg.Template set?}
  T -->|no| RULE[existing guard rule]
  T -->|yes| R[templates.HighLevelStarter]
  R -->|render error| FAIL[error finding: never a silent pass]
  R --> S{IsStarter before?}
  S -->|yes| OK
  S -->|no| RULE
```

Rejected: a `<!-- good-vibes:starter -->` marker the filler deletes. A forgotten marker leaves the doc unguarded
forever. Rejected: an `--adopt` window flag; someone must remember to close it.

### 2. Findings print once per kind, with repo-relative paths and the fix

- `docs.Load` returns a sentinel `ErrNoFrontMatter` ("no YAML front matter") wrapped without the path. Every finding
  message becomes path-free; the printer adds the relative path in front. `highLevelError` and any other message that
  embeds an absolute path switch to the relative one.
- `docs.Finding` and `check.Finding` gain `Fix string`: one command that clears the finding, set by rules that have one.
  `front-matter` with `ErrNoFrontMatter` sets `good-vibes docs adopt`.
- One printer in `cli` (`printFindings(w, dir, []findingLine, verbose)`) serves `check` and `printDocFindings`. Warnings
  sharing `(rule, message)` collapse to one line when there are at least five; errors always print one per file, since
  each one blocks. `--verbose` on `check`, `docs lint`, `docs names`, and `docs fences` prints every line.

```text
warn: front-matter: 212 docs have no YAML front matter (fix: good-vibes docs adopt; --verbose lists them)
docs/decisions/x.md: error: area: ...
0 error(s), 212 warning(s)
```

```mermaid
flowchart LR
  F[findings] --> SPLIT{severity}
  SPLIT -->|error| EACH[one line per file]
  SPLIT -->|warn| GRP{same rule+message, 5 or more, not --verbose?}
  GRP -->|yes| ONE[count line with Fix]
  GRP -->|no| EACH
  EACH --> TOTAL[error and warning totals, unchanged]
  ONE --> TOTAL
```

### 3. `good-vibes docs adopt`

`docs adopt [path...] [--dry-run]` writes front matter into every doc under the docs root (or the given files and
folders) that has none. It never moves a file, never touches a file that already has front matter, and skips high-level
docs. Logic sits in `internal/docs/adopt.go` as `Scan.Adopt(cfg, paths, write bool) ([]Adopted, error)`; the command
prints and writes.

| Field     | Rule                                                                                                          |
| --------- | ------------------------------------------------------------------------------------------------------------- |
| `id`      | File stem as a lowercase slug; on a clash with any existing or adopted id, prefix parent folders joined by `-` |
| `title`   | First `#` heading, else the stem in title case                                                                |
| `type`    | The configured type whose `dir` holds the file; else a stem or heading keyword (`runbook`, `reference`, `concept`); else `guide`. Never `decision` |
| `summary` | First prose sentence of the body that passes `SummaryProblem`; else `<title>.`                                 |

The header goes in front of the original bytes, written with `fsx.WriteFileAtomic`. Each line of output names the file,
the type, and why it was chosen (`folder`, `keyword`, `default`), so a reviewer checks the guesses in `git diff`. It
ends with `Next: review types and summaries, then good-vibes docs index`. `init` counts docs without front matter after
it writes and, when there are any, prints `found N docs without front matter: good-vibes docs adopt`.

A doc adopted outside its type's folder still gets the `type` folder warning and possible section warnings. Those stay
warnings while the doc is untouched and now print as one grouped line each. Moving docs is out of scope.

```mermaid
sequenceDiagram
  participant P as person or agent
  participant CLI as cli docs adopt
  participant S as docs.Scan
  participant FS as fsx
  P->>CLI: docs adopt --dry-run
  CLI->>S: Scan, then Adopt(write=false)
  S-->>CLI: planned headers (type and reason)
  CLI-->>P: one line per doc
  P->>CLI: docs adopt
  CLI->>S: Adopt(write=true)
  S->>FS: WriteFileAtomic per doc
  CLI-->>P: adopted lines, Next: docs index
```

### 4. A managed pointer in `CLAUDE.md`

With `--harness claude`, `init` and `update` add a managed block to `CLAUDE.md` with the same markers `AGENTS.md` uses,
so `uninstall` finds both with one rule:

```markdown
<!-- good-vibes:begin -->
<!-- Managed by `good-vibes init`. Edits inside this block are overwritten. -->

@AGENTS.md
<!-- good-vibes:end -->
```

The `@AGENTS.md` line is Claude Code's import syntax, so Claude sees the whole flow, not only a link. `mergeAgentsBlock`
takes the file name for its error and stays the only merge code. Cases:

- `CLAUDE.md` missing: create it holding only the block.
- `CLAUDE.md` is a symlink to, or the same file as, `AGENTS.md`: skip with `skipped CLAUDE.md (same file as AGENTS.md)`.
- `CLAUDE.md` already has a hand-written `@AGENTS.md` line outside a block: leave it, print `unchanged`.
- An incomplete block: the existing error, naming `CLAUDE.md`.

Text outside the block is never rewritten, with or without `--force`.

```mermaid
flowchart TD
  H{--harness claude?} -->|no| DONE[CLAUDE.md untouched]
  H -->|yes| L{CLAUDE.md same file as AGENTS.md?}
  L -->|yes| SKIP[skipped]
  L -->|no| X{exists?}
  X -->|no| NEW[create with block only]
  X -->|yes| I{hand-written @AGENTS.md outside block?}
  I -->|yes| UNCH[unchanged]
  I -->|no| MERGE[mergeAgentsBlock: replace or append]
  MERGE -->|half a block| ERR[error naming CLAUDE.md]
```

### 5. The `gv-adopt` skill

A new embedded skill `internal/templates/files/skills/adopt/SKILL.md` (harness name `gv-adopt`) gives the order: checks
first through `gv-configure`; then draft `ARCHITECTURE.md` and `GLOSSARY.md` from the code while they are still starter
docs, and commit the full fill in one commit, because the guard applies from the next one; then `docs adopt --dry-run`,
`docs adopt`, review every guessed type and summary, `docs index`, `docs lint`, and `check`. `gv-configure` keeps its
scope and ends by pointing at `gv-adopt` in a repo that already has docs or code. Rejected: folding adoption into
`gv-configure`; it would mix config choices with doc drafting and grow past one job.

### 6. Two first-hour fixes

- **Project root.** Without `--dir`, `projectDir` walks up from the working directory to the nearest folder holding
  `good-vibes.toml`, stopping at the git top-level; with none, it uses the git top-level; outside git, the working
  directory. `init` keeps the working directory, because it creates the project there.
- **`propose --area`.** `writeDeclaredAreas` runs only when `--area` is empty or names an undeclared area. A declared
  area prints nothing extra.

```mermaid
flowchart TD
  D{--dir set?} -->|yes| ABS[absolute --dir]
  D -->|no| INIT{init?}
  INIT -->|yes| CWD[working directory]
  INIT -->|no| WALK[walk up to git top-level for good-vibes.toml]
  WALK -->|found| TOML[that folder]
  WALK -->|none, in git| TOP[git top-level]
  WALK -->|not a repo| CWD
```

## Verification

- `go test ./...`, `golangci-lint`, `good-vibes docs lint`, and `good-vibes check adopt-existing-repo` pass.
- Starter guard, on a fixture git repo:
  - `init`, commit, edit `ARCHITECTURE.md`: `check` passes. Commit the fill, edit again: `check` fails with "is
    guarded". With a proposal that amends `architecture`: passes.
  - A starter reflowed by `rumdl fmt` or saved with CRLF still counts as a starter.
  - A file missing at `HEAD` counts as a starter; deleting a committed filled doc is still a violation.
  - `template = ""` in config: every edit is guarded, as today.
  - The final gate returns the same answer as `check` for each case (shared `GuardOnDisk`, one orchestrate test).
- Findings, on a fixture with 12 docs lacking front matter and one changed broken doc:
  - Default output: one grouped warning line naming `good-vibes docs adopt`, plus one error line for the changed doc.
  - `--verbose`: 13 lines. Totals match in both modes.
  - No finding message contains the fixture's absolute project dir.
- `docs adopt`:
  - `--dry-run` writes nothing; a second run after a real run adopts nothing.
  - A file in `docs/runbooks/` gets `type: runbook (folder)`; `docs/setup.md` gets a keyword or `guide (default)`.
  - Two `setup.md` files in different folders get distinct ids; the body bytes after the header are unchanged.
  - The adopted docs load with `docs.Load` and `docs index` lists them.
- `CLAUDE.md`, each case from Approach 4 in a temp repo: CLAUDE.md-only repo, no CLAUDE.md, symlinked CLAUDE.md,
  existing hand import, incomplete block, and a second `update --harness claude` that reports `unchanged`. Text outside
  the block is byte-identical. Without `--harness claude`, `CLAUDE.md` is untouched.
- Skills: golden tests cover `gv-adopt`; `init` lists and links it; `good-vibes guide adopt` prints it.
- Root discovery: `good-vibes check <slug>` from `changes/` and from `changes/<slug>/` finds the change; a run worktree
  subfolder resolves to the worktree; `init` in a subfolder still writes there.
- `propose x --area docs` (declared) prints no area list; `--area nope` and no `--area` print it.

## Risks

- **A wrong starter match unlocks a real doc.** The match is whole-file, only whitespace is ignored, and a doc with no
  template never matches. Tests cover a one-word edit to a committed fill. We would notice as a guarded edit passing
  `check`.
- **A starter from an older binary no longer matches.** That repo keeps today's behavior: the first edit needs `amends`.
  Safe, but the friction returns; the error message stays the same, so a report would say so.
- **A partial first fill.** Once any filled copy is committed, the doc is guarded. The `gv-adopt` skill says to commit
  the full fill at once; otherwise the fix is a proposal that amends `architecture`.
- **Adopt writes into many user files.** It only prepends a header, only to files with none, and `--dry-run` shows the
  plan. Output is reviewable in `git diff` before commit.
- **Grouping hides a warning someone needs.** Errors are never grouped, totals stay exact, and `--verbose` lists all.
- **Root discovery changes every command's project dir.** A test harness or script that relied on the working directory
  in a subfolder now gets the parent project. `--dir` still wins. Tests that pass `--dir` are unaffected; the cli test
  suite catches the rest.
- **`CLAUDE.md` edits.** Only the block is ours, a same-file link is skipped, and an incomplete block stops with an
  error instead of guessing.

## TODO

### Phase 1: Leave starter docs unguarded until the first fill

Complexity: medium (the rule must sit in the one guard path that `check` and the final gate share, and init must render
the same starter)

Risk: medium (a wrong match lets a guarded doc change without a person; fixture tests on real git repos cover it)

- [x] Add `templates.HighLevelStarter` and move `TitleFromSlug` into `templates`; make `init` render high-level docs
  through it; add `docs.IsStarter` and have `docs.GuardOnDisk` skip a doc whose `before` is absent or matches its
  rendered starter ignoring whitespace, with docs, check, and final gate tests for every guard case in Verification.
  Update the guard text in `docs/reference/change-files.md` and the high-level docs section of
  `docs/reference/config.md`, and add the glossary term `Starter doc`.

### Phase 2: Short, actionable doc findings and docs adopt

Complexity: medium (spans the docs lint rules, two cli printers, and a new writer with type and id guessing)

Risk: medium (adopt writes into many user files at once; grouping changes every check output line, covered by cli output
tests)

- [x] Make every docs and check finding message path-free (sentinel `ErrNoFrontMatter`, relative paths in
      `highLevelError`), add a `Fix` field set by rules that have one, and route `check`, `docs lint`, `docs names`, and
      `docs fences` through one printer that groups five or more matching warnings into a count line with the fix, with
      a `--verbose` flag that lists every finding. Update `docs/reference/commands.md`.
- [x] Add `good-vibes docs adopt [path...] [--dry-run]` backed by `Scan.Adopt`, guessing id, title, type, and summary as
      the Approach table says and printing each choice with its reason; have `init` print the adopt hint when docs
      without front matter exist. Document the command in `docs/reference/commands.md` and
      `docs/reference/doc-front-matter.md`.

### Phase 3: Point Claude at the flow and add the gv-adopt skill

Parallel: first-hour

Complexity: medium (generalizes the managed-block merge to a second file with symlink and hand-import cases, plus skill
text that must match the new commands)

Risk: medium (writes into a user's `CLAUDE.md`; temp-repo tests cover each case, but skill guidance is only reviewed)

- [x] With `--harness claude`, have `init` and `update` add the `@AGENTS.md` managed block to `CLAUDE.md` through a
  file-parameterized `mergeAgentsBlock`, covering the missing, same-file, hand-import, and incomplete-block cases.
  Update `docs/guides/getting-started.md` step 1 and `docs/guides/agent-access.md`, and add the glossary term
  `Managed block`.
- [x] Add the `gv-adopt` skill template, end `gv-configure` with a pointer to it, refresh this repo's `.agents/skills/`
      copies, and update golden and init tests. Add an "Adopt an existing repo" section to
      `docs/guides/getting-started.md`.

### Phase 4: Find the project root and quiet propose --area

Parallel: first-hour

Complexity: low (two local cli changes with a clear existing pattern in `verifyRoots`)

Risk: medium (root discovery changes the project dir of every command run from a subfolder; cli tests exercise it)

- [x] Make `projectDir` walk up to the nearest `good-vibes.toml` within the git top-level, then fall back to the
  top-level, then the working directory, keeping `init` on the working directory, with tests that run `check <slug>`
  from `changes/` and `changes/<slug>/`. Update the `--dir` default text in `docs/reference/commands.md`.
- [x] Print the declared area list after `propose` only when `--area` is empty or undeclared, with tests for each case.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
