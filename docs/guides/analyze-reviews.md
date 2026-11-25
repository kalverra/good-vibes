---
id: analyze-reviews
title: Analyze review history
type: guide
summary: Run good-vibes analyze, read the digest behind the gv-analyze report, and turn a cluster or lever into one concrete guard or speed change.
tags: [analyze, reviews, findings, speed, lenses, digest]
related: [commands, orchestrated-runs, config]
covers:
  - internal/analyze
---

# Analyze review history

Every finished run leaves its reviewer verdicts, verify logs, and checkpoints in `.good-vibes/runs/<id>/`.
`good-vibes analyze` reads them together and builds one digest. The `gv-analyze` skill reads that digest and writes a
report, so the agent never opens a run folder or hunts through logs.

## Run it

Start with the text view:

```sh
good-vibes analyze
```

It prints coverage, a cluster table, verify time by check, one task-time line, and every speed lever with its status.
Narrow the window when you want a recent answer, not the whole history:

```sh
good-vibes analyze --since 30d
good-vibes analyze --change rate-limit-api
good-vibes analyze --runs 20
```

For the report, run the skill (`/gv-analyze` in a harness) or ask an agent to follow `good-vibes guide analyze`. The
skill runs `good-vibes analyze --json`, then writes `.good-vibes/analysis/<timestamp>.md` and prints its path. That
folder is gitignored runtime state: the skill edits no config, lint file, or prompt.

`--min-count` and `--min-runs` move the line for a recurring cluster; the default is three findings across two runs.
`--full` adds every finding to each cluster and makes the digest large, so use it only when the quotes are not enough.
The command reads the merged config for its inventory, so `--set` and the user config layer apply.

## Read coverage first

The digest opens with how many selected runs have findings, verify logs, and task timing, then review files, findings,
and any unreadable files. A run with no timing still counts in coverage and in no average.

Say the sample size before giving advice. A repo with nine rejecting reviews cannot support a strong claim about a
theme, and the report should say that plainly instead of inventing a pattern. Check `unreadable_files` too: a corrupt
verdict is skipped, not guessed at.

## Read a cluster

A cluster is a group of finding bullets that say the same thing after paths, line numbers, and identifiers are
normalized. Its `id` is citable: `cluster-01`, then so on.

- `count`, `runs`, `changes`, and `tasks` say how wide the pattern is. A repeat inside one task is weaker evidence than
  the same finding in three changes.
- `first_seen`, `last_seen`, `reviewers`, `categories`, `top_paths`, and `top_packages` say where and when it happens.
- `quotes` are the shortest real bullets, with the file they came from. Use them to rename the digest's three-token
  `name` into a theme a person recognizes.
- `repeated_next_round` counts findings flagged again in the next round of the same task. A high number means the worker
  did not fix the issue after being told, which points at the worker prompt or a fixing check, not a missing reviewer
  rule.

## Turn a cluster into a guard

Pick the cheapest guard that prevents the issue. Work down this list and name the one you chose:

1. A linter rule or config change. Write the exact setting.
2. A new or tighter verify check. Write the `[[implement.verify.checks]]` table, with `paths` so it runs only when its
   files change.
3. A test helper or a fixture that makes the right thing easy.
4. One line in `AGENTS.md` or a repo skill, when the rule is about how work is done.
5. A repo lens, when the concern belongs in every proposal, design, or review of a stage.
6. A reviewer or worker prompt edit, when the issue is about what the reviewer asks for or how the worker fixes it.

Read `inventory` first so you do not propose a check, lens, or guard file the repo already has. If an existing guard
nearly covers the issue, say how to tighten it instead of adding a second one.

## Act on a speed lever

Each lever has an `id`, a `rule`, a `status`, a `summary`, and evidence. Status is one of `fires`, `does not fire`,
`insufficient data`, or `not applicable`. A quiet rule is still worth reading: `insufficient data` says the history
cannot answer the question yet.

- `defer-check:<name>` fires when one check takes a large share of verify time and rarely fails. Read its `catches` and
  `final_failures`: those are the failures it did catch, and any that reached a later gate. Prefer moving an expensive
  check to the phase end or final gate over deleting it, and keep it early when it fails often.
- `order-checks` fires when the configured order differs from sorting by failure rate per second. Keep every fixing check
  before every reading check; a reorder that lets a reader fail first wastes the fixer's pass.
- `coarser-review-cadence` fires when task reviews approve on the first round almost every time. Read the rejections it
  lists and whether their themes show up again in later phase or final reviews.
- `guard-cluster:<id>` points back at a recurring cluster and estimates the wall time its rounds cost. The estimate
  assumes equal round time, so the report must label it as an estimate.

Say what a move could lose before recommending it. Reviewer turn time is not recorded, so the job cannot be sized; the
`other` bucket mixes review time with overhead. Neither number supports a claim about review speed.

## Suggest a lens only when it belongs everywhere

A lens adds a section to every proposal or design in its stage and rides in every reviewer prompt. It also makes
`check` fail every later change that leaves it empty, so a careless suggestion becomes a permanent tax.

Suggest one only when all three hold:

- the cluster spans different changes,
- the concern applies to every future change,
- no configured lens already covers it.

Name the narrowest `stages` (`proposal`, `design`, or `review`), keep the guidance body at or under
`thresholds.lens_guidance_short_bytes`, and write the `[lenses.<name>]` table beside the draft. Use a lowercase slug, a
unique title, and no built-in heading. Never suggest a lens for a one-off finding, a single-task repeat, or a worker
round problem; those want a guard or a prompt change.

The skill only writes the suggestion. A person adds it with `gv-configure` or a normal change.

## What the report can and cannot say

- Code owns the grouping, so the same runs produce the same digest and the same clusters.
- The agent may rename, merge, or split a cluster when the quotes support it, but it keeps the original id.
- Counts come from what the run folder saved. Older runs without `###` verify headers or role timing are weaker
  evidence, and the report should say which numbers are partial.
- Every suggestion cites a cluster id or lever id. Advice without an id is not grounded in the digest.
