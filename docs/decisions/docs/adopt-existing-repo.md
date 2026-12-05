---
id: adr-adopt-existing-repo
title: Adopt good-vibes in an existing repo without a failing first check
type: decision
summary: Treat a high-level doc that still matches its starter template as unguarded, so the first fill is free.
area: docs
touched:
    - .agents/skills/gv-adopt
    - .agents/skills/gv-configure
    - ARCHITECTURE.md
    - GLOSSARY.md
    - README.md
    - internal/check
    - internal/cli
    - internal/config
    - internal/docs
    - internal/fix
    - internal/frontmatter
    - internal/managed
    - internal/orchestrate
    - internal/templates
    - internal/templates/files/skills/adopt
    - internal/templates/files/skills/configure
related:
    - agent-access
    - architecture
    - change-files
    - change-lifecycle
    - commands
    - config
    - configuration
    - doc-front-matter
    - docs-site
    - getting-started
    - git-hooks
    - glossary
    - living-docs
    - reorganize-adr-areas
closed: "2026-12-05"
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

## Overview

```mermaid
flowchart LR
  subgraph Before
    B1[init] --> B2[template ARCHITECTURE.md, GLOSSARY.md]
    B2 -->|first fill| B3[check: is guarded]
    B4[200 old docs] --> B5[200 long warnings with absolute paths]
    B6[CLAUDE.md] -.->|no pointer| B7[new AGENTS.md]
  end
  subgraph After
    A1[init] --> A2[starter high-level docs]
    A2 -->|still the starter, fill free| A3[agent drafts ARCHITECTURE.md, GLOSSARY.md]
    A3 -->|committed fill, guarded from then on| A4[guard]
    A5[existing docs] --> A6[docs adopt: prepend front matter]
    A6 --> A7[review guessed type and summary in git diff]
    A8[check and docs lint] -->|repo-relative paths| A9[grouped count line with the fix]
    A9 -->|--verbose| A10[every finding]
    A11[CLAUDE.md] -->|managed @AGENTS.md block| A12[AGENTS.md]
    A13[gv-adopt skill] --> A3
    A13 --> A6
    A14[any subfolder] -->|project root discovery| A15[good-vibes.toml]
  end
```

`docs adopt` and the `gv-adopt` skill carry a person from `init` to a clean `check` in a repo that already has code and
docs. The starter-doc rule, the shared printer, and the single merge path keep the new behavior from drifting apart.

## Consequences

- **Easier:** the first hour in an existing repo. Filling `ARCHITECTURE.md` and `GLOSSARY.md` right after `init` no
  longer fails `check`, because the guard skips a doc that is absent or still matches its rendered starter.
- **Easier:** adopting a docs tree. One command prepends front matter to every doc that lacks it, and a dry run shows
  every guessed type and summary before anything is written.
- **Easier:** reading findings. Messages carry repo-relative paths, five or more warnings with the same rule and message
  collapse into one line that names the fix, and `--verbose` restores the full list.
- **Easier:** onboarding an agent. `gv-adopt` gives the order (checks, then the high-level fill in one commit, then
  existing docs review) and `gv-configure` points at it.
- **Easier:** Claude Code. `init --harness claude` and `update --harness claude` put an `@AGENTS.md` import block in
  `CLAUDE.md`, so Claude reads the flow without keeping a second copy of the text.
- **Easier:** running from anywhere. Commands find the nearest `good-vibes.toml` up to the git top-level, so `check`
  works from `changes/` and `changes/<slug>/`.
- **Harder:** every change to a high-level starter template resets the exemption for repos that have not filled it. That
  is safe, but it widens the surface where `init` and the guard must render the same bytes.
- **Harder:** `docs adopt` writes a guess into many files at once. The output and `git diff` are the safety net; nothing
  else reviews the type or summary for the user.
- **Harder:** the `CLAUDE.md` block is maintained only by `init` and `update`; `check` does not report a missing or
  edited block, so drift there is invisible.
- **Revisit:** whether the whole-file, whitespace-insensitive starter match stays narrow enough as templates grow, and
  how a repo with a starter from an older binary learns why the exemption did not apply.
- **Revisit:** the grouped-warning wording now assumes every rule is about docs; a future non-doc warning that repeats
  would read oddly.

## Alternatives considered

- **A `` marker the filler deletes.** Rejected: a forgotten marker leaves the doc unguarded forever. Comparing against
  the rendered starter needs no cooperation from the person filling it.
- **An `--adopt` window flag that suspends the guard.** Rejected: someone must remember to turn it back on. The starter
  comparison ends by itself once a filled copy is committed.
- **Folding adoption into `gv-configure`.** Rejected: it would mix check choices with drafting architecture and adopting
  docs, and grow past one job. `gv-configure` keeps its scope and points at `gv-adopt`.
- **Moving existing docs into their Diátaxis folders during adoption.** Rejected: adoption only prepends a header, so
  every existing link keeps working. A doc outside its type folder still gets warnings, but reorganizing is a separate
  change.
- **A separate golden fixture for the `gv-adopt` skill.** Rejected: no skill has its own golden file. The template-wide
  skill loops plus a flow test cover the new skill without inventing a second pattern.
- **Using the design's literal `Managed by good-vibes init` notice in `CLAUDE.md`.** Rejected: a fixed notice cannot be
  compared across releases, so every `update --harness claude` would rewrite the block. The versioned managed stamp lets
  the second run report `unchanged`.

## Implementation notes

- `CLAUDE.md` reuses `mergeAgentsBlock` and the shared managed stamp, and the block body is only `@AGENTS.md`. A
  hand-written import is left alone, a symlink or hardlink to `AGENTS.md` is skipped, and half a block errors naming
  `CLAUDE.md`.
- A file that opens with `---` but has no valid closing block is skipped by `docs adopt` rather than given a second
  header, so it keeps its `front-matter` finding.
- Adopt chooses a keyword type only when that type is configured; otherwise the guess falls through to a folder type or
  `guide`. The parent-folder id prefix appears only on a stem clash, so the first file keeps the bare id.
- `init` resolves its folder through `initDir` and never walks up, while every other command uses the discovered root. A
  script that relies on the working directory inside a project subfolder now acts on the parent project unless it passes
  `--dir`.
- A starter rendered by an older binary no longer matches the current template and stays guarded. A partial first fill
  is treated as filled once committed; the skill's instruction to commit the whole fill is the mitigation.
- The printer never groups errors, and totals stay exact in grouped and `--verbose` modes. The grouped line says "docs
  have" for every rule, though no current rule outside docs repeats five times.

## Follow-ups

- **Check the `CLAUDE.md` block.** Add a `check` finding when `--harness claude` is configured and the block is missing,
  edited, or half-written, reusing the managed stamp the way `AGENTS.md` is checked.
- **Make the grouped-warning noun rule-aware.** Give each finding rule a subject ("docs", "skills", "files") so a future
  non-doc warning that repeats does not print "docs have".
- **Tell a repo with an outdated starter why the guard fired.** Detect a template that changed since the repo's copy and
  add a hint to the "is guarded" error, or a `check` note, so the first-edit friction is explained.
- **Add an adopt escape for malformed front matter.** Report a path whose `---` block never closes, and offer a flag or
  a second pass that replaces the broken block instead of only skipping it.

## Docs checked

- docs/concepts/change-lifecycle.md — still true: the diff adds a `Fix` field to check findings, relative paths on
  `high-level` findings, and grouped warning output. The doc says none of this. Its claims about `amends`, `area`, and
  the TODO and Reviews rules are unchanged. The starter-doc guard exemption is owned by `docs/reference/config.md`,
  which the change updated. (docs:claude@claude-sonnet-5-5)
- docs/concepts/configuration.md — still true: the layers, env rules, and profile rules are untouched.
  `DocsConfig.RootDir` is an internal helper. The new `defaults.toml` text is a comment on high-level docs, covered by
  `docs/reference/config.md`. (docs:claude@claude-sonnet-5-5)
- docs/concepts/living-docs.md — updated
- docs/guides/docs-site.md — still true: `init --site` behavior and the Hugo and MkDocs steps are unchanged. The new
  `init` work is the `CLAUDE.md` block with `--harness claude` and the "docs without front matter" hint. Both are
  documented in `commands.md`, `getting-started.md`, and `agent-access.md`. The `HighLevelStarter` swap is internal.
  (docs:claude@claude-sonnet-5-5)
- docs/guides/git-hooks.md — still true: the pre-commit and pre-push split, the `--fast` skips, and the exit codes are
  unchanged. `managed-<state>` still yields one warning per drift state, so "one line per drift state" holds. `check`
  still does not inspect the `CLAUDE.md` block, so "AGENTS.md block" is right. Grouping and `--verbose` are documented
  in `commands.md`. (docs:claude@claude-sonnet-5-5)
- docs/guides/reorganize-adr-areas.md — still true: `areas.go` only adds `Fix: good-vibes docs area sync` to the
  `adr-folder` finding. The area, set, rename, and sync steps and the lint rules it describes are unchanged.
  (docs:claude@claude-sonnet-5-5)
