# Phase 1: Phase 1: Lead the PR body with its links

## Done

### Task 1: Change `RenderPRBody` to prepend the Proposal, Design, and ADR line, make `buildPRLinks` return the bare line without a separator, and update the renderer tests for placement, empty links, and the trailing provenance block.

- `change.RenderPRBody` now opens the body with the Proposal, Design, and ADR link line, then follows with Intent, Changes, Notes, and the provenance trailers.
- Renamed `buildPRFooter` to `buildPRLinks`; it returns the bare `[Proposal](…) · [Design](…) · [ADR](…)` line with no `---` separator and no link for an empty field.
- Added renderer tests for link placement, the omitted link line when every field is empty, and the provenance trailers staying last; updated existing fixtures to the new shape.

### Task 2: Update `docs/concepts/change-lifecycle.md` and `docs/reference/commands.md` to say the body opens with the links, not ends with them.

- `docs/concepts/change-lifecycle.md` now says the PR body opens with the proposal, design, and ADR links and closes with the provenance trailers.
- `docs/reference/commands.md` describes the link line as opening the body, and says `pr` omits the links rather than a footer when no GitHub URL resolves.

## Deviations

None.

## Open issues

### Task 1

- The docs still describe the link line as a footer. Phase 1's second task updates `docs/concepts/change-lifecycle.md` and `docs/reference/commands.md`.
- CLI and publish tests already matched on the bare link substring, so they needed no edits for this task.

### Task 2

- The docs still describe each link as a permalink to a path's last non-deleted commit. Phase 2 changes that resolution to prefer the live default branch, so its task must rewrite these passages.

## Next-phase notes

### Task 1

- Phase 2 changes only how the links resolve; the renderer contract is now links first, bare line, trailers last.
- `PRBodyLinks`' doc comment now says the links appear at the top of the body.

### Task 2

- Both docs now match the links-first, trailers-last renderer contract; nothing else under `docs/` describes the PR body footer.
- ADRs in `docs/decisions/` still use the old "footer" wording. Leave them as history.

## Files touched

- `docs/concepts/change-lifecycle.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/decisions/orchestration/worker-task-context.md`
- `docs/reference/commands.md`
- `internal/change/prbody.go`
- `internal/change/prbody_test.go`
- `internal/orchestrate/review_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: markdown 100ms, docs 300ms; skipped: lint (no matching files), test (no matching files), mod (no matching files), tidy (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
