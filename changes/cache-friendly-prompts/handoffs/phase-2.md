# Phase 2: Phase 2: Reorder reviewer prompts stable-first and drop redundant metadata

## Done

### Task 2: Reorder `internal/orchestrate/prompts/reviewer.md`, `final-reviewer.md`…

- Reordered the five reviewer templates so static rules, review standards, proposal, design, handoffs, verify, and the
  diff index come first, with only the per-session `## Before you stop` tail last.
- Removed `{{.Number}}`, `{{.Reviewer}}`, the `reviewer:` line in verdict examples, and `{{.Diff.PromptPath}}` from
  `reviewer.md`, `final-reviewer.md`, `handoff-reviewer.md`, `final-docs.md`, and `final-reviewer-docs.md`, while leaving
  every field populated on the Go template structs.
- Moved `{{.VerdictPath}}` and `{{.OutputPath}}` into the final `## Before you stop` section so the verdict path no longer
  breaks the shared prefix.
- Added tests that two parallel reviewers share a byte-identical prefix through `## Design`, that none of the five
  templates render the reviewer number, reviewer name, saved prompt path, or `reviewer:` line, and that `ParseVerdict`
  falls back to the given reviewer when front matter omits `reviewer:`.
- Updated existing tests that asserted the removed metadata or the old top-of-prompt verdict section.

## Deviations

### Task 2

- `final-reviewer.md` no longer has a `## Verdict` section: its verdict format and role rules live in
  `final-reviewer-system.md`, so the turn prompt now leads with the static packet-reading instructions and puts the
  verdict path in the tail.
- `final-docs.md` has no verdict-format block to move: that format lives in `final-docs-system.md`, so its turn prompt
  leads with the static reading instructions, then `## Docs`, `## Docs to check`, and `## Diff`.

## Open issues

### Task 2

- The final reviewer and docs-pass system templates still render `{{.Number}}` and `{{.Reviewer}}`, so their system text
  differs per reviewer. That keeps the system prefix from matching across different reviewer slots even though the turn
  prompts now do.

## Next-phase notes

### Task 2

- Phase 3 owns the worker prompt reordering in `renderWorker`, `renderPhaseFix`, and `final-worker.md`.
- The new `reviewSamplePrompts` helper in `prompt_templates_test.go` renders all five reviewer templates with fixed
  metadata; reuse or extend it for later prefix checks.

## Files touched

- `internal/orchestrate/prompt_templates_test.go`
- `internal/orchestrate/prompts/final-docs.md`
- `internal/orchestrate/prompts/final-reviewer-docs.md`
- `internal/orchestrate/prompts/final-reviewer.md`
- `internal/orchestrate/prompts/handoff-reviewer.md`
- `internal/orchestrate/prompts/reviewer.md`
- `internal/orchestrate/review_test.go`
- `internal/orchestrate/run_test.go`

## Run log

- Mode: 
- Checkpoints: task-2
- Verify: verify passed: gv-fix 1.8s, lint 1.8s, markdown 0s, test 28.2s, test-runs 1m43s, tidy 0s; skipped: mod (no matching files), actionlint (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
