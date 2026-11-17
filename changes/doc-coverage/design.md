# Design: Pick the docs a change must re-check from what they cover

## Context

The doc pieces this change builds on sit in four places:

- **`internal/docs`** owns the tree. `doc.go` holds `FrontMatter`, decoded with `KnownFields(true)`, so a new key must
  be added to the struct or every doc that uses it fails to load. `lint.go` runs `lintDoc` per doc and picks severity
  with `severityFor`: `docs.lint.changed` for paths in `LintOptions.Changed`, `docs.lint.existing` for the rest.
  `names.go` already resolves project-relative paths (`resolveDocPath`, `escapesRoot`) and matches globs with
  `excludedPath`. The sibling change `doc-principles` removes the retired `sources` and `last_verified` keys,
  `retired.go`, and the `retired` rule; this change does not touch them.
- **`internal/orchestrate`** runs the final gate. `final.go` builds each final reviewer prompt in `finalReview`.
  `finalDocs` returns the docs map (a fresh `Scan.LLMSTxt`) and `touchedDocs`, the docs paths in
  `worktree.ChangedSince(run.Base)`. The map renders only on a fresh reviewer conversation. `review.go` parses the
  verdict file: every `##` section other than `Intent` and `Good` holds issue bullets, so a new section would turn into
  issues unless the parser names it. `requireVerdict` turns a missing or broken file into an issue. Each reviewer keeps
  a session (`reviewer-N-final`), so the binary can resume one reviewer's conversation on its own. `gateVerdicts`
  copies results into `GateState.Verdicts`, and `BuildSummary` renders `changes/<slug>/summary.md` from the run record
  alone.
- **`internal/change`** closes a change. `Store.Done` renders the ADR from the proposal's sections and the close-out's
  sections, then deletes the folder, `summary.md` included.
- **`internal/gitx`**. `Worktree.ChangedSince` stages the whole tree first; that is fine in a run worktree the binary
  owns, but not in a person's checkout. `Repo.ChangedFiles` reads `git status` and has no base.

```mermaid
flowchart LR
  WT[run worktree] -->|ChangedSince base| FD[finalDocs]
  FD --> TD[TouchedDocs]
  SC[docs.Scan] --> MAP[LLMSTxt docs map]
  MAP --> FD
  TD --> P[final reviewer prompt]
  FD --> P
  P --> R[reviewer]
  R -->|final-review-N.md| PV[ParseVerdict]
  PV -->|Issues| GATE[GateState]
  GATE --> SUM[summary.md]
  CO[closeout.md] --> ADR[ADR]
  PR[proposal.md] --> ADR
```

Constraints:

- The binary alone writes records. Reviewers write verdict files under `.good-vibes/runs/<id>/`; the binary parses them
  and writes the run record and `summary.md`.
- `implement.prompts.final_reviewer` overrides must keep working. `loadReviewPrompts` already checks an override's
  source text for `.Context`; the same check can tell whether an override asks for doc verdicts.
- `doc-principles` will move ADRs out of `docs/llms.txt`, which changes `.DocsMap`. Nothing here reads the map.
- `doc-name-check` is the one `depends_on` entry and is closing now. This change reuses its path helpers.

## Approach

### The shape

```mermaid
flowchart LR
  FM["covers: in front matter"]:::new --> LINT[lint rule covers]:::new
  FM --> IMP["docs.Impact(scan, changed)"]:::new
  DIFF[changed paths] --> IMP
  IMP --> CLI["good-vibes docs impact"]:::new
  IMP --> FR[final reviewer prompt]
  CLI --> SK[implement and docs skills]
  FR --> DV["## Docs checked"]:::new
  DV --> GS[GateState.Checked]:::new
  GS --> SUM[summary.md]
  SUM --> ADR["ADR ## Docs checked"]:::new
  FM --> COV["good-vibes docs coverage"]:::new
  classDef new stroke-width:3px
```

All new doc logic lives in one new file, `internal/docs/coverage.go`. `lint.go` gains one call. The run side changes
`final.go`, `review.go`, `prompt.go`, `state.go`, `summary.go`, and the final reviewer template. `change/done.go` gains
one section.

### The field

The field is `covers`: a list of plain project-relative paths, each a file or a directory. A directory covers every
path under it. No globs.

```yaml
---
id: living-docs
title: Living docs
type: concept
summary: docs/ describes the system as it is now and is updated by every change.
covers:
  - internal/docs
  - internal/check/check.go
---
```

Plain paths keep the mapping honest. `sources` failed with globs like `internal/docs/*.go`: one glob matched files the
doc never described. A path is easy to read, easy to check, and the coverage report can tell what it leaves out. A
person who wants a whole tree names its directory.

```go
type FrontMatter struct {
    // ... existing fields
    Covers []string `yaml:"covers,omitempty"`
}
```

### The lint rule

`lintCovers` runs from `lintDoc` and reports under rule `covers`:

- an entry with glob characters (`*?[{`), a leading `/`, `..` that leaves the project, or an empty string;
- a duplicate entry after `path.Clean` and dropping a trailing slash;
- an entry that does not exist;
- `covers` on a `decision` doc. ADRs are history and never go on the impact list.

```mermaid
flowchart TD
  E[entry] --> S{plain path?}
  S -->|no| F1[covers: not a plain path]
  S -->|yes| D{duplicate?}
  D -->|yes| F2[covers: listed twice]
  D -->|no| X{exists?}
  X -->|yes| OK[ok]
  X -->|no| C{doc changed, or entry<br/>in Changed?}
  C -->|yes| ERR[error: lint.changed level]
  C -->|no| WARN[existing level]
```

Severity follows `severityFor`, with one twist: a missing entry also uses the changed level when the entry, or a path
under it, is in `LintOptions.Changed`. So the change that deletes `internal/foo` fails until a doc that covers it drops
the entry, even though the doc itself is untouched. Drift from before the change stays at the existing level, as every
other rule does.

### The impact list

```go
// ImpactDoc is one doc whose coverage a diff touched and that the diff did not edit.
type ImpactDoc struct {
    Rel     string   // project-relative doc path
    Entries []string // covers entries the diff hit
    Changed []string // changed paths under those entries, sorted
}

// Impact returns the docs to re-check for a set of changed paths, sorted by Rel.
func (s Scan) Impact(changed []string) []ImpactDoc
```

A doc is on the list when some changed path equals one of its entries or sits under one, and the doc's own path is not
in the changed set. Decision docs are skipped. A changed path that is itself a doc does not put another doc on the list
unless that doc covers it. The function is pure: same scan, same paths, same list.

```mermaid
flowchart TD
  CH[changed paths] --> L{for each doc with covers}
  L --> ED{doc itself changed?}
  ED -->|yes| SKIP[skip: the diff edited it]
  ED -->|no| DEC{decision doc?}
  DEC -->|yes| SKIP2[skip: ADRs are history]
  DEC -->|no| HIT{any path == entry<br/>or under entry/?}
  HIT -->|no| SKIP3[not on list]
  HIT -->|yes| ADD[ImpactDoc with entries and paths]
```

### What "the diff" is

| Where | Changed paths | Source |
|---|---|---|
| Run, final gate | everything since the run base | `Worktree.ChangedSince(run.Base)`, the call `finalDocs` already makes |
| Session, default | staged, unstaged, and untracked against `HEAD` | new `Repo.ChangedFrom("")` |
| Session, `--base <ref>` | the same against `<ref>` | new `Repo.ChangedFrom(ref)` |

`Repo.ChangedFrom(base)` runs `git diff --name-only <base>` (working tree against the base, staged edits included) and
`git ls-files --others --exclude-standard`, trims the project prefix, and returns sorted unique paths. It never touches
the index, so it is safe in a person's checkout. `ChangedSince` stays as it is for runs.

### `good-vibes docs impact`

```text
good-vibes docs impact [--base <ref>]
```

It scans the tree, reads the changed paths, and prints one line per doc, then the changed paths that hit it:

```text
docs/concepts/living-docs.md  internal/docs: lint.go, names.go
docs/reference/config.md      internal/config: defaults.toml
2 docs to check
```

With no docs on the list it prints `no docs to check`. It always exits 0. The list is advice in a session; the final
gate is where it binds. Outside a git repository it fails with a message, since it has no diff to read.

### The final reviewer

`finalReviewerPrompt` gains one field, set on every turn, fresh or resumed, because a fix round can change the list:

```go
// ImpactDocs are the docs whose coverage the run diff touched and that the diff
// did not edit. The reviewer must give each a verdict.
ImpactDocs []docs.ImpactDoc
```

`finalDocs` computes it from the same `changed` slice and scan it already reads. A failed scan drops the list along
with the map and logs why, as today.

The default template gains a section before `## Docs`, and the map section's wording changes to make summaries the
fallback for docs not on the list:

```markdown
## Docs to check

Each doc below covers code this diff changed, and the diff did not edit it. Open every one and judge it against the
diff. Give each one line under `## Docs checked` in your verdict file, `still true: <why>` or `stale: <what is wrong
and the fix>`. Do not repeat a stale doc under `## Bad`.

- docs/concepts/living-docs.md (internal/docs: lint.go, names.go)
- docs/reference/config.md (internal/config: defaults.toml)
```

The verdict file grows one section. It is not a finding list, so it does not reject approval by itself:

```markdown
## Docs checked

- docs/concepts/living-docs.md — still true: lint gains a rule, the concept is unchanged.
- docs/reference/config.md — stale: the Keys table lacks docs.coverage.ignore. Fix: run docs generate.
```

`ParseVerdict` names a third section, `docs checked`. Its bullets parse to `DocVerdict` values. Each bullet starts with
a path (backticks allowed), then a dash or colon, then `still true` or `stale`, then a reason. Continuation lines join
the bullet, as `## Bad` items do.

```go
type DocVerdict struct {
    Path   string
    Stale  bool
    Reason string
}

// in Verdict
Docs []DocVerdict
```

The binary sorts the parsed verdicts before it decides the gate. A stale doc is work for the final worker. A missing
or unreadable verdict is the reviewer's gap, so the binary asks that reviewer again instead of spending a fix round:

```mermaid
flowchart TD
  V[parsed verdict] --> A{template asks<br/>for doc verdicts?}
  A -->|no| R[docs recorded not judged]
  A -->|yes| L{for each doc on the list}
  L --> M{readable verdict given?}
  M -->|yes| S{stale?}
  S -->|yes| I2["issue: [Docs] path — reason"]
  S -->|no| K[keep reason for the record]
  M -->|no| Q[collect as missing for this reviewer]
  Q --> RA[one re-ask turn for this reviewer]
  RA --> M2{verdict now given?}
  M2 -->|yes| S
  M2 -->|no| NJ[not judged in the record]
  NJ --> I3["one issue: [Docs] reviewer N gave no verdict for a, b"]
```

- **Stale** becomes `[Docs] <path> — <reason>` under the reviewer's issues. The prompt says not to repeat it under
  `## Bad`. The worker fixes the doc; on the next round the doc is in the diff and falls off the list.
- **Missing or unreadable** triggers a re-ask, described below. Only what is still missing after it becomes an issue.
- **Extra** verdicts for docs not on the list are dropped.

#### The re-ask

```mermaid
sequenceDiagram
  participant G as final gate
  participant R as reviewer N
  participant F as final-review-N-docs.md
  G->>R: final review turn
  R-->>G: final-review-N.md, some docs missing
  G->>R: re-ask turn: same session, names the missing docs
  R-->>F: ## Docs checked for those docs only
  G->>G: merge F into reviewer N's doc verdicts
  G->>G: checkReviewTree, then decide the gate
```

After `runReviewers` returns, the binary runs one re-ask turn for each reviewer that left listed docs without a
readable verdict, in parallel, before `checkReviewTree` and before the gate decides. The turn resumes the reviewer's
session with a short embedded prompt, `prompts/final-reviewer-docs.md`. It names the missing docs with their changed
paths, the full diff file, and an output file, `final-review-N-docs.md`, that holds only a `## Docs checked` section.
Because the prompt carries the list and the diff path, it also works when the harness starts a fresh conversation.

The re-ask writes its own file so it cannot change the reviewer's approve or changes verdict; the binary merges its
doc verdicts in and ignores everything else in it. The step kind stays `final-review`, so usage and the event log count
it with the reviewer. The prompt is not configurable: it is a mechanical follow-up, and a custom final reviewer template
that renders `.ImpactDocs` gets the same re-ask.

The re-ask runs at most once per reviewer per review round. A doc still missing after it is `not judged` for that
reviewer, and the binary adds one issue per reviewer naming all of them:
`[Docs] reviewer N gave no verdict for docs/a.md, docs/b.md; check them against the diff`. That keeps the gate from
passing on silence. The final worker can check those docs and fix any that are wrong, and the next review round lists
any it left alone again. A re-ask turn that fails or is blocked is handled like any reviewer turn failure.

"Asks for doc verdicts" is `strings.Contains(source, ".ImpactDocs")` on the final reviewer template source, checked
once in `loadReviewPrompts` and kept on `promptSet`. The embedded template asks. An override that never renders the
list keeps working and is not held to verdicts it was never asked for; its docs are recorded as `not judged`. The
config reference says how to opt in.

### The record

```mermaid
sequenceDiagram
  participant G as final gate
  participant R as reviewers
  participant S as GateState
  participant F as summary.md
  participant D as good-vibes done
  G->>G: finalDocs: ImpactDocs for this round
  G->>S: Impact = union of every round's list
  G->>R: prompt with list
  R-->>G: verdicts with ## Docs checked
  opt a reviewer left docs without a verdict
    G->>R: one re-ask turn naming them
    R-->>G: final-review-N-docs.md
  end
  G->>S: Verdicts[i].Docs
  alt issues
    G->>G: fix round, recompute list
  else approved
    G->>S: Checked from Impact, final diff, last verdicts
    S->>F: BuildSummary renders ## Docs checked
    D->>F: read ## Docs checked
    D->>D: append it to the ADR after the close-out sections
  end
```

```go
// in GateState
// Impact is every doc that was on a final review's list, across rounds.
Impact []string `json:"impact,omitempty"`
// Checked is the outcome per doc, set when the gate approves.
Checked []DocCheck `json:"checked,omitempty"`

type DocCheck struct {
    Path    string   `json:"path"`
    Updated bool     `json:"updated,omitempty"` // the final diff edits it
    Reasons []string `json:"reasons,omitempty"` // "reason (reviewer)" per still-true verdict
}

// in GateVerdict
Docs []DocVerdict `json:"docs,omitempty"`
```

At approval the binary reads `ChangedSince(run.Base)` once more. A doc in `Impact` that the final diff edits is
`updated`; that is a fact code knows, so no model says it. The rest carry the still-true reasons from the approving
round. A doc with no reason, because a custom template did not ask or a reviewer skipped it after the re-ask, is
`not judged`.

`BuildSummary` renders the section after `## Final gate` when `Checked` is non-empty:

```markdown
## Docs checked

- docs/concepts/living-docs.md — updated
- docs/reference/config.md — still true: no key changed (claude:top)
```

`Store.Done` reads `summary.md` when it exists and appends its `## Docs checked` body to the ADR as the last section.
The close-out stays the agent's prose: the `close` skill says the section is carried for it and to mention a doc only
when a judgment needs explaining. `summary.md` then goes with the change folder, and the ADR keeps the verdicts.

Sessions have no binary to record verdicts. The `implement` skill asks the agent to list each doc from
`good-vibes docs impact` in the handoff's **Done** section with `updated` or `still true: <reason>`. That is prose an
agent owns, and the close-out reads handoffs already.

### The coverage report

```text
good-vibes docs coverage
```

It lists code directories no doc covers:

```text
internal/feed
internal/pricing
2 of 31 code directories have no doc
```

```mermaid
flowchart TD
  T[git ls-files] --> D[dirs holding a tracked file directly]
  D --> X{skip?}
  X -->|project root, docs root, change folder,<br/>hidden dir, docs.coverage.ignore| DROP[drop]
  X -->|no| C{covered?}
  C -->|entry is the dir or an ancestor| COV[covered]
  C -->|entry is a file in the dir| COV
  C -->|no| OUT[print]
```

A code directory is one that holds at least one tracked file directly. Directories that hold only other directories,
such as `internal`, do not count. A file entry covers its own directory for the report, because naming one file says
someone thought about that package. The report always exits 0; coverage is optional.

`docs.coverage.ignore` is a list of globs, matched with the same `doublestar` helper the name rules use. The default is
`["**/testdata", "**/testdata/**", "vendor/**", "node_modules/**"]`. Globs are fine here: this list lives in config,
where nobody judges a doc against it.

```toml
[docs.coverage]
# Directory globs the coverage report skips. Listed globs replace the default.
ignore = ["**/testdata", "**/testdata/**", "vendor/**", "node_modules/**"]
```

The report is a command, not a `check` rule. A gap is something to see, not something that fails a build.

### Rejected

- **Globs in `covers`.** They brought back the `sources` noise: one pattern grew to match files the doc never meant.
- **Convert `sources` to `covers` on migration.** The old globs are the mappings that caused the noise. Removing the
  retired keys belongs to `doc-principles`.
- **Send a missing verdict to the final worker as an issue.** The gap is the reviewer's, so a worker turn and a full
  verify would spend a round on work nobody can do. One short re-ask to the reviewer costs less and asks the right
  agent.
- **Re-ask until every doc has a verdict.** A reviewer that skips a doc twice is unlikely to answer a third time. One
  re-ask, then a single issue, keeps the cost bounded and the gate honest.
- **Have the re-ask rewrite `final-review-N.md`.** The reviewer could change its approve or changes verdict while only
  asked about docs. A separate docs-only file keeps the re-ask's reach to doc verdicts.
- **Have reviewers write `updated`.** The binary knows which docs the diff edits. Asking a model for a fact code has
  invites a wrong answer.
- **A separate verdicts file in the change folder.** It would be a second record next to `summary.md`, written at a
  different moment. The summary already holds the gate's outcome and is folded into the branch.
- **Fail `done` when a doc has no verdict.** The gate already blocked; outside it the list is advice, per the proposal.
- **Put the impact list in the docs map.** `doc-principles` is reshaping the map. A separate list keeps this change
  independent of that one.
- **Run the coverage report in `check`.** It would warn on every project that has not mapped its docs, which is most of
  them, and train people to skip `check` output.

## Verification

- `go test ./...`, `golangci-lint run ./...`, and `good-vibes check` pass after every phase.
- **Lint:** a glob entry, `/abs`, `../out`, a duplicate (`internal/docs` and `internal/docs/`), a missing path, and
  `covers` on an ADR each report `covers`. A missing entry is an error when the doc is changed, and when only the
  deleted path is in `Changed`; it is a warning when neither is. A doc without `covers` produces nothing new.
- **Load:** a doc with `covers` loads under strict decoding.
- **Impact:** a change under a covered dir lists the doc; a change to a covered file lists it; a change in a sibling dir
  with a shared prefix (`internal/docsx`) does not; an edited doc drops off; an ADR never appears; a deleted path under
  an entry lists the doc. Output order is stable across runs.
- **`docs impact` end to end** in a temp repo: untracked, unstaged, and staged edits all count; `--base` against an
  older commit adds committed edits; the index is byte for byte the same before and after.
- **Final gate** with a fake harness: the prompt lists the impact docs on fresh and resumed turns; a reviewer that gives
  `still true` for each approves; one that marks a doc `stale` gets the matching `[Docs]` issue and a fix round; after
  the worker edits that doc, the next prompt drops it. `## Docs checked` bullets never count as `## Bad` issues.
- **Re-ask:** a reviewer that omits one doc gets exactly one re-ask turn on its own session, naming that doc; the other
  reviewers get none; no worker turn or verify runs before it. A re-ask that answers `still true` lets the gate approve
  in the same round. One that answers `stale` yields the `[Docs]` issue. One that still omits the doc yields one issue
  naming every missing doc for that reviewer, and the record marks them `not judged`. An unreadable bullet is re-asked
  the same way. A re-ask file that also says `verdict: changes` or holds `## Bad` bullets does not change the approval.
  A failed re-ask turn stops or retries like a failed reviewer turn. A re-ask that edits the worktree trips
  `checkReviewTree`. A fresh-session harness still gets the doc list and diff path in the re-ask prompt.
- **Override:** a custom `final_reviewer` without `.ImpactDocs` approves with no doc verdicts, and the summary marks
  its docs `not judged`. A custom template that renders `.ImpactDocs` is held to verdicts.
- **Record:** an approved run writes `## Docs checked` in `summary.md` with `updated` for docs the final diff edits and
  reasons with reviewer names for the rest; a run with no impact docs writes no section; an old `state.json` without
  the new fields still renders. `good-vibes done` copies the section into the ADR, and an ADR from a change with no
  summary is unchanged.
- **Coverage report:** in a fixture repo, a dir covered by an ancestor entry, a dir with one covered file, an ignored
  testdata dir, and the docs root are not printed; an unmapped package is. The count line is right.
- **Skills:** both copies of `implement`, `docs`, and `close` mention the commands, and the template golden tests pass.
- **This repo:** after the last phase, `good-vibes docs coverage` prints only directories we chose to leave unmapped,
  and `good-vibes docs impact --base HEAD~1` on a commit that touched `internal/docs` lists the docs that cover it.

## Risks

- **Lists grow until verdicts become rubber stamps.** A doc that covers `internal` lands on every list. Plain paths and
  the coverage report help, but nothing caps an entry's reach. Watch final-gate prompts: if lists often run past five docs,
  narrow the entries before adding a cap.
- **Reviewers write `still true` without opening the doc.** The verdict needs a reason, and the reason lands in the
  ADR where a person reads it. That makes a lazy answer visible, not impossible.
- **The re-ask adds a turn.** A reviewer that skips docs costs one more short turn per round, and the gate waits for
  it. A reviewer that still skips them after the re-ask raises one issue, which costs a fix round; a model that keeps
  doing that burns `final.max_rounds` and the run stops resumably with the issue named. The event log shows each
  re-ask, so a model that needs one every round is easy to spot.
- **Verdict parsing is loose.** A bullet with a novel separator or wording counts as missing and is re-asked. The
  prompt gives the exact shape, and tests pin the accepted spellings.
- **ADR length.** Every ADR from a run grows by one line per checked doc. `doc-principles` adds per-type line budgets;
  if ADRs carry one, this section counts against it.
- **Custom templates see nothing new.** An override that never renders `.ImpactDocs` gets today's behavior with no
  warning at run start. The config reference and `orchestrated-runs.md` say how to opt in.
- **Shared files with sibling changes.** `doc-principles` and `tested-examples` also edit `internal/docs/lint.go`,
  `internal/config/config.go`, `internal/config/defaults.toml`, `docs/reference/config.md`,
  `docs/reference/doc-front-matter.md`, `docs/concepts/living-docs.md`, and the `docs` skill. `doc-principles` also
  changes what `.DocsMap` holds and edits the final reviewer's docs section. This change keeps its code in
  `internal/docs/coverage.go` and adds one call in `lintDoc` and one `Coverage` table in `DocsConfig`, so a merge
  conflict stays small. Whichever lands second rebases its template and doc edits by hand.
- **`summary.md` is the only path to the ADR.** A change closed with `--force` after a stopped run has no approved
  `Checked`, so its ADR has no section. That matches the record: nothing was judged.
- **No architecture amendment.** `docs` gains coverage beside lint and index, and the run records one more gate field.
  No module's responsibility or invariant changes: the binary still writes the record and the agent still writes prose.
  If the implementer finds the code map must change, stop and ask for an `amends: [architecture]` edit.

## TODO

Effort: medium (adds a front matter field and a pure query in `docs`, then threads a new verdict section through the
final reviewer's prompt, parser, run record, summary, and ADR while keeping custom templates working)

### Phase 1: Name what a doc covers

- [x] Add `covers` to `docs.FrontMatter` and the `covers` lint rule in `internal/docs/coverage.go` (plain path, no
      duplicates, exists, not on a decision doc, changed level when the missing path is in `Changed`), called from
      `lintDoc`; update `docs/reference/doc-front-matter.md` (field table and lint rules) and the Front matter section of
      `docs/concepts/living-docs.md`, and add the **Coverage** term to `GLOSSARY.md`

### Phase 2: List the docs a diff touches

- [x] Add `Scan.Impact`, `gitx.Repo.ChangedFrom`, and `good-vibes docs impact [--base <ref>]`; run
      `good-vibes docs generate` so `docs/reference/commands.md` lists it, rewrite the session bullet of the Doc impact
      section in `docs/concepts/living-docs.md`, and add the **Impact list** term to `GLOSSARY.md`
- [x] Point the `implement` skill's handoff docs step and the `docs` skill's find step at `good-vibes docs impact`, with
      `docs/llms.txt` summaries as the fallback for docs with no `covers`, and the handoff's per-doc `updated` or
      `still true` line, in both `internal/templates/files/skills/` and `.agents/skills/`; refresh the template golden
      files

### Phase 3: Report uncovered code

Effort: easy (one read-only command over tracked files that follows the `docs` command pattern, plus one config table)

- [x] Add `docs.coverage.ignore` with its defaults and `good-vibes docs coverage`, which lists code directories no
      `covers` entry reaches; run `good-vibes docs generate` for `docs/reference/commands.md` and the config keys table,
      and describe the report in `docs/reference/config.md` and `docs/concepts/living-docs.md`

### Phase 4: Make the final reviewer judge each doc

Effort: hard (changes the verdict parser every reviewer shares, adds a reviewer-only turn inside the final gate before
it decides, and keeps the prompt contract custom templates depend on)

- [x] Add `.ImpactDocs` to the final reviewer prompt on every turn, the `## Docs to check` section and summary-fallback
      wording in `prompts/final-reviewer.md`, the `## Docs checked` parse into `Verdict.Docs`, and the stale-verdict
      `[Docs]` issue, enforced only when the template source renders `.ImpactDocs`; update the final gate and prompt
      override text in `docs/concepts/orchestrated-runs.md` and `docs/reference/config.md`, the run bullet of the Doc
      impact section in `docs/concepts/living-docs.md`, and add the **Doc verdict** term to `GLOSSARY.md`
- [x] Re-ask a reviewer that left listed docs without a readable verdict: one turn per reviewer per round on its own
      session with `prompts/final-reviewer-docs.md`, writing `final-review-N-docs.md`, merged into its doc verdicts
      before `checkReviewTree` and the gate decision; docs still missing become one `[Docs]` issue per reviewer and are
      marked `not judged`; describe the re-ask in the final gate section of `docs/concepts/orchestrated-runs.md`

### Phase 5: Record the verdicts

- [x] Save `GateState.Impact` across rounds and `GateState.Checked` at approval, render `## Docs checked` in
      `summary.md`, and have `good-vibes done` append that section to the ADR; update the Run summary section of
      `docs/concepts/orchestrated-runs.md` and the close section of `docs/concepts/change-lifecycle.md`
- [x] Tell the `close` skill that `done` carries `## Docs checked` into the ADR, in both skill copies, and refresh the
      golden files

### Phase 6: Map this repo's docs

Effort: easy (reads each living doc and names the packages it explains; no code changes)

- [x] Add `covers` to every living doc under `docs/concepts`, `docs/reference`, `docs/guides`, and `docs/runbooks` that
      explains specific code, leaving `ARCHITECTURE.md` and `GLOSSARY.md` without it; set `docs.coverage.ignore` in
      `good-vibes.toml` if the defaults miss a directory we leave unmapped on purpose; run `good-vibes docs coverage`
      and `good-vibes docs lint --all`, and run `good-vibes docs index`

## Reviews

- [x] Final review: claude@claude-opus-5-5
