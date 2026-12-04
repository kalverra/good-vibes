## Done

- Verified the end-to-end `good-vibes release notes` path already renders the Breaking section, `Replaces:` lines,
  tag-pinned forge permalinks (full shas when `--to` is not a tag), parse warnings on stderr, and the empty-range line,
  so no second renderer was added.
- Fixed the Breaking section to print each ADR's `breaking` note in place of its summary, so the release body says what
  broke and what to do, matching the design's output example.
- Added CLI coverage for commit-pinned links when `--to` names no tag and for a malformed ADR at `--to` that warns while
  the release still renders.
- Updated the renderer table test to pin the breaking note, including a check that the summary no longer appears in the
  Breaking bullet.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Phase 3 owns the workflow side: add the notes step to `.github/workflows/release.yml`, pass `--release-notes` to
  GoReleaser, drop the changelog commit filters from `.goreleaser.yaml`, and add the preview step to
  `docs/runbooks/release.md`.
- The command contract is fixed: `good-vibes release notes --to <tag>` writes the body to stdout and warnings to
  stderr, so the workflow can redirect stdout to a file.
- A breaking ADR's bullet text comes from `breaking`, not `summary`; keep that rule if the renderer changes.

## Commit

fix(release): print the breaking note in release notes

The Breaking section printed each ADR's summary, so the sentence that says
what broke and what to do never reached the release body.
