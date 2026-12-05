---
slug: uninstall
status: implementing
created: "2026-12-01"
accepted_by:
    - adam
accepted_at: "2026-12-01T23:01:23Z"
area: agents
complexity: medium
risk: high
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
