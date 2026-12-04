## Done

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

## Deviations

- The design proposed `gitx.FilesAt(rev, dir, withContent)`, but `Repo.FilesAt(rev)` already returns a `RevFiles`
  handle. I added `RevFiles.ReadFiles(dir)` instead and corrected the design's snippet and sequence diagram in place.

## Open issues

- The Markdown renderer already carries Task 4's Breaking section, `Replaces:` lines, tag-pinned links, parse warnings,
  and empty-range line, because they share one renderer and the task asked for the command end to end. Task 4 should
  verify and extend that work rather than add a second path.

## Next-phase notes

- Task 4's remaining scope is the release workflow side: the notes step in `.github/workflows/release.yml`,
  `--release-notes` in `.goreleaser.yaml`, and the runbook preview step. The CLI contract is fixed:
  `good-vibes release notes --to <tag>` writes the body to stdout and warnings to stderr.
- `PreviousTag` follows `to^`, so a tag on a release branch picks that branch's previous tag; `--from` overrides it.
- An annotated tag resolves to a tag object hash in `RefHash`, but `ls-tree` and `rev:path` peel it, so the tag pin and
  recursive read work with both annotated and lightweight tags.

## Commit

feat(release): print release notes from the ADRs

A release body now comes from the decision records a tag added instead of
commit subjects, so each entry carries its title, summary, and a stable link.
The range compares ADR slugs, so moving a file never makes it look new.
