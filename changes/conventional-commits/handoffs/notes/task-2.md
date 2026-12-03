# Task 2: Lift `BREAKING CHANGE:` paragraphs into a footer

## Done

- Pulled paragraphs that start with `BREAKING CHANGE:` or `BREAKING-CHANGE:` out of every task, final, close, phase, and
  squash body. Each one becomes a single canonical `BREAKING CHANGE:` line in the final block, directly above the
  provenance trailers.
- Set `!` on a typed subject whenever a footer is present and shortened the description again so the whole subject still
  fits 72 runes. A subject that already carries `!` stays marked, and an untyped subject keeps its prose.
- Deduped footers across phase and squash constituents, and carried a constituent's `!` up to the aggregate header.
- Left a token inside a fenced code block in the body, and left an empty `BREAKING CHANGE:` paragraph as prose.
- Added formatter tests for a typed task, an untyped task, duplicate spellings, subject recapping, a phase, a squash, and
  a fenced code block.

## Deviations

None.

## Open issues

- The footer shares git's final trailer block, as the design requires. `git interpret-trailers --parse` returns nothing
  for such a block because the token contains a space, so tools built on that command miss every trailer on a breaking
  commit. `provenance.Parse` still reads them because it scans every line.
- Phase and squash subjects are still untyped, so the `!` set there has no visible effect until phase 2 adds aggregate
  types.

## Next-phase notes

- Call `markBreaking(subject)` after setting an aggregate type. It sets `Breaking` and shortens the description so the
  header stays within the cap.
- `liftBreakingChanges(checkpoints)` returns cleaned copies plus the deduped footers. Reuse it for the squash aggregate
  when choosing types.
- `hasBreakingSubject(checkpoints)` reports whether any constituent already carries `!`.

## Commit

Lift breaking changes into a commit footer

Workers could write BREAKING CHANGE: in a note, but body wrapping turned it
into prose, so the commit neither warned readers nor carried the marker.
Hoisting the paragraph above the provenance trailers makes the break visible
and lets phase and squash commits keep every constituent's warning.
