# Close-out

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

- **A `<!-- good-vibes:starter -->` marker the filler deletes.** Rejected: a forgotten marker leaves the doc unguarded
  forever. Comparing against the rendered starter needs no cooperation from the person filling it.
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
  compared across releases, so every `update --harness claude` would rewrite the block. The versioned managed stamp
  lets the second run report `unchanged`.

## Implementation notes

- `CLAUDE.md` reuses `mergeAgentsBlock` and the shared managed stamp, and the block body is only `@AGENTS.md`. A
  hand-written import is left alone, a symlink or hardlink to `AGENTS.md` is skipped, and half a block errors naming
  `CLAUDE.md`.
- A file that opens with `---` but has no valid closing block is skipped by `docs adopt` rather than given a second
  header, so it keeps its `front-matter` finding.
- Adopt chooses a keyword type only when that type is configured; otherwise the guess falls through to a folder type or
  `guide`. The parent-folder id prefix appears only on a stem clash, so the first file keeps the bare id.
- `init` resolves its folder through `initDir` and never walks up, while every other command uses the discovered root.
  A script that relies on the working directory inside a project subfolder now acts on the parent project unless it
  passes `--dir`.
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
- **Add an adopt escape for malformed front matter.** Report a path whose `---` block never closes, and offer a flag or a
  second pass that replaces the broken block instead of only skipping it.
