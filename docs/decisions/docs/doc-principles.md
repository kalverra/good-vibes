---
id: adr-doc-principles
title: Lint docs against the principles they should follow
type: decision
summary: Write the principles down once, in the concept doc and the skill, and back each one with the cheapest check that catches its common failure.
area: docs
closed: "2026-11-17"
---

# Lint docs against the principles they should follow

## Context

good-vibes has rules for how a doc is shaped: front matter, required sections, a diagram in each architecture section.
It has no stated view on what a doc is *for*. So docs grow into retellings of the code, and nothing pushes back:

- `orchestrated-runs` is 1,126 lines with about 700 code spans. `config` is 741 lines with 16 TOML blocks. A reader
  looking for the idea wades through the mechanics, and every mechanic is one more line that can drift.
- Hand-written tables still list facts the code owns. Generated regions exist, but only where someone thought to add
  one.
- 80 of the 98 entries in `docs/llms.txt` are ADRs, so the map an agent reads first is mostly history. Older ADR
  summaries are broken: `fast-test-suites` has a whole Mermaid block as its summary. The bug that wrote them is fixed;
  the summaries are not, and nothing reports them.

Five principles should hold for every doc good-vibes manages:

1. Docs explain what the code cannot: concepts, guides, the why.
2. Anything that can be generated is generated.
3. Docs hold little code, and the code they hold is tested.
4. Docs stay true as the code changes.
5. A person or agent finds a concept or term fast.

Some of each can be checked by code. The rest is judgment, and today both halves live only in people's heads.

```mermaid
flowchart LR
  W[agent writes doc] --> L[lint: front matter, sections, names]
  L --> D[doc grows with no limit]
  D --> M[map mostly ADRs]
```

## Goals and non-goals

**Why now:** generated regions and the name check just landed, so the tools behind principles 2 and 4 exist. Writing the
principles down now tells agents when to reach for them.

**Success looks like:**

- The living-docs concept and the `docs` skill state the five principles, and mark which parts code checks and which
  parts the writer must judge.
- Each doc type can set budgets: maximum lines, maximum code spans per 100 lines, and which fence languages it allows.
  Lint reports a doc over budget at the usual changed/existing levels. Defaults keep concept docs to diagrams and short
  prose.
- Lint reports a hand-written table whose first column is all names from one configured vocabulary, and says to make it
  a generated region.
- Lint reports a summary that is not one plain sentence: no code fence, no line break, under a length cap.
- The docs map lists living docs on their own. ADRs go to a separate map that the main one links to.
- This repo's docs pass at the new defaults, or carry a recorded budget override with a reason.

**Non-goals:**

- Choosing which docs to re-check after a change. That is `doc-coverage`.
- Testing the code samples that remain. That is `tested-examples`.
- A prose style linter such as Vale. Word choice stays with the writer and the glossary.
- Rewriting `orchestrated-runs` or `config` beyond what the budgets require. A budget override with a reason is fine.

## Decision

```mermaid
flowchart LR
  subgraph Before
    BW[doc] --> BL[lint: shape only]
    BL --> BM[one map, mostly ADRs]
  end
  subgraph After
    AP[five principles<br/>in concept doc and skill]:::new --> AW[doc]
    AW --> AL[lint: shape]
    AB[type budgets<br/>lines, spans, fences]:::new --> AL
    AG[should-be-generated table]:::new --> AL
    AS[one-sentence summary]:::new --> AL
    AL --> AM[living-docs map]
    AL --> AD[ADR map]:::new
  end
  classDef new stroke-width:3px
```

Write the principles down once, in the concept doc and the skill, and back each one with the cheapest check that catches
its common failure. Size and code density stand in for "explains what the code cannot". A table full of vocabulary names
stands in for "should be generated". A plain-sentence summary and a map without ADRs make things easy to find. What no
number can judge, such as whether a paragraph is a concept or a retelling, stays in the skill and in `doc-review`.

**Why this way.** Budgets are crude, but they are cheap, deterministic, and set per type, and a crude limit that holds
beats a fine rule nobody applies. An LLM pass over every doc for "too much code" would cost turns on every change and
give a different answer each time. A prose linter checks style, not purpose. Splitting ADRs out keeps the map an agent
reads first about the system as it is, which is what the map is for.

**Why `medium`.** It extends doc type config and lint with several small rules, splits the index, and needs judgment to
pick defaults that flag real bloat without failing every existing doc.

## Consequences

- **Enforcing doc purpose is deterministic and fast.** Cheap lint rules (`budget-lines`, `budget-spans`,
  `budget-fences`, `diagram`, `hand-table`, `summary`) catch mechanics creeping into concepts, hand-written vocabulary
  tables, missing Overview diagrams, and multi-line or fenced summaries during fast lint.
- **The main map reflects the current system.** Moving `decision` into its own `docs/decisions/llms.txt` removes ~80 ADR
  entries from `docs/llms.txt` and from the final reviewer's `DocsMap`, while `docs lint --fix` repairs broken ADR
  summaries.
- **Upgrading repos will hit new findings.** Existing projects with docs over the new defaults will see warnings on lint
  and errors on edited docs until they trim, add a reasoned `budget` override, or zero out the type limits. Projects
  that never ran the old `docs lint --fix` will hit `front-matter` load errors on `sources` or `last_verified` and must
  remove those lines by hand.
- **Three docs carry temporary overrides.** `docs/concepts/orchestrated-runs.md`, `docs/guides/herdr.md`, and
  `docs/reference/config.md` use `budget` overrides until they are split or trimmed.
- **Things to revisit:** The built-in type budgets (`250`/`60` for concepts, `300`/`60` for guides, `200`/`60` for
  runbooks, `600` for reference) may need tuning as docs evolve. Also, `docs.DefaultSummaryMax` (`240`) is duplicated
  between `internal/docs` and `internal/config/defaults.toml` because `config` cannot import `docs` without a cycle.

## Alternatives considered

- **Budget overrides in `good-vibes.toml`:** Rejected because path keys drift on renames and reviewers of a doc diff
  would not see the exemption alongside the doc.
- **LLM review for "too much code" or prose style linters (e.g., Vale):** Rejected because LLM passes cost turns and
  vary across runs, while style linters check wording rather than doc purpose.
- **Enabling type budgets in the same phase they were added:** Rejected because `docs/reference/config.md` was already
  over 600 lines and would have broken the repo mid-change before overrides or trims landed.
- **Overriding `docs/concepts/change-lifecycle.md`:** Rejected in favor of moving its YAML and Markdown grammar examples
  into `docs/reference/change-files.md` so the concept doc stays focused on ideas.
- **Measuring code-span density per prose line:** Rejected because ignoring code fences hides code-heavy docs.
- **Requiring `hand-table` names to be listed in their vocabulary:** Rejected because it would move the check out of
  fast lint into `LintVocab`, while `names-<vocab>` already reports unlisted names.
- **One combined `budget` rule:** Rejected so `budget-fences` (allowed languages per type) and `tested-examples`
  (testing allowed fences) stay separate rules with separate config.
- **An `## Optional` ADR section in `docs/llms.txt`:** Rejected because agents and the final reviewer would still read
  80+ history lines first.
- **A one-time script for broken ADR summaries:** Rejected in favor of `docs lint --fix` (`Scan.FixSummaries`), which
  user projects can also run.

## Implementation notes

- `summary` reports only the first matching issue (fence, then line break, then length over `summary_max`), and YAML
  folded blocks (`>`) collapse newlines into spaces so only literal blocks (`|`) trigger the line-break check.
- `markdown.Fences` marks fences inside generated regions with `Generated: true` rather than dropping them, so
  `budget-fences` skips them explicitly; `markdown.WrittenLines` excludes generated region bodies while still counting
  the two marker lines.
- `budget` override caps are `*int` so an omitted field inherits the type's limit while `0` lifts it; `budget-override`
  also rejects negative caps and blank `extra_fences` entries. Overrides on high-level docs (`ARCHITECTURE.md`,
  `GLOSSARY.md`) are decoded and silently ignored.
- `own_map` skips writing `<dir>/llms.txt` when a type has zero docs, and `StaleIndexes` reports project-relative paths
  (such as `docs/decisions/llms.txt`) so the two `llms.txt` files are never confused.
- In `docs/concepts/living-docs.md`, the generated-region `markdown` snippet was moved to `docs/reference/config.md`
  rather than adding a concept override, keeping all concept docs Mermaid-only.
- Override caps in this repo include small headroom above current line counts (`1200`, `500`, `760`), which does not
  hide growth because the stale-override check compares against the type budget.

## Follow-ups

- **Split or trim the three overridden docs:** Extract a reference doc from `docs/concepts/orchestrated-runs.md` (1160
  lines, 70 spans/100, and `toml`/`sh`/`markdown` fences), trim or split `docs/guides/herdr.md` (478 lines), and split
  `docs/reference/config.md` (736 lines) so their `budget` overrides can be removed.
- **Concept template starter diagram:** `internal/templates/files/docs/concept.md` asks for a Mermaid diagram in
  `## Overview` without including a placeholder fence, so a newly generated concept doc fails `diagram` until filled in;
  decide whether to add a placeholder Mermaid fence to the template.
- **Pass `docs/decisions/llms.txt` in `doc-review`:** When implementing `doc-review`, pass the ADR map alongside
  `docs/llms.txt` to proposal reviewers so they can still spot overlap with past ADRs.

## Docs checked

- docs/guides/agent-access.md — still true: it covers the `guide` command and skill stubs; the `docs` skill edits change
  its content, not how stubs are installed or reached. (claude@claude-sonnet-5-5)
- docs/guides/git-hooks.md — still true: the pre-push check still warns on stale generated maps, now one `index` warning
  per map; "the `llms.txt` freshness warning" remains accurate, and the new `hand-table` and budget rules run in the
  fast doc lint as the doc describes. (claude@claude-sonnet-5-5)
- docs/guides/markdown.md — still true: it covers the rumdl standard and where linting runs; the new `markdown.Tables`
  and `WrittenLines` helpers are internal and change nothing it states. (claude@claude-sonnet-5-5)
