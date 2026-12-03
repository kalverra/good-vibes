# Phase 3: Phase 3: Type the pull request title

## Done

### Task 6: Add `RunHeader` and `change.PRTitleTyped`, and use them in `publish` so a typed run's pull request title carries the aggregate type, scope, and `!`; document the title rule in the publish section of `docs/reference/commands.md`.

- Added `orchestrate.RunHeader`, which returns the squash aggregate header: the most significant type, the shared scope, and the breaking flag, with path types applied and the auto-close checkpoint skipped.
- Added `change.PRHeader` and `change.PRTitleTyped`, and wired `renderPRForRevision` to prefix the ADR/proposal title with the run's aggregate header.
- Documented the typed-title rule in the publish section of `docs/reference/commands.md`.
- Added unit tests for `RunHeader` and `PRTitleTyped`, plus a publish render test covering a typed run, an untyped run, and a nil run.

## Deviations

### Task 6

- `change` cannot import `orchestrate` because `orchestrate` already imports `change`, so `PRTitleTyped` takes a small `change.PRHeader` and `publish` converts the exported `orchestrate.Header` into it.
- The existing publish integration test now expects `docs: Rate limit API`, because its checkpoints only touch Markdown files and path typing makes the run typed.
- To stay under the reference doc's line budget, the remote-push and stack-link sentences in the same paragraph were tightened without changing their rules.

## Open issues

None.

## Next-phase notes

### Task 6

None. This was the last task in the design.

## Files touched

- `docs/reference/commands.md`
- `internal/change/prbody.go`
- `internal/change/prbody_test.go`
- `internal/cli/publish.go`
- `internal/cli/publish_internal_test.go`
- `internal/cli/publish_test.go`
- `internal/orchestrate/commit.go`
- `internal/orchestrate/commit_test.go`

## Run log

- Mode: 
- Checkpoints: task-6
- Verify: verify passed: gv-fix 500ms, lint 3.1s, markdown 0s, test 1m16.9s, tidy 0s, docs 200ms; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
