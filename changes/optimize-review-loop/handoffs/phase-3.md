# Phase 3 handoff

## Done

- `internal/orchestrate/state.go`: `Checkpoint` gained `InputTokens`, `OutputTokens`, and `CacheReadTokens`, all
  `omitempty`. The struct comment now says a phase's final checkpoint also carries the handoff turn's spend and tokens.
- `internal/orchestrate/task_totals.go`: added `taskUsageTotals` with duration, USD cost, and the three token counters.
  `addTaskUsage` accumulates tokens even when a harness reports no USD cost. Added a second usage window for the
  end-of-phase worker turn (`beginHandoff`, `handoffTotals`, `clearHandoff`) and shared the delta math in
  `taskUsageTotals.add`.
- `internal/orchestrate/run.go`: the runner now holds one `taskUsage` value instead of separate `taskCost`/`taskHasCost`
  fields. `approve()` writes the task's tokens into its checkpoint. `endPhase()` opens the handoff window around only
  the handoff `runWorker()` call, then `checkpointHandoff()` adds the handoff cost and tokens to the phase's final
  checkpoint alongside the handoff tree.
- `internal/harness`: `Usage` carries `CacheReadTokens`, populated from `cache_read_input_tokens` (Claude),
  `cache_read`/`cache_read_tokens` (OpenCode), and `cache_read_tokens` (Antigravity). `InputTokens` keeps its old
  meaning, so existing display totals do not change; cache reads are a subset, not a separate sum.
- `internal/orchestrate/state_test.go`: extended `TestRunRoundTrip` with tokens, added `TestCheckpointTokensRoundTrip`
  for a token-only checkpoint with no USD cost, and added `TestCheckpointTokensUseSchemaNamesAndOmitEmpty` for the JSON
  names and `omitempty` behavior.
- Docs: `docs/concepts/orchestrated-runs.md` lists the recorded fields, explains token-only harnesses and cache-read
  semantics, and documents that the final phase checkpoint carries the handoff turn.

## Deviations

- The design's `Checkpoint` schema needs a cache-read figure, but `harness.Usage` had no cache field. Its `InputTokens`
  folded fresh and cached tokens together. This phase added `CacheReadTokens` to `harness.Usage` and populated it in the
  three narrators. `InputTokens` still includes cache reads, so TUI and existing totals are unchanged.
- The design allowed persisting handoff spend into "the final checkpoint or run totals." This phase chose the final
  checkpoint of the phase, the snapshot that already absorbs the handoff tree and design edits. No new `Run` fields were
  added.
- "Phase spend" here means USD cost and tokens. The handoff turn's duration is not added to `DurationMS`, so a task's
  recorded time stays its own.
- `taskTotals()` now returns a `taskUsageTotals` value instead of three separate values. Its only caller was
  `approve()`.

## Open issues

- Handoff reviewer turns still run outside task and handoff accounting. Phase 3 records the worker handoff turn only, so
  run spend still omits those reviewer turns when a handoff review runs.
- The last checkpoint in each phase now mixes task and handoff spend. The dashboard plan and phase totals attribute it
  to the phase's last task. That matches real spend and is documented, but it is no longer strictly per-task.
- A phase with no checkpoint (for example, no tasks) drops its handoff usage, because there is no checkpoint of that
  phase to fold it into.
- Usage is collected through the observer's narrators. A caller that starts a run with no `Observer` records neither
  task nor handoff tokens. That path is pre-existing, but it now applies to handoff spend too.

## Files touched

- `internal/orchestrate/state.go`
- `internal/orchestrate/task_totals.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/state_test.go`
- `internal/harness/activity.go`
- `internal/harness/activity_test.go`
- `internal/harness/agy_activity.go`
- `internal/harness/claude_activity.go`
- `internal/harness/opencode_activity.go`
- `docs/concepts/orchestrated-runs.md`
- `changes/optimize-review-loop/design.md` (Approach section 4 clarified for the cache field and final-checkpoint
  choice)

## Next-phase notes

- Phase 4 adds the stale-binary build check in `internal/orchestrate/run.go`; it does not depend on the token work.
- Existing `state.json` files load unchanged because every new checkpoint field is `omitempty`.
- Full verify after this phase: `go test ./internal/orchestrate/ ./internal/harness/` passes;
  `golangci-lint run ./internal/orchestrate/... ./internal/harness/...` reports 0 issues; `good-vibes docs lint` passes.
  `good-vibes check` still warns about the pre-existing stale docs (`implement-sessions`, `herdr`, `markdown`).

## Run log

- Mode: balanced
- Checkpoints: task-8, task-9, task-10, task-11
- Verify: passed
- Rounds used: 1 of 3
- Nits:
  - phase 1, task 2: Precise, consistent names (APOSD): in internal/orchestrate/prompts/reviewer.md:7, "(output above)"
    should be "(output below)" because the Verify output section appears below that instruction in the template.

## Reviewer check

- Reviewer 1 (agy@gemini-3.8-flash-medium): approved
