# Design: Carry dates, tickets, and better summaries into ADRs

## Context

This change builds on `decision-areas`, which turns the decision map into a top map plus one map per area. It assumes
that change has landed: the map code, `docs list`, and `docs for` it edits are the ones that change adds to.

Seams that matter:

- **`change.Meta`** is the proposal front matter. `tickets` and `depends_on` live here and are validated by `check`.
- **`change.renderADR`** builds a `docs.Decision` and `docs.RenderDecision` writes the front matter. Today it passes the
  id, title, `touched`, and `related`. It never reads `tickets` or `depends_on`.
- **`change.DoneProvenance`** carries values the CLI gathers from git and the docs scan, because `change` cannot import
  them. `BuildDoneProvenance` already takes the scan and the change.
- **`docs.FirstSentence` and `summaryProblem`** make the summary. `FirstSentence` splits at the first `". "`, which is
  why `…ADRs: 1.` happens. `docs lint --fix` already rewrites a failing ADR summary through `FixSummaries`, and
  `RenderDecision` falls back to the title when the sentence fails `summaryProblem`.
- **`setFrontMatterKey`** sets one front matter key and keeps every other byte.

```mermaid
flowchart LR
  META[change.Meta] --> RENDER[renderADR]
  PROV[DoneProvenance: touched, related] --> RENDER
  RENDER --> DEC[docs.Decision]
  DEC -->|FirstSentence, summaryProblem| FM[docs.FrontMatter]
  FM --> LINT[docs lint, FixSummaries]
  FM --> MAPS[Scan maps]
  FM --> LOOK[docs list, docs for]
```

## Approach

Three new ADR fields and one new proposal field. The binary fills the three at close from facts it already holds. Lint
checks them. The maps and lookup commands sort and filter by the date.

```mermaid
flowchart TD
  PROP["proposal: tickets, depends_on, summary?"] --> RENDER[renderADR]
  CLOCK["closing clock: UTC date"] --> RENDER
  SCAN["docs scan: which ADR ids exist"] -->|BuildsOn| PROV[DoneProvenance]
  PROV --> RENDER
  RENDER --> ADR["ADR: closed, tickets, builds_on, summary"]
  GIT["git: first commit that added the file"] -->|"docs dates"| ADR
  ADR --> MAPS["maps: newest first, date on the line"]
  ADR --> LOOK["docs list --since, --ticket; docs for"]
```

### Data

- **ADR front matter** gains decision-only `closed` (a `YYYY-MM-DD` date, UTC), `tickets` (copied from the proposal,
  `<system>:<key>` entries), and `builds_on` (ADR ids). A non-decision doc that sets any of them fails lint, as with
  `touched`.
- **`builds_on`** holds the ADR id for each `depends_on` slug whose ADR exists when the change closes. A dependency with
  no ADR yet is left out, since an id that resolves to nothing would fail lint. `BuildDoneProvenance` computes it from
  the scan, next to `Related`. A batch renders every plan before the first write, so a change records only dependencies
  whose ADRs are already on disk, not the ones closing later in the same batch.
- **`closed`** comes from a clock on `DoneOptions` that `closing.Prepare` sets, so tests can pin the date. The date is
  UTC, like `accepted_at`.
- **Proposal** gains optional `summary`. `check` runs it through the same rules lint runs on a summary. `renderADR`
  hands it to `RenderDecision`, which prefers it over the Decision section's first sentence and keeps the title
  fallback.

### Summaries

- **Sentence splitter.** `FirstSentence` stops treating a dot as a sentence end when the word before it is only digits
  or one letter, so `…ADRs: 1. Foo` is not cut at `1.`. A sentence still ends at the first real `". "`.
- **`summaryProblem`** also rejects a summary that ends in `:` or in a list marker (`1.`, `a.`). `RenderDecision` and
  `FixSummaries` both go through it, so a cut-off first sentence now falls back to the title, and `docs lint --fix`
  repairs existing ones.
- **`summary-short`** is a separate lint rule, not part of `summaryProblem`, because the fixer cannot write a better
  sentence than the one it has. It warns when a summary is under `docs.lint.summary_min` characters (default 40, `0`
  off). A short summary is only reported; a person or agent rewrites it.

### Using the date

```mermaid
flowchart LR
  ADRS[ADRs] -->|"sort: closed desc, then id; no closed last"| ORDER[stable order]
  ORDER --> TOP["top map and area maps"]
  ORDER --> FOR["docs for"]
  ADRS -->|"closed >= date"| SINCE["docs list --since"]
  ADRS -->|"tickets contains key"| TICKET["docs list --ticket"]
```

- **Maps.** Every ADR list sorts newest first, ties by id, and an ADR with no `closed` goes last. A map line reads
  `- [Title](file.md) (2026-11-25): summary`. This changes the flat map too, so a repo that declares no areas gets the
  same order.
- **`docs list --since <date>`** keeps docs whose `closed` is on or after the date; a doc with no `closed` is dropped.
  **`--ticket <key>`** keeps docs whose `tickets` hold the key, with or without the `<system>:` prefix. Both combine
  with `--type`, `--tag`, and `--area`.
- **`docs for`** orders decisions newest first and prints `closed` in text and JSON.

### Backfill command

`docs dates` finds every ADR with no `closed`, reads the date of the commit that first added its file, and writes it
with `setFrontMatterKey`. The date is the author date in UTC.

```mermaid
flowchart TD
  START[docs dates] --> FIND[ADRs with no closed]
  FIND --> GIT{git history for the file?}
  GIT -->|yes| DATE[first add commit, author date, UTC]
  GIT -->|no| SKIP[listed as skipped]
  DATE --> ALL[collect every date first]
  SKIP --> ALL
  ALL --> WRITE[write all, or none if one read fails]
```

It never changes an existing `closed`. `--check` lists the ADRs it would date and exits `1` without writing; when every
ADR without a date is also skipped, it exits `0`, because no command can supply those dates. Outside a git repo, or for
a file with no history, the ADR is reported as skipped and the command still succeeds; lint keeps naming it.

### Rejected inside the design

- **Date from git on every read.** Slow, and it fails outside a repo or in a shallow clone.
- **Required `summary` on every proposal.** Most first sentences are fine; the lint rules catch the rest.
- **Backfill `touched`, `related`, `tickets`, or `depends_on` on old ADRs.** Git names some slugs and not others. A
  guessed link is worse than none.
- **Put the length floor in `summaryProblem`.** `RenderDecision` would then swap a short but correct first sentence for
  the title, and `--fix` would keep rewriting it.

## Verification

- **Close.** A golden close of a change with `tickets`, a `depends_on` whose ADR exists, and one whose ADR does not: the
  ADR carries `closed` (pinned clock), `tickets`, and `builds_on` with only the first id. A close with none of them
  carries only `closed`.
- **Lint.** Table tests: `closed` missing, malformed, or on a non-decision doc; `builds_on` to an unknown id, to a
  living doc, and to itself; summary ending in `:`, in `1.`, and clean; `summary-short` under, at, and over the floor,
  and off at `0`.
- **Summaries.** `FirstSentence` on `…provenance on ADRs: 1. Foo bar.` returns the whole lead-in and not `…ADRs: 1.`; on
  `Use v1.2 here. Next.` it returns `Use v1.2 here.`. A proposal `summary` wins over the Decision sentence, and a
  failing one fails `check`.
- **Sorting.** A fixture with three dated ADRs, one undated, and a tie: the order and the map line text in the flat map
  and in an area map.
- **Lookup.** `docs list --since` and `--ticket` on that fixture, with and without the prefix; `docs for` order and the
  `closed` field in JSON.
- **`docs dates`.** In a temp git repo with two ADRs added on different days: it writes both dates, leaves a third ADR
  that already has `closed` untouched, skips an uncommitted one, and `--check` exits `1` before and `0` after. Outside a
  repo it skips every ADR and exits `0`.
- **End to end.** In a temp repo: propose with a ticket and a summary, accept, design, close, then `docs lint` is clean
  and the map line shows the date and the proposal's sentence.
- **Backfill.** After Phase 3, `docs lint --all` reports no `closed`, `summary`, or `summary-short` finding on any ADR,
  and the top map lists newest first.
- Standard lint and test commands run at every phase.

## Risks

- **Close breaks for every run.** The new fields are written at the end of every orchestrated run. The no-extras golden
  guards the default, and each new field is empty-safe.
- **Older binary reads a newer repo.** Strict front matter rejects `closed`. The rollout order (binary first) is the one
  `decision-areas` already set, and `min_version` backs it up.
- **A date is a day off.** Author dates and the close clock are both UTC, so one repo does not mix zones, but an old
  commit's date is when it was committed, not when it was decided. The field is documented as the close date.
- **The splitter hides a real sentence end.** `1.` and a single letter are the only exceptions, and the test table pins
  both sides. `summary-short` and `summary` findings would show a bad cut.
- **`--fix` rewrites a good summary.** It only touches a summary that fails `summaryProblem`, and the new marker rule
  fails only a summary that ends in `:` or a list marker.

## TODO

### Phase 1: Write more at close and check it

Complexity: medium (the renderer, a clock seam, ids resolved from a scan, and a sentence rule must agree across close,
check, and lint)

Risk: medium (the close step runs at the end of every orchestrated run, and its output is checked mostly by golden and
table tests)

- [x] Add decision-only `closed`, `tickets`, and `builds_on` to doc front matter. Make close write them: the date from
      an injectable UTC clock, the proposal's tickets, and the ADR ids of the `depends_on` changes that have one. Lint
      `closed` (valid date) and `builds_on` (resolves to a decision, not itself). Docs: `reference/doc-front-matter.md`
      fields and lint rules, `reference/commands.md` for what `done` writes.
- [x] Add optional `summary` to the proposal, checked by `check`, and used by close ahead of the Decision sentence. Fix
      `FirstSentence` so a list marker is not a sentence end, make `summaryProblem` reject a trailing `:` or list
      marker, and add the `summary-short` rule with `docs.lint.summary_min` (default 40). Update the proposal template
      and the `propose` and `close` skills, then refresh the repo's installed skills with `good-vibes update`. Docs:
      `reference/change-files.md` proposal fields, `reference/config.md` key table, `reference/doc-front-matter.md` lint
      rules.

### Phase 2: Use the date

Complexity: low (a sort and two filters, each following an existing pattern in the map and lookup code)

Risk: medium (the map is what every agent reads first, and tests check its text but not how an agent reads it)

- [x] Sort every ADR list newest first, ties by id and undated last, and show the date on each ADR map line, in the flat
      map and in each area map. Docs: `concepts/living-docs.md` where it describes the decision maps.
- [x] Add `docs list --since` and `--ticket`, and order `docs for` decisions newest first with `closed` in text and
      JSON. Docs: `reference/commands.md` for both commands.

### Phase 3: Backfill this repo

Complexity: medium (the command reads git history for the first commit that added a file, across renames and missing
history, and must write all or nothing)

Risk: low (the edit is one front matter line per file, `docs lint` flags any miss, and git reverts it)

- [x] Add `good-vibes docs dates` with `--check`: write `closed` on every ADR that lacks one from the first commit that
      added its file, skip an ADR with no history, and never overwrite an existing date. Docs: `reference/commands.md`.
- [x] Run it on this repo. Run `docs lint --fix` for the summaries cut at a list marker, rewrite by hand each summary
      that `summary-short` names so it says what changed, run `good-vibes docs index`, and confirm `docs lint --all`,
      `check`, and `docs index` pass with the maps newest first.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
