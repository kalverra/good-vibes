# Task 2

## Done

- Added `fresh` and `fresh_paths` to final verify checks, with validation that rejects them on a task gate and rejects `fresh_paths` without `fresh`.
- Added `gate.Options.FreshRun`, `CheckResult.Mode`, exported `gate.InputDigest`, and `gate.MemoryStore`, keying a stored pass by the check's `run` whichever form produced it.
- The final gate now keeps a per-process memory store and fresh marks: a check runs `fresh` on the first attempt, after a `fresh_paths` change, and after a failure, and reuses the pass otherwise.
- Final verify env values expand `{run_cache}` to a folder under the run's state directory, and the verify log prints `fresh` or `cached` beside each live check.
- Reworded the final worker hint, the `fresh`/`-count=1` prose in `internal/config/defaults.toml` (regenerated `docs/reference/config.md`), and the Final gate section of `docs/concepts/orchestrated-runs.md`.

## Deviations

- The concept doc hit its 250-line cap, so it carries a `budget` block with a reason instead of cutting the fresh-once rule.
- The gate tells a fresh-once gate from a task gate by a non-nil `FreshRun`; under that map, a check without `fresh` gets no store at all. The design did not name the marker.

## Open issues

- `resyncVerify` expands `{run_cache}` but passes no store or fresh marks, so it runs each check's plain command. The env pin still points at the run cache.
- Final verify `env` pins apply to the built-in `gv-fix` check as well as the project's checks.

## Next-phase notes

- Task 3 sets the repo opt-in: `race` gets `fresh = "go clean -testcache && go test -race ./..."`, the docs checks get `fresh` equal to `run`, `GOCACHE = "{run_cache}/go"` goes under `[implement.final.verify.env]`, and the `GOFLAGS = "-count=1"` pin and comment are removed.
- Config validation only enforces the final-only rule through `VerifyConfig.validate`; a new call site must pass `inherit = true` for a final gate.

## Commit

feat(gate): run final checks fresh once

The final gate reran every check on every attempt, so a fix that touched one package paid a full race build each round. A check can now opt into one fresh run per process and reuse that pass while its inputs hold, so later rounds trust the cache the fresh run filled.
