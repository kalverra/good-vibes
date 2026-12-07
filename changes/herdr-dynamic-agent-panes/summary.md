---
slug: herdr-dynamic-agent-panes
run: 20261207-174736-herdr-dynamic-agent-panes
outcome: done
generated: 2026-12-07T18:19:12Z
---

# Run summary: herdr-dynamic-agent-panes

## Outcome

- Status: done
- Branch: herdr-dynamic-agent-panes
- Close-out: written
- Close: pending
- Final verdict: no final review

## Totals

- Tasks: 4 of 4
- Phases: 2
- Checkpoints: 4
- Duration: 28m53s
- Cost: $0.56
- Fresh input tokens: 469873
- Cache read tokens: 18952893
- Cache write tokens: 37398
- Output tokens: 97343

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 19374259 | $0.37 |
| claude-sonnet-5-5 | 183248 | $0.19 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 10m6s | 35% |
| Worker commands | 4m47s | 17% |
| Worker other | 7m23s | 26% |
| Gate checks | 6m36s | 23% |
| Other | 1s | 0% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `gofmt -w internal/orchestrate/run_test.go && git diff --check && go test ./internal/orchestrate/ ./internal/cli/ -count=1` | lint | 1 | 1m13s |
| `go test ./internal/runner/ ./internal/orchestrate/` | test | 1 | 51s |
| `go test ./internal/orchestrate/ ./internal/runner/` | test | 1 | 50s |
| `go test -short ./...` | test | 2 | 43s |
| `go test ./internal/orchestrate/ ./internal/cli/` | test | 1 | 19s |

Duplicate work:

- `go test -short ./...`: 2 runs, 43s; the gate ran `test` 3 times, 1m56s.
- `go test ./internal/orchestrate/ ./internal/cli/`: 1 run, 19s; the gate ran `test-runs` 3 times, 6m17s.
- `go run ./cmd/good-vibes docs lint`: 1 run, 1s; the gate ran `docs` 1 time, 0s.
- `go run ./cmd/good-vibes fix --fast --no-checks`: 1 run, 1s; the gate ran `gv-fix` 3 times, 7s.
## Phases

### Phase 1: Zero-slot `OpenWall` and dynamic `Grid` open/close

Tasks:

- [x] Update `Wall` (`RunPane`) and `OpenWall` in `internal/runner/wall.go` to locate the run pane without pre-opening placeholder slots, clean up any stale ephemeral placeholders from a prior `Wall`, and remove unused static-grid shape/repair code and `wallSlotCount` in `internal/orchestrate/wall.go`, with tests.
- [x] Update `Grid` in `internal/runner/grid.go` so `Show` dynamically splits `RunPane` right (or the last active pane down for concurrent agents) and shows the agent with focus restoration, and add `Hide`/`Close` (and update `Release`) to detach `terminal.show` and kill only the ephemeral placeholder terminal so the pane closes while the live agent survives, with tests.

Phase totals: 2 checkpoints, 18m32s, $0.17, 8151989 input / 48132 output / 7927482 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Update `Wall` (`RunPane`) and `OpenWall` in `internal/runner/wall.go` to locate the run…

- `Wall` now records `RunPane`; `Slots` describes only the ephemeral panes that are currently open.
- `OpenWall` locates the run terminal's pane and returns `{Space, Tab, RunTab: true, RunPane}` without opening any placeholder panes.
- A prior wall's leftover `gv.run` + `gv.role=slot` placeholders are killed and removed best-effort before the new wall is recorded.
- Removed the static start/resume/reuse/repair code, the unused `WallOptions.Slots` field, and `wallSlotCount` from `internal/orchestrate/wall.go`; `ensureWall` no longer sizes the grid.
- Tests cover zero-pane startup, stale cleanup with live and finished placeholders, cleanup failure tolerance, and the new `run_pane` record field.

### Task 2: Update `Grid` in `internal/runner/grid.go` so `Show` dynamically splits `RunPane` right…

- `Grid.Show` now opens a pane on first activation, splitting `Wall.RunPane` `"right"` and stacking concurrent agents `"down"` from the last open pane.
- `Show` reuses a role's open pane for a warm-spare or replacement terminal, snapshots focus before `terminal.show`, restores it after, and memoizes each visible terminal.
- A first split retries once after re-locating the run pane when the saved `RunPane` is stale; `maxWallSlots` caps concurrent visible agents at 6.
- Added `Grid.Hide` and `Grid.Close`: they detach with `terminal.show {pane}`, kill only the ephemeral `gv.role=slot` placeholder, drop the slot, and persist the wall.
- `Release` now closes the role's pane, and the unused static shape/repair helpers and their tests are gone.

### Phase 2: Wire turn activation, deactivation, and blocked retention

Tasks:

- [x] Wire `coreHost.hide` in `internal/runner/runner.go` and `internal/runner/core.go` so `roleAdapter.Run` opens the pane on activation, closes it when a turn settles cleanly, keeps it open when `statusBlocked` is returned, and closes it once `Answered` settles cleanly, plus call `Grid.Close` on clean run finish in `internal/orchestrate`, with tests.
- [x] Update `docs/guides/herdr.md` to document dynamic open-on-active / close-on-inactive agent panes (replacing the static placeholder-slot wall description) and verify `good-vibes docs lint`.

Phase totals: 2 checkpoints, 9m14s, $0.19, 11127554 input / 46584 output / 10882194 cache read / 0 cache write tokens

Checkpoints: task-3, task-4 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Wire `coreHost.hide` in `internal/runner/runner.go` and `internal/runner/core.go` so…

- `coreHost` now has `hide(ctx, role)`, and `roleAdapter` calls it through a new `hideHost` interface.
- `roleAdapter.finish` and `Answered` hide the role's pane when the turn settles without `statusBlocked`; a blocked turn keeps its pane open for a person.
- `roleAdapter.resume` hides after a clean resumed turn too, which covers a dialog hold that clears and settles.
- `Start` calls the new `runner.closeWall(ctx)` on a clean completion, closing any pane still open. A stop or blocker leaves panes in place.
- Tests cover clean-turn close, blocked retention until `Answered`, warm-spare adoption, replacement and resume turns, retire, and `closeWall`.

### Task 4: Update `docs/guides/herdr.md` to document dynamic open-on-active / close-on-inactive…

- `docs/guides/herdr.md` now describes the zero-slot wall, a pane opening when an agent's turn starts, closing when the turn settles cleanly, staying open for a blocked turn, and a clean finish closing any pane left open.
- The guide explains the first split on the run pane's explicit ID, concurrent agents stacking below with a cap of 6, focus snapshot and restore, warm-spare swaps, stop and resume behavior, and the 6-pane overflow staying hidden.
- The stale steady-grid, slot-count, placeholder, dead-slot repair, and recorded-tab-reuse descriptions are gone, along with the corresponding wording in the panel, find-the-agents, and layout sections.
- `docs/reference/commands.md` and `docs/reference/config.md` no longer call the desktop app's panes placeholder slots.
- `good-vibes verify docs` passes with only the three pre-existing warnings, and `good-vibes verify markdown` is clean.

## Final gate

- Rounds used: 0; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
