## Done

- Task and phase reviews now write a classified packet under `diffs/review-t<task>-a<n>/` or `diffs/review-p<phase>-a<n>/` and render `reviewer.md` from `diffView` with the same layout as the final review: verdict first, then standards, verify, index, and a closing block.
- Each task and phase reviewer prompt is saved as `<stem>-<n>.prompt.md` beside its verdict and copied into the run folder by the archive step.
- `TestRunTaskAndPhaseReviewPromptsStaySmall` builds the stalled shape for both cadences and checks prompt size, layout, the packet index, and the saved prompt.
- `TestRunTinyDiffUsesDiffPacket` checks a one-line change still goes to the packet, with the index in the prompt and the patch in `files/`.
- `TestDiffViewCapsIndexAt250` checks 300 files render 250 index lines plus "50 more", with source lines before generated ones.

## Deviations

- None. The packet stem matches the task and phase verdict names, and the prompt names add the `.prompt.md` suffix the design describes.

## Open issues

- The later Phase 3 docs task still owns the `docs/reference/config.md` and `docs/concepts/orchestrated-runs.md` prose for the packet, the saved prompts, and the new `diffView` fields. The `reviewer` template now exposes the same `Diff.*` fields the final reviewer template already had, so the field list should name both.

## Next-phase notes

- All three diff-bearing templates use `diffView`; no prompt field carries raw patch text anymore. A custom template that reads `.Diff` as a string fails loudly at render time.
- The round-trace goldens now list the new task and phase prompt files. Regenerate them with `go test ./internal/orchestrate/ -run TestRoundTraceGolden -update-round-trace` after any further file-name change.

## Commit

Give task and phase reviewers a diff packet

Task and phase prompts inlined the whole diff, so a large change could still overflow argv or a TUI paste even after the final review moved to a packet. They now write their own classified packet, render the same prompt layout, and save each prompt beside its verdict so a cut prompt can be recovered.
