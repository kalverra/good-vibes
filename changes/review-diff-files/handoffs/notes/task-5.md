## Done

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

## Deviations

- The design says every packet stem matches the verdict file names. Final verdicts keep their `final-review-<n>.md`
  names so resume paths and existing callers stay stable, so the packet and prompt stem is `final-r<round>` while the
  verdict keeps its old name. The design sentence now says this.
- The stall test covers the final review and doc re-ask only. Task and phase prompts still inline the diff until the
  next task wires them, so those prompts cannot yet meet the size assertion.

## Open issues

- The next task must extend the stall test to task and phase prompts once `reviewer.md` uses the packet.
- The later docs task still owns the `docs/concepts/orchestrated-runs.md` and `docs/reference/config.md` prose for the
  packet, the generated split, the saved prompt, and the new template fields. `config.md` had about 14 counted lines of
  headroom after task 4, so the new field prose may need another small budget raise.

## Next-phase notes

- Call `writeDiffPacket(diff, stem)` before rendering. It parses, classifies, and writes the packet, and it warns once
  when `git check-attr` fails. `diffViewFor` builds the prompt view and applies the 250-line index cap with source files
  first.
- `reviewerTurn` now carries `promptPath` and `promptArchivePath`. Fill both, and `runReviewers` archives the prompt
  beside the verdict. `archiveVerdict` became `archiveFile` because it now copies both.
- Keep the final prompt naming convention `final-r<round>-<n>.prompt.md` and
  `final-r<round>-<n>-docs.prompt.md`. Task and phase prompts can use `<stem>-<n>.prompt.md` with their existing
  stems.

## Commit

Send final reviewers a diff packet

The final prompt inlined the whole diff, so a large change could blow past the argv limit and stall a reviewer. Reviewers
now read a per-round packet with a short index, source patches, and a marked generated split, and each prompt is saved
beside its verdict so a cut prompt can still be recovered.
