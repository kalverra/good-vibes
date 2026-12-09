# Task 2 notes

## Done

- Added `Scan.lintAnchors` in `internal/docs/anchors.go` and called it after `lintADRFolders` in `Scan.Lint`.
- Resolution follows the design: relative `.md` targets with a `#fragment` only; targets outside the project root,
  missing targets, non-Markdown files, and bare fragments are skipped; fragments are `url.PathUnescape`d and compared
  case-insensitively.
- Targets already in the scan use their stripped `Body`; targets outside it (`AGENTS.md`, files under `changes/`) are
  read from disk once, split with `frontmatter.Split`, and cached by target path.
- Decision docs always warn; living docs use `severityFor`. The message names the destination, the target path, and the
  missing anchor.
- Added the `anchor` row to `LintRules` after `related`; `good-vibes fix` regenerated the
  `docs/reference/doc-front-matter.md` list.
- Added tests for a renamed heading (changed error, untouched warn, ADR warn), skip cases, repeats and percent-decoding,
  a same-file link written with its path, and an unscanned target whose front matter comment must not become a heading.

## Deviations

- The design estimated 99 cross-file anchor links on this repo. A one-off count over the scanned tree found 73 links
  with `#`, of which 55 are cross-file fragments (49 in living docs) and 18 are bare same-file fragments left to
  MD051. All 55 resolve, matching the zero `anchor` finding from `docs lint --all`. The counting helper was deleted;
  no repo-state-dependent test remains.
- `good-vibes fix --fast` skips generated regions, so the reference list needed a plain `good-vibes fix` run. A
  `verify markdown` pass then re-wrapped two generator lines in `docs/reference/config.md` and
  `docs/reference/doc-front-matter.md`.

## Open issues

- `good-vibes docs lint --all` still exits 1 on this worktree from pre-existing findings unrelated to this change:
  `ARCHITECTURE.md` has 907 prose words against a 700 cap, plus two warnings (`summary-short` and `area-size`). It
  reports no `anchor` finding.
- Inline HTML anchors (`<a id="x">`) are still reported, as the design accepts; the fix is a heading or a link without
  the fragment.

## Next-phase notes

None; this is the last phase of the change.

## Commit

feat(docs): check cross-file heading anchors

Add an `anchor` lint rule so a relative link into another Markdown file's heading fails when no heading produces the
fragment, closing the gap left by rumdl MD051, which only checks same-file anchors. Decision docs always warn so
historical ADRs never block a change.
