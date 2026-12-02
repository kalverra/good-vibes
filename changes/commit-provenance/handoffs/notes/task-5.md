# Task 5 notes

## Done

- `change.RenderPRBody` now takes a `provenance.Trailers` and appends `provenance.Format` as its last section, after
  the footer and separated by one blank line. An empty block adds nothing, so a record with no facts renders as before.
- `cli.prBodyTrailers` fills the block from the record (`Change`, `ADR`) and the proposal front matter (`Ticket`),
  with each field overridden by the run when one exists. `pr-body` passes no run; `publish` passes its run and reads
  the record and proposal from the pushed revision through `gitx.FilesAt`.
- `change.ReadProposalMeta` reads only a proposal's front matter through a `FileSource`, returning an empty `Meta` for a
  missing proposal so a closed change whose folder is gone still renders, and an error for a present but malformed one.
- Tests pin the block after the footer in the renderer, a record-plus-proposal ticket in `pr-body`, a run-supplied
  ticket in `publish`, and that the ADR path stays in the trailer block when no GitHub URL omits the footer link.
- The `pr-body` entry in `docs/reference/commands.md` and the commit-trailer passage in
  `docs/concepts/orchestrated-runs.md` say the body closes with the change-level block.

## Deviations

None.

## Open issues

- The block carries only change-level keys. A run's `Task` and `Phase` values are deliberately left out, matching the
  design's rejected option of burying the PR body in task lines.
- For an active change the `ADR` line names `rec.Paths.ADR`, which may not exist yet. A squash before close would put a
  path to a missing file into the commit message.
- `pr-body` reads the proposal from the working tree, so uncommitted `tickets` show up there, while `publish` reads the
  proposal at the revision it is about to push.
- `publish`'s no-GitHub-remote test used to assert the ADR path never appeared. It now asserts only that the `[ADR](`
  link is absent, because the path legitimately appears in the trailer block.

## Next-phase notes

- The remaining Phase 4 task adds `SquashSettings` to the publish provider. It does not need to touch
  `RenderPRBody`; the `PR_BODY` half of the warning is now true because squash merges end in this block.
- Phase 5's `docs why --fetch` can rely on a `PR_BODY` squash body ending in the same parsed block that task commits
  already carry.
- Keep the trailer block last. The renderer tests assert a suffix, so any section added after it breaks them.

## Commit

Close the PR body with the change record

A PR_BODY squash merge copies the pull request body straight into the
commit message, so the record has to be in that body. This appends the
change-level trailer block from the run or the change's own files.
