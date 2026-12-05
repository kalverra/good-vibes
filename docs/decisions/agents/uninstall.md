---
id: adr-uninstall
title: Remove good-vibes from a repo in one command
type: decision
summary: Add an uninstall command that removes repo-managed files by default, reports what it keeps, and supports `--all` to rip out all repo and user-level good-vibes state in one command.
area: agents
touched:
    - internal/cli
related:
    - agent-access
    - commands
    - docs-site
    - getting-started
closed: "2026-12-05"
---

# Remove good-vibes from a repo in one command

## Context

`init` writes about thirty paths: config files, high-level docs, nine skills, skill links, empty docs folders, and edits
to `AGENTS.md` and `.gitignore`. `skills remove` undoes the user-level stubs, but nothing undoes `init`. A teammate who
tries good-vibes and decides against it has to find each file by hand, and must guess which `AGENTS.md` and `.gitignore`
lines are good-vibes'.

People try a tool more readily when they know they can back out cleanly.

```mermaid
flowchart LR
  INIT[init] -->|writes ~30 paths, edits 2 files| REPO[repo]
  REPO -.->|no reverse| PERSON[person removes by hand]
```

## Goals and non-goals

**Why now:** the team release invites people to try it on real repos, and some will want to back out.

**Success looks like:**

- One command lists what it would remove and asks before removing it, or prints the list with a dry-run flag.
- By default it removes only repo-managed files: managed skills and skill links, the managed `AGENTS.md` block and
  `.gitignore` entries, any managed `CLAUDE.md` pointer, and the config files `init` wrote.
- It leaves anything a person wrote: filled-in high-level docs, docs with content, ADRs, and active changes. It names
  them so the person can decide.
- Passing `--all` also removes repo runtime state (unregistering stopped worktrees cleanly), user-level managed skill
  stubs, and user config and cache directories, then prints the one-line commands to uninstall the binary with Homebrew,
  Go, or `mise`.
- It refuses while a run is active.

**Non-goals:**

- Self-deleting the binary itself. Package managers own the binary, so `--all` prints the exact removal commands for
  Homebrew, Go, and `mise` instead.
- Rewriting git history.

## Decision

```mermaid
flowchart LR
  subgraph After
    UN[good-vibes uninstall]:::new --> PLAN[list: remove, keep, ask]
    PLAN -->|confirm| RM[remove repo managed files and blocks]
    PLAN -->|--all| ALL[also remove .good-vibes, user stubs, user config/cache + print binary commands]:::new
    PLAN --> KEEP[report person-written files kept]
  end
  classDef new stroke-width:3px
```

Add an uninstall command that removes repo-managed files by default, reports what it keeps, and supports `--all` to rip
out all repo and user-level good-vibes state in one command. A file counts as managed when its content still matches
what `init` or `update` would write. Managed blocks are removed by their markers.

**Why this way.** Matching content means a file someone edited is never deleted, without keeping a separate manifest
that can drift. A manifest written at init time would miss files that `update` added later. Keeping the default
repo-scoped prevents accidentally wiping user-level stubs or config when removing good-vibes from one project, while
`--all` gives someone who is done trying the tool a single clean exit ramp without self-deleting a package-managed
binary.

**Why `medium` complexity.** The default path inverts `init` and `update`, and `--all` coordinates across repo worktree
unregistration, user-level harness skill folders, and user config/cache directories.

**Why `high` risk.** It deletes files in a user's repo and, under `--all`, removes git worktrees, run history, and
user-level config/cache outside the repo. The confirm step, dry-run listing, active-run guard, and temp-dir fixture
tests bound and verify what gets removed.

## Overview

`good-vibes uninstall [--all] [--dry-run] [--yes]` inverts `init` and `update`. It classifies each path by comparing its
bytes with the rendered template, prints a remove/ask/keep plan, confirms once, asks once per edited path, then removes
files and links, strips managed blocks, drops dead ignore entries, and prunes folders it emptied. `--all` extends the
same plan past the repo.

```mermaid
flowchart LR
  subgraph Before
    INIT[init / update] -->|writes files, edits AGENTS.md and .gitignore| REPO[repo]
    REPO -.->|by hand, guessing which lines are good-vibes| OUT[person removes each path]
  end
  subgraph After
    UN[uninstall] --> PLAN[plan: remove / ask / keep]
    PLAN -->|confirm, or --yes| APPLY[remove files and links, strip blocks, drop ignore entries, prune]
    APPLY --> CLEAN[repo keeps only its own files]
    UN -->|--all| ALL[unregister worktrees, remove .good-vibes, user stubs, user config and cache]
    ALL --> HINT[print Homebrew, Go and mise removal commands]
  end
```

## Consequences

- **Easier:** trying good-vibes on a real repo. Backing out is one command with a preview, not a hand audit of thirty
  paths and two edited files.
- **Easier:** a clean exit. `--all` removes repo runtime state, user stubs, and user config/cache in one pass, and names
  the three package-manager commands instead of deleting a binary it does not own.
- **Easier:** trust in the delete. Byte equality with the rendered template is the only removal rule, so an edited file
  always becomes a question. A dry run, a single confirm, and a per-item question bound what can go wrong.
- **Easier:** no state to keep. There is no manifest to write, migrate, or lose, and `update`-added skills are still
  recognized because the comparison happens at uninstall time.
- **Easier:** help and reference agree. The uninstall prose lives in one `referenceLong` entry, so `--help` and
  `docs/reference/commands.md` cannot drift.
- **Harder:** every new path `init` learns to write needs a matching case in the plan. The round-trip test fails the
  moment they diverge, which is the point, but it turns each init change into a two-sided edit.
- **Harder:** any byte change makes a managed file "edited". A formatter that touches a starter doc or config turns a
  silent removal into a prompt, and `--yes` then keeps it.
- **Harder:** a scripted full removal cannot finish unattended. `--yes` keeps edited paths by design, so a repo with an
  edited `good-vibes.toml` or skill needs a second interactive run or a manual delete.
- **Revisit:** whether init and uninstall should share a package. Both live in `cli` today because the markers, ignore
  sections, and skill helpers are unexported there; the round-trip test is the only coupling.
- **Revisit:** the "a running run blocks uninstall" rule. It depends on a status string, so a crashed run blocks
  uninstall until someone resumes or stops it.

## Alternatives considered

- **A manifest written at init.** Rejected: it drifts. `update` adds skills later, a person can delete or edit it, and
  the record then describes a tree that no longer exists. Comparing bytes needs no state and cannot go stale.
- **Reverting the init commit.** Rejected: many repos never commit init on its own, and later commits touch the same
  files, so a revert would take unrelated work with it.
- **Deleting `.good-vibes/` by default.** Rejected: it holds run history and registered worktrees a person may still
  want. The default names it and points at `--all`; `--all` unregisters worktrees through git first so bookkeeping stays
  clean.
- **Deleting the binary.** Rejected: Homebrew and `mise` own the binary, and removing it behind their back leaves their
  metadata wrong. Printing the exact commands works for every install method.
- **A shared `setup` package for init and uninstall.** Rejected for now: cleaner long term, but it moves code this
  change does not need to move. The round-trip test guards the seam instead.
- **Treating an edited config as "keep" instead of "ask".** Rejected: `rumdl.toml` and `good-vibes.toml` can be edited
  and still be good-vibes-owned, so the person gets the choice rather than a policy.

## Implementation notes

- The design named `os.UserConfigDir()/good-vibes` as the user config folder. The binary actually reads the folder that
  holds `config.DefaultUserPath`, which is `~/.config/good-vibes` on macOS. Uninstall follows the binary, not the
  design.
- The plan signature changed shape. `planUninstall` is a method that takes `all`, and `planUserState` builds the
  user-level items, because those need the app's home, config, and cache seams. User-level items carry an absolute
  `Full` path so one apply loop covers repo and user state.
- Repo skills are compared by the managed body, ignoring the version stamp, matching `managed.Inspect`. A skill copied
  from a different release whose text is unchanged is therefore removed rather than asked about.
- Site files are checked against every embedded starter and a shared path is listed once, so
  `.github/workflows/docs.yml` is removed regardless of which starter wrote it.
- `pruneUninstallDirs` prunes every empty ancestor of a removed path, not only the changes, docs, and skill folders.
  Nested starter folders such as `layouts/_default/_markup` and `.github/workflows` disappear with the files.
- Block stripping cannot tell the blank line init added before the block from a blank line the person wrote at the end
  of their file. A person `AGENTS.md` or `CLAUDE.md` that ended in an extra blank line comes back one line shorter.
- `CLAUDE.md` has no init heading, so a block-only `CLAUDE.md` is removed while one with any other text is kept. A file
  with a single marker is reported in the plan and left untouched; the rest of the plan still applies.
- Ignore entries are re-checked for existence at apply time as well as plan time, so the "path is gone" rule holds even
  when another planned removal changed the tree. An entry that still covers a kept path, such as `.good-vibes/`, stays.
- The generated commands table has one `commands` region in this repo, not the `commands-setup` name the design used.
  `good-vibes docs generate` refreshes it from the command tree.
- `--all` must run outside a git repo too. It skips the repo plan there and cleans only user state; the active-run guard
  still runs first.
- Temp-dir tests inject `App.UserConfigDir` and `App.UserCacheDir`, so no test reads or writes the real user folders.

## Follow-ups

- **Share the init writers with uninstall.** Move the rendering that `initWriter` and the uninstall plan both need into
  one package so a new init path cannot compile without a matching plan case, instead of relying on the round-trip test
  to fail.
- **Detect dead runs.** A crashed run keeps status `running` and blocks uninstall. Add a liveness or heartbeat check (or
  a `--force` escape that names the run) so a person is not stuck.
- **A non-interactive way to drop edited paths.** `--yes` keeps them by design, which leaves a scripted full removal
  half-done. Add an explicit flag, such as `--edited=remove`, for callers who have reviewed the dry run.
- **Share the block heading literals.** `# Agents` is hardcoded at the uninstall call site and `CLAUDE.md` has no
  heading. Export both from the same place `mergeAgentsBlock` uses when the `adopt-existing-repo` change lands its
  `CLAUDE.md` pointer.
- **Confirm the trial folder location.** Once `trial-mode` lands, check whether its folder sits under `.good-vibes/`. If
  it lives elsewhere, add it to the keep list and make sure its ignore entry is not dropped while the folder exists.

## Docs checked

- docs/guides/docs-site.md — still true: the only change in `internal/cli/init.go` is the new `stripManagedBlock`
  helper, which only `uninstall` calls. `init --site`, the starter files, the ignore entries, and the `--force` skip
  behavior are unchanged. The guide's "never rewrites them" line is about `update`, and uninstall does not change it.
  The `uninstall` command is documented in `docs/reference/commands.md`, so the guide does not need to repeat it.
  (docs:claude@claude-sonnet-5-5)
