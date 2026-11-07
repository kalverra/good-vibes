# Phase 1 handoff

## Done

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

## Deviations

- The design’s “drop `Nits`” was applied to orchestration logic, not the data model. `Verdict.Blockers`/`Nits`,
  `Event.Blockers`/`Nits`, and `Cursor.Nits` remain as deprecated fields because `runview`, `feed`, `tui`, `watch`, and
  the Herdr JS still read them until phase 2. New runs leave the counts at zero. `GateVerdict.Nits` is gone. Design
  updated to match.
- The parser is slightly broader than designed: every bullet outside `## Intent` and `## Good` becomes an issue, not
  only bullets under `## Bad` or `## Findings`. This keeps custom prompt templates working. Legacy labeled bullets also
  still populate the deprecated `Blockers`/`Nits` slices.
- The design named `prompt_checks_test.go`, which does not exist. Prompt contract coverage lives in
  `prompt_templates_test.go` and `run_test.go`.
- `internal/feed` was touched in this phase only to update the fixture and golden (`- nit:` fixture became
  `## Intent`/`## Good`, so `nits` is now 0). The feed schema and `Version` are still unchanged.
- `good-vibes` on this machine needed `go run ./cmd/good-vibes` because the binary is not on `PATH`.

## Open issues

- Phase 2 must move `runview.Review` and `feed.Review` to `Intent`, `Good`, and `Issues`. Do that before deleting the
  deprecated `Verdict.Blockers`/`Nits` and `Event.Blockers`/`Nits`, or the views stop compiling.
- `feed.Version` is still `4`; phase 2 bumps it to `5` and updates the Herdr panel/board together, or the installed mod
  keeps the old contract.
- Golden `internal/feed/testdata/document.golden.json` still has `blockers`/`nits` keys because the feed schema has not
  changed yet. Phase 2 should rewrite those keys to the new review shape and bump the golden with `Version: 5`.
- Legacy verdict files are parsed, but `internal/feed/testdata/project/.../review-p2-t3-r1.md` was migrated to the new
  format. A legacy-fixture test would keep the fallback covered after phase 2 removes the old fields.

## Next-phase notes

- Start from `internal/runview/review.go`; it copies `Verdict.Intent`, `Good`, and `Issues` into the view. `feed.go`
  then maps the view into the JSON contract.
- Keep the two-tier fields until every reader is migrated in the same phase, then delete them and the legacy
  `blockers` unmarshal shims in one pass.
- The TUI inspector should render `Intent`, `Good`, and each `Bad` item. The parser already preserves multi-line
  findings as one string per bullet.
- Run `go test ./...`, `golangci-lint run ./...`, and `go run ./cmd/good-vibes docs lint` after the field removal.

## Files touched

- `internal/feed/feed_test.go`
- `internal/feed/testdata/document.golden.json`
- `internal/feed/testdata/project/good-vibes-runs/20261102-100000-running-change/review-p2-t3-r1.md`
- `internal/orchestrate/event.go`
- `internal/orchestrate/final.go`
- `internal/orchestrate/group.go`
- `internal/orchestrate/integrate.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/progress.go`
- `internal/orchestrate/prompt.go`
- `internal/orchestrate/prompt_templates_test.go`
- `internal/orchestrate/prompts/final-reviewer.md`
- `internal/orchestrate/prompts/final-worker.md`
- `internal/orchestrate/prompts/handoff-reviewer.md`
- `internal/orchestrate/prompts/reviewer.md`
- `internal/orchestrate/review.go`
- `internal/orchestrate/review_test.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/run_test.go`
- `internal/orchestrate/state.go`
- `internal/orchestrate/state_test.go`
- `internal/orchestrate/step.go`
- `internal/orchestrate/summary.go`
- `internal/orchestrate/summary_test.go`
- `internal/orchestrate/testdata/summary/done.md`
- `internal/orchestrate/testdata/summary/stopped.md`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: lint 1.4s, test 36.5s; skipped: docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
