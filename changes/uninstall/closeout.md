# Close-out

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
  holds `config.DefaultUserPath`, which is `~/.config/good-vibes` on macOS. Uninstall follows the binary, not the design.
- The plan signature changed shape. `planUninstall` is a method that takes `all`, and `planUserState` builds the
  user-level items, because those need the app's home, config, and cache seams. User-level items carry an absolute
  `Full` path so one apply loop covers repo and user state.
- Repo skills are compared by the managed body, ignoring the version stamp, matching `managed.Inspect`. A skill copied
  from a different release whose text is unchanged is therefore removed rather than asked about.
- Site files are checked against every embedded starter and a shared path is listed once, so `.github/workflows/docs.yml`
  is removed regardless of which starter wrote it.
- `pruneUninstallDirs` prunes every empty ancestor of a removed path, not only the changes, docs, and skill folders.
  Nested starter folders such as `layouts/_default/_markup` and `.github/workflows` disappear with the files.
- Block stripping cannot tell the blank line init added before the block from a blank line the person wrote at the end of
  their file. A person `AGENTS.md` or `CLAUDE.md` that ended in an extra blank line comes back one line shorter.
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
