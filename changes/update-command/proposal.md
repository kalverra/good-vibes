---
slug: update-command
status: implementing
created: "2026-11-17"
accepted_by:
    - adam
accepted_at: "2026-11-17T21:30:31Z"
effort: easy
---

# Add a safe repository update command

## Context

A new good-vibes release can contain new agent instructions and skills, but an installed repository has no clean upgrade
path. Plain `init` refreshes the managed agent-instructions block while leaving existing skills stale. `init --force`
refreshes those skills, but also replaces the project's configuration and other starter files. Choosing between stale
agents and lost project settings makes every release harder to adopt.

## Goals and non-goals

**Success looks like:**

- One `good-vibes update` command refreshes the managed agent-instructions block and every embedded repo skill.
- The existing legacy-skill migration still runs, so an update handles old names as well as changed content.
- An optional harness selection refreshes that harness's repo-level skill links in the same command.
- Updating deliberately replaces locally edited repo skills with the latest embedded versions.
- Project configuration, hand-written agent instructions outside the managed block, living docs, and other project files
  stay untouched.
- Repeating the command is safe and reports unchanged files accurately.

**Non-goals:**

- Installing or upgrading the good-vibes binary itself.
- Changing `init`, `--force`, or user-level skill stubs.
- Updating project-owned high-level docs or docs-site files.
- Preserving locally edited repo skills; people choose `update` when they want the embedded versions.

## Decision

```mermaid
flowchart LR
  subgraph Before
    INIT[Plain init] -->|refreshes| AGENTS[Managed agent instructions]
    INIT -->|skips existing| SKILLS[Repo skills stay stale]
    FORCE[init --force] -->|overwrites| CONFIG[Project config and starter files]
  end
  subgraph After
    UPDATE[good-vibes update] --> NEWAGENTS[Latest managed instructions]:::new
    UPDATE --> NEWSKILLS[Latest embedded skills]:::new
    UPDATE --> LINKS[Selected harness links]:::new
    UPDATE -.->|never writes| SAFE[Project config and project-owned docs]
  end
  classDef new stroke-width:3px
```

Add a dedicated repository `update` command with the same optional harness selection as `init`. It reuses the existing
instruction merge, legacy migration, skill renderer, and harness linker, but uses update-specific overwrite behavior
only for repo skills. It does not write project configuration, starter docs, or site files.

A dedicated command is clearer than another `init` flag: setup creates a project, while update replaces a defined set of
managed agent assets. Reusing the current writers keeps one source of truth and avoids a second implementation of skill
migration and linking. Unlike broad `--force`, the command makes the update safe to recommend after every release.

The `easy` rating fits because this adds one CLI composition over existing local writers and tests, without changing the
change lifecycle, storage, configuration model, or orchestration.
