---
id: adr-default-review-standards
title: Ship default review standards and read REVIEW.md files
type: decision
summary: Ship coding standards in the binary as every reviewer's default, let a user or project replace or extend them, and add the repo's root and nested REVIEW.md rules on top.
area: review
touched:
    - ARCHITECTURE.md
    - GLOSSARY.md
    - README.md
    - internal/cli
    - internal/config
    - internal/docs
    - internal/gitx
    - internal/orchestrate
    - internal/orchestrate/prompts
    - internal/review
    - internal/templates
    - internal/templates/files/review
related:
    - architecture
    - commands
    - config
    - configuration
    - docs-site
    - getting-started
    - glossary
    - living-docs
    - orchestrated-runs
    - run-state
closed: "2026-12-07"
---

# Ship default review standards and read REVIEW.md files

## Context

A reviewer gets standards only when someone configures `implement.review_context`, which is empty by default. A fresh
install sends reviewers no rules at all, only the category order in the prompt. This repo's reviews are good because one
person's user config points at a coding-standards file in a separate skills repo. A teammate, CI, or a new machine
without that file gets weaker reviews, and nothing tells them so.

The `hold-blocked-turns` run (2026-12-05) also showed the setup failing silently. Six of its nine final rounds ran
without the standards, because the slim resume prompt drops them. `converge-review-loop` fixes that case. But the
standards still live outside the product, so good-vibes can't ship, test, or improve its own review quality.

The layering is also awkward. A project's `review_context` replaces the user's list instead of adding to it, so a
project that wants one extra rule must copy the user's whole file.

A repo also has no place for its own review rules: what counts as severe here, what to skip, what to always check. Other
review tools already read a root `REVIEW.md` for this
([Claude Code Review](https://code.claude.com/docs/en/code-review-customize),
[Qodo](https://docs.qodo.ai/governance/use-review-md), [Kilo](https://kilo.ai/docs/automate/code-reviews/overview)).
Large repos need rules that apply to one part of the tree, such as "every query here filters by tenant" for one package.
They put those in nested files beside the code, the way `AGENTS.md` nests. The `review-and-security-docs` proposal
planned a root `REVIEW.md`. This change takes over that half, adds nested files, and leaves that proposal with
`SECURITY.md`.

```mermaid
flowchart LR
  NONE[fresh install] -->|nothing| R[reviewer]
  USER[user config: path to an outside file] -->|review_context| R
  PROJ[project review_context] -.->|replaces the user's list| USER
  REPO[repo's own review rules] -.->|no home| R
```

## Goals and non-goals

Goals:

- With no config, every reviewer (task, phase, handoff, final) applies a built-in coding-standards document.
- A user can replace or extend the default once, for every project. A project can replace or extend whatever it
  inherits.
- A root `REVIEW.md` adds repo-wide rules to every review, on top of the standards.
- A `REVIEW.md` in a subfolder adds rules for the files under that folder. A reviewer gets it only when the diff it
  reviews touches that folder.
- A worker can't weaken the review it is under: a run reads every `REVIEW.md` from its base, not from its own worktree.
- One command prints what a review will apply, for a given set of paths, and where each part came from. It can also
  write the built-in standards out as a file to edit.
- `init` scaffolds a short starter root `REVIEW.md`.

Non-goals:

- `SECURITY.md` and the security model. `review-and-security-docs` keeps that.
- Suggesting `REVIEW.md` rules from review history. `review-doc-suggestions` does that, and now depends on this change.
- Changing the verdict format or the category order.
- Standards for the worker. Workers keep following the design.

## Decision

Ship a coding-standards document in the binary, based on the one this repo's reviews use today. Make it the base of a
**review standards** stack that each config layer can replace or extend. Stack the repo's `REVIEW.md` rules on top: the
root file always, and nested files for the paths the diff touches.

```mermaid
flowchart LR
  subgraph Before
    B0[no default] --> BR[reviewer]
    B1[user review_context] -->|or| BR
    B2[project review_context] -->|replaces| B1
  end
  subgraph After
    A0[built-in standards]:::new --> A1[user: replace or extend]:::new
    A1 --> A2[project: replace or extend]:::new
    A2 --> A3[root REVIEW.md]:::new
    A3 --> A4[nested REVIEW.md for touched folders]:::new
    A4 --> AR[reviewer]
  end
  classDef new stroke-width:3px
```

- **Default.** The binary ships the standards as an embedded template, the way it ships reviewer prompts today. A run
  with no config uses it.
- **Override.** The user config and the project config can each say whether their files replace what they inherit or add
  to it. Today's `review_context` keeps working as a replacing layer, so existing setups don't change.
- **`REVIEW.md` files.** The root file applies to every review. A nested file applies when the diff under review touches
  a file in its folder or below. Files apply from the root down, so the most specific rules come last. The run reads
  them from its base when it starts, so edits inside the run take effect only after they land.
- **Inspect and copy.** One command shows the stack for a set of paths, layer by layer, and can write the built-in
  standards out as a starting point.
- **Placement.** The standards and the root `REVIEW.md` are the same every round, so they go in the cached system text
  `converge-review-loop` adds. Nested files depend on the diff, so they go in the turn's prompt beside it.

**Why this way.**

- A config default that points at a file path needs a file on every machine, which is today's problem.
- Putting review rules in `AGENTS.md` mixes them into instructions every agent reads. A separate `REVIEW.md` is the name
  other review tools already read.
- Sending every nested file to every review wastes context on rules for code the diff never touched.
- Reading `REVIEW.md` from the worktree would let a worker edit the rules that judge its own work.

**Why `medium` complexity.** It adds a layered stack with replace and extend across three config layers, picks nested
files by the diff of each review scope, and reads them from the base tree while keeping old configs working.

**Why `medium` risk.** Every reviewer prompt changes for every user, so review behavior shifts on upgrade. Prompt golden
tests and the inspect command make the change visible, and one config line restores the old behavior.

**Why amend `architecture` and `readme`.** The architecture doc's review-input flow gains the standards stack and the
`REVIEW.md` layers. The README's list of files `init` scaffolds gains `REVIEW.md`.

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
- **Harder:** A run now reads `REVIEW.md` through git, so a missing base commit or a git error stops prompt loading, as
  a missing context file did.
- **Revisit:** This repo's user config still names the coding-standards skill file, which replaces the built-in
  standards. This repo keeps the older text until someone switches to `@default`, and the two copies can drift.

## Alternatives considered

- **A separate `review_context_add` key.** Two keys for one list are harder to read, and the order between them becomes
  a second rule. `@inherit` keeps one ordered list.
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

- **Decide this repo's standards source.** Switch the user config to `@default`, or reconcile the coding-standards skill
  file with the embedded copy, so the two texts stop drifting.
- **Add `--profile` to `standards`.** A named profile's stack should be inspectable without
  `--set implement.profile=<name>`.
- **Route lens guidance through `review.ResolvePath`.** `lens.go` still carries its own `~/` expansion; one resolver
  would remove the last path-rule drift.
- **Shorten the repo-file origin in reports.** `Source.Origin` carries the full base revision, while the `standards`
  header already shows a short hash.
- **Handle pre-change resumes.** Decide whether a run saved with a nil `ReviewContext` should default to `@default` on
  resume, or whether only new runs get the built-in text.
- **Preview uncommitted rules.** `standards` reads commits only, so an uncommitted `REVIEW.md` edit is invisible. Add a
  working-tree mode or document the gap.

## Docs checked

- docs/concepts/configuration.md — still true: it states layer order and the "later layers win" rule. The diff adds
  `@inherit` list splicing for `implement.review_context`, but `docs/reference/config.md` already owns that rule, and
  the concept doc does not claim lists always replace. (docs:claude@claude-sonnet-5-5)
- docs/concepts/living-docs.md — still true: its root-doc paragraph points to the front matter reference for the
  meta-file list instead of naming files, so adding `REVIEW.md` to that list does not make it wrong. The scan now skips
  `REVIEW.md` files under `docs/`, which no sentence in it contradicts. (docs:claude@claude-sonnet-5-5)
- docs/guides/docs-site.md — still true: the fix only edits the `init` and `update` help text in `internal/cli/init.go`
  to name `REVIEW.md`. The guide covers `--site` output, the Pages workflow, and the generator mapping, and none of that
  changed. (docs:claude@claude-sonnet-5-5)
