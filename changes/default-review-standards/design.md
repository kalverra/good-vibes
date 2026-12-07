# Design: Ship default review standards and read REVIEW.md files

## Context

**How reviewers get standards today.**

- `implement.review_context` (`internal/config`) is a list of file paths, empty by default. `settingsFromConfig` saves
  the list on the run (`RunSettings.ReviewContext`), and `Policy` carries it, so a resume reads the same paths.
- `loadReviewPrompts` (`internal/orchestrate/prompt_templates.go`) calls `loadReviewContext` (`promptdata.go`). It reads
  each file from disk once at run start, drops YAML front matter, joins the bodies, and appends
  `lenses.ReviewGuidance()`. The result is `promptSet.context`.
- The task, phase, handoff, and final reviewer turns pass `prompts.context` as the template's `.Context` only when
  `promptDocs` says the session is fresh (`lane.go` review and handoff turns, `final.go` `finalReview`). The docs pass
  and integration prompts carry no `.Context`.
- An override template that lacks `.Context` while context or lenses are set fails at load (`reviewContextError`).

**How config lists merge.** `config.merge` walks the sources from embedded defaults up to flags and overwrites each key.
A list from a higher layer replaces the lower one, and `Loaded.Origins` keeps one origin per key. That is why a
project's `review_context` drops the user's file.

**What a review scope sees.** `writeDiffPacket` parses one diff into `diffpacket.Packet`, whose `Paths()` names every
changed file. Task and phase reviews diff from the last checkpoint or the phase start, the final review from `run.Base`.
The handoff review has no packet, and `changedSince(phaseStartBase)` gives its paths.

**What the run can read from its base.** The run saves `base` and moves it at the base sync before the final gate.
`gitx.Repo.FilesAt(rev)` lists a tree and `FileAt(rev, path)` reads one blob, so a reviewer input can come from the base
without touching the worktree the worker edits.

**Root-doc lint.** `docs.lintRootDocs` warns on a top-level Markdown file that is neither a high-level doc nor in
`standardRootMetaFiles`. A root `REVIEW.md` would warn today.

**Related changes.** `converge-review-loop` adds `Request.System` for text that stays the same every round and moves
"the review standards (`review_context`)" there. This change must work whether that lands first or second.
`review-and-security-docs` now owns only `SECURITY.md`. `review-doc-suggestions` depends on this change for `REVIEW.md`.

```mermaid
flowchart LR
  CFG[review_context paths<br/>highest layer wins] --> LRC[loadReviewContext: read disk at start]
  LENS[review lenses] --> LRC
  LRC --> CTX[prompts.context]
  CTX -->|fresh session only| T[task, phase, handoff, final reviewer .Context]
```

## Approach

### A `review` package owns the standards

A new package, `internal/review`, owns what a reviewer applies. `orchestrate` and `cli` call it, and it imports
`templates` for the embedded standards, the way `lens` does. It knows nothing about runs.

```go
// Source is one layer of the stack and where it came from.
type Source struct {
    Label  string        // "built-in standards", "~/standards.md", "REVIEW.md", "internal/x/REVIEW.md"
    Origin string        // "embedded", a config origin such as "user config", or "base 1a2b3c4"
    Body   string
}

// Stack is the resolved standards for one run: the configured layers plus the
// repo's REVIEW.md files at one revision.
type Stack struct {
    Standards []Source   // built-in or configured files, in order
    Root      *Source    // REVIEW.md at the repo root, if any
    Nested    []Source   // every other REVIEW.md, by directory depth then path
}

func Load(projectDir string, entries []string, origins []string, repo *gitx.Repo, rev string) (Stack, error)
func (s Stack) Stable() string                  // standards + root REVIEW.md, byte-identical for a run
func (s Stack) Scoped(paths []string) []Source  // nested files whose folder holds a changed path
func Builtin() string                           // the embedded standards body
```

`Stable` is what `.Context` (and later `Request.System`) carries. `Scoped` depends on the diff, so it goes in each turn.

### The built-in standards and the `@default` and `@inherit` entries

- The embedded document is `internal/templates/files/review/standards.md`. It is the body of the coding-standards skill
  this repo's reviews use today, with the front matter dropped and the text made repo-neutral. It opens with one line:
  the repo's `REVIEW.md` rules win where they conflict.
- `review_context` keeps its type, a list of strings, and gains two reserved entries:
  - `@default` stands for the built-in standards.
  - `@inherit` stands for the list the layer below resolved to.
- The embedded default becomes `review_context = ["@default"]`, so a fresh install reviews against the built-in
  standards.
- A list without `@inherit` replaces what it inherits, exactly as today. A user config that names its own file keeps
  today's behavior: the file replaces the default.
- `review_context = ["@inherit", "docs/standards.md"]` extends. `["@default", "~/mine.md"]` keeps the built-in and adds
  a file. `[]` turns standards off.
- A profile's `review_context` resolves `@inherit` against the plain `implement.review_context`.

```mermaid
flowchart LR
  D["defaults: [@default]"] --> U["user: [@inherit, ~/mine.md]"]
  U --> P["project: [@inherit, docs/extra.md]"]
  P --> R["resolved: @default, ~/mine.md, docs/extra.md<br/>each with its origin"]
```

Resolution happens in `config.merge`: for a key in a small `inheritable` set (`implement.review_context` and
`implement.profiles.*.review_context`), each layer's `@inherit` entry is replaced by the list resolved so far. `Loaded`
gains `ListOrigins map[string][]Origin`, one origin per resolved entry, and `config show --origin` prints them. An
`@inherit` in the lowest layer, an unknown `@` entry, or a repeated entry fails validation and names the layer.

The run keeps saving the resolved list, so `@default` stays a token in `RunSettings` and a resume reads the running
binary's built-in text. Paths still resolve from the project root, and `~/` still means home.

Rejected:

- **A separate `review_context_add` key that accumulates across layers.** Two keys for one list is harder to read, and
  the order between them would be a second rule.
- **A `mode = "replace" | "extend"` table per layer.** The merge works on flat keys, so a per-layer mode needs the same
  special case as `@inherit` with more syntax.
- **Turning on accumulation for every config list.** It would change every list for every user.

### REVIEW.md files are read from the base

- `review.Load` lists the tree at `rev` with `FilesAt` and keeps paths whose base name is exactly `REVIEW.md`. It reads
  each body with `FileAt`. The root file is `Root`; the rest are `Nested`, sorted by depth, then path.
- `rev` is the run's `base`. The lane caches the stack per base commit. The base sync moves `base` before the final
  gate, so the final review reads the rules that landed on the base branch, and nothing the worker wrote.
- A `REVIEW.md` the diff adds or edits shows in the diff like any file. It takes effect after it lands.
- A file over 200 lines adds a warning to the run report. It still applies.

```mermaid
sequenceDiagram
  participant L as lane
  participant RV as review
  participant G as gitx
  L->>RV: Load(entries, origins, repo, run.Base)
  RV->>G: FilesAt(base) and FileAt(base, path) for each REVIEW.md
  RV-->>L: Stack (cached for this base)
  L->>L: writeDiffPacket(diff) gives Paths()
  L->>RV: Scoped(Paths())
  RV-->>L: nested sources, root to deepest
  L->>L: write rules.md in the packet, render .Rules
```

### Selection per review scope

- `Scoped(paths)` keeps a nested file when at least one changed path sits in its folder or below. A deleted file and
  both sides of a rename count. The root file is never in `Scoped`, because `Stable` already holds it.
- Task and phase reviews use their packet's `Paths()`, the final review the whole change's packet, and the handoff
  review `changedSince(phaseStartBase)`.
- The lane writes the selected files into the packet as `rules.md`, one section per file headed by its repo path, root
  first. The prompt inlines `rules.md` when it is under 24 KiB. Otherwise it lists the files and points at `rules.md`,
  the way a large diff points at the packet.
- A new template field, `.Rules`, carries that block on every turn, fresh or resumed. A resumed session still needs the
  rules for a new diff.

### What goes where in the prompt

```mermaid
flowchart TB
  subgraph Stable["Stable: same every turn of a run"]
    S1[standards: @default or files] --> S2[root REVIEW.md] --> S3[review lenses]
  end
  subgraph Turn["Turn: changes with the diff"]
    T1[nested REVIEW.md for touched folders]
  end
  Stable -->|".Context on a fresh turn today; Request.System once converge-review-loop lands"| P[reviewer prompt]
  Turn -->|".Rules on every turn"| P
```

- `loadReviewPrompts` builds `prompts.context` from `Stack.Stable()` plus `lenses.ReviewGuidance()`, replacing
  `loadReviewContext`.
- If `converge-review-loop` has landed, its system-text split already names "the review standards". It takes
  `Stack.Stable()` as that text. If this change lands first, `.Context` keeps today's fresh-turn rule, and
  `converge-review-loop`'s task wires `Stable()` into `Request.System`.
- The override guard extends to `.Rules`. A custom reviewer, handoff, or final template that lacks `.Rules` while the
  base holds a nested `REVIEW.md` fails at load, naming the file.

### Init and lint

- `init` writes a short starter `REVIEW.md` at the root when none exists, from `templates/files/review/REVIEW.md`. It
  holds three headings (what counts as severe here, what to skip, what to always check) with one example bullet each.
- `review.md` joins `standardRootMetaFiles`, so the root file lints clean.
- A nested `REVIEW.md` under the docs root is skipped by the docs tree, like other meta files, so it needs no front
  matter.

### Inspecting the stack

`good-vibes standards [path...]` prints what a review of those paths would apply, in order, with each source's origin
and line count:

```text
review standards for internal/orchestrate/turn.go (base: HEAD 1a2b3c4)
  1. built-in standards        embedded (via @default in user config)      152 lines
  2. ~/standards/extra.md      user config                                  40 lines
  3. REVIEW.md                 HEAD                                         18 lines
  4. internal/orchestrate/REVIEW.md   HEAD, matches internal/orchestrate/turn.go   12 lines
```

- With no paths it shows the standards and the root file, and lists every nested file as "applies to <folder>/".
- `--rev <ref>` reads `REVIEW.md` files at another revision (default `HEAD`). `--full` prints each body under its
  heading. `--write <path>` writes the built-in standards to a file for editing and refuses to overwrite one without
  `--force`.
- It is a top-level command because no group fits: `config show` prints settings, not file contents, and `docs` owns the
  living docs, which `REVIEW.md` is not.

## Verification

- **Default.** With no `review_context` anywhere, a task, phase, handoff, and final reviewer prompt each open `.Context`
  with the built-in standards. The prompt goldens show the stack.
- **Replace, as today.** A user `review_context = ["~/mine.md"]` gives only that file. The run saves `["~/mine.md"]`.
- **Extend.** A user `["@inherit", "~/mine.md"]` and a project `["@inherit", "docs/extra.md"]` resolve to the built-in,
  then the user file, then the project file. `config show --origin` names each entry's layer.
- **Off.** `review_context = []` with no `REVIEW.md` renders no `.Context`, and an override without `.Context` loads.
- **Bad entries.** `@inherit` in the defaults layer, `@unknown`, and a repeated entry each fail with the layer named.
- **Profiles.** A profile's `["@inherit", "x.md"]` extends the plain value.
- **Root REVIEW.md.** A root file joins `Stable()` after the standards and before the lenses, in every reviewer.
- **Nested selection.**
  - A task touching `internal/a/x.go` gets `internal/REVIEW.md` and `internal/a/REVIEW.md`, root to deepest, and not
    `internal/b/REVIEW.md`.
  - A deleted file and the old path of a rename select their folders' files.
  - The handoff review selects by the phase's changed files.
  - The final review selects by the whole change.
- **Base, not worktree.** The worker edits `internal/a/REVIEW.md` in its turn, and the task review still gets the base
  text. After a base sync to a tip that changed the root file, the final review gets the new text.
- **Cap.** Selected files over 24 KiB put a file list and the `rules.md` path in `.Rules`, and `rules.md` holds every
  body.
- **Override guard.** A custom final reviewer template without `.Rules` fails at load when the base holds a nested
  `REVIEW.md`, and loads when it holds none.
- **Init and lint.** `init` writes `REVIEW.md` and skips an existing one. `docs lint` reports no root-doc finding for
  it, and none for a nested `REVIEW.md` under `docs/`.
- **Command.** `good-vibes standards internal/orchestrate/turn.go` lists sources with origins in order. `--rev`,
  `--full`, and `--write` (with and without `--force`) behave as described.
- Standard checks: `go test ./...`, `golangci-lint run ./...`, `good-vibes docs lint`.

## Risks

- **Every review changes on upgrade.** Fresh installs and users without `review_context` get the built-in standards.
  Reviews may find more, and runs may take more rounds. `good-vibes standards` shows the change, and
  `review_context = []` restores the old prompts.
- **The built-in copy drifts from the skill it came from.** This repo's user config names the skill file, which replaces
  the default, so this repo keeps today's text until someone switches to `@default`. The two can drift apart. The
  closeout should say which one this repo uses.
- **Prompt growth.** Standards plus several nested files add tokens to every reviewer. The 24 KiB cap and the 200-line
  warning bound it, and a stable prefix caches once `converge-review-loop` lands.
- **`@inherit` surprises.** A layer that forgets `@inherit` replaces silently, as lists do today. `config show --origin`
  and `good-vibes standards` show the resolved list.
- **Base reads fail.** A missing base commit or a git error stops the run at prompt load with the git error, as a
  missing context file does today.

## TODO

### Phase 1: Ship the built-in standards and extend the stack

Complexity: medium (adds a package and a merge rule that resolves one list across config layers with per-entry origins,
and rewires the four reviewer prompts without changing the fresh-turn rule)

Risk: medium (every reviewer prompt changes for every user; prompt goldens and config tests cover the stack, but review
quality is only seen in real runs)

- [x] Ship the built-in standards: add `internal/review` with `Source`, `Stack`, `Builtin`, and the standards-only part
      of `Load` and `Stable`, embed `templates/files/review/standards.md` adapted from the coding-standards skill body,
      make the default `review_context = ["@default"]`, and build `prompts.context` from `Stack.Stable()` plus review
      lenses in place of `loadReviewContext`. Update the prompt goldens for task, phase, handoff, and final reviewers.
      Rewrite the "Reviewer standards and prompts" prose in `internal/config/defaults.toml` and the "Reviewer prompts"
      section of `docs/concepts/orchestrated-runs.md`. Add **Review standards** to `GLOSSARY.md`. Amend
      `ARCHITECTURE.md`: under Lenses, show that reviewers get the review standards stack, then lens guidance.
- [x] Extend instead of replace: resolve `@inherit` in `config.merge` for `implement.review_context` and profile
      `review_context`, add `Loaded.ListOrigins` and print per-entry origins in `config show --origin`, and validate
      `@inherit` in the lowest layer, unknown `@` entries, and repeats. Replace the "A project-level `review_context`
      replaces the user-level list" paragraph in `internal/config/defaults.toml` with the `@inherit` rule and examples.

### Phase 2: Read root and nested REVIEW.md files from the base

Complexity: medium (selection differs per review scope, reads go through the base tree and must follow the base sync,
and the rules must reach resumed turns while the standards stay fresh-only)

Risk: medium (a wrong selection or a worktree read silently changes what reviewers apply; fixture repos with nested
files and a base sync cover it, but real runs show the review effect)

- [x] Read `REVIEW.md` files at the run's base: list and read them in `review.Load` with `gitx` (cache per base commit),
      add the root file to `Stable()`, add `Scoped(paths)`, write the selected files to `rules.md` in each packet,
      render them as `.Rules` on every task, phase, handoff, and final reviewer turn (inline under 24 KiB, otherwise a
      list and the file path), extend the override guard to `.Rules`, and warn on a file over 200 lines. Describe
      `REVIEW.md` selection and the base rule in "Reviewer prompts" in `docs/concepts/orchestrated-runs.md` and the
      template fields in `internal/config/defaults.toml`. Amend `ARCHITECTURE.md`: the Lenses flow gains root
      `REVIEW.md` in the stable block and nested files in the turn.
- [x] Scaffold and lint `REVIEW.md`: `init` writes a starter root `REVIEW.md` from `templates/files/review/REVIEW.md`
      when none exists, `review.md` joins `standardRootMetaFiles`, and the docs tree skips a nested `REVIEW.md`. Amend
      `README.md`: add `REVIEW.md` to the files `init` scaffolds for a new repo.

### Phase 3: Show the stack a review will apply

Complexity: low (one command over the `review` package, following the existing command and flag patterns)

Risk: low (read-only output plus one guarded file write, covered by CLI tests)

- [x] Add `good-vibes standards [path...]` with `--rev`, `--full`, `--write`, and `--force`: list each source in order
      with its origin, line count, and the path it matched, and write the built-in standards out on `--write`. Point to
      it from the "Reviewer standards and prompts" prose in `internal/config/defaults.toml` and from "Reviewer prompts"
      in `docs/concepts/orchestrated-runs.md`.

## Reviews

- [x] Phase 1 review: claude@claude-sonnet-5-5
- [x] Phase 2 review: claude@claude-sonnet-5-5
- [x] Final review: claude@claude-sonnet-5-5
