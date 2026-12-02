---
id: adr-run-select
title: Choose which run to resume
type: decision
summary: Let a person resume a named run, and keep the current newest-run behavior when they do not name one.
area: runs
closed: "2026-10-29"
---

# Choose which run to resume

## Context

`good-vibes implement <slug> --resume` always takes the newest run for a change. Runs outlive the loop that made them: a
change can be worked again after a run closes, a stopped run is the only record of what a worker tried, and a repaired
or copied `.good-vibes/runs` folder can hold several. Only the newest is reachable from the command line, even though
every run's state, transcripts, and checkpoints are still on disk.

`good-vibes watch` lists runs when several are unfinished, and `status` names the current run, but neither lets a person
continue a run other than the newest. The only workaround is to edit or delete files under `.good-vibes/runs`, which the
docs discourage.

The run id is the only stable name for a run, and `implement --resume` does not accept it. A person cannot pick which
run continues.

## Goals and non-goals

Support resuming a run by specific ID when multiple runs exist for a change. Non-goals: merging or reconciling divergent
runs.

## Decision

Let a person resume a named run, and keep the current newest-run behavior when they do not name one. Show the run id
where a person needs it, in `status`, `watch`, and the stop and resume hints, so it can be copied into the command. A
wrong id fails with the runs that do exist for that change and their status, instead of starting anything new; a done
run is refused as it is today.
