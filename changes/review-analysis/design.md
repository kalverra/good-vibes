---
slug: review-analysis
status: proposed
created: 2026-11-16
---

# Design: Find recurring review issues across runs

## Context

Everything the analysis needs is already on disk in `.good-vibes/runs/<id>/` for every finished run:

| File | Holds | Written by |
| --- | --- | --- |
| `state.json` | run record: `started`, `updated`, per-task checkpoints (`at`, `phase`, `task`, `usage.duration_ms`, `usage.roles`) | `orchestrate` |
| `review-t<N>-a<round>-<n>.md`, `review-p<P>-a<round>-<n>.md`, `handoff-p<P>-…md`, `final-review-<n>.md` | reviewer verdict: front matter `verdict`, `reviewer`; `## Bad` bullets shaped `[Category] path:line — rule. Fix: change.` Older runs use `-r<round>` names and `blocker:` / `nit:` bullets under `## Findings` | reviewers; `orchestrate.ParseVerdict` reads them |
| `verify-p<P>-t<T>-a<N>.log`, `verify-p<P>-review-a<N>.log`, `verify-final-a<N>.log` | one `### <check> (<status>, <duration>)` header per check, then the command and output | `gate.Result.Log` |
| `checks/*.json` | passing check records: `duration_ms`, `finished_at`, `source` | `gate` |

Facts that bound the design:

- `orchestrate.Store.List()` already lists runs, `orchestrate.ParseVerdict` already parses both verdict dialects, and
  `gate.Result.Log` is the only writer of the verify log format. Nothing reads these files across runs today.
- `runview` assembles a *live* run for status, watch, the feed, and the dashboard. It needs the worktree, the change
  copy, and git. An analysis over finished runs needs none of that, so it reads the run folder directly through the same
  `orchestrate` and `gate` types and does not go through `runview`. It renders no run state, so the `runview` invariant
  in `ARCHITECTURE.md` holds and nothing is amended.
- Timing is partial. Checkpoints carry task wall time (`at` deltas) and `usage.duration_ms`, but only the worker role is
  recorded: reviewer turn time is not saved for any harness, and worker logs have no timestamps. Verify durations are
  complete for any run new enough to write the `###` header format. Older runs lack some or all of this and must
  degrade, not fail.
- This repo's own history is thin: 9 rejecting reviews across 85 runs. Defaults have to work with little data and say
  so.

```mermaid
flowchart LR
  STORE[orchestrate.Store.List] --> RUNS[run records]
  RUNS --> FILES[review md, verify logs, checkpoints]
  FILES -.->|nobody reads across runs| X[no consumer]
```

## Approach

**The binary does everything that has one right answer. The agent does only what needs judgment.** A new package
`internal/analyze` turns run folders into one deterministic digest. The `gv-analyze` skill reads the digest and writes
advice. The skill never opens run folders or logs.

```mermaid
flowchart TD
  CLI[cli: good-vibes analyze] --> AN[analyze: Build digest]
  AN --> LOAD[load: runs from orchestrate.Store]
  LOAD --> FIND[findings: ParseVerdict + finding grammar]
  LOAD --> TIME[timetable: checkpoints + gate.ParseLog]
  FIND --> CLUS[cluster: normalize, group, count]
  TIME --> LEV[levers: rule table over timetable stats]
  CLUS --> DIG[digest]
  LEV --> DIG
  INV[inventory: verify checks, lenses, and guard files] --> DIG
  DIG -->|--json| SKILL[gv-analyze skill]
  SKILL --> REP[report: themes, guards, speedups]
```

### What code owns

1. **Collect.** List runs, skip runs with no state file, and tag each run with what it has: `findings`, `verify_logs`,
   `task_timing`. Output states the coverage, for example `71 of 85 runs have timing`.

2. **Parse findings.** Reuse `ParseVerdict` for the bullets, then split each bullet into category, path, line, rule
   text, and fix text with one regular expression for the current grammar and a fallback for legacy `blocker:` / `nit:`
   lines. A bullet that does not fit keeps its whole text as the rule and sets no path. Parsing never fails a run.

3. **Cluster.** Group findings that say the same thing, with no model:
   - Normalize the rule text: lowercase, replace paths, line numbers, backticked identifiers, and numbers with
     placeholders (`<path>`, `<id>`, `<n>`), drop stop words, and trim plural and `-ed` / `-ing` endings.
   - Compare two findings by the Jaccard overlap of their normalized token sets. Join at 0.5 or higher when the
     categories match, and at 0.7 or higher when they do not. Link by union-find, so the result does not depend on input
     order beyond a stable sort.
   - Name each cluster by its three most distinctive terms (high in-cluster frequency, low corpus frequency). The agent
     renames it.
   - Per cluster, report: count; distinct runs, changes, and tasks; first and last seen; reviewer and category mix; top
     paths and packages; up to three quotes, shortest first; and `repeated_next_round`, the count of findings flagged
     again in the next round of the same task, which means the worker did not fix it (a worker or prompt problem, not a
     missing rule).
   - A cluster is **recurring** at three findings across two runs, by default, and flags can move that line.

4. **Timetable.** Build the facts for speed, all from records:
   - Per task: wall time (this checkpoint's `at` minus the last), worker time (`usage.roles.worker`), verify time (the
     sum of its `verify-…-a<N>.log` check durations), rounds (the highest review attempt), and `other` (wall minus
     worker minus verify, which is review plus overhead and is labeled that way).
   - Per phase and per run: the same sums. The final stage is the last task's `at` to the `final` checkpoint, with
     verify from `verify-final-*.log`.
   - Per check: gates run, passed, failed, skipped, reused, total, median, and p90 time, and the share of all verify
     time.
   - Per review scope (task, phase, handoff, final): reviews, approvals, rejections, and findings per rejection.
   - Run totals use done runs only. A stopped run's idle gap would swamp the numbers.

5. **Levers.** A small rule table over the timetable. Each lever is a record the agent can cite, and each carries the
   evidence and a quality guard so speed never wins by default:

   | Lever | Fires when | Quality evidence it prints |
   | --- | --- | --- |
   | `defer-check` | A check is at least 25% of verify time, ran in at least 10 per-task or per-phase gates, and failed in at most 5% of them | Failures it caught and where; whether a later gate (phase end or final) already runs the same command; failures that reached the final gate |
   | `order-checks` | `parallel = false`, and sorting by failure rate per second differs from config order | Failure and duration table per check |
   | `coarser-review-cadence` | Task-scope reviews approved on the first round at least 90% of the time across at least 15 reviews | The rejections that did happen, and their findings; how many of those themes also appear in later phase or final reviews |
   | `guard-cluster` | A recurring cluster exists | Estimated saving: for each task the cluster hit, wall time times `(rounds - 1) / rounds`, summed. Labeled an estimate, because per-round time is not recorded |

   A lever with too little data prints `insufficient data` and its counts, and does not fire. Thresholds sit in the
   digest so the agent and the reader see them, and flags override them.

6. **Inventory.** List what already guards the repo, so the agent does not propose an existing rule: each configured
   verify check (name, command, `paths`, `fix`, whether it also runs in the final gate), each configured lens (name,
   title, stages, guidance path, and whether the guidance body is short), and the presence of known guard files from a
   short table (`.golangci.yaml`, `rumdl.toml`, `.pre-commit-config.yaml`, `eslint` and `ruff` configs, git hook files).
   A lens whose guidance fails to load is listed with its error instead of stopping the digest. The agent reads the
   files itself when it needs their content.

The digest is byte-stable: runs, clusters, and map keys sort, and the only clock input is an injected `now` for
`--since`. That makes golden tests possible.

```mermaid
flowchart LR
  F[finding bullet] --> P[split: category, path, rule, fix]
  P --> N[normalize rule: strip paths, ids, numbers, stop words]
  N --> S[token set]
  S --> J{Jaccard with each earlier finding}
  J -->|>= 0.5 same category, >= 0.7 otherwise| U[union-find merge]
  J -->|below| NEW[start own cluster]
  U --> C[cluster stats and quotes]
  NEW --> C
```

### Command and digest

```text
good-vibes analyze [--json] [--since 30d] [--change <slug>] [--runs N]
                   [--min-count 3] [--min-runs 2] [--full]
```

Text output is a short human table (coverage, top clusters, the timetable, and every lever with its status). `--json`
emits the digest the skill reads. By default a digest holds the top 20 clusters and three quotes each, to stay small;
`--full` adds every finding. The command writes nothing to the repo.

```go
// Digest is the whole analysis. Field names are the JSON keys.
type Digest struct {
    Window     Window      // runs considered, since/until, change filter
    Coverage   Coverage    // runs with findings, verify logs, task timing; counts of unparsed files
    Thresholds Thresholds  // the numbers every rule used
    Clusters   []Cluster   // recurring first, by count then recency
    Timetable  Timetable   // runs, phases, tasks, checks, review scopes
    Levers     []Lever     // fired and not-fired, each with evidence
    Inventory  Inventory   // existing guards, including configured lenses
}
```

The text timetable looks like this, so a person can read the same facts the agent sees:

```text
Verify time by check (71 runs, 412 gates)
  check  gates  fail  skip  reuse  median  p90    share
  test   310    3     41    22     36.4s   44.1s  58%
  lint   402    9     0     38     4.1s    6.0s   11%
  race   71     2     0     0      58.3s   64.0s  27%
Task time: wall 4m12s median · worker 2m40s · verify 41s · review and other 51s
```

### The skill

```mermaid
sequenceDiagram
  participant P as person
  participant S as gv-analyze skill
  participant B as good-vibes analyze
  P->>S: /gv-analyze
  S->>B: analyze --json
  B-->>S: digest
  S->>S: check inventory, read the cited guard files
  S->>S: rename clusters, pick a guard per cluster
  S->>S: check each lever's quality evidence
  S-->>P: report at .good-vibes/analysis/<timestamp>.md
```

The skill's rules, which are the only judgment the agent applies:

- Cite a cluster id or lever id for every suggestion. No id, no suggestion.
- For each cluster, pick the cheapest guard that prevents the issue and says why: a linter rule or config change, a new
  or tighter verify check, a test helper, one line in `AGENTS.md`, a repo lens, or a reviewer or worker prompt edit.
  Write the concrete snippet. A cluster with `repeated_next_round` high is a worker-side problem, so the guard is a
  prompt or a fixing check.
- Suggest a lens only when the cluster spans different changes, the concern applies to every future change, and the
  inventory has no lens that covers it. Name the narrowest `stages`, draft a guidance body short enough to ride in every
  reviewer prompt, and write the `[lenses.<name>]` table beside it, following the config rules for a lowercase slug, a
  unique title, and no built-in heading. Never suggest a lens for a one-off finding, a single-task repeat, or a worker
  round problem: a lens makes `check` fail every later change in its stage.
- For each fired lever, state what could be lost and whether the quality evidence supports it. Prefer moving work later
  (an expensive test or race run to the phase end or final gate) over removing it, and say when a check should stay
  early because it fails often.
- Rank by estimated wall time saved, then by recurrence. Say plainly when the history is too thin.
- Write the report to `.good-vibes/analysis/<timestamp>.md` (a gitignored runtime folder) and print its path. The skill
  edits no config, lint file, or prompt. A person turns the advice into a change, or adds a suggested lens with
  `gv-configure`.

The skill's embedded folder is `skills/analyze/`, so the step name is `analyze`, `good-vibes guide analyze` works, and
the harness name is `gv-analyze` under the `skill-prefix` change.

### Rejected options

- **Have the agent read run folders.** It burns context on logs and gives different groupings each time. Code reads
  once.
- **Cluster with an LLM or embeddings.** Cheaper to run and reproducible in code; the agent still gets to rename and
  merge clusters in the report, so a missed link costs little.
- **A fixed keyword classifier.** It misses any theme nobody listed. Normalized overlap finds themes it was not told
  about.
- **Build the digest on `runview`.** It needs a live worktree and git, and it exists to render one run. Reading the run
  folder is simpler and works after the worktree is gone.
- **Read opencode's database for timing.** It would split worker model time from tool time, but it covers one harness,
  sits outside the repo, and matches sessions to runs only by directory. A follow-up could record reviewer and worker
  turn time in checkpoints for every harness, which would shrink the `other` bucket. That change is out of scope here.
- **Let levers edit config.** Advice only. A person decides what speed is worth.

## Verification

Run the standard Go test and lint commands, plus `good-vibes docs lint`. Beyond that:

- **Fixture project.** Add `internal/analyze/testdata/project/.good-vibes/runs/…` with: a current-format run with
  rejections, a legacy run (`-r<round>` names, `blocker:` / `nit:` findings, no `###` verify headers, no usage), a
  stopped run, and a run with a corrupt verdict. Add a `.gitignore` exception for the fixture, as `runview` has.
  Golden-test the JSON digest and the text output, and assert both are byte-identical across repeated runs.
- **Round trip.** `gate.ParseLog` parses what `gate.Result.Log` writes for passed, failed, skipped, and reused checks,
  and for durations like `0s`, `4.1s`, and `1m3s`.
- **Finding grammar.** Parse the current form, wrapped continuation lines, a bullet with no path, and a legacy label.
  Nothing panics or drops a finding.
- **Clustering.** Two findings that differ only in path and line cluster. Two on different rules do not. Same-category
  findings join at a lower threshold than cross-category ones. Input order does not change the result.
- **Recurrence line.** Two findings in one run do not make a recurring cluster. Three across two runs do. `--min-count`
  and `--min-runs` move the line.
- **Timetable arithmetic.** For a fixture task, wall, worker, verify, and `other` add up. A run with no timing counts in
  coverage and in no sum. A stopped run adds no wall time.
- **Levers.** Each fires on a crafted case and stays quiet one step below its threshold. `defer-check` prints a failure
  that reached the final gate and a check that ran in the final gate. `insufficient data` prints below the gate minimum.
- **Lens inventory and advice.** The fixture project configures a lens with a guidance file. The digest lists it with
  its stages, the skill does not suggest that lens again, a cross-change theme in another concern gets the
  `[lenses.<name>]` table and a guidance draft, and a cluster confined to one change gets no lens suggestion. A lens
  whose guidance file is missing is listed with its error and the digest still builds.
- **Window.** `--since`, `--change`, and `--runs` select runs, with an injected clock.
- **Real history.** Run `good-vibes analyze --json` on this repo's 85 runs. It finishes in under two seconds, the
  default digest stays under about 60 KB, and coverage reports the runs it could not time. Spot-read the top clusters
  and check each quote traces to a real file.
- **Skill.** `good-vibes guide analyze` prints the skill. In a repo with no recurring findings, the skill's report says
  the history is too thin and suggests nothing for clusters.
- **Read-only.** After `analyze`, `git status` is clean and no run file changed.

## Risks

- **Over- or under-merged clusters.** A bad threshold groups unrelated findings or splits one theme. The digest prints
  each cluster's quotes and the thresholds, and the agent can merge or split in the report. A golden test on real-shaped
  findings catches a drift in the thresholds.
- **Thin history makes noise.** With 9 rejecting reviews across 85 runs here, a cluster may rest on three findings. The
  recurrence line and `insufficient data` guard this, and the report must state the sample size.
- **Speed advice that costs quality.** Moving a check later can push a failure to a costlier place. Each lever carries
  the failures its check caught and whether a later gate covers it, and the skill must weigh that. We would notice when
  a later `analyze` shows more failures reaching the final gate for a check that was deferred.
- **Estimates read as facts.** Saved time per cluster is an estimate because per-round time is not recorded. The digest
  labels it, and so must the report.
- **Format drift.** The verify log header and the finding grammar are parsed here but written elsewhere. `gate.ParseLog`
  sits beside its writer with a round-trip test, and the finding grammar is tested against the reviewer prompt's
  example, so a prompt edit that changes the grammar fails a test instead of silently emptying the analysis.
- **Missing reviewer time.** The `other` bucket mixes review and overhead, so a review-speed lever cannot be sized.
  Cadence advice rests on approval rates, and the report must say reviewer time is unmeasured.
- **A lens suggestion becomes a permanent gate.** A lens fails `check` on every later change in its stage, and its
  guidance rides in every reviewer prompt, so a careless suggestion taxes the repo long after the observed theme fades.
  The skill suggests one only for a theme that spans changes with no covering lens, names the narrowest stages, and a
  person adds it with `gv-configure` or a normal change.

## TODO

### Phase 1: Recurring findings

Complexity: medium (new read package over several record formats and clustering rule) Risk: low (read-only analysis
command)

- [x] Add `gate.ParseLog` beside `Result.Log`, returning each check's name, status, duration, and reuse note, with a
  round-trip test over every status and the duration spellings the writer produces
- [x] Add `internal/analyze` and `good-vibes analyze [--json] [--since] [--change] [--runs]`: load runs from
      `orchestrate.Store`, parse findings (current and legacy grammar), cluster them, and print coverage and clusters as
      text and as the digest JSON, with the fixture project, golden files, and the `.gitignore` exception

### Phase 2: Timetable and levers

Complexity: medium (derives timetable scopes and lever thresholds) Risk: low (deterministic digest output)

- [x] Add the timetable to the digest: per task, phase, run, check, and review scope, with `other` derived and runs that
  lack timing counted in coverage only; print the verify-time table and task-time line in the text output
- [x] Add the levers (`defer-check`, `order-checks`, `coarser-review-cadence`, `guard-cluster`) with their thresholds in
      the digest, `--min-count` and `--min-runs` flags, and the inventory of verify checks, configured lenses, and known
      guard files

### Phase 3: Skill and docs

Complexity: low (adds embedded skill and docs) Risk: low (skill text and living docs)

- [x] Add the embedded `analyze` skill (`name: gv-analyze`) with the rules above, including the lens suggestion rules,
  and the report path `.good-vibes/analysis/<timestamp>.md`; `init` writes it and `guide analyze` prints it
- [x] Docs: add `good-vibes analyze` and the digest fields to `docs/reference/commands.md`, a guide that explains how to
      read the report and act on a lever or a lens suggestion, a note in `docs/concepts/orchestrated-runs.md` on what a
      run folder keeps for analysis, the skill list in `README.md` and `AGENTS.md`, and a glossary entry for **Digest**
      (the deterministic summary `analyze` builds from run history)

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
