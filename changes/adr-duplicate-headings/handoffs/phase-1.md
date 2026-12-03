# Phase 1: Phase 1: Merge or refuse a repeated ADR heading

## Done

### Task 1: Hold back a proposal section that a later close step writes, merge it into the close-out or `Docs checked` section of the same name with the proposal text first, and fail the close with an error that names the heading and `proposal.md` when any other heading repeats, ignoring case. Tests cover the merge, a case-only difference, a `Docs checked` collision, a `--force` close that keeps the proposal's section, an unmerged duplicate, an all-comment proposal section, and a lens section that keeps its place. Docs: the `Decisions` paragraph of `docs/concepts/change-lifecycle.md` and the section-copy sentence in the `done` text of `docs/reference/commands.md`.

- A proposal extra whose heading matches a close-out or `Docs checked` heading is held back and merged into that
  later section, keeping the proposal text first.
- The merge uses the later step's canonical heading and position, so the ADR order stays the standard three, other
  proposal sections, then the close-out sections and `Docs checked`.
- A repeated heading anywhere else fails the close with an error naming the heading and `proposal.md`, before any ADR
  write or change-folder removal.
- A `--force` close with no close-out leaves the proposal's own section in place.
- Docs updated in `docs/concepts/change-lifecycle.md` (Decisions) and `docs/reference/commands.md` (done).
- Tests cover the merge, a case-only difference, a `Docs checked` collision, a `--force` close, two repeated extra
  headings, an all-comment proposal section, and the existing lens test still keeps its place.

### Task 2: Merge the two `Alternatives considered` sections in `docs/decisions/docs/fix-command.md` into one at the close-out's position, proposal text first, dropping no line, so `rumdl check` and `good-vibes fix` pass on it.

- `docs/decisions/docs/fix-command.md` now has one `## Alternatives considered` section at the close-out's position.
- The section opens with the proposal's four alternatives, restored from git history, and ends with the close-out's
  eight, with no line dropped.
- The heading is back to the close-out's canonical text; the earlier `Implementation alternatives` name is gone.
- `rumdl check .`, `good-vibes fix --fast --no-checks`, and `good-vibes docs lint` all pass.

## Deviations

### Task 2

The task's premise was stale. `def473b2` had already deleted the proposal's four alternatives bullets instead of
merging them, and `3bd32ffa` renamed the remaining close-out section to `Implementation alternatives`. There were not
two sections left to merge. I restored the proposal text from `def473b2^` and merged it into the section under the
close-out's canonical heading, which is what the design's verification calls for.

The merged lists share one blank-line-free list. A blank line between two `-` lists is MD076 ("Unexpected blank line
between list items"), which would fail the Markdown fixer, so the manual merge joins them directly. No text line is
removed; only the separator blank line is absent.

## Open issues

### Task 2

`mergeHeld` in `internal/change/done.go` joins held and close-out text with `"\n\n"`. When both bodies are bullet
lists, that blank line is exactly the MD076 that the manual merge here avoids. A future close that merges two lists
will write an ADR the Markdown fixer flags, though the design only promises no duplicate-heading error for that path.
Either `mergeHeld` should join two list bodies without the blank line, or the docs should state the fixer can rewrite
that separator.

## Next-phase notes

### Task 1

Task 2 still needs the two `Alternatives considered` sections in `docs/decisions/docs/fix-command.md` merged by hand at
the close-out's position, proposal text first, dropping no line.

### Task 2

The duplicate is gone and the dropped proposal text is back. A close-out pass can confirm the ADR reads as intended;
no further structural edit is needed.

## Files touched

- `docs/concepts/change-lifecycle.md`
- `docs/decisions/docs/fix-command.md`
- `docs/decisions/orchestration/run-time-ledger.md`
- `docs/reference/commands.md`
- `internal/change/done.go`
- `internal/change/done_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: gv-fix 200ms, markdown 0s, docs 200ms; skipped: lint (no matching files), test (no matching files), mod (no matching files), tidy (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
