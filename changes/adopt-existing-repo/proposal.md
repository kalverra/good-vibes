---
slug: adopt-existing-repo
status: implementing
created: "2026-12-01"
accepted_by:
    - adam
accepted_at: "2026-12-01T23:01:23Z"
area: docs
complexity: medium
risk: medium
amends:
    - architecture
    - glossary
    - readme
---

# Adopt good-vibes in an existing repo without a failing first check

## Context

`init` was built for a repo with no docs and no agent files. A trial on a scratch repo with a `docs/` folder,
`AGENTS.md`, and `CLAUDE.md` shows four things going wrong in the first hour:

1. **The templates are locked before anyone fills them.** `init` writes template `ARCHITECTURE.md` and `GLOSSARY.md`.
   The first edit to either one fails `check` with "ARCHITECTURE.md is guarded; an accepted change must list
   architecture in amends". Filling in the templates is the first job in every existing repo, and it starts with an
   error.
2. **Existing docs flood the output.** Every doc without front matter gives one warning with a full absolute path. A
   repo with 200 docs gets 200 long lines and no way to fix them in bulk.
3. **`CLAUDE.md` never points at the flow.** In a repo that has only `CLAUDE.md`, `init --harness claude` writes a new
   `AGENTS.md` and leaves `CLAUDE.md` alone. Claude Code finds the linked skills, but not the flow overview in the
   managed block.
4. **`gv-configure` covers only checks.** It chooses verify and final-gate commands, but never helps draft the
   architecture, the glossary, or the front matter for existing docs. These are the hardest parts of adopting.

```mermaid
flowchart LR
  INIT[init] --> TPL[template ARCHITECTURE.md, GLOSSARY.md]
  TPL -->|first edit| FAIL[check fails: guarded]
  OLD[existing docs] -->|one warning each, absolute paths| NOISE[wall of warnings]
  CL[CLAUDE.md only] -.->|no pointer| AG[new AGENTS.md]
```

## Goals and non-goals

**Why now:** teammates will try good-vibes on repos that already exist. A failing check on the first edit is the moment
they give up.

**Success looks like:**

- A person or agent can fill in the starter high-level docs right after `init` with no error and no proposal.
- After the first real fill, the guard applies as it does today.
- Doc findings print repo-relative paths. Many docs with the same finding print as a summary line that names the fix,
  with the full list available on request.
- One command adds front matter to existing docs, so an agent or person only has to review the type and summary it
  writes.
- In a `CLAUDE.md`-only repo, Claude Code sees the flow after `init --harness claude`, and `CLAUDE.md` is never
  overwritten.
- `gv-configure`, or a new onboarding skill, walks an agent through drafting the high-level docs and adopting existing
  docs, after checks are set up.

**Non-goals:**

- Moving or restructuring existing docs into the Diátaxis folders. Adoption adds front matter; reorganizing is a later
  change.
- Writing good architecture prose without an agent. The binary scaffolds and checks; agents draft.
- Uninstall. That is `uninstall`.

## Decision

```mermaid
flowchart LR
  subgraph After
    INIT[init] --> TPL[starter high-level docs]
    TPL -->|unguarded while still the starter| FILL[agent fills them]:::new
    FILL -->|guarded from then on| GUARD[guard]
    OLD[existing docs] --> ADOPT[docs adopt: add front matter]:::new
    ADOPT --> REVIEW[agent or person reviews type and summary]
    CHECK[check] -->|relative paths, grouped| SUM[short summary with the fix]:::new
    CL[CLAUDE.md] -->|managed pointer line| AG[AGENTS.md]:::new
    SKILL[onboarding skill]:::new --> FILL
    SKILL --> ADOPT
  end
  classDef new stroke-width:3px
```

Treat a high-level doc that still matches its starter template as unguarded, so the first fill is free. Add a docs
command that writes front matter into existing docs, guessing the type from folder and content. Group repeated findings,
and print repo-relative paths everywhere. When `--harness claude` sees a `CLAUDE.md`, add a managed pointer to
`AGENTS.md` inside it. Add an onboarding step to the skills so an agent knows the order: checks, then high-level docs,
then existing docs.

**Why this way.** Exempting the starter template keeps the guard's promise, since nobody's decision is being
overwritten. An `--adopt` flag that turns the guard off for a while would need someone to remember to turn it back on.
Adding front matter in place keeps every existing link working.

**Why `medium` complexity.** It touches the guard rule, docs lint output, `init`'s file handling, and skill text. Each
part is simple, but they must agree on what "still a starter" means.

**Why `medium` risk.** A wrong starter test could let a real high-level doc change without a proposal, and `docs adopt`
writes into many user files at once. Both are testable on fixture repos, and adopt's output is reviewable in git before
commit.
