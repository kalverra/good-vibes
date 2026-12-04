## Done

- Added a `Build release notes` step to `.github/workflows/release.yml` that runs the tagged source's `good-vibes
  release notes --to "$GITHUB_REF_NAME"` and writes the body to `$RUNNER_TEMP/release-notes.md`.
- Passed `--release-notes=${{ runner.temp }}/release-notes.md` to GoReleaser so the ADR notes become the GitHub release
  body.
- Dropped the `docs:`, `test:`, `ci:`, and `chore:` commit-subject filters from `.goreleaser.yaml`; only `sort: asc`
  remains, because `--release-notes` supplies the body.
- Updated the checkout comment to say full history and tags are for the notes range, not the changelog.
- Proved the config with `actionlint` and a local `goreleaser release --snapshot --clean --skip=publish
  --release-notes <file>` run, which built all four archives and the cask.

## Deviations

- The design's workflow diagram and prose wrote the notes into the checkout. That would leave an untracked file and
  make GoReleaser reject the release as a dirty tree. The step now writes to `$RUNNER_TEMP`, and the design says why.
- The design's Verification claimed `dist/CHANGELOG.md` matches `notes.md`. `--release-notes` makes GoReleaser skip
  changelog generation, so no `dist/CHANGELOG.md` exists, and snapshot mode skips publishing, so it never reads the
  notes file. Corrected Verification to say the snapshot proves the flag and config are accepted, not the body.
- The design's Risks said the snapshot check catches a GoReleaser that ignores the file. It cannot, for the same
  reason. The risk now says to inspect the first tagged release's body and edit the release page if it is wrong.

## Open issues

- `goreleaser check` fails in this repo on a pre-existing `homebrew_casks.hooks.post.install` deprecation
  (`system_command` should move to `install_steps`). It is unrelated to this change and was left alone; the design's
  Verification now records it.
- The true end-to-end path (`--release-notes` read during publish) only runs on a real tag push. Verify the release
  body on the first tag after this lands.

## Next-phase notes

- Task 6 owns `docs/runbooks/release.md`: add a preview step before tagging, say the body comes from the ADRs, and say
  to edit the release page when a note is wrong. Preview with `good-vibes release notes --to HEAD` before the tag.
- With no earlier tag, the first release lists every ADR; the runbook preview is where a person notices and trims the
  body if needed.
- If the release body comes out empty, check that the `Build release notes` step wrote a non-empty file and that the
  path in `--release-notes` matches; the command prints warnings on stderr and exits non-zero only on git or flag
  errors.

## Commit

ci(release): build the release body from ADRs

GoReleaser built the release body from commit subjects with filters this repo
never matched. The workflow now generates the notes from the ADRs at the tag,
so each release explains what changed in terms users of the tool understand.
