# Design: Optimize the orchestrated implement loop

## Context

`internal/orchestrate` drives worker and reviewer turns around `change.Todo`:

- `ParseVerdict` in `internal/orchestrate/review.go` splits the verdict body on `\n`, trims leading `-` or `* `, and
  matches lines starting with `blocker:` or `nit:`. Because it inspects each line in isolation without tracking an
  active finding, any wrapped continuation line is ignored and dropped from `Verdict.Blockers` and `Verdict.Nits`. By
  contrast, `change.ParseTodo` in `internal/change/todo.go` already handles wrapped bullets by appending indented
  continuation lines (`line[0] == ' ' || line[0] == '\t'`) to the active item.
- `renderWorker`, `renderReviewer`, `renderHandoff`, and `renderHandoffReview` in `internal/orchestrate/prompt.go`
  unconditionally append `## Proposal`, `## Design`, and `## Latest handoff` to every prompt, even when
  `r.run.Sessions["worker"]` or `r.run.Sessions[reviewer.sessionKey]` is non-empty and the harness is resuming an
  existing conversation that already received those documents on turn 1.
- `renderWorker` renders every task in the current phase (`for i, task := range p.Phase.Tasks`), including open tasks
  after `p.TaskIndex`. Workers see those upcoming tasks and implement them early during the first task of the phase.
- `renderReviewer` embeds `## Verify output` and `## Diff since the last approved checkpoint`, but does not tell the
  reviewer that verification has already run on the exact tree or that the diff is complete. Reviewers routinely spend
  tool calls running `git diff`, `git status`, `go test`, and `good-vibes docs lint`.
- `defaults.toml` sets `implement.reviewer_session = "phase"`, and `runner.reviewerSessionKey` in
  `internal/orchestrate/session.go` keys sessions by phase unless `ReviewerSession == "task"`. In `phase` mode, a
  reviewer's conversation accumulates tool outputs across every task in the phase and into `reviewHandoff`.
- `runner.task` in `internal/orchestrate/run.go` runs the full worker -> verify -> review loop for every open task in
  `phase.Tasks`, including `Docs: none (...)` tasks that require no edits.

Note: `changes/reviewer-prompt-templates` is also designed and touches `internal/orchestrate/prompt.go` and
`session.go`. This design keeps `reviewerPrompt` and `handoffReviewPrompt` fields compatible so either change can land
first or merge cleanly.

## Approach

### 1. Multi-line findings in `ParseVerdict`

Update `ParseVerdict` in `internal/orchestrate/review.go` to track the slice element most recently started
(`current *string`), following the same continuation rule as `change.ParseTodo`:

- When a trimmed line (after stripping a leading `-` or `* `) starts with `blocker:` or `nit:`, append the trimmed
  finding text to `result.Blockers` or `result.Nits` and point `current` at that slice slot.
- When a line is not a new bullet (`- `, `* `, `+ `), not a Markdown heading (`#`), not a code fence (`` ``` `` or
  `~~~`), non-empty, and indented (`raw[0] == ' ' || raw[0] == '\t'`), append `" " + trimmed` to `*current`.
- Any blank line, heading, fence, or non-finding bullet clears `current = nil`.

This preserves wrapped multi-line `blocker` and `nit` findings in `mergeFeedback`, `state.json`, and the phase handoff
run log without changing the `Verdict` struct or verdict front-matter contract.

### 2. Omit static documents on resumed sessions and tighten prompt rules

In `internal/orchestrate/prompt.go`:

- **Worker prompt (`renderWorker`):**
  - Only write `## Proposal`, `## Design`, and `## Latest handoff` when `p.Proposal != ""`, `p.Design != ""`, or
    `p.Handoff != ""` respectively. When `r.run.Sessions["worker"] != ""` (a resumed worker conversation, including
    Round 2+ retries, later tasks in the same phase, and `renderHandoff` at phase end), pass empty strings for
    `Proposal`, `Design`, and `Handoff` from `workerTurn` and `endPhase` so the prompt carries only the task, phase
    progress, rules, design file path, and `Feedback`.
  - In the `## Phase` task list, show completed tasks (`[x]`) and the active task (`> - [ ] ...`), and replace the text
    of later open tasks (`i+1 > p.TaskIndex`) with `(later task — do not implement in this turn)` so the worker sees its
    position in the phase without a checklist of future tasks to pre-implement, and add a rule:
    `- Run only targeted package tests while iterating; the binary runs full verify after you finish.`
- **Reviewer prompt (`renderReviewer` and `renderHandoffReview`):**
  - Only write `## Proposal` and `## Design` when `p.Proposal != ""` and `p.Design != ""`. In `session.go` (`review` and
    `reviewHandoff`), pass `proposalBody` and `designBody` only when `r.run.Sessions[sessionKey] == ""` (the first turn
    of that reviewer session). When the reviewer session is being resumed, omit both sections and state the design path
    so the reviewer relies on its existing session context.
  - In `renderReviewer`, add explicit instructions before `## Verify output`:
    - `The diff below is the complete change since the last checkpoint. Do not run git diff, git log, or git status.`
    - `Verification has already run on this exact worktree (output below). Do not re-run tests or linters.`
  - In the `## Verdict` instructions, note that each `- blocker:` or `- nit:` finding may wrap across indented
    continuation lines.

### 3. Default `reviewer_session` to `"task"`

- In `internal/config/defaults.toml`, change `reviewer_session = "phase"` to `reviewer_session = "task"`.
- Update `docs/reference/config.md` to reflect the new default (`task`).
- In `internal/orchestrate/session.go`, `reviewerSessionKey` already returns
  `fmt.Sprintf("reviewer-%d-t%d", index+1, r.run.Task)` when `ReviewerSession == "task"`. Clear finished task reviewer
  sessions from `r.run.Sessions` when a task is approved (or when advancing `r.run.Task`) so `state.json` only holds
  active sessions.

### 4. Auto-approve `Docs: none` tasks in the binary

Add `Task.IsDocsNone() bool` in `internal/change/todo.go`:

```go
// IsDocsNone reports whether a task is a "Docs: none (...)" marker that needs
// no agent turn.
func (t Task) IsDocsNone() bool {
	rest, ok := strings.CutPrefix(strings.ToLower(strings.TrimSpace(t.Text)), docsPrefix)
	if !ok {
		return false
	}
	rest = strings.TrimSpace(rest)
	return strings.HasPrefix(rest, "none") && strings.Contains(rest, "(")
}
```

In `runner.task` (`internal/orchestrate/run.go`), after validating `TaskText` and calling `r.beginTask()` /
`r.observeTask(EventTaskStarted, phase, task)`:

- If `task.IsDocsNone()` is true, report `task %d: %s (skipped: no docs needed)`, call
  `r.approve(task, phase, global, nil)`, and return without running `workerTurn`, `runVerify`, or `review`.
- Ticking the checkbox in `design.md` and writing the `task-N` checkpoint ref still happen inside `r.approve`, so
  checkpoint numbering, commit replay, and the TUI plan view stay identical.

## Verification

```sh
go test -count=1 ./... && golangci-lint run ./... && go run ./cmd/good-vibes docs lint && go run ./cmd/good-vibes check
```

- `TestParseVerdict` covers multi-line wrapped `blocker` and `nit` bullets, multiple wrapped findings in a single
  verdict, and stopping continuation on a blank line, heading, or next bullet.
- `TestRenderWorkerAndReviewer` covers omitting `## Proposal`, `## Design`, and `## Latest handoff` when those fields
  are empty, hiding future task text in `renderWorker`, and including the no-re-run instructions in `renderReviewer`.
- `TestRunApprovesEveryTask` and new orchestrator tests verify:
  - `Docs: none (...)` tasks are ticked and checkpointed without invoking the worker or reviewer adapters.
  - Turn 1 of a worker or reviewer session includes `## Proposal` and `## Design`, while Turn 2+ with an active session
    omits them.
  - Default config uses `reviewer_session = "task"`, giving each task its own reviewer session key while rounds of the
    same task share the session.

## Risks

- **Existing tests in `internal/orchestrate/run_test.go` count `fakeHarness` calls against `runDesign`, which has two
  `Docs: none (test)` tasks.** Auto-approving `Docs: none` reduces `workerCalls` and `reviewerCalls` by 2 in tests that
  use `runDesign` (for example `TestRunApprovesEveryTask` and `TestRunNitOnlyApproves`). Update those call-count
  assertions to match the skipped `Docs: none` turns and add a dedicated test for `IsDocsNone` skipping.
- **A worker resuming a session after context compaction might want to re-read `design.md`.** `renderWorker` always
  prints `- The design lives at <DesignPath>.`, so the worker can read the file on disk whenever needed.
- **Interaction with `changes/reviewer-prompt-templates`.** Both changes edit `internal/orchestrate/prompt.go` and
  `session.go`. Keeping the same `reviewerPrompt` and `handoffReviewPrompt` struct fields (`Proposal`, `Design`) and
  conditioning `## Proposal` / `## Design` on non-empty strings works identically in Go string builders and in
  `{{if .Proposal}}` / `{{if .Design}}` templates.

## TODO

### Phase 1: Multi-line verdict parsing and unit tests

- [x] Update `ParseVerdict` in `internal/orchestrate/review.go` to join indented continuation lines onto the active
      `blocker` or `nit` finding until a blank line, heading, fence, or new bullet
- [x] Add multi-line `blocker` and `nit` cases to `TestParseVerdict` in `internal/orchestrate/review_test.go`
- [x] Docs: none (bug fix to match the existing verdict format)

### Phase 2: Session-aware prompts, default `reviewer_session`, and `Docs: none` fast-path

- [x] Add `Task.IsDocsNone` in `internal/change/todo.go` with unit tests in `internal/change/todo_test.go`, and
      auto-approve `Docs: none` tasks in `runner.task` in `internal/orchestrate/run.go`
- [x] Update `renderWorker`, `renderReviewer`, `renderHandoff`, and `renderHandoffReview` in
      `internal/orchestrate/prompt.go` to omit empty `Proposal`, `Design`, and `Handoff` sections, redact future open
      task text in `renderWorker`, and instruct reviewers not to re-run `git diff` or `go test`
- [x] Pass `Proposal`, `Design`, and `Handoff` in `internal/orchestrate/session.go` and `run.go` only when the role's
      session is empty, and change `reviewer_session` default to `"task"` in `internal/config/defaults.toml`
- [x] Update `internal/orchestrate/review_test.go`, `internal/orchestrate/run_test.go`, and
      `internal/config/config_test.go` for `Docs: none` fast-path, first-turn-only static docs, and the `"task"`
      reviewer session default
- [x] Docs: update `docs/reference/config.md` and `docs/concepts/orchestrated-runs.md` for `reviewer_session = "task"`,
      first-turn-only prompt context, and automatic `Docs: none` approval
