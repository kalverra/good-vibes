# Phase 1 handoff: Guide

## Done

- Added a "Find the agents" section to `docs/guides/herdr.md`, between "Run agents in panes" and "When an agent
  blocks". It shows `herdr agent list` and `herdr agent focus gv-r1-3f2a1c`, explains the `gv-`, `w`/`rN`, run
  hash name shape, and points at `herdr agent` for the full command list.
- Confirmed `docs/llms.txt` needs no change. The guide's summary and front matter are unchanged.
- `good-vibes docs lint` is ok and `go test ./...` passes.

## Deviations

- The design said transcript names use the same agent name. They do not: transcript files are named like
  `worker-p1-t1-r1.log` (`internal/orchestrate/session.go`). The guide says only that the stop reason names the
  agent the same way, and the design's Approach now says so.

## Open issues

- `good-vibes docs index` titles `docs/llms.txt` with the worktree folder name (`# herdr-agent-list`). I reverted
  that line. Do not commit the regenerated title if you run the index inside a worktree; run it in the main
  tree. `check` uses the same base name, so it may also report the index as outdated inside a worktree.

## Files touched

- `docs/guides/herdr.md`
- `changes/herdr-agent-list/design.md` (Approach sentence only)
- `changes/herdr-agent-list/handoffs/phase-1.md`

## Next-phase notes

None. This was the only phase.

## Run log

- Mode: balanced
- Checkpoints: task-1, task-2
- Verify: passed
- Rounds used: 1 of 3
- Nits:
  - phase 1, task 1: docs/guides/herdr.md "Find the agents" calls the last part "the run hash". It is the first six hex characters of the SHA-256 of the run ID (`internal/runner/runner.go` `agentName`), so a reader cannot match it to a run ID by eye. Saying it comes from the run ID would help someone with several runs in one session.

## Follow-up

- Addressed the reviewer nits after the run: the guide now says the agent suffix is a short hash of the run id,
  and the open issue records that the index title comes from the worktree folder.

## Reviewer check

- Reviewer 1 (claude:top): approved
  - nit: The open issue about the `docs/llms.txt` title is real. `internal/cli/docs_cmds.go` passes `filepath.Base(dir)` to `WriteIndex`. `internal/check/check.go` uses the same base name for `IndexOutdated`, so `good-vibes check` inside a worktree likely reports the index as outdated too. Worth adding to the open issue so the next reader does not regenerate the index to quiet it.
  - nit: The handoff does not say whether the "run hash" nit from task 1 was addressed. It was not; the guide text is unchanged. One line under Open issues would make that explicit.
