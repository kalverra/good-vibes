# Task 2 note

## Done

- Rewrote `docs/runbooks/release.md` for the daily 14:00 UTC schedule, including the bump-resolution step that takes
  `minor` on a breaking range and `patch` otherwise.
- Documented `auto` as the dispatch default, with `patch` and `minor` as explicit overrides and the explicit `patch`
  guard against shipping a breaking change.
- Updated the breaking-change section, the daily CI-gate skip wording, and the stalled-schedule check from ~8 days to
  ~2 days with a `bump=auto` recovery dispatch.
- Replaced the `AGENTS.md` rule so a breaking change bumps the next scheduled or dispatched release to `minor`
  automatically.
- Regenerated `docs/llms.txt` after changing the runbook summary.

## Deviations

None.

## Open issues

- `docs/decisions/release/release-cadence.md` still describes the weekly patch schedule. It is a prior ADR and stays as
  history; the close-out for this change should record the new daily cadence.
- The daily schedule and bump resolution have not run live; only `actionlint` and dry-run dispatch after merge can
  confirm them.

## Next-phase notes

- Phase 1 is complete after this task. Close-out should capture the daily schedule, the `auto` default, and the
  automatic `minor` bump in the change ADR.
- Run `gh workflow run cut-release.yml --field dry_run=true` after merge to confirm `auto` resolves the expected bump.

## Commit

docs: document the daily release schedule

The cut workflow now runs daily and resolves its bump from the release notes, so the runbook and agent guidance must
describe automatic minor bumps and the shorter stall check instead of the weekly patch cut.
