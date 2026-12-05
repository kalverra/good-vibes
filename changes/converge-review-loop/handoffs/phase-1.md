# Phase 1: Phase 1: Keep reviewer conversations across final rounds

## Done

### Task 1: Give the final docs pass its own role and agent, and make `promptDocs` ask the adapter whether a saved session will resume: add `harness.SessionProbe`, implement it on the runner's `roleAdapter` and the headless Claude and OpenCode adapters, and clear the saved session and send the full prompt when it will not. Cover a three-round hosted final gate where reviewer 1 and the docs pass each keep one agent, and a round whose agent was lost. Update the final gate and reviewer prompt paragraphs of `docs/concepts/orchestrated-runs.md`.

- Added `harness.SessionProbe`; the runner's `roleAdapter` reports a session only while its live agent holds it, and the headless Claude and OpenCode adapters always resume.
- `promptDocs` now takes its adapter, clears a saved session the adapter cannot resume, and falls back to the full prompt for that turn.
- The final docs pass now runs on its own `docs` role and adapter built from reviewer 1's harness and model, including its own wall slot and retirement.
- Added a three-round hosted final-gate test where reviewer 1 and the docs pass each keep one agent, plus a lost-agent case that starts reviewer 1 fresh with the full prompt and standards.
- Updated the reviewer-prompt and final-gate sections of `docs/concepts/orchestrated-runs.md`.

### Task 2: Add `Request.System` and split the final reviewer and docs pass prompts into run-constant system text (role rules, verdict format, review standards) and per-round turn text. Claude passes it with `--append-system-prompt` and `--exclude-dynamic-system-prompt-sections` at start and in print mode; other adapters prepend it to a fresh session's prompt; the runner restarts an agent whose system text changed. Cover argv, byte-identical system text across rounds, and the prepend fallback. Describe where review standards go in "Reviewer prompts" in `docs/concepts/orchestrated-runs.md`.

- Added `harness.Request.System` and `harness.SystemPrompt`. Claude passes system text with `--append-system-prompt` and `--exclude-dynamic-system-prompt-sections` at start and in print mode; OpenCode, Antigravity, and generic prepend it to a fresh session's first prompt, and a hosted runner does the same for adapters that do not carry it in the start command.
- Split the final reviewer and docs pass prompts into embedded run-constant system templates (role rules, verdict format, ranking, review standards, doc rules) and per-round turn templates (proposal, design, docs map, packet paths, verify, findings).
- Final reviewer turns, the docs pass, both doc re-asks, and reviewer doc re-asks all send the matching system text, so a resumed agent never sees its system change between rounds.
- The runner saves the live agent's system text, restarts an agent when a turn's system text differs, and includes system text in warm-spare start specs so an adopted spare matches.
- Added tests for Claude argv in start and print mode, OpenCode's fresh-versus-resumed prepend, byte-identical system text across three final rounds, a lost reviewer getting the same system text, and the runner restart. Updated `docs/concepts/orchestrated-runs.md` to say where review standards live.

## Deviations

### Task 1

- `roleAdapter.Resumes` also adopts a saved token when this process has no token yet but a live agent exists. That matches `keep`'s adoption rule and avoids replacing a live conversation after a process resume; a different live token or a missing agent still returns false.

### Task 2

- A custom `implement.prompts.final_reviewer` is now turn text only; the review standards always come from the embedded system template. I removed the load-time check that a final reviewer override render `.Context`, since the override can no longer drop the standards. The turn render still receives `.Context` for compatibility with existing overrides that reference it.
- The docs pass still sends its docs map, impact list, and diff on every round. This task splits system from turn text; slimming later doc rounds is phase 2 work.

## Open issues

### Task 2

- The runner compares system text by exact string. The final reviewer and docs helpers therefore pass only run-constant fields; adding a round number, timestamp, or findings count to those templates would restart the agent and lose the cache.
- `--append-system-prompt` is Claude-only. A hosted OpenCode or Antigravity agent reads the system text in its first prompt, so its first turn is larger; resumed turns and later rounds carry no extra system text.

## Next-phase notes

### Task 1

- The next task adds `Request.System` and splits the reviewer prompts into system and turn text. `promptDocs` now has the adapter available at every call site, which is the seam that task needs.
- The docs pass prompt still carries the docs map and diff every round. Only the code reviewers use the slim prompt today; the docs-pass prompt split belongs with the later system-text work.

### Task 2

- Phase 2's follow-up rounds must keep all new round-specific material (previous findings, verdict paths, fix packet, rules about the fix diff) in the turn template, never `final-reviewer-system.md` or `final-docs-system.md`.
- Reuse `l.finalReviewerSystem` and `l.finalDocsSystem` for the follow-up turns so the resumed reviewer and docs agents keep their exact system text.
- `turnSpec.system` is the seam that carries system text through `runReviewers` to the adapter.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `docs/decisions/runs/count-final-gate-spend.md`
- `internal/harness/agy.go`
- `internal/harness/claude.go`
- `internal/harness/generic.go`
- `internal/harness/harness.go`
- `internal/harness/harness_test.go`
- `internal/harness/opencode.go`
- `internal/orchestrate/final.go`
- `internal/orchestrate/integrate.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/prompt_templates.go`
- `internal/orchestrate/prompt_templates_test.go`
- `internal/orchestrate/prompts/final-docs-system.md`
- `internal/orchestrate/prompts/final-docs.md`
- `internal/orchestrate/prompts/final-reviewer-system.md`
- `internal/orchestrate/prompts/final-reviewer.md`
- `internal/orchestrate/run_test.go`
- `internal/orchestrate/session_probe_test.go`
- `internal/orchestrate/turn.go`
- `internal/runner/core_test.go`
- `internal/runner/runner.go`
- `internal/runner/runner_test.go`
- `internal/runner/warm.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: gv-fix 500ms, lint 10.4s, markdown 100ms, test 1m11.7s, test-runs 1m22.8s, tidy 0s, docs 300ms; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
