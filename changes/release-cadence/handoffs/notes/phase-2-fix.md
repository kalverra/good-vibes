# Phase 2 fix notes

## Done

- `cut-release.yml` now skips the breaking-change refusal when no `v*` tag is merged into `HEAD`, so the first cut is
  not blocked by the many existing `breaking` ADRs, and it says so in the job summary.
- `release.yml` passes the release tag to the notes step through `RELEASE_TAG` in `env:` and reads `"$RELEASE_TAG"`, so a
  pushed tag name cannot inject shell syntax.
- Added a `TestRun` case for `--bump major` that asserts the CLI errors and prints nothing.
- Noted the first-release exemption in the runbook's Breaking changes section.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- The breaking-change skip keys off any `v*` tag merged into `HEAD`, the same filter `nexttag` uses, so the first cut and
  a cut with only malformed tags both skip the check. The first tag is always `v0.1.0`, so that is safe.

## Commit

fix(release): guard first cut and shell tag

The first cut runs before any tag exists, so the breaking-change check saw every ADR in the repo and failed every
scheduled patch. The tag name also reached the notes script through a direct expression, which a git-legal tag name could
turn into shell injection.
