# Phase 2: Phase 2: Mark generated files

## Done

### Task 3: Add `Worktree.Attributes` in `gitx` (one `check-attr -z --stdin` call), `Classifier` and `Packet.Classify` in `diffpacket` with the attribute, `implement.review_generated`, built-in list, and header rules in that order, and write `generated.diff` with generated files marked in the index. Cover the precedence fixture from Verification, the `check-attr` failure fallback, and the git process budget. Add **Generated file** to `GLOSSARY.md`, saying how it differs from **Generated region**.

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

### Task 4: Docs: add `implement.review_generated` and the built-in list to `docs/reference/config.md`, and say how to pull a file back into review with `linguist-generated=false`.

- Regenerated the `config-keys` region in `docs/reference/config.md` so the key table lists `implement.review_generated`.
- Added a **Generated files** subsection covering the built-in lockfile, vendored-folder, and build-output list, the
  project globs, the 1 KiB header rule, and `linguist-generated=false` as the way to pull a built-in match back into
  review.
- Raised the doc's `budget.max_lines` from 820 to 850 and extended its reason to name the generated-file entry.

## Deviations

### Task 3

- None. The package API follows the design: `Classifier` holds attribute answers, project globs, and a file reader.

### Task 4

- The design did not account for the reference doc's line budget. The generated row and the new section took
  `config.md` to 836 counted lines, so the existing budget override moved from 820 to 850 with an updated reason.

## Open issues

### Task 3

- Phase 3 must call `Worktree.Attributes`, warn once when it fails, and pass a nil attribute map to `Classify`. The
  classifier then applies the remaining rules.
- `generated.diff` is absent when no file is generated, so the prompt code must treat `Layout.Generated == ""` as a
  missing path rather than an empty file.

### Task 4

- `good-vibes docs generate --check` still reports the `commands-changes` region in `docs/reference/commands.md` as out
  of date. That drift predates this task, is unrelated to generated files, and `docs lint` passes, so it was left
  alone.

## Next-phase notes

### Task 3

- Call `Packet.Classify` after `Parse` and before `Index` or `Write`; it mutates `Packet.Files` in place.
- `Classifier.ReadFile` receives a project-relative path and may return the whole file; the classifier reads only the
  first 1 KiB. A deleted file never calls the reader.
- `review_generated` is already accepted by config and profiles. The `docs/reference/config.md` prose and built-in list
  belong to the separate Phase 2 docs task.
- The 250-line index cap and the `diffView` prompt fields are still Phase 3 work.

### Task 4

- The section says reviewers see generated files marked in the index and read their patches from `generated.diff`. That
  text depends on the Phase 3 prompt and packet wiring; check it again once the reviewer prompts use `diffView`.
- `config.md` now has about 14 counted lines of headroom under its 850-line budget. Documenting the new template fields
  in Phase 3 may need another small raise.
- The built-in list and header wording were checked against `internal/diffpacket`; keep the two in step if the lists
  change.

## Files touched

- `GLOSSARY.md`
- `docs/reference/config.md`
- `internal/config/config.go`
- `internal/config/defaults.toml`
- `internal/diffpacket/diffpacket.go`
- `internal/diffpacket/diffpacket_test.go`
- `internal/gitx/budget_test.go`
- `internal/gitx/gitx.go`
- `internal/gitx/worktree.go`
- `internal/gitx/worktree_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: docs reused; skipped: lint (no matching files), test (no matching files), mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
