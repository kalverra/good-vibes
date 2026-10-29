# Design: Show how to find a run's agents

## Context

The Herdr guide explains the sidebar, the runner, blocked turns, and pane lifetime. It names agents by example
but gives no way to look them up. Herdr's own `agent list` and `agent focus` are the authority.

## Approach

Add a "Find the agents" section after "Run agents in panes" and before "When an agent blocks". It shows:

```sh
herdr agent list
herdr agent focus gv-r1-3f2a1c
```

It explains the name shape: `gv-`, then `w` for the worker or `rN` for reviewer N, then a short hash of
the run id. The stop
reason names the agent the same way. Transcript files are named by phase, task, and round, not by agent.

No code changes. `docs/llms.txt` describes docs by front matter, so the guide's summary does not change.

## Risks

- Herdr's `agent focus` spelling or behavior could change. The guide points at `herdr agent` for the full list.
- A second place that names the prefixes could drift from `internal/runner`. The guide already names examples;
  this adds the rule, not new behavior.

## TODO

### Phase 1: Guide

- [x] Add a "Find the agents" section to docs/guides/herdr.md
- [x] Docs: update docs/guides/herdr.md and confirm docs/llms.txt needs no change
