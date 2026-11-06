---
slug: herdr-runner-usage
status: implementing
created: "2026-11-05"
effort: medium
---

# Record usage for Herdr-run agents

## Context

The good-vibes panel in the Herdr app shows a run's active time, tokens, and spend at the run, phase, and agent levels.
With the Herdr runner, it shows time and nothing else. No tokens, no dollars.

The panel is not at fault. It draws spend whenever the run's usage says a cost is known. The gap is upstream. With the
headless runner, good-vibes reads the harness's JSON stream as the turn runs, and that stream carries token counts and,
for Claude Code, the turn's total cost. The Herdr runner runs each agent as an interactive terminal instead. It sends a
prompt, waits for the agent to settle, and copies the last screenful of output into the transcript. Nothing in that path
ever sees a token count, so every Herdr turn records wall-clock time and zero usage.

The Herdr runner is the default inside the Herdr app once its setup is accepted, so this is the common case there. A
person watching a long run cannot see what it costs, and the run summary, `watch`, and `status --json` all under-report
it.

## Goals and non-goals

**Why now:** the Herdr app is now the main way to watch a run, and the board proposed in `herdr-board` puts spend on
every card. Both are hollow without usage.

**Success looks like:**

- A run on the Herdr runner with Claude Code, OpenCode, or Antigravity records input, output, and cache tokens per turn,
  per role, in the same run state the headless runner fills.
- Spend appears whenever good-vibes knows the model's price. When it does not, tokens still show and spend reads as
  unknown, not $0.00.
- The panel, `watch`, `status --json`, and the run summary show the numbers with no change of their own.
- A turn's usage is counted once, even when the agent is kept alive across many turns.

**Non-goals:**

- Usage for the generic adapter under the Herdr runner. It keeps today's behavior. The seam this change adds makes it a
  local follow-up.
- Exact billing. Spend is an estimate from published prices, and it may drift from the invoice on discounts or tier
  changes.
- Usage for a turn that was already in flight when the run stopped and is settled by a resume. That turn records time
  only.

## Decision

Read usage from the harness's own session store after each turn. Each supported harness keeps one, and the Herdr runner
knows where to look:

- **Claude Code** writes every assistant message, with its model and token counts, to a JSON-lines file per session. The
  runner starts each Claude agent with a session id it picks (`--session-id`), so it knows exactly which file to read.
- **OpenCode** records every session in its own store, with token counts and a cost per assistant message — the same
  cost its batch stream reports. `opencode session list` and `opencode session export` read that store as JSON, so the
  runner asks the CLI for the worktree's newest session and totals its messages.
- **Antigravity** writes each conversation to a JSON-lines transcript under `~/.gemini/antigravity-cli/brain/`, and its
  `history.jsonl` index maps conversations to workspaces. Planner steps carry token counts but no cost and no model, so
  the runner finds the worktree's newest conversation and prices its tokens with the model it launched the agent with.

After each turn the runner sums the session's unique records, subtracts what it already counted, and hands the
difference back with the turn's result. The orchestrator folds that into the active task's usage the same way it folds
the streamed usage from a headless turn today.

The harness's own cost comes first. When a harness records spend in its session store, as OpenCode does, good-vibes uses
that number, the same one its batch stream reports today. Only when the record has no cost, as with Claude's log and
Antigravity's transcript, does good-vibes estimate spend from the model price catalog it already caches for the preview
screen. Pricing happens in the runner, not the harness. That keeps the harness package free of network and cache
concerns, and it keeps tokens exact even when a price is missing.

This beats the alternatives. Parsing the terminal screen is fragile and shows no counts. A status-line hook passed
through Claude's settings would give the exact dollar figure, but it relies on a UI feature, only fires while the screen
draws, and adds a second moving part per agent. Switching the Herdr runner to batch mode would give up the interactive
agent, which is the point of the runner. Effort is medium: the pieces are small, but they cross the harness, runner,
orchestrator, and pricing packages, and the log formats belong to other tools.
