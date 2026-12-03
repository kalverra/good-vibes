## Done

- `change.RenderPRBody` now opens the body with the Proposal, Design, and ADR link line, then follows with Intent, Changes, Notes, and the provenance trailers.
- Renamed `buildPRFooter` to `buildPRLinks`; it returns the bare `[Proposal](…) · [Design](…) · [ADR](…)` line with no `---` separator and no link for an empty field.
- Added renderer tests for link placement, the omitted link line when every field is empty, and the provenance trailers staying last; updated existing fixtures to the new shape.

## Deviations

None.

## Open issues

- The docs still describe the link line as a footer. Phase 1's second task updates `docs/concepts/change-lifecycle.md` and `docs/reference/commands.md`.
- CLI and publish tests already matched on the bare link substring, so they needed no edits for this task.

## Next-phase notes

- Phase 2 changes only how the links resolve; the renderer contract is now links first, bare line, trailers last.
- `PRBodyLinks`' doc comment now says the links appear at the top of the body.

## Commit

Lead PR body with its document links
Move the Proposal, Design, and ADR links above Intent so a reviewer reaches the change documents before the summary. The bare line needs no separator now that it is the first block.
