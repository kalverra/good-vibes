# Phase 3: Phase 3: Use the notes as the GitHub release body

## Done

### Task 5: Add the notes step to `.github/workflows/release.yml`, pass `--release-notes` to GoReleaser, drop the commit filters from `.goreleaser.yaml`, and prove it with a local `goreleaser release --snapshot --skip=publish` run.

- Added a `Build release notes` step to `.github/workflows/release.yml` that runs the tagged source's `good-vibes
  release notes --to "$GITHUB_REF_NAME"` and writes the body to `$RUNNER_TEMP/release-notes.md`.
- Passed `--release-notes=${{ runner.temp }}/release-notes.md` to GoReleaser so the ADR notes become the GitHub release
  body.
- Dropped the `docs:`, `test:`, `ci:`, and `chore:` commit-subject filters from `.goreleaser.yaml`; only `sort: asc`
  remains, because `--release-notes` supplies the body.
- Updated the checkout comment to say full history and tags are for the notes range, not the changelog.
- Proved the config with `actionlint` and a local `goreleaser release --snapshot --clean --skip=publish
  --release-notes <file>` run, which built all four archives and the cask.

### Task 6: Docs: update `docs/runbooks/release.md` with a preview step before tagging, where the notes come from, and how to fix a wrong note on the release page.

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

### Task 5

- The design's workflow diagram and prose wrote the notes into the checkout. That would leave an untracked file and
  make GoReleaser reject the release as a dirty tree. The step now writes to `$RUNNER_TEMP`, and the design says why.
- The design's Verification claimed `dist/CHANGELOG.md` matches `notes.md`. `--release-notes` makes GoReleaser skip
  changelog generation, so no `dist/CHANGELOG.md` exists, and snapshot mode skips publishing, so it never reads the
  notes file. Corrected Verification to say the snapshot proves the flag and config are accepted, not the body.
- The design's Risks said the snapshot check catches a GoReleaser that ignores the file. It cannot, for the same
  reason. The risk now says to inspect the first tagged release's body and edit the release page if it is wrong.

## Open issues

### Task 5

- `goreleaser check` fails in this repo on a pre-existing `homebrew_casks.hooks.post.install` deprecation
  (`system_command` should move to `install_steps`). It is unrelated to this change and was left alone; the design's
  Verification now records it.
- The true end-to-end path (`--release-notes` read during publish) only runs on a real tag push. Verify the release
  body on the first tag after this lands.

### Task 6

- The true end-to-end path (`--release-notes` read during publish) still only runs on a real tag push; check the first
  release body after this lands, as task 5 recorded.
- `good-vibes docs lint` still reports three warnings unrelated to the runbook: `build-version.md` short summary, the
  `getting-started.md` code-span budget, and `change-files.md` hand-reference. The runbook itself is clean.

## Next-phase notes

### Task 5

- Task 6 owns `docs/runbooks/release.md`: add a preview step before tagging, say the body comes from the ADRs, and say
  to edit the release page when a note is wrong. Preview with `good-vibes release notes --to HEAD` before the tag.
- With no earlier tag, the first release lists every ADR; the runbook preview is where a person notices and trims the
  body if needed.
- If the release body comes out empty, check that the `Build release notes` step wrote a non-empty file and that the
  path in `--release-notes` matches; the command prints warnings on stderr and exits non-zero only on git or flag
  errors.

### Task 6

- With this task, the phase 3 TODO is done. Close-out should carry the first-tagged-release check as the one remaining
  verification, plus the pre-existing `goreleaser check` deprecation noted in task 5.
- The runbook assumes the previous commands keep their flags: preview with `--to HEAD`, override with `--from`, and
  redirect stdout to a file. If the command contract changes, update steps 2 and 5 together.

## Files touched

- `.github/workflows/release.yml`
- `.goreleaser.yaml`
- `docs/runbooks/release.md`

## Run log

- Mode: 
- Checkpoints: task-5, task-6
- Verify: verify passed: gv-fix 300ms, markdown 100ms, docs 200ms; skipped: lint (no matching files), test (no matching files), test-runs (no matching files), mod (no matching files), tidy (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
