---
slug: review-diff-files
run: 20261124-194104-review-diff-files
outcome: done
generated: 2026-11-24T20:47:28Z
---

# Run summary: review-diff-files

## Outcome

- Status: done
- Branch: review-diff-files
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 7 of 7
- Phases: 3
- Checkpoints: 8
- Duration: 47m30s
- Cost: $0.87
- Fresh input tokens: 875228
- Cache read tokens: 35607251
- Cache write tokens: 8493
- Output tokens: 255027

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 36238700 | $0.78 |
| claude-sonnet-5-5 | 507299 | $0.09 |

## Phases

### Phase 1: Build diff packets

Tasks:

- [x] Add `internal/diffpacket` with `Parse`, `Paths`, `Index`, and `Write` (index.md, source.diff, files/), covering add, modify, delete, rename, mode-only, binary, spaced and nested paths, plus path-safety refusal. Test it against real `git diff` output in a temp repo: each patch equals `git diff -- <path>`, joined patches equal the full diff, and counts match `--numstat`. Add **Diff packet** to `GLOSSARY.md` near `Reviewer`.
- [x] Move `diffPaths` from `internal/orchestrate/session.go` to `Packet.Paths()` and make `shouldSkipReview` use it; the existing skip-rule tests pass unchanged.

Phase totals: 2 checkpoints, 10m9s, $0.13, 4285609 input / 55596 output / 4155002 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `internal/diffpacket` with `Parse`, `Paths`, `Index`, and `Write` (index.md, source.diff, files/), covering add, modify, delete, rename, mode-only, binary, spaced and nested paths, plus path-safety refusal. Test it against real `git diff` output in a temp repo: each patch equals `git diff -- <path>`, joined patches equal the full diff, and counts match `--numstat`. Add **Diff packet** to `GLOSSARY.md` near `Reviewer`.

- Added `internal/diffpacket` with `Parse`, `Packet.Paths`, `Packet.Index`, and `Packet.Write`.
- `Parse` covers adds, modifies, deletes, pure and edited renames, mode-only changes, binary files, and spaced or nested
  paths. A mode change that also edits content stays `Modified`. It handles git's `c/` and `i/` mnemonic prefixes, the
  tab git appends to a spaced `---`/`+++` path, and C-quoted paths.
- `Write` lays out `index.md`, `source.diff`, and `files/<repo path>.patch`, and refuses an absolute or `..` path before
  writing anything.
- A git-backed test builds the full fixture in a temp repo and checks each per-file patch against
  `git diff --cached -- <paths>`, the joined patches against the full diff, counts against `--numstat`, and the written
  layout.
- Added **Diff packet** to `GLOSSARY.md` next to **Reviewer**.

### Task 2: Move `diffPaths` from `internal/orchestrate/session.go` to `Packet.Paths()` and make `shouldSkipReview` use it; the existing skip-rule tests pass unchanged.

- `shouldSkipReview` now reads paths with `diffpacket.Parse(diff).Paths()`.
- Removed `diffPaths` and its `trimDiffPrefix` helper from `internal/orchestrate/session.go`, leaving `diffpacket` as
  the only diff path parser.
- The `TestShouldSkipReview` table passes unchanged, including deletes, renames, mixed test and code, docs, and the
  empty diff. Package tests and lint pass.

### Phase 2: Mark generated files

Tasks:

- [x] Add `Worktree.Attributes` in `gitx` (one `check-attr -z --stdin` call), `Classifier` and `Packet.Classify` in `diffpacket` with the attribute, `implement.review_generated`, built-in list, and header rules in that order, and write `generated.diff` with generated files marked in the index. Cover the precedence fixture from Verification, the `check-attr` failure fallback, and the git process budget. Add **Generated file** to `GLOSSARY.md`, saying how it differs from **Generated region**.
- [x] Docs: add `implement.review_generated` and the built-in list to `docs/reference/config.md`, and say how to pull a file back into review with `linguist-generated=false`.

Phase totals: 2 checkpoints, 9m0s, $0.18, 8121533 input / 62772 output / 7937624 cache read / 0 cache write tokens

Checkpoints: task-3, task-4 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add `Worktree.Attributes` in `gitx` (one `check-attr -z --stdin` call), `Classifier` and `Packet.Classify` in `diffpacket` with the attribute, `implement.review_generated`, built-in list, and header rules in that order, and write `generated.diff` with generated files marked in the index. Cover the precedence fixture from Verification, the `check-attr` failure fallback, and the git process budget. Add **Generated file** to `GLOSSARY.md`, saying how it differs from **Generated region**.

- Added `Worktree.Attributes`, backed by one `git check-attr -z --stdin` call and NUL-safe parsing, with the three
  attribute names exported as `gitx.GeneratedAttributes`.
- Added `diffpacket.Classifier` and `Packet.Classify` with the precedence order: attributes (a false or unset wins),
  `implement.review_generated` globs, the built-in lockfile/vendor/build list, then the 1 KiB header marker. Deleted
  files are judged from the first hunk's removed lines, and renames use their new path.
- `Packet.Write` now puts source patches in `source.diff` and `files/`, puts generated patches in `generated.diff`
  (omitted when none exist), and marks each generated file with its reason in `index.md`. Index lines put source files
  before generated ones.
- Added `implement.review_generated` to config and profiles with glob validation, plus the config-key default row.
- Tests cover the full precedence fixture, the nil-attribute fallback after a failed `check-attr`, and the git process
  budget: one call for `Attributes`, zero for an empty path list. Added **Generated file** to `GLOSSARY.md`.

### Task 4: Docs: add `implement.review_generated` and the built-in list to `docs/reference/config.md`, and say how to pull a file back into review with `linguist-generated=false`.

- Regenerated the `config-keys` region in `docs/reference/config.md` so the key table lists `implement.review_generated`.
- Added a **Generated files** subsection covering the built-in lockfile, vendored-folder, and build-output list, the
  project globs, the 1 KiB header rule, and `linguist-generated=false` as the way to pull a built-in match back into
  review.
- Raised the doc's `budget.max_lines` from 820 to 850 and extended its reason to name the generated-file entry.

### Phase 3: Send reviewers the packet

Tasks:

- [x] Final review: write a classified packet per round under `diffs/final-r<round>/`, render `final-reviewer.md` from `diffView` with the verdict section moved up and the closing block added, save each prompt beside its verdict and archive it, point the doc re-ask at the same packet, and delete `finalDiffInlineLimit` and `DiffStatSince`. Replace `TestRunFinalReviewLargeDiffPointsAtFile` with the stall scenario from Verification.
- [x] Task and phase review: write a classified packet per review stem, render `reviewer.md` from `diffView` with the same layout, and save the prompt. Cover the tiny-diff case and the 250-line index cap in tests.
- [x] Docs: update `docs/concepts/orchestrated-runs.md` (whole-change diff paragraph and task/phase review) and `docs/reference/config.md` (final gate paragraph and the `implement.prompts.*` template fields) to describe the diff packet, the generated split, and the saved prompt. Run `good-vibes docs lint`.

Phase totals: 4 checkpoints, 26m20s, $0.52, 22734811 input / 122140 output / 22222449 cache read / 8493 cache write tokens

Checkpoints: task-5, task-6, task-7, final Review fixes: 0 Integration checks: 0

#### Done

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

## Final gate

- Rounds used: 1; verify failures: 1
- Final verify: passed
- Open issues: none
