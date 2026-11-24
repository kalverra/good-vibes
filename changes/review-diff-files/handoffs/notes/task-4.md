# Task 4 handoff

## Done

- Regenerated the `config-keys` region in `docs/reference/config.md` so the key table lists `implement.review_generated`.
- Added a **Generated files** subsection covering the built-in lockfile, vendored-folder, and build-output list, the
  project globs, the 1 KiB header rule, and `linguist-generated=false` as the way to pull a built-in match back into
  review.
- Raised the doc's `budget.max_lines` from 820 to 850 and extended its reason to name the generated-file entry.

## Deviations

- The design did not account for the reference doc's line budget. The generated row and the new section took
  `config.md` to 836 counted lines, so the existing budget override moved from 820 to 850 with an updated reason.

## Open issues

- `good-vibes docs generate --check` still reports the `commands-changes` region in `docs/reference/commands.md` as out
  of date. That drift predates this task, is unrelated to generated files, and `docs lint` passes, so it was left
  alone.

## Next-phase notes

- The section says reviewers see generated files marked in the index and read their patches from `generated.diff`. That
  text depends on the Phase 3 prompt and packet wiring; check it again once the reviewer prompts use `diffView`.
- `config.md` now has about 14 counted lines of headroom under its 850-line budget. Documenting the new template fields
  in Phase 3 may need another small raise.
- The built-in list and header wording were checked against `internal/diffpacket`; keep the two in step if the lists
  change.

## Commit

Document generated-file review settings

Reviewers need a reference for why a changed file is left out of source review and how to opt one back in. The config
reference now names the built-in list, the project globs, the header marker, and the attribute escape hatch.
