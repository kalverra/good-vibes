# Design: Remove good-vibes from a repo in one command

## Context

`init` and `update` live in `internal/cli/init.go` and `internal/cli/migrate.go`. They write through `initWriter`, which
renders embedded templates from `internal/templates` and writes with `fsx`. There is no record of what they wrote: each
run decides from the loaded config and the embedded templates.

What `init` writes, and where each answer comes from:

| Path | Source of truth |
| --- | --- |
| `good-vibes.toml`, `rumdl.toml` | `templates.TemplateConfig`, `templates.TemplateRumdl` |
| `ARCHITECTURE.md`, `GLOSSARY.md` | `cfg.Docs.HighLevel[name]` path and template, rendered with `templates.Data` |
| `AGENTS.md` block | `agentsBlockBegin` / `agentsBlockEnd` around `templates.TemplateAgents` |
| `.gitignore` sections | `gitignoreSections` plus a site starter's `Ignore` under `# build output` |
| `.agents/skills/gv-*/SKILL.md` | `templates.SkillNames()`, `SkillFile`, `SkillName` |
| `.claude/skills/gv-*` | relative symlink to `.agents/skills/gv-*`, or a copied `SKILL.md` when symlinks fail |
| site starter files | `templates.SiteFiles(name)` and `SiteContent(name, file, project)` |
| `.gitkeep` in changes, docs, and each doc type dir | `keepDir`, content `"\n"`, dirs from `cfg.ChangesDir`, `cfg.DocsDir`, `cfg.Docs.Types` |

```mermaid
flowchart LR
  CFG[config.Load: layout and high-level docs] --> INIT[initWriter]
  TPL[templates: config, rumdl, agents, skills, sites] --> INIT
  INIT --> FSX[fsx writes]
  FSX --> REPO[repo files]
  STORE[orchestrate.Store: .good-vibes/runs] -.->|not touched by init| REPO
```

Constraints the design keeps:

- `cli` parses, calls, and prints. Uninstall sits beside `init` in `cli` because the markers, ignore sections, and skill
  helpers it inverts are unexported there. Moving init into its own package is out of scope.
- `orchestrate.Store.List()` reads every run; a `Running` status is the only "run is active" signal. There is no process
  liveness check, so a crashed run still reads as running.
- `.good-vibes/` holds run folders and git worktrees registered with git. Deleting it by hand breaks `git worktree`
  bookkeeping.
- The commands table in `docs/reference/commands.md` is a generated region (`commands-setup`), refreshed by
  `good-vibes docs generate` from the registered commands.

## Approach

### Shape

One command, `good-vibes uninstall [--all] [--dry-run] [--yes]`, in a new `internal/cli/uninstall.go`. It works in two
steps: build a plan with no writes, then apply it. By default it plans only repo-level cleanup; `--all` adds repo
runtime state (`.good-vibes/`), user-level managed skill stubs, and user config/cache directories, and prints the binary
removal commands at the end.

```mermaid
flowchart TD
  CMD[uninstall] --> GUARD{any run Running?}
  GUARD -->|yes| REFUSE[error: names slug and run, points at status]
  GUARD -->|no| PLAN[planUninstall: read only]
  PLAN --> PRINT[print remove, ask, keep]
  PRINT --> DRY{--dry-run?}
  DRY -->|yes| EXIT0[exit 0, nothing written]
  DRY -->|no| TTY{canAsk?}
  TTY -->|no and no --yes| REFUSE2[error: pass --yes or --dry-run]
  TTY -->|yes| CONFIRM[ask once for the remove list]
  TTY -->|no, --yes| APPLY
  CONFIRM -->|no| EXIT1[nothing written]
  CONFIRM -->|yes| EDITED[ask once per edited item]
  EDITED --> APPLY[applyUninstall]
  APPLY --> PRUNE[prune empty dirs]
  PRUNE --> REPORT[removed / kept lines, then: review with git status]
```

The plan is built from the loaded config before anything is deleted, so a custom `changes_dir`, docs layout, or
high-level doc path is honored even though `good-vibes.toml` itself may be removed.

### Plan types

```go
type uninstallAction int

const (
	actionRemove  uninstallAction = iota // matches what init or update writes
	actionAsk                            // good-vibes path, edited content
	actionKeep                           // person-written or runtime state
)

type uninstallItem struct {
	Path   string          // repo-relative, slash form
	Kind   string          // file, dir, link, block, ignore
	Action uninstallAction
	Reason string          // "matches embedded", "edited", "has 12 ADRs", ...
}

type uninstallPlan struct{ Items []uninstallItem }

func (c *command) planUninstall(dir string, cfg config.Config, all bool) (uninstallPlan, error)
func applyUninstall(out io.Writer, dir string, items []uninstallItem) error
```

### Classification

A file is managed when its bytes equal what `init` or `update` would write today. No manifest.

```mermaid
flowchart TD
  P[path init can write] --> EX{exists?}
  EX -->|no| SKIP[not listed]
  EX -->|yes| MATCH{bytes equal rendered template?}
  MATCH -->|yes| RM[remove]
  MATCH -->|no| OWN{whose file is it?}
  OWN -->|config, rumdl, skill| ASK[ask: edited]
  OWN -->|high-level doc, site file| KEEP[keep: person-written]
```

- **Config files.** `good-vibes.toml` and `rumdl.toml` are removed on a byte match, asked about when edited. An edited
  `rumdl.toml` may serve the project outside good-vibes, so it is never removed without a yes.
- **High-level docs.** Each configured doc is removed only when it equals its rendered template. A filled-in doc is
  kept.
- **Skills.** `.agents/skills/gv-<name>/` is removed when it holds only `SKILL.md` and that file equals the embedded
  skill. A stale skill from an older release, or a folder with extra files, is asked about. A bare legacy
  `.agents/skills/<step>/` whose front matter names that step (`skillFrontMatterName`) is asked about too.
- **Skill links.** `.claude/skills/gv-<name>` is removed when it is a symlink whose target resolves to
  `.agents/skills/gv-<name>` (even if the target is already gone), or a copied folder whose `SKILL.md` matches. A
  directory-level `.claude/skills` symlink into `.agents/skills` is kept and named, since a person made it.
- **Site files.** Every embedded starter is checked; a file is removed when it equals `SiteContent` for that starter and
  the repo's folder name.
- **Folders.** A `.gitkeep` holding `"\n"` in the changes dir, docs dir, or a doc type dir is removed. After apply, each
  of those dirs and `.agents/skills`, `.agents`, `.claude/skills`, and `.claude` is pruned only when empty, using the
  same rule as `pruneEmptyDir`.
- **Kept and named.** Active change folders, docs with content (counted per dir, ADRs included), filled-in high-level
  docs, `.good-vibes/`, and `good-vibes.local.toml`.

### Managed blocks

Blocks are handled by marker, not by file name. Uninstall scans a short list,
`managedBlockFiles = {"AGENTS.md", "CLAUDE.md"}`, for `<!-- good-vibes:begin -->` and `<!-- good-vibes:end -->`. That
covers the `CLAUDE.md` pointer the sibling change `adopt-existing-repo` adds without depending on it, as long as it uses
the same markers.

```go
// stripManagedBlock removes the block between the markers and the blank
// line init put before it. It reports whether the rest of the file is empty
// or only the heading init wrote, so the caller can remove the file.
func stripManagedBlock(content, heading string) (rest string, empty bool, err error)
```

```mermaid
stateDiagram-v2
  [*] --> scan
  scan --> none: no markers
  scan --> incomplete: one marker only
  scan --> whole: both markers
  none --> [*]: not listed
  incomplete --> keep: report, same error text as mergeAgentsBlock
  whole --> strip
  strip --> removeFile: rest is empty or the init heading
  strip --> rewrite: rest has person text
```

`AGENTS.md` created by `init` is `# Agents` plus the block, so it is removed whole. One with hand-written rules keeps
them byte for byte, minus the block and the one blank line `appendAgentsBlock` added.

### Ignore entries

Uninstall removes an entry from a good-vibes section (`gitignoreSections`, and a site's `# build output` entries) only
when the path it covers does not exist after apply. An entry that still covers a kept path stays, so `.good-vibes/`,
`good-vibes.local.toml`, and `.rumdl_cache/` never turn into untracked noise. A section header line goes when every
entry under it is gone, along with the blank line before it. An empty `.gitignore` left behind is removed.

```mermaid
flowchart LR
  E[good-vibes ignore entry] --> X{path exists after apply?}
  X -->|yes| STAY[keep line, report: still covers .good-vibes/]
  X -->|no| DROP[drop line]
  DROP --> H{header has no entries left?}
  H -->|yes| DROPH[drop header and its blank line]
```

### Runtime state, trial folders, and `--all`

By default, `.good-vibes/` is kept. It holds run history and git worktrees, and removing those safely needs
`git worktree remove` per run. Default uninstall names `.good-vibes/` and prints the cleanup hint (including `--all`).
`good-vibes.local.toml` is a person's private config, so default uninstall keeps it. A trial folder from the sibling
change `trial-mode` is private and untracked; it is person-written, so it is kept and named. If it lives under
`.good-vibes/`, the rule above covers it. If it lives elsewhere behind its own ignore entry, the "entry stays while its
path exists" rule keeps it hidden from git.

When `--all` is passed:

- **Repo runtime state.** Inside a repo, `.good-vibes/` moves from keep to remove. Before deleting `.good-vibes/`, apply
  unregisters each stopped worktree under `.good-vibes/worktrees/` via `gitx` (followed by `git worktree prune`) so
  git's worktree bookkeeping stays clean. Because `.good-vibes/` is gone after apply, its `.gitignore` entry is dropped
  too: the plan already knows the folder is slated for removal, so the entry is listed as remove rather than kept.
- **User-level skill stubs.** Every harness folder in `userSkillDirs` that exists is scanned with the same managed
  marker rule as `skills remove`. Managed `gv-*` and legacy `good-vibes-*` stubs are removed and empty folders pruned;
  foreign files are kept and reported.
- **User config and cache.** The user config directory (the folder holding `config.DefaultUserPath`) and user cache
  directory (`os.UserCacheDir()/good-vibes`) are listed in the plan and removed when present. Tests inject both through
  `App.UserConfigDir` and `App.UserCacheDir` so no test touches the real user folders.
- **Outside a repo.** `good-vibes uninstall --all` still works outside a git repo: it skips the repo plan and cleans
  user-level stubs, config, and cache.
- **Binary removal hints.** After apply (or in `--dry-run` output), `--all` prints the one-line commands to remove the
  binary for Homebrew (`brew uninstall good-vibes`), Go (`rm "$(command -v good-vibes)"`), and `mise`
  (`mise uninstall ...`).

### Active runs

Before planning, uninstall reads `orchestrate.NewStore(dir).List()` and refuses when any run has status `Running`. The
error names each slug and run id and points at `good-vibes status <slug>`. Stopped runs do not block; their worktrees
sit inside the kept `.good-vibes/`, and the keep list names them.

### Apply

Apply walks the plan in order: files and folders, links, blocks, ignore entries, then prune. It stops at the first error
and prints what it did. The plan is rebuilt from disk on every run, so a rerun finishes the job. Uninstall never stages,
commits, or touches git.

```mermaid
sequenceDiagram
  participant P as person
  participant C as cli uninstall
  participant S as orchestrate.Store
  participant FS as repo files
  P->>C: good-vibes uninstall
  C->>S: List()
  S-->>C: runs, none Running
  C->>FS: read and classify (no writes)
  C-->>P: remove / ask / keep list
  P->>C: yes, and per edited item
  C->>FS: remove files, strip blocks, drop ignore lines, prune
  C-->>P: removed and kept lines, review with git status
```

### Rejected

- **A manifest written at init.** It drifts: `update` adds skills later, and a person can delete it. Matching content
  needs no state.
- **Reverting the init commit.** Many repos never commit init on its own, and later commits edit the same files.
- **Deleting `.good-vibes/` by default.** Removing it without `--all` would drop run history a person may still want.
  Under `--all`, worktrees are unregistered through git before the folder is removed so git bookkeeping stays clean.
- **Self-deleting the binary.** Deleting a binary managed by Homebrew or `mise` leaves package-manager metadata broken;
  printing the exact removal commands under `--all` is safer and works across every install method.
- **A new setup package for init and uninstall.** Cleaner long term, but it moves code this change does not need to
  move. The round-trip test guards drift instead.

## Verification

Run `go test ./...`, `golangci-lint run`, `rumdl check .`, and `good-vibes check uninstall`. Behavior checks, as tests
on temp repos through the `App` seam with an injected `Ask`:

- **Round trip.** `init --harness claude` in an empty git repo, then `uninstall --yes`: only `.git/` remains. Repeat
  with `--site hugo` and `--site mkdocs`. This is the guard against init and uninstall drifting apart.
- **Round trip after update.** `init`, then `update --harness claude`, then `uninstall --yes`: same empty result.
- **Existing repo.** A repo with its own `AGENTS.md` rules, `.gitignore` lines, and `README.md`: after init and
  uninstall, those files are byte-identical to before.
- **Dry run.** `--dry-run` prints the three lists and leaves every file and mtime unchanged.
- **Person-written content.** A filled `ARCHITECTURE.md`, an ADR in `docs/decisions/`, and an active change folder are
  kept and named; their dirs and `.gitkeep` siblings stay.
- **Edited files.** An edited `good-vibes.toml` and an edited skill are asked about; a no keeps them, a yes removes
  them; `--yes` alone keeps them.
- **Blocks.** `CLAUDE.md` with person text and a block keeps the text; a `CLAUDE.md` that is only the block is removed;
  a file with one marker is kept and reported, and the rest of the plan still applies.
- **Links.** Symlinked and copied `.claude/skills/gv-*` are removed; a foreign `.claude/skills/other` and
  `.claude/settings.json` keep `.claude/` alive; a directory-level `.claude/skills` link is kept and named.
- **Ignore.** With `.good-vibes/` present, its section stays; with it absent, the section and its blank line go.
- **Active run.** A `Running` run in the store makes uninstall exit non-zero with nothing written; a stopped run does
  not block and is named.
- **No terminal.** Without a TTY and without `--yes`, uninstall prints the plan and exits non-zero with nothing written.
- **Rerun.** A second `uninstall` on a cleaned repo prints "nothing to remove" and exits 0.
- **Custom layout.** A config with a moved `changes_dir` and doc type dirs removes `.gitkeep` from the configured paths.
- **Full uninstall (`--all`).** With `--all --yes`, stopped worktrees under `.good-vibes/worktrees/` are unregistered
  (`git worktree list` shows only the main tree), `.good-vibes/` and its `.gitignore` entry are gone, managed user stubs
  under temp `HOME` are removed while foreign stubs stay, user config and cache dirs are removed, and the binary removal
  commands for Homebrew, Go, and `mise` are printed. Running `--all` outside a git repo cleans user-level state without
  error.

## Risks

- **Deleting a person's file.** Only byte-equal files are removed without a question, and the confirm, dry run, and git
  make any mistake recoverable. Fixture tests pin each class.
- **Drift with init.** A new file `init` learns to write would be left behind. The round-trip test fails the moment that
  happens.
- **Marker misuse.** A doc that quotes the markers outside a code block could be cut. `mergeAgentsBlock` has the same
  exposure today, and only two files are scanned.
- **Stale `Running` run.** A crashed run blocks uninstall until it is resumed or stopped. The error says which run and
  how to see it.
- **Sibling changes.** If `adopt-existing-repo` uses different markers for `CLAUDE.md`, or `trial-mode` puts its folder
  outside an ignore entry, those paths need one line here. The block and ignore rules are generic, so the fix is a list
  entry, not new logic.

## TODO

### Phase 1: Plan and dry run

Complexity: medium (inverts every init writer and its config-driven paths, and must read the run store without crossing
package boundaries)

Risk: low (read only; the plan is unit tested against init output and nothing is written)

- [x] Add `good-vibes uninstall --dry-run` in `internal/cli/uninstall.go`: refuse when any run is `Running`, build the
      remove, ask, and keep lists for config files, high-level docs, skills, skill links, site files, `.gitkeep`
      folders, managed blocks in `AGENTS.md` and `CLAUDE.md`, and ignore entries, and print them; test each class
      against a repo written by `init`, `update`, and `--site`. Run `good-vibes docs generate` for the `commands-setup`
      table and add an `uninstall` paragraph to `docs/reference/commands.md` covering what counts as managed and the
      active-run refusal.

### Phase 2: Remove managed files

Complexity: medium (ordered deletes, symlink resolution, and empty-dir pruning across several roots)

Risk: high (deletes files in a user's repo; mitigated by byte matching and round-trip fixtures)

- [x] Apply the plan for files, skill folders, skill links, site files, and `.gitkeep` folders, then prune empty dirs;
  confirm once through `canAsk`/`ask`, ask once per edited item, take `--yes` for non-interactive use, and refuse
  without a TTY or `--yes`; test round trips for `init --harness claude` with and without `--site`, the edited-file
  answers, kept person content, foreign `.claude` files, and the rerun.

### Phase 3: Strip blocks and ignore entries

Complexity: medium (text surgery that must keep every byte outside the block and reason about which ignore lines still
cover kept paths)

Risk: medium (rewrites `AGENTS.md`, `CLAUDE.md`, and `.gitignore`; byte-equality tests catch damage)

- [x] Add `stripManagedBlock` beside `mergeAgentsBlock` and apply it to `AGENTS.md` and `CLAUDE.md`, removing a file
      left empty or with only its init heading and keeping one with a single marker; drop good-vibes ignore entries
      whose path is gone, their headers, and an empty `.gitignore`; test byte-identical round trips on a repo with its
      own `AGENTS.md`, `CLAUDE.md`, and `.gitignore`, and the `.good-vibes/` kept case.
- [x] Docs: add a "Remove good-vibes" section to `docs/guides/getting-started.md` after "Update an existing repo", and
      finish the `uninstall` paragraph in `docs/reference/commands.md` with blocks, ignore entries, runtime state, and
      trial folders; link it from the `skills remove` text in `docs/guides/agent-access.md`.

### Phase 4: Full uninstall with `--all`

Complexity: medium (coordinates git worktree unregistration via `gitx`, user-level harness stub removal, user config and
cache cleanup, and running outside a git repo)

Risk: high (deletes `.good-vibes/` worktrees, run history, and user-level config/cache outside the repo; guarded by
active-run refusal, dry-run preview, confirmation, and temp-dir fixture tests)

- [x] Add `--all` to `good-vibes uninstall`: extend the plan and apply steps to unregister stopped worktrees under
      `.good-vibes/worktrees/` and remove `.good-vibes/`, remove managed user-level skill stubs across harness folders
      (keeping foreign files), remove user config and cache directories, allow `--all` outside a git repo, and print the
      Homebrew, Go, and `mise` binary removal commands; test `--all` with `--dry-run`, stopped worktrees, user stubs,
      user config/cache, and outside-repo runs, and document `--all` in `docs/reference/commands.md` and
      `docs/guides/getting-started.md`.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
