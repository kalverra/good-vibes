# Phase 2: Phase 2: Check fences with configured commands

## Done

### Task 3: Add `RunArgvInput` and `ArgvError` with unchanged error text, `docs.fences.<lang>` config with validation and `docgen:keys` rows, and `Scan.CheckFences` with dedupe, the worker pool, and `line N:` mapping, called from `check.Docs` outside fast mode; update `docs/reference/config.md`, `docs/concepts/living-docs.md`, and the `docs` skill copies, and add **Fence check** to `GLOSSARY.md`

- `RunArgvInput` and `ArgvError` in `internal/docs/argv.go`: stdin support, `Reason`/`Stderr`/`Started`, and `Error()`
  text byte-for-byte the same as before. `RunArgv` delegates with no stdin.
- `docs.fences.<lang>` config with `check` and `timeout`, validation (language grammar, non-empty argv, positive
  duration), `DocsConfig.FenceLangs`, defaults comments, and the two generated key-table rows in
  `docs/reference/config.md`.
- `Scan.CheckFences` in `internal/docs/fences.go`: skips generated, marked, decision, and unconfigured fences; dedupes by
  language and body; runs unique samples on a `NumCPU` pool; maps `line N: reason` stderr to file lines; clamps past the
  sample end; reports one finding per language when the command never starts. Covered by `internal/docs/fences_test.go`
  and an `--fast` integration test in `internal/check/check_test.go`.
- `check.Docs` calls `CheckFences` after the vocab rule, outside fast mode.
- Docs updated: `docs/reference/config.md` (`## Fence checks`), `docs/concepts/living-docs.md`, the three `docs` skill
  copies (agent, template, golden), and a **Fence check** entry in `GLOSSARY.md`.

### Task 4: Add `good-vibes docs fences`, which checks every doc as changed and exits non-zero on errors; regenerate the command tables and describe it in `docs/reference/commands.md`

- `good-vibes docs fences` in `internal/cli/docs_cmds.go` builds the changed set with `changedDocs(scan, dir, true)`, calls
  `scan.CheckFences(cmd.Context(), cfg.Docs, opts)`, and prints through `printDocFindings`, so errors exit `1` via
  `ErrFindings` exactly like `docs names`.
- Added it to the `docs` command group and the group's example block.
- Regenerated the `commands-docs` table from `go run ./tools/docgen commands --group docs`; the new row reads
  `good-vibes docs fences`.
- `docs/reference/commands.md` now describes the command in the `check` rules, in the `## Docs` prose, and in the exit-code
  list.
- `TestDocsFences` in `internal/cli/cli_test.go` pins a failing sample (`fences-sh`, file line 19) and a passing sample
  against the same config.

## Deviations

### Task 3

- The design says a language-level start failure "stops its runs". Jobs already queued for that language still run in the
  pool; their findings are dropped, so the output and semantics match. A truly early stop would need a per-language
  cancellation gate that the current pool does not have.
- The design's verification names a five-line front matter block. The tests use a valid doc's six-line block plus the
  blank separator (seven dropped lines), as phase 1 noted, so the expected file line is concrete.

## Open issues

### Task 3

- `Fence.Line` and `sampleLineCount` treat an unclosed fence's trailing newline as part of the body, not an extra sample
  line. A `line N` past the sample end clamps to the closing fence, or one line past an unclosed sample.
- `fences-<lang>` rule names can contain `+` (for `c++`). Nothing parses rule names by separator today; do not split on
  `-` or `+` when a later rule groups them.
- A command that cannot start reports `fence check "<lang>": command failed: ...` at `good-vibes.toml` with severity
  `error`, regardless of the docs' lint levels, matching the vocab list failure.
- Identical samples shared by a changed doc and an untouched doc produce one finding per occurrence, at each doc's own
  lint level.

### Task 4

- `docs fences` exits `0` with `ok` when no `[docs.fences.<lang>]` table is configured, because `CheckFences` returns
  nothing before scanning. That matches `docs names` with no vocabularies; phase 5 turns the tables on.
- The command has no `--all` flag: it already treats every doc as changed, as the design says. Do not add one.

## Next-phase notes

### Task 3

- Task 4 (`good-vibes docs fences`) can call `scan.CheckFences(ctx, cfg.Docs, docs.LintOptions{Changed: allChanged})`
  exactly as `docs names` builds its changed set. It needs the CLI command and `docs/reference/commands.md` rows only;
  the check itself is done.
- Phase 3's `docgen sample toml` and `sample sh` plug into `[docs.fences.<lang>].check` with no core changes. Keep
  `line N:` positions on stderr and remember `Started` is false only when the process never ran.
- Phase 5 only declares the two tables in `good-vibes.toml`; no code change is needed to turn the checks on.
- `GOOD_VIBES_HERDR_CHECK=1 go test -count=1 -run '^TestCheckEmbeddedMod$' ./internal/herdr/`, `go test ./...`,
  `golangci-lint run ./...`, and `go run ./cmd/good-vibes docs lint` are clean on this worktree.

### Task 4

- Phase 3 adds `docgen sample toml` and `sample sh`; wire them into `[docs.fences.<lang>]` in `good-vibes.toml` and the
  CLI command needs no further change.
- The command tables are generated, so any later CLI change needs `good-vibes docs generate commands-docs` (or the full
  `docs generate`) before `docs generate --check` passes.
- `go test ./...`, `golangci-lint run ./internal/cli/...`, `go run ./cmd/good-vibes docs generate --check`, and
  `go run ./cmd/good-vibes docs lint --all` are clean on this worktree.

## Files touched

- `.agents/skills/docs/SKILL.md`
- `GLOSSARY.md`
- `docs/concepts/living-docs.md`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `internal/check/check.go`
- `internal/check/check_test.go`
- `internal/cli/cli_test.go`
- `internal/cli/docs_cmds.go`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/docs/argv.go`
- `internal/docs/argv_test.go`
- `internal/docs/fences.go`
- `internal/docs/fences_test.go`
- `internal/templates/files/skills/docs/SKILL.md`
- `internal/templates/testdata/golden/skills/docs/SKILL.md`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: lint 3.2s, test 37.9s, docs 1.2s; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
