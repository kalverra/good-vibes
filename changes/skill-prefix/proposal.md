---
slug: skill-prefix
status: implementing
created: "2026-11-16"
accepted_by:
    - adam
accepted_at: "2026-11-16T21:53:45Z"
effort: easy
amends: [glossary]
---

# Prefix every good-vibes skill with gv-

## Context

good-vibes ships five skills: `propose`, `design`, `implement`, `docs`, and `close`. In a repo they appear as `/propose`
and `/design`. Those are generic words. A user also has global skills, plugin skills, and project skills, and some of
them reach for the same words. When two skills share a name, the harness picks one and the user cannot tell which.

The names also hide where a skill comes from. Seeing `/implement` in a list, nobody can say whether it belongs to
good-vibes or to something else.

The user-level stubs already do half of this. `good-vibes skills install` writes `good-vibes-propose`, so the same step
has two names: `propose` in a repo and `good-vibes-propose` in `~/.claude/skills`. Neither is short, and neither is
consistent.

```mermaid
flowchart LR
  REPO[repo skills] -->|/propose /design /implement| USER[person]
  STUB[user-level stubs] -->|/good-vibes-propose ...| USER
  OTHER[global and plugin skills] -->|/implement ...| USER
  REPO -.->|name clash| OTHER
```

## Goals and non-goals

**Why now:** more skills are coming, starting with an analysis skill. Every new generic name adds another chance to
clash. The rename is cheap today and gets costlier as people build habits and docs pile up.

**Success looks like:**

- Every good-vibes skill is named `gv-<step>`: `/gv-propose`, `/gv-design`, `/gv-implement`, `/gv-docs`, `/gv-close`.
- A repo skill and its user-level stub share one name, so there is one name per step.
- Docs, templates, hints, and the agent instructions use the new names.
- A repo that ran `init` earlier moves to the new names with one command, with no stale folders left behind.

**Non-goals:**

- Renaming the CLI or its subcommands. `good-vibes propose` stays.
- Renaming change steps in the flow, the glossary, or the docs. The step is still "propose"; only the skill gets the
  prefix.
- Keeping the old names as aliases. This is a PoC; compatibility can break.

## Decision

```mermaid
flowchart LR
  subgraph Before
    B1[skill: propose] --> B2[stub: good-vibes-propose]
  end
  subgraph After
    A1[skill: gv-propose]
    A2[stub: gv-propose]
    A1 --- A2
  end
```

Rename each embedded skill to `gv-<step>`. The user-level stub takes the same name, so the two stop diverging. `init`
writes the new names and removes the old good-vibes-managed ones it finds, so a repo upgrades by re-running `init`.
References in docs, hints, the embedded `AGENTS.md`, and the `guide` command change with it.

This beats two alternatives. Keeping the short names and fixing clashes one at a time leaves the "where is this from"
problem. A longer prefix such as `good-vibes-` is clearer but costs eight more characters on every use, and the user
types these names often; `gv-` is short and still says where the skill comes from.

The `effort` is `easy`: it follows one pattern across a known set of files, with simple verification and no state or
cross-package invariants. The only care needed is cleanup of old installs, and managed markers already mark which files
good-vibes owns.
