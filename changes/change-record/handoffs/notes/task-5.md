# Task 5 notes

## Done

- Rewrote "Drafting a PR body" in `docs/concepts/change-lifecycle.md`: `pr-body` and `pr` read one change record, closed
  from the ADR and active from the proposal plus the close-out and run summary when they exist.
- Updated the `pr` paragraph to say it reads the same record at the pushed branch for the title and body, replacing the
  old "title from the ADR or proposal, body from `pr-body`" split.
- Checked `docs/reference/commands.md`: the generated `pr-body` row, the `pr` title/body sentence, and the renderer
  breakdown still match the code, so nothing changed there.
- `go run ./cmd/good-vibes docs lint` passes.

## Deviations

None.

## Open issues

- None.

## Next-phase notes

- `commands.md` still describes `pr-body` as reading "a change's ADR or active files" because that string comes from the
  command's cobra `Short` text. Changing the docs wording alone would break the generated region.

## Commit

Document one change record behind PR bodies

The lifecycle doc still described two ad hoc reads, so a reader could not tell
that pr-body and pr now share one record reader. The new wording names the ADR
and active-file sources and the pushed-branch read.
