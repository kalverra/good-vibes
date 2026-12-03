# Phase 3: Phase 3: Point workers at the check the gate reuses

## Done

### Task 6: List every configured check with its exact command in `verifyHints` for per-turn prompts, capped at eight and skipping a check with no `run`, with the narrower-run line kept and the final worker's wording unchanged. Tests cover a config with and without `quick` forms, more than eight checks, and a check with no `run`. Docs: the worker prompt paragraph of `docs/concepts/orchestrated-runs.md`.

- `verifyHints` now lists each configured check beside the exact command it runs, in config order, so `test` and `lint`
  appear next to the raw commands a worker might otherwise reach for.
- The list caps at eight checks and skips a check with no `run`; when nothing is left to name, the hint is empty rather
  than pointing at an empty command.
- The narrower-run line is kept, showing the first check that has a `quick` form through `good-vibes verify --exec --`.
- The final worker's wording is unchanged: it still shows one example through `--exec` because the final gate never
  reuses a pass.
- Tests cover configs with and without `quick` forms, more than eight checks, a check with no `run`, and the final
  worker's single example. The worker prompt paragraph of `docs/concepts/orchestrated-runs.md` describes the new list.

## Deviations

None.

## Open issues

### Task 6

- The hint lists checks in config order, so with nine or more checks the hidden ones have no hint. The fix gate's
  feedback still names a failing check, so a worker only loses the hint for checks it is not being asked to re-run.

## Next-phase notes

### Task 6

- Phase 3 is complete. The duplicate-work rows in `summary.md` measure whether this list changes worker behavior; a run
  with duplicate `test` rows still means the worker reached for the raw command or the check's text differs by a flag.
- The eight-check cap is `verifyHintChecks` in `internal/orchestrate/prompt.go`; a later config with more checks grows
  the prompt by at most eight lines.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `internal/orchestrate/prompt.go`
- `internal/orchestrate/prompt_checks_test.go`

## Run log

- Mode: 
- Checkpoints: task-6
- Verify: verify passed: gv-fix 300ms, lint 4.3s, markdown 100ms, test 1m53.8s, tidy 0s, docs 200ms; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
