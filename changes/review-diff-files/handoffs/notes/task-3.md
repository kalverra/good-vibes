# Task 3 handoff

## Done

- Added `Worktree.Attributes`, backed by one `git check-attr -z --stdin` call and NUL-safe parsing, with the three
  attribute names exported as `gitx.GeneratedAttributes`.
- Added `diffpacket.Classifier` and `Packet.Classify` with the precedence order: attributes (a false or unset wins),
  `implement.review_generated` globs, the built-in lockfile/vendor/build list, then the 1 KiB header marker. Deleted
  files are judged from the first hunk's removed lines, and renames use their new path.
- `Packet.Write` now puts source patches in `source.diff` and `files/`, puts generated patches in `generated.diff`
  (omitted when none exist), and marks each generated file with its reason in `index.md`. Index lines put source files
  before generated ones.
- Added `implement.review_generated` to config and profiles with glob validation, plus the config-key default row.
- Tests cover the full precedence fixture, the nil-attribute fallback after a failed `check-attr`, and the git process
  budget: one call for `Attributes`, zero for an empty path list. Added **Generated file** to `GLOSSARY.md`.

## Deviations

- None. The package API follows the design: `Classifier` holds attribute answers, project globs, and a file reader.

## Open issues

- Phase 3 must call `Worktree.Attributes`, warn once when it fails, and pass a nil attribute map to `Classify`. The
  classifier then applies the remaining rules.
- `generated.diff` is absent when no file is generated, so the prompt code must treat `Layout.Generated == ""` as a
  missing path rather than an empty file.

## Next-phase notes

- Call `Packet.Classify` after `Parse` and before `Index` or `Write`; it mutates `Packet.Files` in place.
- `Classifier.ReadFile` receives a project-relative path and may return the whole file; the classifier reads only the
  first 1 KiB. A deleted file never calls the reader.
- `review_generated` is already accepted by config and profiles. The `docs/reference/config.md` prose and built-in list
  belong to the separate Phase 2 docs task.
- The 250-line index cap and the `diffView` prompt fields are still Phase 3 work.

## Commit

Mark generated files in diff packets

Reviewers should not spend their context on lockfiles, vendored trees, or generator output. Classifying each changed
file with git attributes, project globs, a short built-in list, and generated headers lets the packet keep generated
patches separate while the index still records that they changed.
