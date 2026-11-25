# Phase 1: Phase 1: Raise and persist one structured blocker

## Done

### Task 1: Add the explicit per-turn blocker request through `callHarness`, the cursor's separate `Blocker` and `Pending` lifecycle, blocker-aware recorder stops and `EventStopped`, and successful-turn clearing. Cover explicit headless requests, prompted and unprompted hosted blocks, repeated blocks, malformed requests, custom prompts, and parallel reviewers and lanes. Add `Blocker` to `GLOSSARY.md` and update the blocker and resume sections of `docs/concepts/orchestrated-runs.md`. Amend `ARCHITECTURE.md`'s **Orchestration and adapters** section for orchestration's blocker coordination and the recorder's blocker event.

- Every turn's prompt now ends with an absolute blocker-request path. `callHarness` creates the folder, consumes a
  strict JSON request, and marks a clean headless exit blocked when the file is present.
- Each cursor saves a `Blocker` beside the separate `Pending` marker. Repeated hosted blocks preserve the question and
  remedy while refreshing the agent; successful turns clear both, and settle errors clear only the blocker.
- `stopBlocked` writes a short `worker needs you: <question>` or agent-name reason, and the recorder's `EventStopped`
  carries a copy of the stopping lane's blocker.
- Tests cover explicit headless requests, prompted and unprompted hosted blocks, repeated blocks, malformed requests, a
  custom close-out prompt, parallel reviewers, parallel lanes, request consumption, and marker clearing.
- Added `Blocker` to `GLOSSARY.md`, updated the blocked-turn and Herdr resume sections, and amended the architecture
  section for orchestration's blocker coordination and the recorder's blocker event.

## Deviations

### Task 1

- A stale request file is removed before each turn, in addition to consuming a valid request when read. This keeps a
  resumed attempt from applying an earlier file that the harness no longer overwrote.
- Saved `<turn>.prompt.md` files keep the role template; the blocker section is added at transport by `callHarness`.
  Prompt-archive tests now compare the template and the sent prompt separately.

## Open issues

### Task 1

- Phase 2 must resolve `Cursor.Blocker` and each group lane's `LaneState.Blocker` in `runview` and carry the optional
  blocker through the feed. `EventStopped.Blocker` is already available for the live dashboard.
- The documented crash window remains: a process death after consuming the request and before the blocker save leaves
  only the generic hosted block. The question survives in the transcript when the agent printed it.
- Views still use the old pending-role and stop-text fallback until Phase 2 lands.

## Next-phase notes

### Task 1

- `Blocker.Role` is the unqualified cursor role (`worker`, `reviewer-2`); qualify it with the lane phase when resolving
  group lanes, as the existing `-p<phase>` rule does.
- The first blocked outcome in turn order owns the run-level blocker, matching the existing first-reason-wins stop.
- The feed field can be additive without a version bump; older panels ignore it.
- `promptTemplate` in `internal/orchestrate/run_test.go` strips the appended section when tests compare saved prompt
  files. Reuse it for any new prompt-archive assertions.

## Files touched

- `ARCHITECTURE.md`
- `GLOSSARY.md`
- `docs/concepts/orchestrated-runs.md`
- `internal/harness/harness.go`
- `internal/orchestrate/blocker.go`
- `internal/orchestrate/blocker_internal_test.go`
- `internal/orchestrate/blocker_test.go`
- `internal/orchestrate/closeout.go`
- `internal/orchestrate/closeout_test.go`
- `internal/orchestrate/event.go`
- `internal/orchestrate/group.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/run_test.go`
- `internal/orchestrate/session.go`
- `internal/orchestrate/state.go`

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: verify passed: lint 9.6s, test 1m6.8s, docs 1.8s; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
