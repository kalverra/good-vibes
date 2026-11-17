# Phase 3: Phase 3: Check this repo's TOML and shell samples

## Done

### Task 5: Add `config.LoadLayer` and `docgen sample toml`, which loads stdin as one layer over the embedded defaults and prints `line N:` for syntax errors

- `config.LoadLayer(data, label)` in `internal/config/config.go` merges the embedded defaults with one TOML layer, then
  uses the same allow-list, decode, and `Validate` path as `Load`. It reads no user file, project file, profile, or
  environment layer.
- A TOML syntax error from `LoadLayer` renders as `line N: reason` with the sample's own row. Unknown keys, type
  mismatches, and validation errors keep their existing messages.
- `DecodeError.Key()` now prefixes type-mismatch decode errors with the dotted key, so `Load` and `LoadLayer` name the
  setting instead of only the Go struct field.
- `docgen sample toml` reads stdin, calls `LoadLayer`, and fails with its reason. A `findingsError` makes `main` print
  those lines without the `docgen:` prefix, so the fence runner sees `line N:` at the start of the line.
- Tests cover a passing one-table sample, unknown keys, wrong types, a bad `review_cadence`, a syntax-error line, a bad
  language, and a `GOOD_VIBES_*` variable that must not change the result.

### Task 6: Add `docgen sample sh`, which splits each `good-vibes` line into shell words, swaps placeholders for typed values, and parses it against `cli.New(cli.App{})` with `Find`, `ParseFlags`, and the validators, never calling `RunE`

- `docgen sample sh` reads a shell sample from stdin and checks every line whose first command word, after any
  `NAME=value` prefix, is `good-vibes`. Other lines pass untouched.
- `tools/docgen/shell.go` joins backslash continuations, splits shell words (quotes, escapes), stops at an unquoted
  comment, pipe, ampersand, semicolon, or redirect, and keeps an angle-bracketed placeholder a word so `<slug>` is not a
  redirect. A numeric file descriptor such as `2>` is dropped rather than checked as an argument.
- Each line is parsed against a fresh `cli.New` tree: `Find`, placeholder swap, `ParseFlags`, `ValidateArgs`,
  `ValidateRequiredFlags`, `ValidateFlagGroups`, and then a deprecation check. A placeholder becomes `x` positionally
  and a typed value for a flag (`1` int, `1s` duration, `true` bool, `x` string/slice).
- Failures carry `line N: <reason>` for every bad line and go through `findingsError`, so `main` prints them without the
  `docgen:` prefix and the fence runner matches each sample line.
- Tests cover quotes, escapes, comments, pipes, redirects, file descriptors, placeholders, continuations, env prefixes,
  pass and fail lines from the design's verification, and a synthetic tree whose `PersistentPreRun`, `PreRun`, and
  `RunE` panic, which proves no command runs.

## Deviations

### Task 5

- The design's verification says a one-table `[implement.effort]` snippet passes. It does not over today's defaults:
  `implement.effort` values must name profiles under `implement.profiles`, and the defaults ship none. The tests use a
  `[implement]` table instead. Validation is unchanged, as the design intends; the two real effort fences in the docs
  are phase 5's work.
- The wrong-type error text changed for every `Load`, not only `LoadLayer`: `decode` now prefixes the `DecodeError` key
  so `docgen` can name the setting. The design only required the name, not where it came from.

### Task 6

- The design says the sample parses against `cli.New(cli.App{})`. A sample needs `good-vibes --version` to pass, and cobra
  adds `--version` only when `App.Version` is non-empty, so docgen builds the tree with `Version: "dev"`, like the
  built binary's development build.
- The tree is rebuilt for each line of a sample, not once per sample. A parse keeps flag values and `Changed` on the
  command, so the orchestrated-runs fence that shows `--merge` and then `--checkout` would otherwise fail
  `ValidateFlagGroups` on its second line.

## Open issues

### Task 5

- `docgen sample toml` reports unknown-key errors with the layer origin, such as `project: sample: unknown setting ...`.
  A fence finding on the opening fence also includes `go run`'s `exit status 1`, because the check argv is `go run`.
  Both are harmless; a `line N:` failure still matches first and becomes a finding at the sample line.
- The two TOML fences that fail today are `docs/concepts/orchestrated-runs.md` line 195 and `docs/reference/config.md`
  line 220. Both map `easy`/`medium`/`hard` to profiles that are not defined, and both are `implement.effort` examples.
- Empty stdin passes, because `LoadLayer` is defaults plus an empty layer.

### Task 6

- A cobra unknown-command error includes its suggestion block, so a finding's message can run over several lines. The
  first line still starts `line N:`, and the fence runner only keeps stderr lines that match, so the suggestion text is
  dropped from findings; it does show in a direct `docgen sample sh` run.
- `root.Find` stops at the first non-command word, so `good-vibes docs nonsense` reads as `docs` with an argument and
  passes because `docs` accepts arguments. The design accepts this, as it does for the vocab prefix rule.
- A placeholder in a flag value set (an enum) becomes `x` and may pass a flag whose real values are narrower. The typed
  swap only covers the flag's Go type.

## Next-phase notes

### Task 5

- Task 6 (`docgen sample sh`) can extend `runSample` with a `sh` case. `findingsError` already carries text with
  multiple lines, and `run` already takes an `io.Reader` for stdin; keep each failure at the start of its own
  `line N: reason` line.
- Phase 5 can wire the TOML check with
  `check = ["go", "run", "./tools/docgen", "sample", "toml"]` in `[docs.fences.toml]`. No core change is needed.
- The effort samples need real profiles in their own snippet or an `unchecked` marker with a reason; they cannot pass
  over defaults alone.
- `go test ./...`, `golangci-lint run ./...`, and `go run ./cmd/good-vibes docs lint` are clean on this worktree.

### Task 6

- Phase 5 can wire the shell check with
  `check = ["go", "run", "./tools/docgen", "sample", "sh"]` in `[docs.fences.sh]`. No core change is needed.
- Every `sh` fence in this repo's docs passes today, including the ones that name `good-vibes` in the guides and in
  `docs/concepts/orchestrated-runs.md`.
- `go test ./...`, `golangci-lint run ./...`, `go run ./cmd/good-vibes docs lint`, and
  `GOOD_VIBES_HERDR_CHECK=1 go test -count=1 -run '^TestCheckEmbeddedMod$' ./internal/herdr/` are clean on this worktree.

## Files touched

- `internal/config/config.go`
- `internal/config/config_test.go`
- `tools/docgen/main.go`
- `tools/docgen/main_test.go`
- `tools/docgen/shell.go`
- `tools/docgen/shell_test.go`

## Run log

- Mode: 
- Checkpoints: task-5, task-6
- Verify: verify passed: lint 5s, test 5.1s; skipped: mod (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
