## Done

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

- A stale request file is removed before each turn, in addition to consuming a valid request when read. This keeps a
  resumed attempt from applying an earlier file that the harness no longer overwrote.
- Saved `<turn>.prompt.md` files keep the role template; the blocker section is added at transport by `callHarness`.
  Prompt-archive tests now compare the template and the sent prompt separately.

## Open issues

- Phase 2 must resolve `Cursor.Blocker` and each group lane's `LaneState.Blocker` in `runview` and carry the optional
  blocker through the feed. `EventStopped.Blocker` is already available for the live dashboard.
- The documented crash window remains: a process death after consuming the request and before the blocker save leaves
  only the generic hosted block. The question survives in the transcript when the agent printed it.
- Views still use the old pending-role and stop-text fallback until Phase 2 lands.

## Next-phase notes

- `Blocker.Role` is the unqualified cursor role (`worker`, `reviewer-2`); qualify it with the lane phase when resolving
  group lanes, as the existing `-p<phase>` rule does.
- The first blocked outcome in turn order owns the run-level blocker, matching the existing first-reason-wins stop.
- The feed field can be additive without a version bump; older panels ignore it.
- `promptTemplate` in `internal/orchestrate/run_test.go` strips the appended section when tests compare saved prompt
  files. Reuse it for any new prompt-archive assertions.

## Commit

Persist explicit blockers beside pending turns

Workers, reviewers, and close-out turns can now ask a person a question through a per-turn request file, and the run
saves that question and remedy separately from the prompt-replay marker. The recorder carries the blocker on
`EventStopped` so later views can show an actionable answer instead of inferring a role from stop text.
