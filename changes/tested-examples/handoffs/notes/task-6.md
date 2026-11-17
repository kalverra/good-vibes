# Task 6 notes

## Done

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

- The design says the sample parses against `cli.New(cli.App{})`. A sample needs `good-vibes --version` to pass, and cobra
  adds `--version` only when `App.Version` is non-empty, so docgen builds the tree with `Version: "dev"`, like the
  built binary's development build.
- The tree is rebuilt for each line of a sample, not once per sample. A parse keeps flag values and `Changed` on the
  command, so the orchestrated-runs fence that shows `--merge` and then `--checkout` would otherwise fail
  `ValidateFlagGroups` on its second line.

## Open issues

- A cobra unknown-command error includes its suggestion block, so a finding's message can run over several lines. The
  first line still starts `line N:`, and the fence runner only keeps stderr lines that match, so the suggestion text is
  dropped from findings; it does show in a direct `docgen sample sh` run.
- `root.Find` stops at the first non-command word, so `good-vibes docs nonsense` reads as `docs` with an argument and
  passes because `docs` accepts arguments. The design accepts this, as it does for the vocab prefix rule.
- A placeholder in a flag value set (an enum) becomes `x` and may pass a flag whose real values are narrower. The typed
  swap only covers the flag's Go type.

## Next-phase notes

- Phase 5 can wire the shell check with
  `check = ["go", "run", "./tools/docgen", "sample", "sh"]` in `[docs.fences.sh]`. No core change is needed.
- Every `sh` fence in this repo's docs passes today, including the ones that name `good-vibes` in the guides and in
  `docs/concepts/orchestrated-runs.md`.
- `go test ./...`, `golangci-lint run ./...`, `go run ./cmd/good-vibes docs lint`, and
  `GOOD_VIBES_HERDR_CHECK=1 go test -count=1 -run '^TestCheckEmbeddedMod$' ./internal/herdr/` are clean on this worktree.
