# Phase 3: Phase 3: Send reviewers the packet

## Done

### Task 5: Final review: write a classified packet per round under `diffs/final-r<round>/`, render `final-reviewer.md` from `diffView` with the verdict section moved up and the closing block added, save each prompt beside its verdict and archive it, point the doc re-ask at the same packet, and delete `finalDiffInlineLimit` and `DiffStatSince`. Replace `TestRunFinalReviewLargeDiffPointsAtFile` with the stall scenario from Verification.

- Each final review round writes a classified diff packet under `diffs/final-r<round>/`: `index.md`, `source.diff`,
  `generated.diff` when needed, and one whole patch per source file under `files/`.
- `final-reviewer.md` renders from `diffView`, with `## Verdict` moved ahead of the diff and a closing block that
  repeats the verdict path.
- Every final reviewer prompt is saved as `final-r<round>-<n>.prompt.md` beside its verdict and copied into the run
  folder by the archive step. The doc re-ask reuses its round's packet and saves its prompt the same way.
- `finalDiffInlineLimit` and `Worktree.DiffStatSince` are gone.
- `TestRunFinalReviewLargeDiffPointsAtFile` is replaced by `TestRunDiffPacketKeepsReviewerPromptsSmall`, which builds
  the stalled shape (300 KB source file, 100 KB `go.sum`, small edits) and checks prompt size, prompt layout, packet
  contents, the generated-only lockfile, and the saved prompts.

### Task 6: Task and phase review: write a classified packet per review stem, render `reviewer.md` from `diffView` with the same layout, and save the prompt. Cover the tiny-diff case and the 250-line index cap in tests.

- Task and phase reviews now write a classified packet under `diffs/review-t<task>-a<n>/` or `diffs/review-p<phase>-a<n>/` and render `reviewer.md` from `diffView` with the same layout as the final review: verdict first, then standards, verify, index, and a closing block.
- Each task and phase reviewer prompt is saved as `<stem>-<n>.prompt.md` beside its verdict and copied into the run folder by the archive step.
- `TestRunTaskAndPhaseReviewPromptsStaySmall` builds the stalled shape for both cadences and checks prompt size, layout, the packet index, and the saved prompt.
- `TestRunTinyDiffUsesDiffPacket` checks a one-line change still goes to the packet, with the index in the prompt and the patch in `files/`.
- `TestDiffViewCapsIndexAt250` checks 300 files render 250 index lines plus "50 more", with source lines before generated ones.

### Task 7: Docs: update `docs/concepts/orchestrated-runs.md` (whole-change diff paragraph and task/phase review) and `docs/reference/config.md` (final gate paragraph and the `implement.prompts.*` template fields) to describe the diff packet, the generated split, and the saved prompt. Run `good-vibes docs lint`.

- `docs/concepts/orchestrated-runs.md` now describes the diff packet in the task and phase review step and in the
  Reviewer prompts section: `diffs/<stem>/` with `index.md`, `source.diff`, `generated.diff` when needed, and one patch
  per source file under `files/`, plus the 250-line index cap.
- The whole-change paragraph and the final gate log paragraph describe the per-round `diffs/final-r<round>/` packet,
  the saved `final-r<round>-<n>.prompt.md`, and the archive step. The doc re-ask points at the same packet.
- `docs/reference/config.md`'s final gate paragraph describes the packet and saved prompt, and the
  `implement.prompts.*` prose lists the `.Diff` fields: `Dir`, `SourcePath`, `GeneratedPath`, `IndexPath`, `PromptPath`,
  `Index`, `More`, `Files`, and `Generated`, with the removed `.DiffStat`, `.DiffPath`, and `.LargeDiff` called out.
- Raised the `orchestrated-runs.md` line budget from 1220 to 1240 with an updated reason.

## Deviations

### Task 5

- The design says every packet stem matches the verdict file names. Final verdicts keep their `final-review-<n>.md`
  names so resume paths and existing callers stay stable, so the packet and prompt stem is `final-r<round>` while the
  verdict keeps its old name. The design sentence now says this.
- The stall test covers the final review and doc re-ask only. Task and phase prompts still inline the diff until the
  next task wires them, so those prompts cannot yet meet the size assertion.

### Task 6

- None. The packet stem matches the task and phase verdict names, and the prompt names add the `.prompt.md` suffix the design describes.

### Task 7

- `docs/concepts/orchestrated-runs.md` sat exactly at its 1220-line budget, so it got an override raise to 1240 instead
  of cutting unrelated run-loop prose.

## Open issues

### Task 5

- The next task must extend the stall test to task and phase prompts once `reviewer.md` uses the packet.
- The later docs task still owns the `docs/concepts/orchestrated-runs.md` and `docs/reference/config.md` prose for the
  packet, the generated split, the saved prompt, and the new template fields. `config.md` had about 14 counted lines of
  headroom after task 4, so the new field prose may need another small budget raise.

### Task 6

- The later Phase 3 docs task still owns the `docs/reference/config.md` and `docs/concepts/orchestrated-runs.md` prose for the packet, the saved prompts, and the new `diffView` fields. The `reviewer` template now exposes the same `Diff.*` fields the final reviewer template already had, so the field list should name both.

### Task 7

- The generated config-key table in `docs/reference/config.md` still describes `implement.prompts.reviewer` and
  `implement.prompts.final_reviewer` without `.Diff`. The prose section names the fields; changing the table needs an
  edit to `internal/config/defaults.toml` and a `docs generate` run.
- `docs/decisions/final-gate.md` still mentions the old `final.diff` cap in its Revisit line. ADRs are history, so it was
  left alone.

## Next-phase notes

### Task 5

- Call `writeDiffPacket(diff, stem)` before rendering. It parses, classifies, and writes the packet, and it warns once
  when `git check-attr` fails. `diffViewFor` builds the prompt view and applies the 250-line index cap with source files
  first.
- `reviewerTurn` now carries `promptPath` and `promptArchivePath`. Fill both, and `runReviewers` archives the prompt
  beside the verdict. `archiveVerdict` became `archiveFile` because it now copies both.
- Keep the final prompt naming convention `final-r<round>-<n>.prompt.md` and
  `final-r<round>-<n>-docs.prompt.md`. Task and phase prompts can use `<stem>-<n>.prompt.md` with their existing
  stems.

### Task 6

- All three diff-bearing templates use `diffView`; no prompt field carries raw patch text anymore. A custom template that reads `.Diff` as a string fails loudly at render time.
- The round-trace goldens now list the new task and phase prompt files. Regenerate them with `go test ./internal/orchestrate/ -run TestRoundTraceGolden -update-round-trace` after any further file-name change.

### Task 7

- No code changed in this task. `good-vibes docs lint` passes.
- If a later change edits the prompt fields, keep the concept doc's packet paragraph and the config field list in step.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `docs/reference/config.md`
- `internal/gitx/worktree.go`
- `internal/orchestrate/final.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/packet.go`
- `internal/orchestrate/packet_internal_test.go`
- `internal/orchestrate/prompt.go`
- `internal/orchestrate/prompt_checks_test.go`
- `internal/orchestrate/prompt_templates_test.go`
- `internal/orchestrate/prompts/final-reviewer-docs.md`
- `internal/orchestrate/prompts/final-reviewer.md`
- `internal/orchestrate/prompts/reviewer.md`
- `internal/orchestrate/review_test.go`
- `internal/orchestrate/run_test.go`
- `internal/orchestrate/session.go`
- `internal/orchestrate/testdata/round_trace/final_gate_verify_fix_review_approve.json`
- `internal/orchestrate/testdata/round_trace/parallel_group_verify_fail.json`
- `internal/orchestrate/testdata/round_trace/phase_review_then_fix_verify_fail.json`
- `internal/orchestrate/testdata/round_trace/task_verify_then_review.json`

## Run log

- Mode: 
- Checkpoints: task-5, task-6, task-7
- Verify: verify passed: docs 1.2s; skipped: lint (no matching files), test (no matching files), mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
