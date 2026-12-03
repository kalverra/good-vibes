# Phase 2: Phase 2: Working set

## Done

### Task 2: Add `gitx.Worktree.DiffStatBetweenTrees` and a `## Working set` section on fresh worker sessions: files from the lane base to the last checkpoint, with line counts, this phase's files first and marked, the change folder left out, capped at 40 lines, and a warning instead of a stop on error. Add `Working set` to `GLOSSARY.md` and describe the section in `docs/concepts/orchestrated-runs.md`.

- `gitx.Worktree.DiffStatBetweenTrees` reads two trees with `diff-tree --numstat -M` and returns `[]gitx.FileStat` with added, removed, and binary facts, without touching the index or worktree.
- Fresh worker prompts carry `## Working set` between earlier task notes and feedback: files from the lane base through the last checkpoint, this phase's files first and marked, the change folder left out, and the list capped at 40 files with an `… and N more` line.
- A missing checkpoint or empty list leaves the section out; a failed git read reports `warning: working set: …` and never stops the turn.
- `Working set` is in `GLOSSARY.md`, and `docs/concepts/orchestrated-runs.md` describes the section in the first-turn context list.

## Deviations

### Task 2

- The task-1 note said to replace existing doc lines or add a budget override. I raised the existing override from 1295 to 1305 lines and named the working set in its reason, because the new prose did not fit the old cap.

## Open issues

None.

## Next-phase notes

None.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/orchestrated-runs.md`
- `internal/gitx/worktree.go`
- `internal/gitx/worktree_test.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/prompt.go`
- `internal/orchestrate/review_test.go`
- `internal/orchestrate/run_test.go`

## Run log

- Mode: 
- Checkpoints: task-2
- Verify: verify passed: lint 4.2s, markdown 0s, test 1m51.9s, tidy 0s, docs 1.4s; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
