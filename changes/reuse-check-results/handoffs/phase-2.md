# Phase 2 handoff

## Done

- Added `internal/gate/inputs.go`. `worktreeInputs` reads `git ls-files -s` for clean tracked files and overlays
  `git status --porcelain=v1 -z` entries with the content digest `worktreeSnapshot` already uses. `inputDigest` hashes
  the matching path/identity pairs, with no paths matching the whole tree. `resultKey` hashes the check name, command,
  pinned environment, and input digest; `fixResultKey` hashes the fix commands, pinned environment, and whole-tree
  digest. `canonicalEnv` sorts entries and lets the last value win, so the key is stable.
- Added `internal/gate/store.go`: `Record`, the `Store` interface, and `FileStore`, which writes one JSON file per key
  with `fsx.WriteFileAtomic`. A key must be a SHA-256 hex digest, and a missing or corrupt record is a miss.
- `gate.Options` now carries `KeyEnv` and `Store`. `runCheck` computes the key, returns a stored pass as
  `Status: Passed` with `Reused: *Record`, and otherwise runs the command. `recordPass` stores only a pass whose
  digest is unchanged after the run, so a check that races an edit or writes its own inputs is not recorded. Failures
  and canceled runs are never recorded. `runFixStep` looks up a fix key first, skips with
  `fix skipped: no files changed since the last fix`, and records the tree its own commands produced.
- `Result.Log` prints `reused from <source> at <time>, ran <duration>` plus the stored tail; `Result.Summary` prints
  `<check> reused`. Both keep the `passed` status.
- `orchestrate` wires reuse in: `Store.ChecksDir` names `<runs>/<id>/checks`, `lane.checkStore` returns a file store
  there, and `verifyCommands` now takes the gate pins and a store and passes `KeyEnv: l.keyEnv(pins)`. Task, phase, and
  integration gates reach it through `runVerify` with the store; the final gate passes `commands.Env` and `nil`, so it
  always runs fresh. `checkProgress` copies `Reused` and `ReusedFrom` into `CheckState`.
- `CheckState` and the feed's `Check` carry `reused` and `reused_from`. `CheckLine` prints `test ✓ reused`, and the watch
  golden follows.
- TUI: the pipeline verify chip marks a reused result as `[↺ verify …]`; panel: each reused check pill renders `↺`
  beside its glyph.
- Tests cover a hit, misses on a matched path, command text, and pinned env, the race guard, the no-paths rule,
  failures never being stored, the fix skip and its post-fix tree, an end-to-end task gate that reuses a prior task's
  pass, and the final gate running fresh with a record present. Row round-trip, check line, TUI chip, watch golden,
  feed golden, and the embedded panel check are covered too.
- Docs: the reuse paragraph, run environment, verify log, watch line, and `status --json` row in
  `docs/concepts/orchestrated-runs.md`; the `reused`/`reused_from` fields in `docs/reference/commands.md`; and the `↺`
  pill in `docs/guides/herdr.md`.

## Deviations

- The design's key section called for hashing pinned env values, but its `Options` sketch had no field for them. The
  implementation adds `KeyEnv` so the key hashes only the pinned part of the command environment (the lane profile
  plus per-gate pins), never inherited values like `HOME`. Hashing the full `Env` would miss every time another
  process or shell started the gate.
- Gate records carry source `gate` with no step label, while the design's Store paragraph also mentions a step label.
  The reporting table already words gate reuse as `gate`; Phase 3 writes `agent <step>` records through the same
  `Record.Source`.
- `verifyCommands` gained two parameters (`pins` and `store`) rather than reading them from the lane inside the method.
  The final gate's `nil` store is now visible at its one call site.
- A reused pass skips the `running` progress update and settles straight to `passed`, because there is no command to
  watch. The seeded `queued` row moves to `passed` with the original duration.
- In the TUI the `↺` lands on the verify pipeline chip, while the per-check line keeps the shared `test ✓ reused` form.
  The design's original "`↺` beside the check glyph" applies literally to the Herdr panel; the TUI has no per-check
  glyph outside `CheckLine`, and changing that line would also change the watch and plain-log views.
- An `inputDigest` error (for example, git is unavailable) turns reuse off for that check: it runs normally, is not
  recorded, and the gate logs no warning. Correctness is unaffected; only the opportunity to reuse is lost.

## Open issues

- The fix key is recorded after the fix commands even when one exits non-zero, because fix status is logged rather than
  gated. A transient fix failure that changed nothing makes the next gate on the same tree skip the fix. Deleting the
  run's `checks/` folder forces a fresh fix. This is now listed in the design's Risks.
- The digest runs `git ls-files -s` and `git status` once per check, per gate. That is cheap at this repo's size, but
  the design's mitigation (compute once per gate, filter per check) is still the fallback if gate timing regresses.
- `keyEnv` includes `PATH` and the four temp variables from the saved profile. A resume on a different host therefore
  misses every record, which is correct but means cross-machine resume gets no reuse.
- A check that reads an input outside its `paths` can still hit a stale pass. The final gate runs fresh and the log
  names every reuse, but a project with loose `paths` will only notice there.

## Next-phase notes

- Phase 3's `good-vibes verify` must pass `KeyEnv` built the same way `lane.keyEnv` builds it (saved profile plus this
  gate's `[implement.verify] env`), not the full `os.Environ()`. If the agent run keys inherited variables, the gate's
  next lookup misses and the feature earns nothing.
- Reuse the run's own store: `gate.NewFileStore(runs.ChecksDir(runID))`. The run lookup already needs the run folder,
  so the store path comes with it.
- Record an agent pass with `Record.Source = "agent p2 t3"` (source plus the step label). `reuseNote` renders that
  directly as `reused from agent p2 t3 at …`.
- `verifyCommands` is now `(ctx, cfg, logName, changed, into, pins, store)`. The agent command can call `gate.Run`
  directly with the checks it was asked for, the run profile, the store, and a `Progress` that prints check sections;
  it does not need the lane's row bookkeeping.
- `inputDigest` and the store both live in `internal/gate`, so the agent path can record without exporting new
  internals. `gate.Record`, `gate.Store`, and `gate.NewFileStore` are already public.
- `.good-vibes/runs/<id>/checks/` and `.good-vibes/tmp/` both sit under the existing `.good-vibes/` ignore rule, so
  neither reaches a checkpoint. Keep store writes there.
- `TestFinalGateRunsFreshDespiteRecordedPass` in `internal/orchestrate/checks_test.go` is the pattern for proving a
  record exists but a later gate still ran; `TestRunRecordsReusedTaskChecks` is the pattern for a reuse hit.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `docs/guides/herdr.md`
- `docs/reference/commands.md`
- `internal/feed/feed.go`
- `internal/feed/testdata/document.golden.json`
- `internal/feed/testdata/project/good-vibes-runs/20261102-100000-running-change/state.json`
- `internal/gate/gate.go`
- `internal/gate/gate_test.go`
- `internal/gate/inputs.go`
- `internal/gate/store.go`
- `internal/herdr/mod/panel.js`
- `internal/orchestrate/checks_test.go`
- `internal/orchestrate/env.go`
- `internal/orchestrate/final.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/state.go`
- `internal/tui/dashboard_render.go`
- `internal/tui/tui_test.go`
- `internal/watch/render_test.go`
- `internal/watch/testdata/frame.golden.txt`

## Run log

- Mode: 
- Checkpoints: task-2, task-3
- Verify: verify passed: lint 2.1s, test 32.7s, mod 21.9s, docs 500ms
- Rounds used: 1 of 2; verify failures: 0
