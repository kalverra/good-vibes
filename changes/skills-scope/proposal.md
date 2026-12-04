---
slug: skills-scope
status: proposed
created: 2026-12-04
complexity: low
risk: medium
area: agents
---

# Scope skills to repo by default, with global and print options

## Context

People trying good-vibes want three ways to hand the skills to an agent: install them in one repo, install them globally
for every repo, or print them straight from the CLI without writing any files.

Today those three modes are split across different commands and default to global state:

- `skills install` writes user-level stubs into home harness folders by default, with no way to target just the current
  repo.
- Getting skills into a repo requires running full `init`, which also scaffolds config, high-level docs, agent
  instructions, and empty folders.
- Printing a skill lives only under `guide`, so someone exploring `skills` does not see a print option.

```mermaid
flowchart LR
  SK[skills install] -->|always global| HOME[user harness folders]
  IN[init] -->|bundled with full scaffold| REPO[repo skills]
  GD[guide] -->|separate command| OUT[stdout]
```

## Goals and non-goals

**Why now:** the upcoming release invites people to try good-vibes on one repo before installing anything globally, and
the CLI should make all three skill delivery modes obvious under one command.

**Success looks like:**

- `skills install` and `skills remove` target the current repository by default, installing or removing the repo skills
  (and optional harness links) without running `init`.
- Passing `--global` to `skills install` or `skills remove` targets user-level harness folders instead, keeping the
  existing stub behavior and `--harness` / `--dir` selectors.
- `skills print` prints the flow overview or any named skill to stdout, giving people who want zero files on disk a
  direct entry point alongside `guide`.
- Existing `guide` continues to work unchanged, and repo skills still take precedence over global stubs.

**Non-goals:**

- Changing the skill prose or the managed-marker safety rules.
- Removing skill installation from `init` or `update`.

## Decision

Make `skills install` and `skills remove` default to the current repository, add `--global` for user-level stubs, and
add `skills print` to print the flow or a named skill to stdout.

```mermaid
flowchart LR
  subgraph Before
    B1[skills install] --> B2[user harness folders]
    B3[init] --> B4[repo skills + full scaffold]
    B5[guide] --> B6[stdout]
  end
  subgraph After
    A1[skills install]:::new --> A2[repo skills only]:::new
    A3[skills install --global]:::new --> A4[user harness folders]
    A5[skills print / guide]:::new --> A6[stdout]
  end
  classDef new stroke-width:3px
```

Defaulting to the repo matches how people try a new tool: local first, opt-in for global system changes. Keeping
`skills install` separate from `init` lets a person hand skills to an agent in an existing repo without committing
config or doc scaffolds. Adding `skills print` puts all three modes—repo, global, and stdout—under `skills` while
keeping `guide` intact for stubs and existing docs.

**Why this beats alternatives.** Adding a `--repo` flag while keeping global as the default still writes to a person's
home directory on a bare `skills install`, which surprises someone who just wants to try the tool in one repo. Moving
printing out of `guide` would break existing user stubs that tell agents to run `guide`.

**Why `low` complexity.** The repo skill writer, user stub writer, and guide printer already exist; this change
reorganizes flag scoping and adds a thin print subcommand with no cross-package invariants.

**Why `medium` risk.** Flipping the default of `skills install` and `skills remove` from global to repo-local is a
breaking CLI change and touches filesystem writes in both scopes, though unit tests on temp repos and home directories
verify both paths directly.
