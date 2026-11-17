# Task 3 handoff

## Done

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

## Deviations

- The design says a language-level start failure "stops its runs". Jobs already queued for that language still run in the
  pool; their findings are dropped, so the output and semantics match. A truly early stop would need a per-language
  cancellation gate that the current pool does not have.
- The design's verification names a five-line front matter block. The tests use a valid doc's six-line block plus the
  blank separator (seven dropped lines), as phase 1 noted, so the expected file line is concrete.

## Open issues

- `Fence.Line` and `sampleLineCount` treat an unclosed fence's trailing newline as part of the body, not an extra sample
  line. A `line N` past the sample end clamps to the closing fence, or one line past an unclosed sample.
- `fences-<lang>` rule names can contain `+` (for `c++`). Nothing parses rule names by separator today; do not split on
  `-` or `+` when a later rule groups them.
- A command that cannot start reports `fence check "<lang>": command failed: ...` at `good-vibes.toml` with severity
  `error`, regardless of the docs' lint levels, matching the vocab list failure.
- Identical samples shared by a changed doc and an untouched doc produce one finding per occurrence, at each doc's own
  lint level.

## Next-phase notes

- Task 4 (`good-vibes docs fences`) can call `scan.CheckFences(ctx, cfg.Docs, docs.LintOptions{Changed: allChanged})`
  exactly as `docs names` builds its changed set. It needs the CLI command and `docs/reference/commands.md` rows only;
  the check itself is done.
- Phase 3's `docgen sample toml` and `sample sh` plug into `[docs.fences.<lang>].check` with no core changes. Keep
  `line N:` positions on stderr and remember `Started` is false only when the process never ran.
- Phase 5 only declares the two tables in `good-vibes.toml`; no code change is needed to turn the checks on.
- `GOOD_VIBES_HERDR_CHECK=1 go test -count=1 -run '^TestCheckEmbeddedMod$' ./internal/herdr/`, `go test ./...`,
  `golangci-lint run ./...`, and `go run ./cmd/good-vibes docs lint` are clean on this worktree.
