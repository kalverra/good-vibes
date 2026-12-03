# Task 6

## Done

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

- The hint lists checks in config order, so with nine or more checks the hidden ones have no hint. The fix gate's
  feedback still names a failing check, so a worker only loses the hint for checks it is not being asked to re-run.

## Next-phase notes

- Phase 3 is complete. The duplicate-work rows in `summary.md` measure whether this list changes worker behavior; a run
  with duplicate `test` rows still means the worker reached for the raw command or the check's text differs by a flag.
- The eight-check cap is `verifyHintChecks` in `internal/orchestrate/prompt.go`; a later config with more checks grows
  the prompt by at most eight lines.

## Commit

List every check beside its verify command

Workers fell back to raw commands like `go test -short ./...` because the prompt named only one example check, so the
gate could not reuse their pass. Showing every check's exact command next to its verify name gives each raw command a
recorded alternative, and the final worker keeps its `--exec` wording because the final gate always runs fresh.
