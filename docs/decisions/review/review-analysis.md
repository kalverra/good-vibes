---
id: adr-review-analysis
title: Find recurring review issues across runs
type: decision
summary: The binary gathers the facts and the agent reasons over them.
touched:
    - .gitignore
    - AGENTS.md
    - GLOSSARY.md
    - README.md
    - internal/analyze
    - internal/analyze/testdata
    - internal/analyze/testdata/project
    - internal/analyze/testdata/project/.good-vibes/runs/20261101-090000-current-change
    - internal/analyze/testdata/project/.good-vibes/runs/20261102-090000-legacy-change
    - internal/analyze/testdata/project/.good-vibes/runs/20261103-090000-stopped-change
    - internal/analyze/testdata/project/.good-vibes/runs/20261104-090000-corrupt-change
    - internal/analyze/testdata/project/docs/lenses
    - internal/cli
    - internal/gate
    - internal/lens
    - internal/templates
    - internal/templates/files
    - internal/templates/files/skills/analyze
related:
    - agent-access
    - analyze-reviews
    - commands
    - glossary
    - orchestrated-runs
area: review
closed: "2026-11-25"
---

# Find recurring review issues across runs

## Context

Every `implement` run keeps its reviews. Each reviewer verdict is saved in the run folder with its findings, and a
rejection sends the worker back for another round. A repo with dozens of runs holds hundreds of these findings.

Nobody reads them together. Each run is judged alone, so a reviewer can flag the same mistake in run after run: a missed
error check, a test that skips the failure path, a doc that was not updated. Every catch costs a round, which costs
tokens and time. The fix is often a lint rule, a verify check, a line in `AGENTS.md`, a repo lens, or a better prompt,
but nobody sees the pattern, so nobody writes the rule.

```mermaid
flowchart LR
  R1[run 1] --> F1[reviews: findings]
  R2[run 2] --> F2[reviews: findings]
  R3[run N] --> F3[reviews: findings]
  F1 --> X[read once, then forgotten]
  F2 --> X
  F3 --> X
```

## Goals and non-goals

**Why now:** the run folders are already a record of what reviewers catch, and the binary already assembles them in one
read model. The data exists and only the reading is missing. Each repeated finding that becomes a rule removes a round
from every later run.

**Success looks like:**

- A `/gv-analyze` skill reads the review history of a repo's runs and groups findings into recurring themes, with
  counts, the runs they came from, and a few quotes as evidence.
- For each theme it suggests the cheapest way to stop it: a lint rule, a new or tighter verify check, a test helper, a
  line in the project's agent instructions, a repo lens with short guidance, or a reviewer or worker prompt change. It
  says why it picked that one.
- The output is advice in a file a person reads. The skill changes nothing else.
- A theme seen once is not a pattern. The skill ranks by how often and how recently a finding recurs, and says so when
  the history is too thin to conclude anything.
- A lens is suggested only when a theme recurs across different changes and no configured lens already covers it,
  because a lens gates every later change in its stage. The skill names the stages and drafts the guidance.

**Non-goals:**

- Writing or applying the lint rules. A person or a normal change does that.
- Running automatically after each run or blocking a run.
- Judging worker or reviewer quality, or comparing models.
- Reading anything outside the repo's own run history.

## Decision

The binary gathers the facts and the agent reasons over them. Collecting findings from run folders is a deterministic
read, so code does it. Grouping similar findings and picking a fix is ambiguous judgment, so the skill does it.

```mermaid
flowchart LR
  subgraph Before
    BR[run folders] --> BN[no one reads across runs]
  end
  subgraph After
    AR[run folders] -->|binary: one read of all findings| AD[findings digest]
    AD -->|/gv-analyze| AG[agent groups themes]
    AG --> AO[report: themes and suggested guards]
    AO --> AP[person decides]
  end
```

A new read command in the binary builds the digest from the existing run read model, so the skill never walks run
folders itself. The `gv-analyze` skill, named with the prefix from `skill-prefix`, tells the agent to read the digest,
cluster findings, check what lint and verify rules and lenses the repo already has so it does not suggest a guard that
exists, and write the report.

This beats having the agent read run folders directly, which wastes context on logs and gets different answers each
time. It also beats a fixed keyword classifier in code, which would miss themes it was not written to expect. The digest
is a deterministic input; the clustering is where a model earns its cost.

The `effort` is `medium`: it adds a read seam over the run read model and a skill whose output quality depends on prompt
design, but it holds no state machine and writes no run records. This change adds a skill and a read command and does
not alter any module's responsibility or invariant, so it amends no high-level doc. The glossary gains no new term that
redefines an existing one.

## Overview

`good-vibes analyze` now reads every finished run folder into one deterministic digest, and the `gv-analyze` skill turns
that digest into advice. Nothing reads run folders directly except the binary, and nothing in the skill needs judgment
the digest can already answer.

```mermaid
flowchart LR
  subgraph Before
    BR[run folders] --> BF[review verdicts and verify logs]
    BF --> BX[read one run at a time]
    BX --> BN[recurring findings and gate cost stay hidden]
  end
  subgraph After
    AR[run folders] -->|good-vibes analyze| AD[digest]
    AD --> AC[coverage and clusters]
    AD --> AT[timetable by run, task, phase, check]
    AD --> AL[levers with quality evidence]
    AD --> AI[inventory of checks, lenses, guard files]
    AD -->|--json| AS[gv-analyze skill]
    AS --> AO[report at .good-vibes/analysis/timestamp.md]
    AO --> AP[person decides, then a normal change]
  end
```

## Consequences

- **Easier:** a reviewer's repeated catch becomes a writable rule. The digest names the cluster, counts the runs and
  changes, and prints the shortest quotes, so a person can choose a lint rule, verify check, `AGENTS.md` line, lens, or
  prompt edit instead of guessing.
- **Easier:** verify cost is now visible per check. The text view shows gates, failures, skips, reuse, medians, and
  share of verify time, so a slow check that rarely fails is a measured fact, not a suspicion.
- **Easier:** guard advice starts from what the repo already has. The inventory lists configured checks by gate, lenses
  with their stages and guidance size, and known guard files, so an agent does not propose a rule that exists.
- **Easier:** every clone and update gets the new skill. `init` and `update` write it through the existing
  embedded-skill walk, and `good-vibes guide analyze` prints it without a registry entry.
- **Harder:** two formats are written elsewhere and parsed here. The verify log header and the reviewer finding grammar
  can drift; a round-trip test and a test that reads the reviewer prompt's own example now fail on that drift instead of
  silently emptying the analysis.
- **Harder:** the analysis inherits the limits of the records. Runs with no `###` verify headers, no role usage, or
  legacy `blocker:`/`nit:` bullets produce weaker counts, and the digest must keep saying which numbers are partial.
- **Revisit:** the `other` time bucket is still review plus overhead. The final stage does record `reviewer-*` role
  time, but task and phase reviews do not, so a review-speed lever still cannot be sized.
- **Revisit:** the guard-file table checks the project root. In a worktree `.git` is a file, so real git hooks are
  invisible and the skill has to tell the agent to look by hand.

## Alternatives considered

- **Have the agent read run folders.** Rejected. It burns context on logs, and two runs of the skill group the same
  findings differently. One deterministic read in code makes the input stable and cheap.
- **Cluster with an LLM or embeddings.** Rejected. Token-overlap clustering is reproducible and needs no model call; the
  agent can still rename, merge, or split a cluster when its quotes justify it, so a missed link costs little.
- **A fixed keyword classifier.** Rejected. It only finds themes someone listed in advance. Normalized overlap finds
  themes nobody wrote down.
- **Build the digest on `runview`.** Rejected. `runview` needs a live worktree, the change copy, and git to render one
  run. Analysis must keep working after the worktree is gone, so it reads the run folder through `orchestrate` and
  `gate` directly.
- **Read opencode's session database for timing.** Rejected for this change. It splits worker model time from tool time,
  but covers one harness, sits outside the repo, and matches sessions to runs only by directory. Recording turn time in
  checkpoints for every harness is the durable fix.
- **Let levers edit config.** Rejected. A lever prints evidence and a status; a person decides whether the speed is
  worth the risk, and a normal change applies it.
- **One lever per rule instead of one per subject.** Rejected during implementation. A single `defer-check` or
  `guard-cluster` entry cannot be cited. Emitting `defer-check:<name>` and `guard-cluster:<id>` keeps every suggestion
  traceable to a specific check or cluster, at the cost of a longer lever list.

## Implementation notes

- **Four medians do not add.** The design said `other` was wall minus worker minus verify, which reads as a separate
  median. Summing independent medians produced an `other` of 2.4s beside a wall of 4m14s. Summaries now take the
  residual of the medians and clamp at zero; raw samples keep the exact subtraction, which can go negative when a worker
  window overlaps the previous checkpoint.
- **The design understated review timing.** It says no harness saves reviewer turn time. Final checkpoints do save
  `reviewer-*` role time, so the final stage's `other` includes it. Task and phase review time is still unrecorded.
- **Stopped runs are handled per scope.** Run totals exclude a stopped run because its idle gap would swamp them, but
  per-task and per-phase samples keep that run's finished tasks. The design only said run totals exclude it.
- **Legacy labels had to be recovered.** `orchestrate.ParseVerdict` strips `blocker:` and `nit:` before returning
  issues, so the analysis rescans the verdict body for the label and uses it as the legacy category. The current
  `[Category] path — rule. Fix:` grammar is read from the issue text.
- **Task counts are work units, not task numbers.** A cluster's `tasks` counts distinct `(run, phase, task)` triples, so
  task 1 in two changes counts twice. Counting task numbers alone would understate a theme that recurs across changes.
- **Windows without `--since` have no clock input.** `window.until` is written only when `--since` is set. A digest
  built without a window is therefore byte-identical across invocations, which the golden tests depend on.
- **Some verify logs have no time home.** Logs the parser does not recognize, such as `verify-rN.log` and
  `verify-integrate-panel-rN.log`, still count in the check table and the run verify total, but no task, phase, or final
  sum. Their time is in the run total and nowhere else.
- **An approved handoff with a nit reads as a rejection.** `ParseVerdict.Approved` requires no issues, so a handoff
  verdict of `approve` carrying one nit counts in the rejection rate. Review-scope counts inherit that rule.
- **Inventory keys are name plus run.** A same-named check with a different command in the other gate appears as a
  second row rather than merging. That keeps final-only checks such as `race` visible, which the lens and defer advice
  needs.
- **Path detection uses a fixed extension list.** `pathExtensions` decides what looks like a path when a finding puts no
  location in brackets. A new source type needs its extension added or its findings lose their path.
- **Real history exercises only the legacy dialect.** The 87 findings read during this change use legacy labels and
  produced no recurring cluster, so the current grammar and the recurring path are covered by the fixture and unit
  tests, not by real verdicts yet.

## Follow-ups

- **Record turn time in checkpoints.** Save reviewer and worker turn durations for every harness, so `other` shrinks,
  and `coarser-review-cadence` can be sized against time rather than approval rates alone. The design already marks the
  opencode database read as out of scope; this is the harness-neutral version.
- **Act on `defer-check:test`.** It fired on this repo during the change at 52% of verify time, with 11 failures in 269
  per-turn gates (4.1%). Weigh those catches and the final-gate coverage, then either move the check to a phase or final
  gate or record why it stays early.
- **Resolve git hooks through the real git directory.** Teach the guard inventory to follow a worktree `.git` file and
  `core.hooksPath`, and drop the skill's manual-hook caveat once the digest can see them.
- **Separate nits from rejections.** Teach review-scope counting to treat an approved verdict with nits as an approval,
  or to report nits as their own column, so handoff rejection rates stop including them.
- **Infer path extensions.** Read source types from the repo or config instead of `pathExtensions`, so a finding in a
  language the list does not know still gets a path and a package.
- **Revisit clustering on current-format history.** Once enough runs use the `[Category] path — rule. Fix:` grammar,
  re-run the analysis and check that cluster names, thresholds, and quotes still read well. Today's sample cannot
  exercise that path.
- **Attribute unknown verify logs.** Give `verify-rN.log` and integration-panel logs a scope, or count their time as
  explicitly unattributed in coverage, so a run total and its task sums can be reconciled.

## Docs checked

- docs/concepts/orchestrated-runs.md — still true: the diff adds only a reader (`gate.ParseLog`) beside the verify log
  writer and leaves the writer's `### <check> (<status>, <duration>)` format unchanged, and the doc's added analyze
  paragraph and budget bump are gone. (claude@claude-sonnet-5-5)
