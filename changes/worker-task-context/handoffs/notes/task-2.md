# Task 2: Working set

## Done

- `gitx.Worktree.DiffStatBetweenTrees` reads two trees with `diff-tree --numstat -M` and returns `[]gitx.FileStat` with added, removed, and binary facts, without touching the index or worktree.
- Fresh worker prompts carry `## Working set` between earlier task notes and feedback: files from the lane base through the last checkpoint, this phase's files first and marked, the change folder left out, and the list capped at 40 files with an `… and N more` line.
- A missing checkpoint or empty list leaves the section out; a failed git read reports `warning: working set: …` and never stops the turn.
- `Working set` is in `GLOSSARY.md`, and `docs/concepts/orchestrated-runs.md` describes the section in the first-turn context list.

## Deviations

- The task-1 note said to replace existing doc lines or add a budget override. I raised the existing override from 1295 to 1305 lines and named the working set in its reason, because the new prose did not fit the old cap.

## Open issues

None.

## Next-phase notes

None.

## Commit

Add the worker working set prompt section

Fresh task sessions now list the files the run changed through the last checkpoint, with line counts and this phase's files marked. The worker can open the relevant files first instead of re-reading the design and earlier notes to find them.
