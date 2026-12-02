---
id: adr-doc-impact-review
title: Review doc impact at the final gate instead of dating sources
type: decision
summary: Feed the final reviewers the docs map and the list of touched docs, and ask them to name each doc the diff invalidates but does not update.
area: docs
closed: "2026-11-15"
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

## Consequences

- Doc drift is caught before a change ends instead of after it lands. The final reviewer gets the docs map and the docs
  paths the run touched, so a doc still describing old behavior becomes a `[Docs]` finding and a fix round. Session work
  gets the same question from the `implement` and `docs` skills.
- The noisy signal is gone. `good-vibes check` no longer prints `stale` findings, no doc carries `last_verified`, and
  nobody bumps a date to quiet a warning. `check` also reads less: it skips the git history walk that fed the old scan.
- Existing projects migrate in one safe command. Old docs still load because the two keys stay in `FrontMatter`; lint
  reports `retired`, and `good-vibes docs lint --fix` deletes both keys in place without touching other keys, comments,
  or spacing. A second run is a no-op.
- The final reviewer prompt grows by one line per living doc on a fresh conversation. At hundreds of docs the map is
  still small next to the diff, but projects with thousands will notice it.
- Anything outside the flow that called `good-vibes docs stale` or read `check` for stale warnings breaks. The command
  is gone with no alias or deprecation period.
- A custom `implement.prompts.final_reviewer` keeps working but sees no docs unless its author renders `.DocsMap` and
  `.TouchedDocs` and adds the question. The config reference says so.
- The schema cleanup is only half done. `sources` and `last_verified` still parse on purpose, so the loader and lint
  carry retired-key code until a later change drops it.

## Alternatives considered

- **Hash the sourced files instead of dating them.** Still fires on any edit to a glob, so a refactor that leaves the
  documented behavior alone raises the same noise with a different number.
- **Run a doc-impact agent per phase.** More turns and cost for a question the final reviewer can answer with the diff
  it already holds. The gate sees the whole change once, which catches cross-phase drift a per-phase agent would miss.
- **Fold this into `doc-review`.** That change reviews proposals and designs before code exists. This one compares code
  against docs after the code is written.
- **Drop `sources` and `last_verified` from `FrontMatter` outright.** Strict decoding would reject every old doc on
  load. Keeping them as parsed-but-retired fields plus a lint rule and `--fix` gives projects a migration window.
- **Add `Worktree.DiffNamesSince` as the design named it.** `ChangedSince` already returns the staged paths since a
  base, so the new method would have been a second name for the same call. The implementation reuses `ChangedSince`.

## Implementation notes

- `last_verified` pulled more code than the design listed. `Decision.Date`, `DoneOptions.Today`, the `renderADR` date
  parameter, the `docs template` date, and `docs.DateLayout`/`ValidDate` existed only to fill or format that field, and
  they went with it.
- Cleaning the retired key out of `ARCHITECTURE.md` and `GLOSSARY.md` trips the high-level guard, so the proposal lists
  `amends: [architecture, glossary]` even though their content is unchanged.
- The `docs` skill's new map-and-diff search replaced its step 2, not step 1. Step 1 is the high-level doc read that
  `high-level-docs` added first.
- The default `## Docs` section renders only on a fresh reviewer conversation, gated on `.DocsMap`. `.TouchedDocs` is on
  every turn, so a custom template can show the touched list on a resumed turn. The default trades that for a smaller
  prompt; split the condition if runs show missed docs in later rounds.
- The touched list includes `docs/llms.txt` whenever a run regenerates it. Reviewers are told to judge docs by their
  summaries, so the index is noise rather than a trap.
- `docs lint --fix` snapshots the changed set before rewriting. A migration therefore does not turn an old doc's
  unrelated warnings into errors just because the fix touched the file.
- `good-vibes docs lint --fix` needs a build that contains this change. An older installed binary rejects the flag.
  Closing a change is the same kind of trap: the installed `good-vibes` still stamped `last_verified` into the ADR, so
  the close has to run from a fresh build until the new one is installed.
- A session worker has no commit for an uncommitted phase, so the `implement` skill's diff step falls back to the
  working-tree diff.
- The only remaining `last_verified` prose is the historical ADR `docs/decisions/adr-close-out.md`, which stays as
  written.

## Follow-ups

- Drop `sources` and `last_verified` from `docs.FrontMatter`, delete `internal/docs/retired.go`, and remove the
  `retired` lint rule and `--fix` once a release with this change has shipped and projects have migrated.
- Install a fresh `good-vibes` so `done`, `docs lint --fix`, and the rest of the retired-key path run from this build
  instead of the older binary on `PATH`.
- Split the default `## Docs` section so the touched list also renders on resumed reviewer turns, if the first few final
  gates show reviewers missing docs they only see once.
- Exclude `docs/llms.txt` from `TouchedDocs`, or mark it as generated, if reviewers start asking to hand-edit the index.
- Watch final-gate fix rounds on the next runs. If reviewers over-ask for docs on internal refactors, tighten the
  `## Docs` wording or the "no docs on internal refactors" rule.
