## Done

- Added a preview step to `docs/runbooks/release.md` before tagging: `good-vibes release notes --to HEAD`, with the slug
  range explained, the `--from <tag>` override for a patch cut from a branch, and the warning to commit an ADR fix
  before tagging because the workflow reads the tagged source.
- Said where the body comes from: the workflow's `Build release notes` step runs the notes command at the tag, writes
  `$RUNNER_TEMP/release-notes.md`, and passes it to GoReleaser through `--release-notes`. The commit log no longer builds
  the body, and a notes error fails the job before publishing.
- Added a `Fix a wrong note` section: the release body and its tag-pinned links are a frozen copy, so edit the page with
  `gh release view`/`gh release edit`, fix the ADR separately for the next release, and check the notes step's log when
  the body is empty.
- Added a Verify bullet that the published body matches the preview and points at the fix section otherwise.

## Deviations

None.

## Open issues

- The true end-to-end path (`--release-notes` read during publish) still only runs on a real tag push; check the first
  release body after this lands, as task 5 recorded.
- `good-vibes docs lint` still reports three warnings unrelated to the runbook: `build-version.md` short summary, the
  `getting-started.md` code-span budget, and `change-files.md` hand-reference. The runbook itself is clean.

## Next-phase notes

- With this task, the phase 3 TODO is done. Close-out should carry the first-tagged-release check as the one remaining
  verification, plus the pre-existing `goreleaser check` deprecation noted in task 5.
- The runbook assumes the previous commands keep their flags: preview with `--to HEAD`, override with `--from`, and
  redirect stdout to a file. If the command contract changes, update steps 2 and 5 together.

## Commit

docs(release): document notes preview and fixes

The release body now comes from the ADRs, but the runbook still described a
commit-log changelog and had no way to correct a wrong body. It now shows the
preview before tagging, where the workflow gets the file, and how to edit a
published page.
