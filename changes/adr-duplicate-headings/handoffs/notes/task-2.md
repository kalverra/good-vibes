## Done

- `docs/decisions/docs/fix-command.md` now has one `## Alternatives considered` section at the close-out's position.
- The section opens with the proposal's four alternatives, restored from git history, and ends with the close-out's
  eight, with no line dropped.
- The heading is back to the close-out's canonical text; the earlier `Implementation alternatives` name is gone.
- `rumdl check .`, `good-vibes fix --fast --no-checks`, and `good-vibes docs lint` all pass.

## Deviations

The task's premise was stale. `def473b2` had already deleted the proposal's four alternatives bullets instead of
merging them, and `3bd32ffa` renamed the remaining close-out section to `Implementation alternatives`. There were not
two sections left to merge. I restored the proposal text from `def473b2^` and merged it into the section under the
close-out's canonical heading, which is what the design's verification calls for.

The merged lists share one blank-line-free list. A blank line between two `-` lists is MD076 ("Unexpected blank line
between list items"), which would fail the Markdown fixer, so the manual merge joins them directly. No text line is
removed; only the separator blank line is absent.

## Open issues

`mergeHeld` in `internal/change/done.go` joins held and close-out text with `"\n\n"`. When both bodies are bullet
lists, that blank line is exactly the MD076 that the manual merge here avoids. A future close that merges two lists
will write an ADR the Markdown fixer flags, though the design only promises no duplicate-heading error for that path.
Either `mergeHeld` should join two list bodies without the blank line, or the docs should state the fixer can rewrite
that separator.

## Next-phase notes

The duplicate is gone and the dropped proposal text is back. A close-out pass can confirm the ADR reads as intended;
no further structural edit is needed.

## Commit

Merge the fix-command alternatives section

The ADR had already lost the proposal's alternatives text and kept only a renamed close-out list. Restoring both sets
under the close-out's canonical heading gives the lasting record the text the proposal wrote without a duplicate
heading.
