---
id: adr-doc-coverage
title: Pick the docs a change must re-check from what they cover
type: decision
summary: Pick the docs a change must re-check from the directories and files each doc covers.
area: docs
closed: "2026-11-17"
---

# Pick the docs a change must re-check from what they cover

## Context

Three checks keep docs true today. Two are exact and narrow: generated regions fail when a table drifts from the code,
and the name check fails when a code span names a path, command, flag, or key that is gone. Both guard text that quotes
code. Neither looks at prose, and prose is what docs are for.

Prose drift is left to the final reviewer. It reads `docs/llms.txt`, guesses from one-sentence summaries which docs the
diff might break, and opens those. That guess is the weak link:

- **Recall rests on a summary.** `orchestrated-runs` is 1,126 lines under a one-sentence summary. A change to how lanes
  land can break a paragraph that no summary mentions, and the reviewer never opens the doc.
- **Nothing records the answer.** A run that raises no `[Docs]` finding looks the same whether the reviewer checked
  three docs or none. A person cannot see which docs were judged still true.
- **Sessions depend on memory.** The `implement` and `docs` skills ask the agent to do the same search by hand.

The retired `sources` and `last_verified` fields tried the deterministic side and failed: any edit under a glob flagged
every doc naming it (6 of 16 docs on 2026-11-13), and the only fix was bumping a date. The trouble was the date and the
person, not the mapping.

```mermaid
flowchart LR
  D[final diff] --> R[final reviewer]
  M[llms.txt summaries] --> R
  R -->|guesses which docs| O[opens some docs]
  O -->|maybe| F["[Docs] finding"]
  O -->|no finding| N[nothing recorded]
```

## Goals and non-goals

**Why now:** the exact checks just landed, so code-quoting text is covered. The remaining drift is prose, and the
reviewer is the only guard on it.

**Success looks like:**

- A living doc can say what part of the code it explains, as a few directories or files. Lint fails a coverage entry
  that no longer exists.
- For any diff, one command lists the docs whose coverage the diff touched and that the diff did not edit. Same input,
  same list, no model.
- The final reviewer gets that list as the docs it must open, and gives each one a verdict: updated, or still true and
  why in one line. Summaries still serve as a fallback for docs with no coverage.
- The verdicts land in the change folder, so the close-out and the ADR show which docs were judged and how.
- Sessions get the same list from the same command, so the skill step stops depending on a manual search.
- A report lists code directories no doc covers, so a gap in the docs is visible.

**Non-goals:**

- Dates, hashes, or any staleness state that lives in the doc. A verdict belongs to one change and expires with it.
- Annotating source code with markers that point at docs, as Google's `IfChange`/`ThenChange` does. Worth a later look
  for a few hard couplings, but it asks every code author to maintain links.
- Blocking a change on a missing verdict outside the final gate. Sessions get the list as advice.
- Making coverage required. A doc without it keeps today's summary-based review.

## Decision

```mermaid
flowchart LR
  subgraph Before
    BD[diff] --> BR[final reviewer]
    BM[summaries] --> BR
    BR -->|guess| BF[maybe a finding]
  end
  subgraph After
    AC[doc coverage]:::new --> AS[impact list<br/>code, no model]:::new
    AD[diff] --> AS
    AS --> AR[final reviewer<br/>must open each]
    AM[summaries, fallback] --> AR
    AR --> AV[verdict per doc<br/>in change folder]:::new
    AV --> AF["[Docs] finding when wrong"]
  end
  classDef new stroke-width:3px
```

Split the job by who does it best. Code picks the candidates: each doc names the directories or files it explains, and a
diff intersects them. The model judges each candidate against the diff, the one question code cannot answer. The binary
records each verdict, so "no finding" means "checked" and not "unread".

**Why this way.** It keeps the mapping from `sources` and drops what made it noisy: no date to bump and no warning on a
doc nobody is asked to judge. A refactor that leaves behavior alone costs the reviewer one line per covered doc, not a
person's attention. The other options miss prose: hashing files (Codocia) fires on the same edits `sources` did, snippet
coupling (Swimm) and name checks only guard text that quotes code, and summaries alone are what we have.

**Why `medium`.** It adds a front matter field and lint rule, a diff-to-docs query, and a new verdict section in the
final reviewer's prompt and output, which projects may override. The reasoning is in keeping the reviewer contract
backward compatible and the list small enough that verdicts stay honest.

## Consequences

- **Prose drift review is deterministic and recorded.** `good-vibes docs impact` and the final gate compute the exact
  living docs whose `covers` entries a diff touched and did not edit. The final gate records per-doc verdicts
  (`updated`, `still true: <reason> (<reviewer>)`, or `not judged`) in `summary.md`, and `good-vibes done` carries them
  into the ADR.
- **Coverage gaps are visible without blocking builds.** `good-vibes docs coverage` lists tracked code directories no
  doc covers and exits 0; this repo now maps all 40 non-ignored code directories.
- **Extra cost when reviewers skip docs.** Omitted or unreadable verdicts trigger one parallel re-ask turn per
  default-template reviewer per round before falling back to a `[Docs]` issue, adding latency and tokens when a model
  drops the section.
- **Broad entries risk noisy lists.** Package-level entries (such as `internal/orchestrate` and `internal/herdr`) put
  multiple docs on one diff's list. No hard cap exists yet; if lists regularly pass five docs, entries should be
  narrowed.
- **Custom templates opt in via `.ImpactDocs`.** Overrides of `implement.prompts.final_reviewer` that do not render
  `.ImpactDocs` keep working with no doc verdict enforcement and record `not judged`.
- **ADR length grows with checked docs.** `## Docs checked` adds one line per checked doc to every run-generated ADR,
  which counts against any future ADR line budget.

## Alternatives considered

- **Globs in `covers`, or migrating `sources`:** Rejected because globs caused the original `sources` noise by matching
  files a doc never described. Plain project-relative paths keep mappings explicit.
- **File hashes or snippet coupling:** File hashing fires on behavior-preserving refactors just like `sources` did, and
  snippet coupling (like name checks) misses prose.
- **Source-code `IfChange`/`ThenChange` markers:** Deferred because it asks every code author to maintain doc links in
  source files.
- **Routing missing verdicts to the final worker, or rewriting `final-review-N.md`:** Sending a missing verdict to the
  worker wastes a fix round on the reviewer's gap. Writing `final-review-N-docs.md` isolates doc verdicts so a re-ask
  cannot alter the reviewer's approve/changes verdict, and capping at one re-ask bounds cost.
- **Having reviewers write `updated`, or failing `done` on missing verdicts:** Code already knows which docs the diff
  edited, so the binary sets `updated`. Outside the final gate the list is advice, so `done` never blocks on missing
  verdicts.
- **Running `docs coverage` in `good-vibes check`, or embedding the list in `docs/llms.txt`:** Checking coverage in
  `check` would warn on most unmapped projects; keeping the impact list out of `docs/llms.txt` avoided conflicts with
  `doc-principles`.

## Implementation notes

- `lintDoc`'s single `add` closure baked in one severity per doc, so `lintCovers` added an `addAt` closure and
  `changedSeverity` helper so a missing `covers` entry errors at the changed level when the deleted path is in
  `LintOptions.Changed`, even if the doc itself was untouched.
- `coversProblem` also rejects `.` (the project root), which was omitted from the design's list of invalid plain paths.
- `Repo.TrackedFiles` was added in `internal/gitx` so `Scan.Coverage` stays a pure function over a file list rather than
  shelling out to git from `internal/docs`.
- An explicit empty `docs.coverage.ignore = []` falls back to the default ignore list via `CoverageConfig.Ignores`,
  matching `docs.names.path_ignore`.
- In a repository with an unborn `HEAD`, `gitx.Repo.ChangedFrom("")` returns git's `ambiguous argument 'HEAD'` error.
- `runview`'s newest-verdict lookup excludes `final-review-<n>-docs.md` so re-ask outputs are not mistaken for the main
  verdict file; the re-ask turn still shares `StepFinalReview` for event and usage counting.
- `covers` was intentionally omitted from `docs/guides/getting-started.md`, `docs/guides/install.md`,
  `docs/runbooks/release.md`, `ARCHITECTURE.md`, and `GLOSSARY.md` because they describe workflows, release steps, or
  cross-cutting overviews rather than specific packages.

## Follow-ups

- Add prose documentation for `good-vibes docs impact` in `docs/reference/commands.md` beyond its generated command
  table row.
- Narrow `covers` entries on `docs/concepts/orchestrated-runs.md` and `docs/guides/herdr.md` from package directories to
  specific files if final-gate impact lists regularly exceed five docs.
