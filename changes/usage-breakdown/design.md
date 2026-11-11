---
slug: usage-breakdown
status: proposed
created: 2026-11-11
---

# Design: Break down run usage by token kind, model, and role

## Context

One usage value, `orchestrate.Usage`, carries a run's numbers. It is checkpointed in `state.json` and read by every
view.

- **Shape today.** Scalars: `DurationMS`, `CostUSD`/`HasCost`, `InputTokens`, `OutputTokens`, `CacheReadTokens`. A
  `Roles` map holds the same scalars per role, one level deep. `Add` sums two values and merges roles.
  `Record(role, delta)` folds one turn into an open window. `Run.Usage(scope)` rolls checkpoints and in-flight windows
  into a run, phase, lane, or task.
- **Two ways in.** A hosted turn (Herdr runner) returns `Result.Usage`, one summed `harness.Usage`; the lane folds it in
  `runTurn` (`internal/orchestrate/lane.go`). A headless turn streams `Note.Usage` deltas that the session writer folds
  (`internal/orchestrate/session.go`) and leaves `Result.Usage` nil. Both end in `lane.recordUsage`, so a turn is
  counted once.
- **Where detail is lost.** The runner's `roleAdapter.usage()` reads the ledger per model, prices each model, and sums.
  `harness.Usage` already has `CacheWriteTokens`; `orchestrate.Usage` has no field for it, so it is dropped at the lane.
  The model key is dropped in the same sum.
- **Token meaning.** `InputTokens` includes cache read and cache write. So fresh input is
  `Input − CacheRead − CacheWrite`. Only Claude's ledger reports cache writes today; the others report zero, so their
  fresh input includes any write.
- **Views.** `internal/feed` builds the wire doc (`wireUsage`, `withRoleUsage`) for the panel and `status --json`.
  `internal/runview` hands `orchestrate.Usage` straight to the TUI. The panel is `internal/herdr/mod/panel.js`. The
  summary is `internal/orchestrate/summary.go`.

```mermaid
flowchart LR
    Ledger[ledger: per-model tokens] --> RU[runner.usage<br/>prices each model, then sums]
    RU -->|Result.Usage, one sum| Lane[lane.recordUsage]
    Narr[headless narrator notes] --> Lane
    Lane -->|Record role, delta| OU[orchestrate.Usage<br/>scalars + Roles]
    OU --> Feed[feed.wireUsage]
    OU --> TUI[TUI via runview]
    Feed --> Panel[panel.js]
```

## Approach

### Record: per-model and cache write

`harness.Usage` gains `Model string`. `harness.Result` gains `ByModel []Usage`, one priced entry per model in the turn,
each with `Model` set. `Result.Usage` stays as the sum, so existing consumers and tests keep working.

```mermaid
flowchart LR
    RU[runner.usage] -->|Result.ByModel: one entry per model| Lane[lane.runTurn]
    RU -->|Result.Usage: the sum| Lane
    Lane -->|ByModel set: Record each| Rec[Usage.Record role, model, delta]
    Lane -->|ByModel empty, Usage set| Rec
    Narr[headless notes] --> Rec
    Rec --> Total[total scalars]
    Rec --> Roles[Roles role]
    Rec --> Models[Models model]
```

`orchestrate.Usage` gains:

```go
CacheWriteTokens int              `json:"cache_write_tokens,omitempty"`
Models           map[string]Usage `json:"models,omitempty"` // leaf entries: tokens and cost, no time
```

- `Record(role, model string, delta)` adds the delta to the total, to `Roles[role]` when role is set, and to
  `Models[model]` when model is set. A caller with no model passes the role's `Role.Model` from the turn spec, and
  `unknown` when that is empty too. So a headless turn groups by the role's configured model, and a hosted turn groups
  by the model the ledger reported. An empty ledger key (Antigravity) uses the launched model, as pricing already does.
- `mergeRoleEntry` already merges leaf scalars. It adds `CacheWriteTokens`, and `Add` merges `Models` with it, the same
  way it merges `Roles`. `Empty` checks the new fields. A model entry has no `DurationMS`.
- When `ByModel` is set the lane records each entry and skips `Result.Usage`, so a turn is never counted twice. The lane
  emits one `EventUsage` per entry. The dashboard adds deltas, so its card total is unchanged.
- Old `state.json` files have no `cache_write_tokens` or `models`. Both decode to zero. The views hide a model table
  that has no entries. Nothing migrates.
- Headless Claude reports cost in a separate stream note with no tokens. We do not tag its tokens with the stream's
  model, so cost and tokens stay in one bucket (the role's model). The headless split is therefore by configured model;
  the proposal's mislabel caveat applies there.

### Derived numbers

Views must not do their own math, and the TUI reads `orchestrate.Usage` directly, so the derivations live on the type.
The feed copies the results onto the wire.

```go
func (u Usage) FreshInput() int          // Input − CacheRead − CacheWrite, floored at 0
func (u Usage) CacheHitRate() (float64, bool) // CacheRead / Input; false when Input is 0
func (u Usage) ModelsByCost() []ModelUsage    // sorted by cost desc, then tokens desc, then name
func (u Usage) RoleShares() map[string]Share  // each role's fraction of summed role cost and time
func CostPerTask(u Usage, tasksDone int) (float64, bool) // false when no cost or no finished task
```

- A role's share uses the sum of the role entries as its denominator. `Record` adds to a role whenever it has one, so
  that sum matches the total for recorded turns, and a role-less turn can't skew the shares.
- Cost sums skip unknown cost, like `Add` does. A scope with some unpriced models is a lower bound. The wire says so:
  `has_cost` is true when any entry has a price, and each model row carries its own `has_cost`, so the panel marks an
  unpriced row `$—` instead of $0.

### Feed wire

`feed.Usage` gains:

| Field | Meaning |
| --- | --- |
| `fresh_input_tokens` | `FreshInput()` |
| `cache_write_tokens` | the new count |
| `cache_hit_rate` | `*float64`, 0..1, null when input is 0 |
| `models` | `[]ModelUsage`, `ModelsByCost()` order; omitted when empty |

`ModelUsage` is
`{model, input_tokens, fresh_input_tokens, cache_read_tokens, cache_write_tokens, output_tokens, cost_usd, has_cost}`.
`Role` gains `cost_share` and `time_share` (`*float64`) from `RoleShares()`, set in `withRoleUsage`. `Run` and `Phase`
gain `cost_per_task` (`*float64`) from `CostPerTask(usage, tasksDone)`. Existing fields keep their names and meaning, so
`status --json` consumers don't break. A lane's usage is built by the same `wireUsage`, so it gets the breakdown for
free.

### Summary

`summary.go` replaces the run-level `Cache read tokens` line with fresh, cache read, cache write, and output lines, and
adds a `Models` table (model, tokens, cost) when the run has any. The phase totals line adds the cache write count.
Golden files under `internal/orchestrate/testdata/summary/` change.

### Panel

`telemetryStrip` in `panel.js` swaps `980k in / 12k out` for `{fresh} new · {cached} cached · {out} out`, so the one
truncated line shows the token kinds. Clicking the strip's token text toggles a detail block under it, kept in the same
kind of per-panel set that the done/queued folds use (`expandedDoneGroups`). The block holds:

- a token line with all four kinds and the cache hit rate: `new 40k · cached 940k (96%) · cache write 5k · out 12k`
- one row per model: name, tokens, spend, sorted as the feed sorted them
- one row per role: time, spend, and `cost_share` as a percent
- `$x.xx / task` when the feed sends it

A phase card's header keeps its current `time · tokens · $`. Its detail rides the same toggle on the card. The panel
only formats feed values; it never sums or divides.

### TUI

The overview drawer shows activity on the left and the inspector on the right. A `u` key swaps the left pane to a usage
table: the same four token kinds and hit rate, then models, then roles with their shares, all read from `runView.Usage`
through the `orchestrate.Usage` helpers. `u` again swaps back. The footer lists the key. It does nothing in the compact
layouts and in Focus Mode, which have no room, and the hint is hidden there. The header `Cost:` and agent card lines
stay as they are, except the card's `tok` count which keeps in+out.

```mermaid
stateDiagram-v2
    [*] --> Activity
    Activity --> Usage: u
    Usage --> Activity: u
    Activity --> Focus: v
    Usage --> Focus: v
    Focus --> Activity: esc
```

Leaving the overview resets the pane to Activity, so Focus Mode never opens on a hidden pane.

### Left sidebar

No work. See the proposal: the sidebar mods can't carry these numbers without a clone.

### Rejected

- **A model field on every `harness.Usage` note.** It would split headless Claude's tokens and cost into different
  buckets. We set the model only where the runner knows both.
- **Changing `Result.Usage` to a slice.** It touches every runner and orchestrate test for no gain. `ByModel` is
  additive.
- **A shared `Usage` helper package.** The helpers need `orchestrate.Usage`, so they live beside it. The feed and the
  TUI already import it.

## Verification

Run `mise run check` (lint, tests) after each phase. Add:

- **Unit, `usage_test.go`:** `Record` with a model fills total, role, and model once; two models in one turn make two
  entries; `Add` merges `Models` and `CacheWriteTokens`; `Empty` is false for a cache-write-only value; an old JSON
  state with neither new field round-trips unchanged.
- **Runner, `usage_test.go`:** a fake ledger with two models returns two priced `ByModel` entries whose sum equals
  `Result.Usage`; an unpriced model has `HasCost` false and does not zero the sum; an empty model key uses the launched
  model.
- **No double count:** a lane turn with `ByModel` set records each entry once. A turn with only `Usage` records the sum
  under the role's model. A headless turn with notes records under the role's model.
- **Derived values:** `FreshInput` floors at 0 when a harness reports cache above input; `CacheHitRate` is false at zero
  input; `CostPerTask` is false at zero tasks; role shares sum to 1 and skip a role with no cost.
- **Feed, `feed_test.go`:** a run fixture with two models and two roles produces the expected `models`, `cost_share`,
  `cache_hit_rate`, and `cost_per_task`. An old-state fixture has no `models` key. Existing golden JSON gains only
  additive fields.
- **Summary:** the done and stopped goldens show the new lines. A run with no models omits the table.
- **TUI:** `u` swaps the pane in the overview at 120 columns and at 80x24, is ignored in compact layouts and Focus Mode,
  and resets when the view changes. A run with no models shows token kinds and roles without a model table.
- **Panel:** `herdr-app check internal/herdr/mod` passes. Feed JSON fixtures in `internal/herdr` still drive the mod
  tests. Check the strip, the toggle, and a long model name in the app with `herdr-app shot`.
- **End to end:** a Herdr-runner run with Claude Code shows model rows in the panel and TUI, and the spend by model sums
  to the run's spend within rounding.

## Risks

- **Double counting.** If the lane records both `ByModel` and `Usage`, spend doubles. Covered by the no-double-count
  test; a run whose model rows sum to more than its total would show it.
- **Mislabeled headless split.** Headless turns group by the role's configured model, so a model switch inside a session
  lands in the configured row. The total stays right. The docs say how each path groups.
- **Cache write only for Claude.** Other harnesses show write as 0 and count writes in fresh input. A low hit rate on
  those harnesses may be this, not a bust. The docs say so.
- **Name collisions.** A model name shared by two harnesses merges into one row. That's fine for grouping spend and
  wrong for a per-harness bill; the lineup pills still show the harness.
- **Panel width.** The strip is one truncated line and a long model name could crowd a detail row. Truncate names in the
  detail rows and check at the panel's minimum width.
- **Merge with `live-run-view`.** It edits the same feed, panel, and TUI files. Merge conflicts are the likely cost.
  Land the later change on top of the earlier one.

## TODO

Effort: easy (every piece extends an existing role-usage pattern in the usage record, the feed, and the views; no state
machine, no new capture path)

### Phase 1: Record cache writes and per-model usage

Effort: medium (the change spans the harness, runner, and lane seams, and must keep the once-per-turn counting
invariant)

- [ ] Add `Model` to `harness.Usage` and `ByModel` to `harness.Result`; have `roleAdapter.usage()` return a priced entry
      per model beside the sum. Add `CacheWriteTokens` and `Models` to `orchestrate.Usage`, change `Record` to take a
      model, merge both in `Add`, `Empty`, and `mergeRoleEntry`, and have the lane record `ByModel` entries (else the
      sum, else headless notes) under the role's model as a fallback. Test two-model turns, the no-double-count rule,
      and an old-state round trip.

### Phase 2: Derive the breakdown and put it on the wire

- [ ] Add `FreshInput`, `CacheHitRate`, `ModelsByCost`, `RoleShares`, and `CostPerTask` beside `orchestrate.Usage`. Add
      `fresh_input_tokens`, `cache_write_tokens`, `cache_hit_rate`, and `models` to `feed.Usage`, `cost_share` and
      `time_share` to `feed.Role`, and `cost_per_task` to `feed.Run` and `feed.Phase`. Test the helpers and a feed
      fixture with two models and two roles.
- [ ] Update the run summary: token kinds and a Models table in the totals, the cache write count in phase totals.
      Refresh the summary goldens. Docs: the `status --json` fields in `docs/reference/commands.md` and the usage
      paragraph in `docs/concepts/orchestrated-runs.md`.

### Phase 3: Show the breakdown in the panel

Parallel: views

- [ ] Change the telemetry strip to `new · cached · out` and add the click-to-expand detail block with the four token
  kinds, hit rate, model rows, role rows with shares, and cost per task. Validate with `herdr-app check` and a feed
  fixture. Docs: the telemetry strip paragraph in `docs/guides/herdr.md`.

### Phase 4: Show the breakdown in the TUI

Parallel: views

- [ ] Add the `u` key and the usage pane to the overview drawer, using the `orchestrate.Usage` helpers. Reset it on
      leaving the overview, hide it in compact layouts and Focus Mode, and list it in the footer. Test at 120 columns
      and 80x24. Docs: the key in `docs/reference/commands.md` and the dashboard paragraph in
      `docs/concepts/orchestrated-runs.md`.
