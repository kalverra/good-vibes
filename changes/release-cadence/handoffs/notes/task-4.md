# Task 4 notes

## Done

- Rewrote `docs/runbooks/release.md` around the weekly schedule and the `cut-release.yml` dispatch, with `bump` and
  `dry_run`, and kept the `v*` tag push as a fallback that skips the automated gates.
- Documented the CI gate, the "nothing to release" exit, the always-`main` checkout, the `GITHUB_TOKEN` tag that cannot
  start `release.yml` through `push: tags` and the `workflow_call` handoff, and the ruleset bypass the tag job needs.
- Added a **Breaking changes** section: the proposal `breaking` note, a hand-dispatched `minor` instead of a scheduled
  patch, a migration through `good-vibes update` or manual steps in the note, and a raised `min_version`.
- Added a **Check for a stalled schedule** section with the 60-day disable and the pending-CI skip, plus the commands to
  check and recover, and noted in Rollback that a cut tags `main`.
- Added the breaking-change rule to `AGENTS.md` outside the managed block and regenerated `docs/llms.txt` for the new
  runbook summary.

## Deviations

None.

## Open issues

- `good-vibes check release-cadence` reports pre-existing drift in `docs/reference/commands.md` (a missing `s`
  keybinding row). This change leaves it alone, and the configured gate's `docs lint` passes.

## Next-phase notes

- The Breaking changes bullet says to raise `min_version` "once `init` writes it". Phase 3 should drop that qualifier
  once `init` writes the key, so the runbook reads as a standing rule.
- The runbook examples use `v0.4.0`. That is a placeholder; no release tag exists yet, so the first real cut prints
  `v0.1.0`.
- Phase 4's install guide should point at the same upgrade-then-`good-vibes update` sequence the notice and this
  runbook use.

## Commit

docs(release): rewrite the release cut runbook

Release no longer starts only from a hand-pushed tag, so the runbook leads with the schedule and the dispatch and states
the rule that keeps a breaking change out of a scheduled patch. It also names the GITHUB_TOKEN tag limit and the
stalled-schedule check, the two ways an automated cut fails quietly.
