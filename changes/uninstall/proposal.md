---
slug: uninstall
status: designed
created: "2026-12-01"
accepted_by:
    - adam
accepted_at: "2026-12-01T23:01:23Z"
area: agents
complexity: low
risk: medium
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
- It removes the managed skills and skill links, the managed `AGENTS.md` block and `.gitignore` entries, any managed
  `CLAUDE.md` pointer, and the config files `init` wrote.
- It leaves anything a person wrote: filled-in high-level docs, docs with content, ADRs, and active changes. It names
  them so the person can decide.
- It refuses while a run is active.

**Non-goals:**

- Removing the binary or the user-level stubs. Homebrew and `skills remove` do that.
- Rewriting git history.

## Decision

```mermaid
flowchart LR
  subgraph After
    UN[good-vibes uninstall]:::new --> PLAN[list: remove, keep, ask]
    PLAN -->|confirm| RM[remove managed files and blocks]
    PLAN --> KEEP[report person-written files kept]
  end
  classDef new stroke-width:3px
```

Add an uninstall command that removes what good-vibes manages and reports what it keeps. A file counts as managed when
its content still matches what `init` or `update` would write. Managed blocks are removed by their markers.

**Why this way.** Matching content means a file someone edited is never deleted, without keeping a separate manifest
that can drift. A manifest written at init time would miss files that `update` added later.

**Why `low` complexity.** It inverts `init` and `update`, which already know every path and block.

**Why `medium` risk.** It deletes files in a user's repo. The confirm step, the dry-run listing, and git make a mistake
recoverable, and fixture tests can pin exactly what is removed.
