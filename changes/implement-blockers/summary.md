---
slug: implement-blockers
run: 20261125-030351-implement-blockers
outcome: done
generated: 2026-11-25T04:01:09Z
---

# Run summary: implement-blockers

## Outcome

- Status: done
- Branch: implement-blockers
- Close-out: written
- Close: pending
- Final verdict: claude@claude-opus-5-5 approved (issues: 0)

## Totals

- Tasks: 3 of 3
- Phases: 2
- Checkpoints: 4
- Duration: 54m24s
- Cost: $2.07
- Fresh input tokens: 1444692
- Cache read tokens: 69152664
- Cache write tokens: 119274
- Output tokens: 248193

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 69858389 | $1.13 |
| claude-opus-5-5 | 1106434 | $0.94 |

## Phases

### Phase 1: Raise and persist one structured blocker

Tasks:

- [x] Add the explicit per-turn blocker request through `callHarness`, the cursor's separate `Blocker` and `Pending` lifecycle, blocker-aware recorder stops and `EventStopped`, and successful-turn clearing. Cover explicit headless requests, prompted and unprompted hosted blocks, repeated blocks, malformed requests, custom prompts, and parallel reviewers and lanes. Add `Blocker` to `GLOSSARY.md` and update the blocker and resume sections of `docs/concepts/orchestrated-runs.md`. Amend `ARCHITECTURE.md`'s **Orchestration and adapters** section for orchestration's blocker coordination and the recorder's blocker event.

Phase totals: 1 checkpoints, 17m15s, $0.26, 16479097 input / 69455 output / 16225970 cache read / 0 cache write tokens

Checkpoints: task-1 Review fixes: 0 Integration checks: 0

#### Done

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

### Phase 2: Put the question and recovery action in every view

Tasks:

- [x] Resolve sequential and lane blockers in `runview`, add optional run and lane blockers to the feed without a version bump, and render question, remedy, supported open action, and resume in status, stopped reports, watch, and the dashboard. Keep old-run fallbacks and existing attach/resume semantics. Update `docs/concepts/orchestrated-runs.md`, `docs/reference/commands.md`, and the run-state reference; amend `ARCHITECTURE.md`'s **Storage and read models** section for the resolved blocker.
- [x] Make the Herdr stop banner read the feed blocker, show wrapped question and remedy, open the exact native pane or sub-agent, and resume from the same banner; use the concise blocker reason in existing desktop and multiplexer notifications. Add mod-driver coverage, run `herdr-app check`, and perform the manual hosted recovery pass. Update `docs/guides/herdr.md` and amend `ARCHITECTURE.md`'s **Herdr integration** section for the panel's open/resume recovery flow.

Phase totals: 3 checkpoints, 36m28s, $1.80, 54043457 input / 175773 output / 52763232 cache read / 119274 cache write tokens

Checkpoints: task-2, task-3, final Review fixes: 0 Integration checks: 0

#### Done

### Task 2: Resolve sequential and lane blockers in `runview`, add optional run and lane blockers to the feed without a version bump, and render question, remedy, supported open action, and resume in status, stopped reports, watch, and the dashboard. Keep old-run fallbacks and existing attach/resume semantics. Update `docs/concepts/orchestrated-runs.md`, `docs/reference/commands.md`, and the run-state reference; amend `ARCHITECTURE.md`'s **Storage and read models** section for the resolved blocker.

- `runview` now resolves one blocker for every reader: the sequential cursor's blocker, or the first blocked group lane
  in design order with its `-p<n>` role suffix. Each lane also carries its own resolved blocker.
- The status feed adds an optional `blocker` to the run and each lane, and the feed version stays at 9. Old runs with
  only `pending` and `stop_reason` keep the old fallback.
- `status`, the stopped-run report, `watch`, and the dashboard render the blocked role, question, remedy, next step,
  and resume command. The legacy Herdr multiplexer also gets `open: herdr agent focus <agent>`; the desktop leaves
  opening to the panel.
- The dashboard reads `EventStopped.Blocker` for live stops and falls back to the loaded run view, while its existing
  `a` attach key and resume semantics stay unchanged.
- Added `docs/reference/run-state.md` for the saved cursor and blocker, updated `docs/reference/commands.md` and
  `docs/concepts/orchestrated-runs.md`, and amended the architecture's **Storage and read models** section.

### Task 3: Make the Herdr stop banner read the feed blocker, show wrapped question and remedy, open the exact native pane or sub-agent, and resume from the same banner; use the concise blocker reason in existing desktop and multiplexer notifications. Add mod-driver coverage, run `herdr-app check`, and perform the manual hosted recovery pass. Update `docs/guides/herdr.md` and amend `ARCHITECTURE.md`'s **Herdr integration** section for the panel's open/resume recovery flow.

- The Herdr stop banner now reads `run.blocker` first, falls back to the first lane blocker, then to the existing live
  agent and cleaned stop-reason path. It shows the role, phase and task, agent name, and the full question and remedy as
  wrapped text.
- **Open <role>** matches the agent by name and lane-qualified role, uses `terminal.show` for a native pane, and
  `terminal.peek` for a sub-agent without one. **Resume** keeps the existing idle-shell-or-new-tab behavior and exact
  feed command.
- Saved blockers now highlight the matching phase card and agent pill, and lane-qualified roles read `Worker` or
  `Reviewer N` instead of their `-p<n>` suffix.
- Desktop OSC 7501 and multiplexer stop notifications use the concise question from the saved blocker, including a
  repeated hosted block that preserves an earlier question.
- Added mod-driver coverage for blocker-first rendering, lane blockers, native-pane show, sub-agent peek, legacy
  fallback, headless resume without an agent, and wrapped text. Ran `herdr-app check` and a disposable hosted recovery
  pass in the running app.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Docs checked

- docs/concepts/implement-sessions.md — still true: it describes the start screen and session setup, and never mentions `harness.Result` fields or blocked handling, so the additive `BlockRequest` field does not contradict it. (claude@claude-opus-5-5)
