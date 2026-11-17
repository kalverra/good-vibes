# Phase 2: Phase 2: Check names against project vocabularies

## Done

### Task 2: Add `docs.names.vocab.<name>` config, the vocab rule in `check` outside fast mode, and `good-vibes docs names`, sharing the argv runner from `generated-docs`; update `docs/reference/config.md` and `docs/reference/commands.md`

- Added `docs.names.vocab.<name>` with `pattern`, `list`, `match`, and `timeout` in config, plus load validation for the
  name, empty pattern or list, a pattern that does not compile, an unknown match mode, and a bad timeout. Added
  `SortedVocabNames`, `Vocab.MatchMode`, `Vocab.TimeoutDuration`, and the four keys to the defaults doc block.
- Added `Scan.LintVocab` in `internal/docs/names.go`. It compiles patterns, runs each list command once, sends a span to
  the first matching vocabulary in name order, and supports exact and prefix matching with `<...>`/`*` segments as
  wildcards. A failed or timed-out list command is one error for that vocabulary, pointed at the project config file.
  `docs.names.exclude` and the doc's changed/existing lint level apply.
- Wired the vocabulary rule into `check.Docs` after the `--fast` return, so fast `check` runs only the path rule and a
  full check runs both.
- Added `good-vibes docs names`, which runs the vocabulary rule on every doc (every doc counts as changed) and exits
  non-zero on errors. Added it to the parent command's examples.
- Moved the argv runner out of `internal/docs/generated` into `internal/docs/argv.go` as `RunArgv`, so generated regions
  and vocabularies share one timeout, stderr-tail, and error path.
- Updated `docs/reference/config.md` with the key rows and a vocabularies section, and `docs/reference/commands.md` with
  the new command row, a `docs names` paragraph, the `check` rule, the fast-mode list, and the exit-code list.
- Removed the stale `.git/hooks` path mention in `docs/reference/commands.md`, because editing that doc made it an
  error under `names-path`.

## Deviations

### Task 2

- The design did not say how a failed list command is rated. It is an error pointed at `good-vibes.toml`, not a
  changed/existing lint level, because the vocabulary cannot be checked at all.
- The design did not say whether `docs names` uses the changed set. It treats every doc as changed, so an untouched doc
  with a stale name fails the command. Otherwise the on-demand check would print warnings and exit zero.
- `RunArgv` reports an empty argv as `command is empty`; config validation still rejects an empty `list` first.

## Open issues

### Task 2

- Six pre-existing `names-path` warnings remain in untouched docs (`.github/workflows/*.yml`, `.git/hooks` in
  `docs/guides`, `docs/guides/index.md`, and two `docs/decisions/rate-limit-api.md` examples). Phase 3 still owns them.
- `docs names` checks vocabularies only, not paths. Paths stay in `docs lint`.
- Prefix matching accepts any suffix at a word boundary, so a listed `docs` lets `good-vibes docs nonsense` pass. This is
  the accepted risk in the design.

## Next-phase notes

### Task 2

- `docgen names commands` must print each command path **without** the `good-vibes ` prefix, because the capture group
  in `^good-vibes ([a-z][a-z -]*)` starts after it. Print `docs lint`, not `good-vibes docs lint`.
- `docgen names flags` must print flags with `--`. Collect local and persistent flags from `cli.New(cli.App{})`.
- `docgen names config-keys` can print `config.Keys()` as-is. The matcher treats both `*` and `<...>` as one-segment
  wildcards, so the key table's `docs.names.vocab.<name>.pattern` spans match `docs.names.vocab.*.pattern`.
- The commands pattern captures trailing arguments (for example `docs lint --all`), which is why commands use `prefix`
  matching. Point-suffixed names such as config keys use `exact`.
- `good-vibes.toml` has no vocabularies yet, so `check` and `docs names` are clean now. Phase 3 declares the three
  vocabs, adds the `docs names` final verify check, and fixes the findings.

## Files touched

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
- `internal/docs/docs_test.go`
- `internal/docs/generated/generated.go`
- `internal/docs/names.go`
- `internal/docs/names_internal_test.go`

## Run log

- Mode: 
- Checkpoints: task-2
- Verify: verify passed: lint 7s, test 40.5s, docs 0s; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
