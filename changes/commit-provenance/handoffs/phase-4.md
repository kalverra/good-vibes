# Phase 4: Phase 4: Make the squash commit carry the record

## Done

### Task 5: End `RenderPRBody` output with a `provenance.Format` block filled from the run or the change record and proposal front matter, in both `pr-body` and `publish`.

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

### Task 6: Add `SquashSettings` to the publish provider, implement it for GitHub with `gh api`, and have `publish` warn once with the fix command when squash is allowed and the title and message are not `PR_TITLE` and `PR_BODY`. Document the recommended settings, and that merge and rebase keep the full per-task history, in the publish section of `docs/reference/commands.md` and in `docs/concepts/orchestrated-runs.md`.

- The publish provider interface gained `SquashSettings(ctx, dir) (SquashSettings, bool, error)`, and
  `GitHubProvider` reads `allow_squash_merge`, `squash_merge_commit_title`, and `squash_merge_commit_message` with
  `gh api repos/{owner}/{repo}`.
- `publish.Publish` asks once per non-dry-run publish, adds one warning to `Result.Warnings` when squash is allowed and
  the title or message is not `PR_TITLE`/`PR_BODY`, and the existing result printer writes it to stderr with the
  `gh api -X PATCH` command that fixes the settings.
- Tests cover the GitHub read and its silent read failure, the warning combinations, one warning per publish, and the
  warning reaching `good-vibes pr` output.
- `docs/reference/commands.md` and `docs/concepts/orchestrated-runs.md` give the recommended settings, the fix command,
  and note that merge and rebase keep every per-task commit and its `Task` trailer.

## Deviations

### Task 6

None. The warning runs in `publish.Publish` rather than in the `pr` command, so the current-branch and landing publish
paths inherit it without separate wiring.

## Open issues

### Task 5

- The block carries only change-level keys. A run's `Task` and `Phase` values are deliberately left out, matching the
  design's rejected option of burying the PR body in task lines.
- For an active change the `ADR` line names `rec.Paths.ADR`, which may not exist yet. A squash before close would put a
  path to a missing file into the commit message.
- `pr-body` reads the proposal from the working tree, so uncommitted `tickets` show up there, while `publish` reads the
  proposal at the revision it is about to push.
- `publish`'s no-GitHub-remote test used to assert the ADR path never appeared. It now asserts only that the `[ADR](`
  link is absent, because the path legitimately appears in the trailer block.

### Task 6

- Dry runs skip the settings read, so `pr --dry-run` never warns.
- The landing flow calls `publishSingleRun` without printing `Result.Warnings`; only `pr` and `pr --current` show the
  warning today.
- The warning says the record is dropped even when only one of the two modes is wrong; the fix command always sets
  both.

## Next-phase notes

### Task 5

- The remaining Phase 4 task adds `SquashSettings` to the publish provider. It does not need to touch
  `RenderPRBody`; the `PR_BODY` half of the warning is now true because squash merges end in this block.
- Phase 5's `docs why --fetch` can rely on a `PR_BODY` squash body ending in the same parsed block that task commits
  already carry.
- Keep the trailer block last. The renderer tests assert a suffix, so any section added after it breaks them.

### Task 6

- Phase 5's `docs why --fetch` is unaffected. The warning is repository-wide and has no per-change state.
- Any new provider must answer `SquashSettings`; return `ok = false` to stay silent.

## Files touched

- `docs/concepts/change-lifecycle.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/reference/commands.md`
- `internal/change/prbody.go`
- `internal/change/prbody_test.go`
- `internal/change/proposal.go`
- `internal/cli/prbody.go`
- `internal/cli/prbody_test.go`
- `internal/cli/publish.go`
- `internal/cli/publish_internal_test.go`
- `internal/cli/publish_test.go`
- `internal/orchestrate/recipecheck_test.go`
- `internal/orchestrate/summary_test.go`
- `internal/publish/github.go`
- `internal/publish/github_test.go`
- `internal/publish/helpers_test.go`
- `internal/publish/provider.go`
- `internal/publish/publish.go`
- `internal/publish/publish_test.go`

## Run log

- Mode: 
- Checkpoints: task-5, task-6
- Verify: verify passed: lint 6.6s, markdown 100ms, test 1m24.2s, tidy 0s, docs 1.2s; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
