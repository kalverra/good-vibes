# Phase 2: Phase 2: Print release notes for a tag range

## Done

### Task 3: Add `good-vibes release notes --from --to` end to end: `gitx.FilesAt` and `gitx.PreviousTag`, `docs.ParseDoc`, `docs.PlanRelease` and `ReleaseNotes.Markdown` (entries by area with title, summary, and repo-relative link; slug-set difference so moves are not new; recursive walk), and the `release` parent command in `cli`. Add the command to `docs/reference/commands.md` and a `Release notes` term to `GLOSSARY.md`.

- Added `good-vibes release notes --from --to`, under a new `release` parent in the Docs help group, that prints a
  GitHub-ready body from the ADRs whose slug is absent at `--from` and present at `--to`.
- Added `gitx.PreviousTag`, which finds the tag before `--to` via `git describe --tags --abbrev=0 <rev>^`, and
  `gitx.RevFiles.ReadFiles`, which lists a folder recursively and reads every file with one `cat-file --batch`.
- Added `docs.ParseDoc`, `docs.PlanRelease`, and `docs.ReleaseNotes.Markdown`: entries group by declared area and render
  last as `Other`, sort by `closed` then slug, and stay flat or nested under the same slug set.
- Wired links through `publish.Links` pinned to the tag (or full sha when `--to` is not a tag), with repo-relative
  fallback when no forge URL resolves; parse warnings go to stderr and an empty range prints
  `No changes closed in this release.`
- Added table tests for the planner and renderer, real-repo tests for both git reads, and a fixture-repo CLI test with
  tag-pinned links, repo-relative links, an unknown ref, an empty range, and an old ADR carrying an unknown field.
- Regenerated `docs/reference/commands.md` and added the `Release notes` term to `GLOSSARY.md`.

### Task 4: Add the Breaking section, `Replaces:` lines, forge permalinks pinned to the tag (or sha), parse warnings on stderr, and the empty-range line, with the fixture-repo CLI test.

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

### Task 3

- The design proposed `gitx.FilesAt(rev, dir, withContent)`, but `Repo.FilesAt(rev)` already returns a `RevFiles`
  handle. I added `RevFiles.ReadFiles(dir)` instead and corrected the design's snippet and sequence diagram in place.

## Open issues

### Task 3

- The Markdown renderer already carries Task 4's Breaking section, `Replaces:` lines, tag-pinned links, parse warnings,
  and empty-range line, because they share one renderer and the task asked for the command end to end. Task 4 should
  verify and extend that work rather than add a second path.

## Next-phase notes

### Task 3

- Task 4's remaining scope is the release workflow side: the notes step in `.github/workflows/release.yml`,
  `--release-notes` in `.goreleaser.yaml`, and the runbook preview step. The CLI contract is fixed:
  `good-vibes release notes --to <tag>` writes the body to stdout and warnings to stderr.
- `PreviousTag` follows `to^`, so a tag on a release branch picks that branch's previous tag; `--from` overrides it.
- An annotated tag resolves to a tag object hash in `RefHash`, but `ls-tree` and `rev:path` peel it, so the tag pin and
  recursive read work with both annotated and lightweight tags.

### Task 4

- Phase 3 owns the workflow side: add the notes step to `.github/workflows/release.yml`, pass `--release-notes` to
  GoReleaser, drop the changelog commit filters from `.goreleaser.yaml`, and add the preview step to
  `docs/runbooks/release.md`.
- The command contract is fixed: `good-vibes release notes --to <tag>` writes the body to stdout and warnings to
  stderr, so the workflow can redirect stdout to a file.
- A breaking ADR's bullet text comes from `breaking`, not `summary`; keep that rule if the renderer changes.

## Files touched

- `GLOSSARY.md`
- `docs/reference/commands.md`
- `internal/cli/cli.go`
- `internal/cli/release.go`
- `internal/cli/release_test.go`
- `internal/docs/doc.go`
- `internal/docs/releasenotes.go`
- `internal/docs/releasenotes_test.go`
- `internal/gitx/gitx.go`
- `internal/gitx/releasenotes_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: lint 8.6s, test 1m7.4s, test-runs 1m56.7s, tidy 0s; skipped: gv-fix (no matching files), markdown (no matching files), mod (no matching files), actionlint (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
