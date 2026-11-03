# Phase 4 handoff

## Done

- `internal/orchestrate/run.go`: `runner.setup()` now calls `warnStaleBinary()` at startup. It reads
  `runtime/debug.ReadBuildInfo()`, compares the `vcs.revision` the binary was built from against the project's
  `repo.Head()`, and prints a warning when the binary predates HEAD. `vcs.modified` marks the binary hash with `-dirty`.
- `buildRevision()` splits the build info into a revision, a modified flag, and a "has VCS stamping" flag, so a binary
  built without stamping stays silent.
- `StaleBinaryWarning(repo, revision, modified)` holds the comparison and is exported so the external test package can
  drive it. It returns `""` when the binary is current, already at or ahead of HEAD, built from a revision the
  repository does not know, or tested against a nil repo or non-repository directory. Otherwise it returns
  `warning: good-vibes binary (<short>) is behind HEAD (<short>);` and tells the operator to rebuild with
  `go install ./cmd/good-vibes`.
- `internal/gitx/gitx.go`: added `Repo.IsAncestor(commit, other)`. It wraps `git merge-base --is-ancestor`, treating
  exit status 1 as "not an ancestor" and every other failure, such as an unknown object, as an error. That lets the
  warning tell "behind" from "cannot compare".
- `internal/orchestrate/run_test.go`: added `TestStaleBinaryWarning` with helpers `commitFile`, `staleBinaryRepo`, and
  `staleWarningText`. The test builds a real git history with a first commit, a HEAD commit, a descendant commit HEAD
  was reset away from, and a sibling commit on another branch. It covers current, behind, behind from a modified tree,
  ahead, diverged, unknown revision, empty revision, non-repository directory, and nil repo.
- Design: corrected Approach section 5 to describe the check the code actually performs.

## Deviations

- Design step 5.3 said to warn when the binary commit "is not equal to or an ancestor of `repo.Head()`". That fires on
  the opposite set: it suppresses the warning exactly when the binary sits behind HEAD, which is the case the proposal's
  goal names. The code warns when HEAD is not an ancestor of the binary's revision (binary behind or diverged) and stays
  silent when the binary is at or ahead of HEAD. Approach 5 now says this.
- Design step 5.2 asked to check that `ProjectDir` matches the repository where the binary was built. That is not
  directly knowable. The code trusts git's object database instead: a revision the repository does not know means the
  binary came from another checkout, so there is nothing to compare and no warning.
- Added `gitx.Repo.IsAncestor`, because `gitx` had no history query. The alternative was duplicating `merge-base`
  plumbing inside `orchestrate`, which would have bypassed the package's git error handling.
- A diverged revision, one that is neither an ancestor nor a descendant of HEAD, warns as stale. The binary does not
  contain HEAD's commits, so the operator still needs to rebuild.
- `vcs.modified` only adds a `-dirty` suffix to the binary hash. It does not change whether the warning fires.

## Open issues

- The warning goes through `r.report`, like the run's other warnings, so it lands on `Options.Stdout` or the observer's
  log stream. A caller that leaves `Stdout` unset gets `io.Discard` and will not see it. The CLI sets the writers, so
  the command line is covered.
- `TestStaleBinaryWarning` covers the comparison with injected revisions. The actual `debug.ReadBuildInfo()` path is
  only exercised by a stamped build, so the test binary's own build info is not asserted on.
- A binary built from a commit this repository no longer knows, such as one from a rebased or deleted branch, produces
  no warning. That is deliberate, but it means a genuinely old binary can pass silently when history was rewritten.

## Files touched

- `internal/orchestrate/run.go`
- `internal/orchestrate/run_test.go`
- `internal/gitx/gitx.go`
- `changes/optimize-review-loop/design.md` (Approach section 5 correction)

## Next-phase notes

- This is the last phase of the change. Next is the close-out, then `good-vibes done optimize-review-loop`.
- No docs page covers the warning, per the design's "Docs: none (internal developer warning)". The warning text itself
  is the only user-facing description.
- Full verify after this phase: `go test ./internal/orchestrate/ ./internal/gitx/` passes;
  `golangci-lint run ./internal/orchestrate/... ./internal/gitx/...` reports 0 issues; `good-vibes docs lint` passes.
  `good-vibes check` still warns about the pre-existing stale docs (`implement-sessions`, `herdr`, `markdown`).

## Run log

- Mode: balanced
- Checkpoints: task-12, task-13, task-14
- Verify: passed
- Rounds used: 1 of 3
- Nits:
  - phase 1, task 2: Precise, consistent names (APOSD): in internal/orchestrate/prompts/reviewer.md:7, "(output above)"
    should be "(output below)" because the Verify output section appears below that instruction in the template.

## Reviewer check

- Reviewer 1 (agy@gemini-3.8-flash-medium): approved
