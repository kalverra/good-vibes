# Phase 1 handoff: multi-line verdict parsing

## Done

- `ParseVerdict` in `internal/orchestrate/review.go` now tracks the finding most recently started (`current *string`)
  and appends each indented continuation line (`" " + trimmed`) to it, so wrapped `blocker` and `nit` text survives into
  `Verdict.Blockers`, `Verdict.Nits`, `mergeFeedback`, `state.json`, and the handoff run log.
- Continuation stops and `current` clears on a blank line, a Markdown heading, a code fence (``` or `~~~`), or a new
  bullet (`-`, `*`, or `+`). Label parsing still strips only a leading `-` or `* `, matching the design.
- Added `isBullet` and `isIndented` helpers next to `hasLabel`/`trimLabel` in `review.go`.
- `TestParseVerdict` now covers:
  - a wrapped `blocker` joined across two continuation lines,
  - a wrapped `nit` joined across one continuation line,
  - multiple wrapped findings in one verdict,
  - continuation stopping at a blank line, a heading, a fence, and a next `-` or `+` bullet.
- Docs: none, per the task. The verdict front-matter contract and the `Verdict` struct are unchanged.
- Verification: `go test -count=1 ./...` passes; `gofmt -l` is clean; `golangci-lint run ./internal/orchestrate/...`
  reports 0 issues.

## Deviations

- No design deviations. The design's stop rule names bullets `-`, `*`, and `+`; the parser and tests honor all three.
- The `+` bullet case was added to the stop-boundary fixture because the original fixture only exercised `-`. This is
  extra coverage, not a behavior change.

## Open issues

- A finding whose first line is only `- blocker:` and whose text is entirely on continuation lines becomes
  `"(no detail) <continuation>"` because `trimLabel` fills the placeholder before continuation joining. Reviewers in
  practice put text on the label line, so this is an edge case only.
- `go run ./cmd/good-vibes docs lint` and `go run ./cmd/good-vibes check` fail in this environment before reading the
  repo: `~/.config/good-vibes/config.toml` sets `implement.review_context`, which this worktree's build does not know.
  The failure is unrelated to this phase and does not affect `go test ./...`. Phase 2's docs task will hit the same
  error until that user config is adjusted or the setting lands in this branch.

## Files touched

- `internal/orchestrate/review.go`
- `internal/orchestrate/review_test.go`
- `changes/optimize-implement/handoffs/phase-1.md` (this file)

## Next-phase notes

- Phase 2 is independent of this phase: no prompt, session, or change-package files were touched here.
- `isBullet` and `isIndented` are unexported helpers in `package orchestrate`; reuse them if Phase 2 needs the same
  bullet or indentation rules rather than adding duplicates.
- The parser deliberately reads the raw body line for indentation (`raw`) while matching labels on the trimmed text, so
  leading whitespace is preserved for the continuation check. Keep that split if the parser changes again.
- Docs lint/check currently need a user-config workaround in this environment; see Open issues.

## Run log

- Mode: balanced
- Checkpoints: task-1, task-2, task-3
- Verify: passed
- Rounds used: 1 of 3

## Reviewer check

- Reviewer 1 (agy@gemini-3.8-flash-medium): approved
