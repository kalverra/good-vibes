# Design: Record usage for Herdr-run agents

## Context

Usage reaches run state through one path today. `lane.callHarness` (`internal/orchestrate/lane.go`) wraps the turn's
`req.Stdout` in a `logWriter` (`internal/orchestrate/session.go`). The writer runs each line through the adapter's
`harness.LineNarrator`. Each `harness.Note` that carries a `Usage` goes to `lane.addRoleUsage`, which records it in the
cursor's `InFlight` window, and the writer sends an `EventUsage` to the observer. `addRoleDuration` records the turn's
wall clock no matter what the harness reports.

The Herdr runner (`internal/runner/runner.go`) wraps the real adapter in a `roleAdapter`. It starts the agent with
`harness.Starter.Start`, sends the prompt through the host, waits, and then writes the pane's last 400 lines to
`req.Stdout` (`transcript`). That text is a screen, not stream JSON, so the Claude narrator rejects every line and no
usage note is ever made. `settled()` and `blocked()` return a `harness.Result` that holds no usage.

Facts this design relies on:

- `claude --session-id <uuid>` starts an interactive session with a chosen id. Claude Code appends the session to
  `<config>/projects/<encoded cwd>/<uuid>.jsonl`, where `<config>` is `$CLAUDE_CONFIG_DIR` or `~/.claude`. Each
  assistant line has `message.model`, `message.id`, and `message.usage` with `input_tokens`, `output_tokens`,
  `cache_creation_input_tokens`, and `cache_read_input_tokens`. One message is written as several lines, one per content
  block, and they repeat the same id and usage. Sub-agent sessions live in
  `<config>/projects/<encoded cwd>/<uuid>/subagents/*.jsonl` when present. The log has no cost.
- `opencode session list --format json`, run in a directory, lists that project's sessions newest first, and
  `opencode session export <id>` prints one JSON document: `info.cost` and `info.tokens` hold session totals, and each
  assistant message carries `model` (`id` and `providerID`), `cost`, and `tokens` with `input`, `output`, `reasoning`,
  and `cache.read`/`cache.write`. The cost is the number OpenCode's batch stream reports. Both subcommands are local
  reads; neither touches the network. OpenCode v2.2 also lets `--session` create a session with a chosen id, but a
  pinned id goes stale the moment someone runs `/clear` in the pane, so this design discovers the newest session instead
  of pinning one.
- Antigravity appends every step to `~/.gemini/antigravity-cli/brain/<conversation-id>/.system_generated/logs/`, as
  `transcript_full.jsonl` with a truncated `transcript.jsonl` beside it. `PLANNER_RESPONSE` lines carry `input_tokens`,
  `cache_read_tokens`, and `output_tokens`, but no cost and no model. `~/.gemini/antigravity-cli/history.jsonl` indexes
  conversations by `workspace` and `conversationId`, so the worktree's newest entry names the file to read.
  `--conversation` only resumes; there is no way to pin a new conversation's id.
- `internal/pricing` already resolves `(harness, model)` to a `pricing.Price` in USD per million tokens for input,
  output, cache read, and cache write. `cli.command.cachedPrices` reads its cache without touching the network.
- A runner session token lives only in its process. A resumed run starts fresh agents, except for a pending turn that
  settles in its live terminal (`roleAdapter.resume`).

## Approach

**A result can carry usage.** Add `Usage *harness.Usage` to `harness.Result`. `callHarness` folds it in after `Run`
returns, through one lane helper that `logWriter.emit` also uses:

```go
// recordUsage folds one usage delta into the active window and tells the display.
func (l *lane) recordUsage(role string, agent int, spec Role, usage harness.Usage)
```

A headless adapter leaves `Result.Usage` nil, so nothing is counted twice. Add `CacheWriteTokens` to `harness.Usage`
next to `CacheReadTokens`. It is part of `InputTokens` and only feeds pricing. `orchestrate.Usage` does not need it.

**The harness reads its own store.** Add two optional pieces to the harness package:

```go
// Request.SessionPin asks Start to open a session with this id, so a host can
// find the session's log later. Empty means the harness picks.
SessionPin string

// Ledger reads a hosted session's own record of spend, keyed by model. An
// empty session asks a harness that can discover one for the newest session in
// dir; a harness that needs the pin returns nothing. The returned id says which
// session was read, so a caller can spot a switch. A total sets HasCost only
// when the harness itself recorded the cost.
type Ledger interface {
	SessionUsage(dir, session string) (totals map[string]Usage, id string, err error)
}
```

The harness's own cost always wins over an estimate. It is the same number its batch stream reports, so a turn costs the
same under either runner. Claude's session log and Antigravity's transcript record no cost, so their totals leave
`HasCost` false and the runner prices them. OpenCode's store records a cost per message, so its totals return with
`HasCost` set and skip pricing.

Each adapter implements `Ledger` against its own store:

- `claudeAdapter.Start` adds `--session-id <pin>` when `SessionPin` is set. `claudeAdapter.SessionUsage` finds
  `<config>/projects/*/<session>.jsonl` by glob, not by encoding `dir`, because the id is unique and the encoding
  belongs to Claude Code. It reads that file and any `<session>/subagents/*.jsonl`. It keeps the last usage seen per
  `message.id` and skips `<synthetic>` models. It returns totals per model. A file that does not exist yet returns an
  empty map and no error. An empty pin returns an empty map, because the id is the only way to pick the right log.
- `opencodeAdapter.SessionUsage` ignores the pin (OpenCode's `--session` predates id creation on some installs, and a
  pinned id goes stale after `/clear`). It runs `opencode session list --format json` in `dir`, takes the newest
  session, and runs `opencode session export <id>`. It sums the export's assistant messages per `providerID/id`, tokens
  and cost alike, so a model switch mid-session still bills each model at its own recorded cost. A missing or empty
  session list returns an empty map and no error.
- `agyAdapter.SessionUsage` ignores the pin for the same reason. It scans `~/.gemini/antigravity-cli/history.jsonl` for
  the newest entry whose `workspace` is `dir`, then reads that conversation's `transcript_full.jsonl` (falling back to
  `transcript.jsonl`). It sums `PLANNER_RESPONSE` steps per model; today's lines carry no model, so the totals land
  under one empty key and the runner prices them with the model it launched the agent with. A missing index or
  transcript returns an empty map and no error.

The generic adapter does not implement `Ledger` and keeps today's behavior.

**The runner prices the delta.** `runner.Options` gains `Prices *pricing.Catalog`. `roleAdapter` gains `pin string`,
`model string`, `ledgerID string`, and `counted map[string]harness.Usage`. When `ensure` starts an agent and the inner
adapter is a `Ledger`, it makes a new UUID, passes it as `SessionPin` (adapters that cannot pin ignore it), remembers
the request's model, and resets `counted` and `ledgerID`. After every turn that sent a prompt (`finish`, and the blocked
return after a prompt), the runner:

1. reads `SessionUsage(worktree, pin)`;
2. resets `counted` when the returned id changes, so a `/clear` or `/new` in the pane starts a fresh baseline instead of
   a negative delta;
3. subtracts `counted` per model and stores the new totals;
4. keeps each model's delta cost as given when the ledger recorded it, and otherwise prices the delta with
   `Prices.Price(harness, model)` and the new `pricing.Price.Estimate` — an empty model key, as Antigravity returns
   today, prices at the model the agent was launched with;
5. returns the summed delta as `Result.Usage`, or nil when it is zero.

`HasCost` is true only when every model in the delta has a cost, recorded or priced. Otherwise the tokens stand and the
cost is unknown, which the displays already render. A read error goes to `warnOnce` and the turn returns no usage; it
never fails the turn. `resume` in a new process has no pin and returns no usage, as the proposal accepts.

```go
// Estimate prices token counts at this rate. Fresh input is input minus both
// cache parts. A zero cache rate falls back to the input rate.
func (p Price) Estimate(input, cacheRead, cacheWrite, output int) float64
```

**Plumbing.** `orchestrate.Options` gains `Prices *pricing.Catalog`, and `lane` passes it to `herdrrunner.New`.
`implement` sets it from the catalog the start screen loaded, or else `cachedPrices()`. The run path makes no network
call. A nil catalog means tokens only.

**Rejected.** Parsing the screen gives no counts. A status-line command in `--settings` gives Claude's exact cost but
runs only while the UI draws, needs a helper process per agent, and still needs a ledger for tokens. Byte offsets into
the log were rejected for a re-read with a per-model running total: the files are small, and totals are immune to
partial lines and rewrites.

## Verification

- Harness, Claude: fixture logs cover repeated message ids (counted once), two models in one session, a sub-agent file,
  a `<synthetic>` line, a half-written last line, and a missing file (empty, no error). `Start` with a pin adds
  `--session-id`; without one the argv is unchanged.
- Harness, OpenCode: a fake `opencode` on PATH answers `session list` and `session export` from fixtures. Tests cover
  two models in one session (each billed at its own recorded cost), a message with no cost, an empty session list
  (empty, no error), and a failed subcommand (error, no usage).
- Harness, Antigravity: fixture `history.jsonl` and transcripts cover the newest-workspace pick, a workspace with
  several conversations, planner steps summed once, the `transcript.jsonl` fallback, and a missing index (empty, no
  error).
- Pricing: `Estimate` with all four rates, with zero cache rates, and with cache reads larger than input clamped to zero
  fresh input.
- Runner, with the fake host and a fake ledger adapter: two turns on one agent return only each turn's delta; a fresh
  agent resets the count; a changed ledger id resets the count; a ledger-recorded cost is used as given even when the
  catalog has a different price; a session mixing a recorded-cost model and an unrecorded one prices only the second; an
  empty model key prices at the launched model; an unknown model with no recorded cost returns tokens with `HasCost`
  false; a ledger error warns once and returns nil usage; a non-ledger adapter returns nil usage; `resume` returns nil
  usage.
- Orchestrate: a fake adapter that returns `Result.Usage` lands in the task's `InFlight` and the role totals, then in
  the checkpoint, and sends one `EventUsage`. A headless stream with a narrator is not counted twice.
- End to end: run a two-task change with `runner = "herdr"` in the Herdr app, once per supported harness. The panel's
  telemetry strip and agent pills show tokens and spend. `status --json` and the run summary agree. For Claude the spend
  is within a few percent of Claude Code's own `/cost` for the worker session; for OpenCode it matches
  `opencode session export`'s `info.cost`; for Antigravity the tokens match a sum of the transcript's planner steps.
- `go test ./...`, `golangci-lint run`, and `good-vibes docs lint` pass.

## Risks

- **A harness changes its store layout.** The reader then finds no file or no usage, and spend goes back to unknown. It
  never breaks a run. The fixture tests pin today's shapes; a run that shows time but no tokens is the signal.
- **The agent runs under another config dir.** The runner reads the same environment the agent inherits, so this only
  breaks if someone changes `CLAUDE_CONFIG_DIR` inside the agent's shell. Same signal as above.
- **Discovery picks the wrong session.** OpenCode and Antigravity reads take the newest session for the worktree, so a
  person running the same harness in the run's worktree by hand would mix their usage into the run's. Run worktrees are
  dedicated, and Claude's pin avoids this for the default harness.
- **OpenCode's CLI changes its subcommands.** `session list` and `session export` are the read path; if they change, the
  ledger errors, the runner warns once, and the turn records time only.
- **Antigravity usage is priced at the launched model.** The transcript records no model, so a `/model` switch in the
  pane misprices later turns. Tokens stay exact.
- **Prices drift or a model is missing from the catalog.** Spend shows as unknown or slightly off. The guide calls spend
  an estimate.
- **Double counting.** If an adapter both streams usage and returns `Result.Usage`, it would count twice. Only the Herdr
  runner sets `Result.Usage`, and a test pins that headless turns leave it nil.

## TODO

Effort: medium (small pieces, but they cross the harness, runner, orchestrate, pricing, and cli packages, and the log
format belongs to another tool)

### Phase 1: Turn results carry usage

- [x] Add `harness.Result.Usage` and `harness.Usage.CacheWriteTokens`. Fold a result's usage into the active window
  through a new `lane.recordUsage` that `logWriter.emit` also uses, with tests that a returned usage reaches
  `InFlight`, the role totals, and one `EventUsage`, and that headless turns are not counted twice.
- [x] Add `pricing.Price.Estimate` and thread `Prices *pricing.Catalog` from `implement` through `orchestrate.Options`
  to `herdrrunner.Options`, using the start screen's catalog or the cache, never the network.

### Phase 2: Read harness session stores under the Herdr runner

- [x] Add `Request.SessionPin` and the `harness.Ledger` interface. Make `claudeAdapter.Start` pass `--session-id` and
  implement `claudeAdapter.SessionUsage` over the session log and its sub-agent files, with fixture tests.
- [x] Implement `opencodeAdapter.SessionUsage` over `opencode session list` and `opencode session export`, summing
  assistant messages per model with their recorded costs, with a fake-CLI fixture test.
- [x] Implement `agyAdapter.SessionUsage` over `history.jsonl` and the conversation transcript, summing planner steps
  under an empty model key, with fixture tests.
- [x] Make `roleAdapter` pin a UUID on each new ledger-backed agent, read and price the per-turn delta after each
      prompted turn, and return it as `Result.Usage`. A cost the ledger recorded is used as given; only a missing cost
      is priced from the catalog, with the launched model standing in for an empty key. A changed ledger id resets the
      baseline. Cover deltas, resets, recorded versus priced cost, unknown prices, read errors, non-ledger adapters, and
      resume with runner tests. Docs: update the telemetry and limits sections of `docs/guides/herdr.md` and the usage
      accounting section of `docs/concepts/orchestrated-runs.md`.
