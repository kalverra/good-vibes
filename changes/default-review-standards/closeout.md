# Close-out

## Overview

The built-in standards become the base of a stack that each config layer can replace or extend. The repo's own
`REVIEW.md` files sit on top, read from the run base, and the `standards` command exposes the result.

```mermaid
flowchart LR
  BASE[run base commit] --> LOAD[review.Load]
  WT[worker worktree] -.->|"never read for rules"| LOAD
  subgraph STACK["Standards stack, resolved once per run"]
    B["built-in standards<br/>@default, embedded"] --> U["user config<br/>replace or @inherit"]
    U --> P["project config<br/>replace or @inherit"]
    P --> R["root REVIEW.md"]
    R --> N["nested REVIEW.md<br/>touched folders only"]
  end
  LOAD --> STACK
  STACK --> V["task, phase, handoff,<br/>final reviewer"]
  CMD["good-vibes standards"] -.->|"prints the stack, --full, --rev, --write"| STACK
  INIT["init"] -.->|"starter root REVIEW.md"| R
```

The stable part of the stack (standards plus root file) goes in the reviewer's system text; the nested files go in
`.Rules` on every turn, selected by the paths each review scope touches.

## Consequences

- **Easier:** A fresh install gets usable review standards with no config file to copy and no machine-specific setup.
- **Easier:** A config layer extends the layer below with `@inherit` instead of copying its list; `[]` still turns the
  standards off.
- **Easier:** A repo keeps review rules beside its code. Root rules apply everywhere; a nested file reaches only reviews
  whose diff touches that folder.
- **Easier:** `good-vibes standards` shows the resolved stack, each source's origin, and its line count, and `--write`
  copies the built-in text out for editing. `init` scaffolds a starter `REVIEW.md`, and `uninstall` removes it when
  unedited.
- **Easier:** Rules are read at the run base, so a worker cannot weaken its own review by editing `REVIEW.md` in the
  worktree. An added `REVIEW.md` shows in the diff and takes effect after it lands.
- **Harder:** Every fresh install and every user without `review_context` now reviews against the built-in standards.
  Reviews may find more and runs may take more rounds; `review_context = []` restores the old prompts.
- **Harder:** A custom `reviewer`, `handoff_reviewer`, or final template must render `.Context` when standards or a root
  `REVIEW.md` are set, and `.Rules` when the base holds a nested file. A template that omits `.Context` now fails at
  start on a fresh install.
- **Harder:** Reviewer prompts grow by the standards, the root file, and every matching nested file. The 24 KiB inline
  cap and the 200-line warning bound the cost but do not remove it.
- **Harder:** A run now reads `REVIEW.md` through git, so a missing base commit or a git error stops prompt loading, as a
  missing context file did.
- **Revisit:** This repo's user config still names the coding-standards skill file, which replaces the built-in
  standards. This repo keeps the older text until someone switches to `@default`, and the two copies can drift.

## Alternatives considered

- **A separate `review_context_add` key.** Two keys for one list are harder to read, and the order between them becomes a
  second rule. `@inherit` keeps one ordered list.
- **A per-layer `mode = "replace" | "extend"` table.** The merge works on flat keys, so this needs the same special case
  as `@inherit` with more syntax.
- **Accumulating every config list across layers.** That would change every list for every user; only `review_context`
  inherits.
- **Putting review rules in `AGENTS.md`.** It mixes review-only rules into instructions every agent reads. `REVIEW.md`
  is the name other review tools already read.
- **Sending every nested file to every review.** It wastes context on rules for code the diff never touched; `Scoped`
  selects by changed paths instead.
- **Reading `REVIEW.md` from the worktree.** That would let a worker edit the rules that judge its own work, so the run
  reads its base.
- **Making a file path the config default.** That needs a file on every machine, which is the problem this change
  removes. The standards ship in the binary.
- **A `config` or `docs` subcommand for inspection.** `config show` prints settings, and `docs` owns living docs. The
  command ships in the `setup` group so the generated reference can list it.

## Implementation notes

- The `standards` command carries the `setup` help group, though the design called for a top-level command with no
  group. Without a group the command generator omits it from `docs/reference/commands.md`.
- `rules.md` and `.Rules` hold nested files only. The root `REVIEW.md` is already in the stable `.Context`, so repeating
  it would duplicate it on fresh turns.
- `review.Load` reads through `FilesAt(rev).ReadFile` rather than `Repo.FileAt`: `FilesAt` handles a project subfolder
  and returns project-relative paths. Staged diffs and changed-path lists pass `--relative` for the same reason.
- A base sync keeps the standards files read at start and rereads only the repo files through `Stack.AtRev`. A
  configured standards file deleted mid-run no longer changes the final prompt or stops the review.
- A profile's `@inherit` expands when the profile overlays the plain list, not during the base merge, so it sees a plain
  value set in the same or a higher file.
- `--write` takes no paths and `--force` requires `--write`; the design named neither combination.
- `standards` reads the merged config's `implement.profile` and has no `--profile` flag, so a profile's stack needs
  `--set implement.profile=<name>`. It reads `REVIEW.md` from a revision, so an uncommitted edit is invisible until
  committed.
- The docs tree and the root-doc exemption match `REVIEW.md` by exact name. A differently cased file is treated as an
  ordinary doc.
- A run saved before this change has a nil `ReviewContext` and resumes without standards, matching the old behavior. The
  built-in default applies to new runs.
- The git budget moved from 65 to 66 calls for the `ls-tree` a run now needs to find `REVIEW.md` at its base.
- The prompt template tests are the rendered-text contract; the repo has no reviewer-prompt golden files.

## Follow-ups

- **Decide this repo's standards source.** Switch the user config to `@default`, or reconcile the coding-standards
  skill file with the embedded copy, so the two texts stop drifting.
- **Add `--profile` to `standards`.** A named profile's stack should be inspectable without `--set
  implement.profile=<name>`.
- **Route lens guidance through `review.ResolvePath`.** `lens.go` still carries its own `~/` expansion; one resolver
  would remove the last path-rule drift.
- **Shorten the repo-file origin in reports.** `Source.Origin` carries the full base revision, while the `standards`
  header already shows a short hash.
- **Handle pre-change resumes.** Decide whether a run saved with a nil `ReviewContext` should default to `@default` on
  resume, or whether only new runs get the built-in text.
- **Preview uncommitted rules.** `standards` reads commits only, so an uncommitted `REVIEW.md` edit is invisible. Add a
  working-tree mode or document the gap.
