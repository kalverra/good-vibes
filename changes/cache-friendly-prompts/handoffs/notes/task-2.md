# Task 2 note

## Done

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

- `final-reviewer.md` no longer has a `## Verdict` section: its verdict format and role rules live in
  `final-reviewer-system.md`, so the turn prompt now leads with the static packet-reading instructions and puts the
  verdict path in the tail.
- `final-docs.md` has no verdict-format block to move: that format lives in `final-docs-system.md`, so its turn prompt
  leads with the static reading instructions, then `## Docs`, `## Docs to check`, and `## Diff`.

## Open issues

- The final reviewer and docs-pass system templates still render `{{.Number}}` and `{{.Reviewer}}`, so their system text
  differs per reviewer. That keeps the system prefix from matching across different reviewer slots even though the turn
  prompts now do.

## Next-phase notes

- Phase 3 owns the worker prompt reordering in `renderWorker`, `renderPhaseFix`, and `final-worker.md`.
- The new `reviewSamplePrompts` helper in `prompt_templates_test.go` renders all five reviewer templates with fixed
  metadata; reuse or extend it for later prefix checks.

## Commit

refactor(prompts): reorder reviewer prompts stable-first

Reviewer prompts put per-session metadata and verdict paths first, so parallel reviewers and later sessions could not
share a prompt prefix. Leading with the role, standards, proposal, design, and diff keeps the shared bytes stable and
moves only the verdict tail per turn.
