# Phase 2: Phase 2: Let the final gate trust the cache it filled

## Done

### Task 2: Add `fresh` and `fresh_paths` to final verify checks: validate them (final only…

- Added `fresh` and `fresh_paths` to final verify checks, with validation that rejects them on a task gate and rejects `fresh_paths` without `fresh`.
- Added `gate.Options.FreshRun`, `CheckResult.Mode`, exported `gate.InputDigest`, and `gate.MemoryStore`, keying a stored pass by the check's `run` whichever form produced it.
- The final gate now keeps a per-process memory store and fresh marks: a check runs `fresh` on the first attempt, after a `fresh_paths` change, and after a failure, and reuses the pass otherwise.
- Final verify env values expand `{run_cache}` to a folder under the run's state directory, and the verify log prints `fresh` or `cached` beside each live check.
- Reworded the final worker hint, the `fresh`/`-count=1` prose in `internal/config/defaults.toml` (regenerated `docs/reference/config.md`), and the Final gate section of `docs/concepts/orchestrated-runs.md`.

### Task 3: Opt this repo in: in `good-vibes.toml`, give the final `race` check…

- Gave the final `race` check `fresh = "go clean -testcache && go test -race ./..."`, so a fresh pass clears the run's test results and then records new ones.
- Gave `docs-generated`, `docs-names`, and `docs-fences` `fresh` equal to their `run`, so an attempt whose docs and Go inputs did not move reuses them.
- Set `GOCACHE = "{run_cache}/go"` under `[implement.final.verify.env]` and removed the `GOFLAGS = "-count=1"` pin.
- Replaced the pin's comment with one explaining the fresh-once rule and the run-scoped cache.

## Deviations

### Task 2

- The concept doc hit its 250-line cap, so it carries a `budget` block with a reason instead of cutting the fresh-once rule.
- The gate tells a fresh-once gate from a task gate by a non-nil `FreshRun`; under that map, a check without `fresh` gets no store at all. The design did not name the marker.

## Open issues

### Task 2

- `resyncVerify` expands `{run_cache}` but passes no store or fresh marks, so it runs each check's plain command. The env pin still points at the run cache.
- Final verify `env` pins apply to the built-in `gv-fix` check as well as the project's checks.

### Task 3

- The first final attempt of a run pays one cold race build into `.good-vibes/runs/<id>/cache/go`; later attempts and a resume build warm. The folder lives until the run's state is cleaned up.
- `resyncVerify` still runs each check's plain `run` command with the run-cache env, so a resync warms the cache without a fresh pass.
- The design's end-to-end check (a second final attempt logging `race (passed, cached, …)`) was not observed in this turn; only config load and `config show --origin` were exercised here.

## Next-phase notes

### Task 2

- Task 3 sets the repo opt-in: `race` gets `fresh = "go clean -testcache && go test -race ./..."`, the docs checks get `fresh` equal to `run`, `GOCACHE = "{run_cache}/go"` goes under `[implement.final.verify.env]`, and the `GOFLAGS = "-count=1"` pin and comment are removed.
- Config validation only enforces the final-only rule through `VerifyConfig.validate`; a new call site must pass `inherit = true` for a final gate.

### Task 3

No tasks remain in the design. The close-out should record that the repo now opts into the fresh-once rule and that the `-count=1` pin is gone.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `docs/reference/config.md`
- `good-vibes.toml`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/gate/gate.go`
- `internal/gate/gate_test.go`
- `internal/gate/inputs.go`
- `internal/gate/log.go`
- `internal/gate/log_test.go`
- `internal/gate/store.go`
- `internal/orchestrate/env.go`
- `internal/orchestrate/env_internal_test.go`
- `internal/orchestrate/final.go`
- `internal/orchestrate/finalchecks.go`
- `internal/orchestrate/finalchecks_internal_test.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/prompt.go`
- `internal/orchestrate/prompt_checks_test.go`
- `internal/orchestrate/resync.go`
- `internal/orchestrate/run.go`

## Run log

- Mode: 
- Checkpoints: task-2, task-3
- Verify: verify passed: gv-fix 300ms, docs 200ms; skipped: lint (no matching files), markdown (no matching files), test (no matching files), test-runs (no matching files), mod (no matching files), tidy (no matching files), actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
