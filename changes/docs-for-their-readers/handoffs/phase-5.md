# Phase 5: Phase 5: Generate the commands reference

## Done

### Task 9: Move each command's reference prose into its `Long` help, generate `docs/reference/commands.md` whole from the CLI tree and the TUI key maps with `generated: true`, and drop the per-group regions from `good-vibes.toml`.

- `docs/reference/commands.md` is now `generated: true` and one whole-body `commands` region. `tools/docgen commands`
  renders it from the CLI tree, each command's `Long` help and examples, the TUI key maps, and the exit-code text.
- The old per-group `commands-setup`, `commands-changes`, `commands-docs`, and `commands-hooks` regions are gone from
  `good-vibes.toml`, replaced by one `[docs.generated.commands]` table.
- The reference prose moved into `internal/cli/reference.go`, which appends it to each command's `Long` help at
  construction. `--help` and the generated reference now share one text.
- The dashboard, landing, and landing-recovery key tables come from `internal/tui/keys.go`.
- The large `status --json` schema example moved to `docs/reference/run-state.md` under `## Status feed`.

## Deviations

### Task 9

- The design said whole-doc generators print front matter and an H1. They print the region body only; the doc keeps its
  front matter and H1, which `generated-prose` already allows. I corrected that sentence in `design.md`.
- Reference prose lives in `internal/cli/reference.go` and is appended to `Long` in `New`, instead of being pasted into
  each command definition. This keeps one map keyed by command path and avoids two `Long` literals drifting.
- The `status --json` example and its field notes moved to `run-state.md`, not into `status` help, because embedding the
  schema in `--help` would be unusable. The `status` help now links to `run-state.md#status-feed`.
- `docs/reference/config.md`'s generated-region example and the embedded `docs` skill example were renamed from
  `commands-setup` to the real `commands` generator.

## Open issues

### Task 9

- `implement` and `commit` now have long `Long` help because their old reference prose moved there. The design's risk
  about `--help` length applies; a future pass could move narrative paragraphs to a concept doc.
- `internal/tui/keys.go` is a documentation map. The dashboard and landing handlers still switch on key strings
  directly, so a handler change can drift from the map without a compile error.
- `docs/reference/run-state.md` owns the status feed but still has no generator; Phase 6 owns that. It still warns
  `hand-reference`.
- The generated doc has no command index table; each section is a heading with usage, help, and examples. That is a
  larger structural change than the old group tables.

## Next-phase notes

### Task 9

- Phase 6 can set `generated: true` on `run-state.md` and move the new `## Status feed` section into its generator along
  with the run-record fields.
- Any new command, flag, or example automatically appears in the reference; no manual table edit is needed.
- Keep `internal/tui/keys.go` and `internal/cli/reference.go` in step with the handlers and command definitions. The
  `TestReferenceLongReachesEveryCommand` test catches a map key that names no command.
- `docs generate --check`, `docs names`, `docs fences`, `docs lint`, `check`, `rumdl check`, and `go test -short ./...`
  pass. The only lint warnings are the pre-existing `summary-short` and `hand-reference` ones.

## Files touched

- `.agents/skills/gv-docs/SKILL.md`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `docs/reference/run-state.md`
- `good-vibes.toml`
- `internal/cli/cli.go`
- `internal/cli/docs_cmds.go`
- `internal/cli/reference.go`
- `internal/cli/reference_test.go`
- `internal/templates/files/skills/docs/SKILL.md`
- `internal/tui/keys.go`
- `tools/docgen/main.go`
- `tools/docgen/main_test.go`

## Run log

- Mode: 
- Checkpoints: task-9
- Verify: verify passed: gv-fix 600ms, lint 1.5s, markdown 0s, test reused, test-runs 1m14.3s, tidy reused, docs 200ms; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
