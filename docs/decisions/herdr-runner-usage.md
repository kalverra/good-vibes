---
id: adr-herdr-runner-usage
title: Record usage for Herdr-run agents
type: decision
summary: Read usage from the harness's own session store after each turn.
area: herdr
closed: "2026-11-06"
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

## Consequences

- A Herdr-run turn now records tokens and spend, so the panel's telemetry strip, `watch`, `status --json`, and the run
  summary show the same numbers they already show for headless runs. No display code changed.
- The orchestrator counts a returned usage through the same `lane.recordUsage` path as a streamed one, so a parallel
  lane, a checkpoint, and the open in-flight window all agree without new summing rules.
- The pricing and network concerns stay out of `internal/harness`. A ledger returns raw totals per model and says
  whether the harness recorded a cost; only the runner prices the rest, so tokens stay exact when a price is missing.
- Joining the seam is local work: a harness with a session store implements `SessionPin` and `Ledger` and gets usage
  under the Herdr runner. The generic adapter is the remaining candidate.
- Three readers now depend on undocumented, unversioned formats: Claude Code's JSON-lines project store, OpenCode's
  `session list`/`session export`, and Antigravity's `history.jsonl` plus transcript. Fixture tests pin today's shapes,
  and a format change costs usage, not the run.
- OpenCode and Antigravity identify a session by discovery, so a person running the same harness by hand in the run's
  worktree mixes their usage into the run. Run worktrees are dedicated, which makes this rare but not impossible.
- Usage becomes visible when the turn settles, so a long turn shows time and then adds tokens at once instead of
  streaming them the way a headless turn does.
- Revisit: whether a shrinking session total should clamp or reset, whether a stalled Claude log should trigger a fresh
  agent, and whether discovery is worth keeping now that the pin path exists.

## Alternatives considered

- **Parse the terminal screen.** Rejected: it is fragile, it needs a per-harness regex for a formatted UI, and a screen
  capture carries no token counts.
- **Install a Claude Code status-line hook.** Rejected: it gives the exact dollar figure, but it relies on a UI feature,
  fires only while the screen redraws, and adds a settings file and a moving part per agent.
- **Switch the Herdr runner to batch mode.** Rejected: it would give up the interactive agent, which is the runner's
  whole point.
- **Keep the change to Claude's log only.** The original scope read Claude's session log because it was the default
  harness. Implementation extended the same seam to OpenCode and Antigravity, whose local stores answer the same
  question, so a person running either harness sees spend without a second change.
- **Pin OpenCode and Antigravity sessions.** Rejected: OpenCode's `--session` predates id creation on some installs, and
  a pinned id goes stale after `/clear`; Antigravity's `--conversation` only resumes and cannot name a new id. Discovery
  by newest workspace session is the only portable read.
- **Have the harness count usage as it runs, as the headless adapters do.** Rejected: it would count a turn twice
  wherever an adapter also returns `Result.Usage`. Returning one delta per prompted turn keeps a single rule for both
  runners.

## Implementation notes

- The design promised that an empty session means "newest session in `dir`". Claude cannot do that: the pin is the only
  way to pick the right project log. Only harnesses that discover sessions honor the empty case, and the runner never
  asks with an empty pin, so the clause survives for tests and for a future caller that wants it.
- OpenCode's export has two shapes in the wild: older exports nest the message under `info`, newer ones keep `type`,
  `model`, `cost`, and `tokens` at the top level. The reader accepts both.
- Antigravity's transcript carries no model, so its totals land under one empty key and the runner prices them at the
  model it launched the agent with. Tokens stay exact, but a `/model` switch in the pane misprices later turns.
- The design and the docs first said a `/clear` starts a new baseline everywhere. Claude's reader returns its pin as the
  session id, so a `/clear` is invisible there and the pinned log simply stops growing. The docs now separate pinned
  Claude from the discovery harnesses.
- `Price.Estimate` falls back to the input rate when a cache rate is zero, and clamps fresh input to zero when cache
  reads exceed the inclusive input count, so an odd catalog entry cannot produce negative spend.
- The price catalog is snapshotted when the run starts. A refresh on the start screen after that point does not reach a
  live run, which keeps the runner offline but makes spend slightly stale until the next run.
- A pending turn that a resume settles records no usage, because the pin lives only in the process that started the
  agent. `resume` also starts a fresh agent on the next prompted turn, which is where the baseline resets.
- Reads are best effort. An adapter error warns once per agent and the turn keeps its active time; a delta whose totals
  carry no cost for some model reports tokens with `has_cost` false rather than a guessed number.
- `go test ./...`, `golangci-lint run`, and `good-vibes docs lint` pass on the merged tree. The end-to-end check against
  each harness's own accounting was not run.

## Follow-ups

- Floor each model's delta at zero, or reset the baseline when a total shrinks, so an OpenCode compaction or undo, or a
  transcript rewrite under the same session id, cannot report negative tokens and cost.
- Give `opencode session list` and `session export` a short context timeout. A hung CLI currently stalls the turn
  instead of warning and leaving it with active time only.
- Notice a stalled Claude log. If a `/clear` moves Claude to a new session, find the newer log or start a fresh agent
  instead of silently reporting no usage for the rest of the run.
- Add a runner test that carries `CacheWriteTokens` from a ledger delta through `Price.Estimate`; today's deltas cover
  cache reads only.
- Settle the empty-pin clause in `harness.Ledger`: drop it, or let the OpenCode and Antigravity readers use it so the
  runner can stop pinning a session nobody reads.
- Run the end-to-end check per harness: a two-task `runner = "herdr"` change, with the panel, `status --json`, and the
  summary compared to Claude Code's `/cost`, `opencode session export`'s `info.cost`, and a sum of the Antigravity
  planner steps.
- Feed a refreshed price catalog into a running run, so a price updated on the start screen applies without waiting for
  the next run.
