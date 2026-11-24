## Done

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

- `docs/concepts/orchestrated-runs.md` sat exactly at its 1220-line budget, so it got an override raise to 1240 instead
  of cutting unrelated run-loop prose.

## Open issues

- The generated config-key table in `docs/reference/config.md` still describes `implement.prompts.reviewer` and
  `implement.prompts.final_reviewer` without `.Diff`. The prose section names the fields; changing the table needs an
  edit to `internal/config/defaults.toml` and a `docs generate` run.
- `docs/decisions/final-gate.md` still mentions the old `final.diff` cap in its Revisit line. ADRs are history, so it was
  left alone.

## Next-phase notes

- No code changed in this task. `good-vibes docs lint` passes.
- If a later change edits the prompt fields, keep the concept doc's packet paragraph and the config field list in step.

## Commit

Describe reviewer diff packets in docs

The reviewer prompts now carry a packet index and file paths instead of patch text, and each prompt is saved. The
concept and config docs described the old inline diff and 200 KB cutoff, so they were rewritten to match.
