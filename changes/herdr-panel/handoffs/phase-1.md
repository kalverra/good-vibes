# Phase 1: Feed

## Done

- Added `internal/feed`, a read-only package that builds the versioned document the Herdr panel draws from the change
  store, the run store, and `watch.Load`.
- `good-vibes status --json` prints every active change. `good-vibes status <slug> --json` prints the same document with
  one change.
- Each change carries slug, title, lifecycle status, `accepted`, overall and per-phase task counts, absolute proposal,
  design, and latest-handoff paths, and its newest run.
- Each run carries id, status, stop reason, pending role, phase and task position with names, round and limit, verify,
  latest review with verdict/blocker/nit counts and file path, start and update times, elapsed seconds, nullable spend,
  worktree, branch, nullable terminal, the exact resume command, and one role entry per agent slot.
- Parallel groups produce one role entry per lane with the lane phase as `team` (`p2`, `p3`); the base role stays
  `worker` or `reviewer-N`.
- Unlanded lane approvals count toward the change's and each phase's done count, matching the text status command.
- Runs started in the Herdr desktop app now record `HC_TERMINAL_ID` as `terminal` in `state.json`. A resume from another
  app terminal overwrites it.
- Added golden tests over a fixture project with a proposed change, a designed change, a running run with lanes, a
  stopped run with `pending`, a done run, and a broken design. The fixture also covers a review with blockers and nits,
  spend, a missing cost report, a null terminal, and a worktree copy with more progress than the main checkout.
- Added CLI tests for `status --json`, `status <slug> --json`, and a missing slug, plus an orchestrate test that pins
  the recorded terminal.
- Documented the flag and schema in the `status` section of `docs/reference/commands.md`.

## Deviations

- `watch.Review` gained `Path` and `Verdict` instead of the feed parsing verdict files a second time. This keeps
  run-folder parsing in `watch.Load`, as the design asks. The review `file` field in the feed is absolute.
- `accepted` is derived from lifecycle status: a proposed or rejected change is false, everything later is true. It is
  not derived from `accepted_by`/`accepted_at`, because `flow.require_accept = false` lets a change move to designed
  without those audit fields. The panel only needs this to show "waiting for accept" on proposed changes.
- `files.design` is always the absolute design path, even when the file does not exist yet. The schema names only
  `handoff` as nullable. See the open issue below for the panel.
- The terminal is recorded in `orchestrate.Start` from `herdr.Detect`, not inside `CoreDisplay`. Both read the same
  `HC_TERMINAL_ID`; keeping it in `Start` means a stopped or failed setup still saves the address.

## Open issues

- `elapsed_seconds` is `updated - started` from the saved run state. A running run's value is as fresh as its last save,
  not live wall-clock time. The panel can tick from `started` if it wants a live counter.
- `files.design` can point at a missing file for a proposed change. The panel should gate the Design button on the
  change's status or run, not on file existence.
- `pending` for a parallel group is the first lane's saved pending role and is not normalized. It may carry the lane
  suffix (`worker-p2`). Team rows should match either the base role or the suffixed role, or use live agent state.
- `roles` for a parallel group includes every lane's planned lineup, including landed lanes whose agents are already
  gone. Those rows should show "not running" when no live terminal joins.
- `terminal` is only written for desktop-app runs. A headless resume leaves the previous app terminal in place, so the
  panel must check that the terminal is live and idle before sending the resume command.
- `watch.Load` reads the newest transcript tail even though the feed does not use the log. At current project sizes this
  is cheap; add a lighter loader if feed cost grows.

## Files touched

- `internal/feed/feed.go` (new)
- `internal/feed/feed_test.go` (new)
- `internal/feed/testdata/document.golden.json` (new)
- `internal/feed/testdata/project/**` (new fixture)
- `internal/cli/change_cmds.go`
- `internal/cli/cli_test.go`
- `internal/orchestrate/state.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/run_test.go`
- `internal/watch/watch.go`
- `docs/reference/commands.md`

## Next-phase notes

- The feed schema is `version: 1`. The panel must refuse an unknown version and point at setup.
- The resume command is always present, even for done runs. Show Resume only for a stopped or running run that has a
  pending role or blocked agent.
- Phase 2 should label core agents with the base role in `gv.role` and the lane marker in `gv.team` (`p<n>`), matching
  the feed's `role` and `team` values. The panel joins through those labels, never through agent names.
- Phase 4 should read review and handoff paths as absolute. `review` is null until a verdict exists, `cost_usd` is null
  when no harness reported spend, and `terminal` is null outside the desktop app.
- Approach and risks in `design.md` still match what landed; no design changes were needed.

## Run log

- Mode:
- Checkpoints: task-1
- Verify: passed
- Rounds used: 1 of 2
