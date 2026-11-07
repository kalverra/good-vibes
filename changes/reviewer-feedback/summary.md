---
slug: reviewer-feedback
run: 20261107-165819-reviewer-feedback
outcome: done
generated: 2026-11-07T17:27:43Z
---

# Run summary: reviewer-feedback

## Outcome

- Status: done
- Branch: reviewer-feedback
- Final verdict: opencode:top approved (blockers: 0, nits: 0)

## Totals

- Tasks: 4 of 4
- Phases: 2
- Checkpoints: 4
- Duration: 26m24s
- Cost: $1.00
- Input tokens: 32969025
- Output tokens: 149840
- Cache read tokens: 30839760

## Phases

### Phase 1: Update reviewer prompts, verdict parser, and orchestrator feedback

Tasks:

- [x] Update `internal/orchestrate/prompts/{reviewer,handoff-reviewer,final-reviewer,final-worker}.md` and `internal/orchestrate/prompt.go` to use the compact `Intent` / `Good` / `Bad` review format and require workers to fix all findings.
- [x] Update `Verdict`, `ParseVerdict`, and `mergeFeedback` in `internal/orchestrate/review.go` to parse `Intent`, `Good`, and `Issues` (with fallback for legacy `blocker:`/`nit:` bullets), drop `Nits` from `internal/orchestrate` (`state.go`, `lane.go`, `final.go`, `integrate.go`, `run.go`, `summary.go`), and update orchestrator tests and summary goldens.

Phase totals: 2 checkpoints, 15m13s, $0.51, 19852906 input / 88664 output / 18873562 cache tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

- Reviewer prompts (`reviewer.md`, `handoff-reviewer.md`, `final-reviewer.md`) now ask for the compact verdict:
  front matter, `## Intent` (1–2 sentences), `## Good` (1–3 one-line bullets), and `## Bad` only when
  `verdict: changes`. Findings are mandatory and ranked Correctness → Architecture/Design → Tests → Performance →
  Naming/Comments. The nit tier and diff narration are gone, and the reviewer still stops after writing the file.
- `final-worker.md` and `finalWorkerPrompt` use `Intent`, `GoodList`, and `IssueList`. `renderPhaseFix` tells the worker
  to fix every issue in the phase diff.
- `Verdict` now carries `Intent`, `Good`, and `Issues`. `ParseVerdict` reads level-two headings case-insensitively,
  joins intent lines, collects bullets with indented continuations, ignores `None`/`n/a`, accepts legacy `## Findings`
  and `blocker:`/`nit:` labels, and adds a fallback issue when `verdict: changes` has no bullets. Approval requires
  `verdict: approve` with zero issues.
- One `issues()` helper now drives every rejection path: task review, phase review, group integration, and the final
  gate. `mergeFeedback`, `renderReviewerCheck`, and the final worker prompt show intent, good patterns, and issues.
- Nit plumbing is gone from orchestration: no `Cursor.Nits` writes in `lane.go`/`group.go`/`integrate.go`/`final.go`,
  no `Nits:` block in handoff run logs, and no `## Open nits` in summaries. Summaries report `Open issues` and
  `issues: %d`.
- State migrations: `GateState` and `GateVerdict` use `Issues` and read legacy `blockers` JSON on unmarshal;
  `GateVerdict` gained `Intent`/`Good`; `Event` gained `Issues`; `Cursor.Nits` remains read-only for old state files.
- Tests and goldens updated: `review_test.go`, `run_test.go`, `state_test.go`, `summary_test.go`,
  `prompt_templates_test.go`, and `testdata/summary/{done,stopped}.md`. The feed fixture and golden were also adjusted
  so the new parser’s zero-nit result stays green.

### Phase 2: Update runview, feed, TUI, watch, Herdr panel, and docs

Tasks:

- [x] Update `internal/runview`, `internal/feed` (bumping `Version` to `5` and updating `document.golden.json`), `internal/watch`, `internal/tui`, and `internal/herdr/mod/{panel,board}.js` to replace `Blockers`/`Nits` with unified `Issues` and display `Intent` and `Good` where verdicts are inspected.
- [x] Docs: update `docs/concepts/orchestrated-runs.md` and `docs/reference/config.md` to describe the `Intent` / `Good` / `Bad` verdict format and unified issue handling.

Phase totals: 2 checkpoints, 11m11s, $0.49, 13116119 input / 61176 output / 11966198 cache tokens

Checkpoints: task-3, task-4 Review fixes: 0 Integration checks: 0

#### Done

- `internal/runview.Review` now carries `Intent`, `Good`, and the unified `Issues` count. `parseReview` copies them
  straight from `orchestrate.Verdict`, so every view reads one shape.
- `internal/feed` bumped `Version` to `5`. `feed.Review` exposes `intent`, `good`, and `issues` and always serializes
  `good` as a list, never `null`. The fixture and `document.golden.json` match the new contract.
- Herdr mod updated for version 5: `panel.js`, `board.js`, and `feed.js` read `review.issues`, and the panel/board
  pills read `review <verdict> · N issue(s)`. The full verdict still opens in the review document pane.
- `internal/watch/render.go` dropped `renderNits` and the `run.Nits` section. A verdict now prints the reviewer's
  `intent`, each `good` bullet, and `N issue(s)`.
- The TUI dashboard uses one issue count everywhere: agent cards show `N Issues`, the Gate Consensus card shows
  `approved N · issues N`, and the inspector header shows `issues N · reviewed N · N approved`. The verdict history
  renders each review's `Intent`, `Good` bullets, and `Bad` items.
- Removed the deprecated two-tier fields now that every reader is migrated: `Verdict.Blockers`/`Nits` and
  `Event.Blockers`/`Nits` are gone. `Event` carries `Intent`, `Good`, and `IssueItems` for the TUI.
- Docs describe the current system: `docs/concepts/orchestrated-runs.md` gained a "Review verdicts" section and
  updated the review, handoff, final-gate, summary, watch, and TUI prose; `docs/reference/config.md` describes the
  `Intent` / `Good` / `Bad` format and unified issue handling; `docs/reference/commands.md` shows feed version 5 and
  the new review keys; `docs/concepts/change-lifecycle.md` says open issues instead of open nits.
- Tests updated in `internal/runview`, `internal/feed`, `internal/watch`, `internal/tui`, and the affected orchestrate
  tests. `go test ./...` passes and `good-vibes docs lint` reports `ok`.

## Final gate

- Rounds used: 0; verify failures: 0
- Final verify: passed
- Open blockers: none

## Open nits

None.
