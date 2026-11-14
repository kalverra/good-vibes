---
slug: doc-impact-review
status: implementing
created: "2026-11-13"
accepted_by:
    - Adam Hamrick
accepted_at: "2026-11-13T18:33:40Z"
effort: medium
amends: [architecture, glossary]
---

# Review doc impact at the final gate instead of dating sources

## Context

Today a doc lists code globs in `sources` and a date in `last_verified`. `docs stale` warns when any file in those globs
has a commit newer than the date. That signal is mostly noise. On 2026-11-13 it flagged 6 of this repo's 16 living docs,
because any edit to a file under `internal/docs/*.go` flags every doc that names the glob, whether or not the edit
touched behavior the doc describes. People learn to bump the date, and the warning stops meaning anything.

The real question is narrower: did this change make a doc wrong? The data to answer it exists at one moment, the end of
a change, when the full diff and the docs map are both in hand. Nobody asks it there. The final reviewer's prompt
mentions "docs that contradict each other," but it never sees the docs map, so it cannot spot a doc the change should
have touched and did not.

```mermaid
flowchart LR
  C[any commit to a source glob] --> S[docs stale: date compare]
  S --> W[warning on every doc<br/>naming the glob]
  W --> B[person bumps last_verified]
```

## Goals and non-goals

**Why now:** the noise is already training people to ignore it, and the final gate now sees every change whole.

**Success looks like:**

- Final reviewers get the docs map and the list of docs the change touched, and are asked which docs the change makes
  wrong. A missed doc is a `[Docs]` finding the final worker must fix, like any other.
- Session-style changes get the same question through the `implement` and `docs` skills.
- `sources`, `last_verified`, and `docs stale` are gone. Lint tells a doc that still carries them to drop them.
- This repo's docs and templates drop the retired fields.

**Non-goals:**

- Reviewing every doc on every phase. The final gate sees the whole change once, which is enough and cheaper.
- Checking that names in docs exist. That is `doc-name-check`.
- Generating docs. That is `generated-docs`.
- Reviewing proposals and designs. That is `doc-review`.

## Decision

```mermaid
flowchart LR
  subgraph Before
    BC[commit] --> BS[date compare<br/>per glob] --> BW[noisy warning]
  end
  subgraph After
    AD[final diff] --> AR[final reviewer]
    AM[docs map + touched docs]:::new --> AR
    AR -->|missed doc| AF["[Docs] finding"]:::new --> AW[final worker fixes]
  end
  classDef new stroke-width:3px
```

Feed the final reviewers the docs map and the list of touched docs, and ask them to name each doc the diff invalidates
but does not update. Findings flow through the existing fix loop. The skills ask the same question for session-style
work. Remove the date-based machinery and its front matter fields.

**Why this way.** Deciding whether a code change makes prose wrong is judgment, so it belongs to an LLM, and the final
reviewer already holds the full diff, so it costs one prompt section instead of another agent. A smarter date check,
such as hashing sources, would still fire on edits that do not touch documented behavior. Swimm-style snippet coupling
only catches docs that quote code, which most concept docs do not.

**Why `medium`.** It touches the final reviewer's prompt data and template, which projects may override, and removes a
front matter schema that lint, templates, the ADR writer, and `check` all read, so it needs care across several seams.
