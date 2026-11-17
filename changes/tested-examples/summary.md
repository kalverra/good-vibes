---
slug: tested-examples
run: 20261117-033107-tested-examples
outcome: done
generated: 2026-11-17T04:09:21Z
---

# Run summary: tested-examples

## Outcome

- Status: done
- Branch: tested-examples
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 8 of 8
- Phases: 5
- Checkpoints: 9
- Duration: 34m20s
- Cost: $1.17
- Fresh input tokens: 2667391
- Cache read tokens: 23547218
- Cache write tokens: 0
- Output tokens: 193995

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 26408604 | $1.17 |

## Phases

### Phase 1: Read fences and the unchecked marker

Tasks:

- [x] Add `Doc.BodyLine` and switch the `names-path` and `names-<vocab>` findings to file lines, with a test on a doc that has front matter
- [x] Add `markdown.Fences` with the shared `fenceLine` and the `fence-marker` lint rule for a `good-vibes:unchecked` marker with no reason or no fence below it; describe the marker in `docs/concepts/living-docs.md` and the `docs` skill in `.agents/skills` and `internal/templates/files/skills`, and refresh the skill golden file

Phase totals: 2 checkpoints, 8m24s, $0.29, 5358689 input / 42161 output / 4639270 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `Doc.BodyLine` and switch the `names-path` and `names-<vocab>` findings to file lines, with a test on a doc that has front matter

- `docs.Doc` gained `BodyLine`, the 1-based file line where `Body` starts. `Load` counts it from the bytes
  `frontmatter.Split` drops, including the blank separator line.
- `names-path` and `names-<vocab>` findings now report file lines through a `fileLine(doc, bodyLine)` helper. A `Doc`
  built without `Load` (BodyLine 0) keeps the body's own numbers.
- `TestNameRulesUseFileLines` pins a `names-path` finding at file line 10 and a `names-flags` finding at file line 12 in
  a doc whose body starts at file line 8.
- `TestFileLine` covers the zero-offset case.

### Task 2: Add `markdown.Fences` with the shared `fenceLine` and the `fence-marker` lint rule for a `good-vibes:unchecked` marker with no reason or no fence below it; describe the marker in `docs/concepts/living-docs.md` and the `docs` skill in `.agents/skills` and `internal/templates/files/skills`, and refresh the skill golden file

- `markdown.Fences` returns every fenced block in a body with its opening line, `Lang`, `Info`, `Body`, `Generated`, and
  an optional `UncheckedMarker`; a marker with no fence below it comes back as stray. It follows CommonMark for closing
  fences, unclosed fences, list indent, and indented code.
- `FenceLine` moved out of `internal/docs/generated` into `internal/markdown` as the exported shared reader, and
  `generated.Find` now calls `markdown.FenceLine`.
- The `fence-marker` lint rule runs inside `lintDoc` with no commands. It reports a marker with no reason and a marker
  with no fence below it, at the file line through `fileLine`, at the doc's lint level.
- Tests cover the fence reader edge cases, the lint rule's two findings and its changed/untouched levels, and
  `check.Docs` running the rule in both full and fast mode.
- `docs/concepts/living-docs.md` and both `docs` skill copies describe the marker, and the skill golden file matches.

### Phase 2: Check fences with configured commands

Tasks:

- [x] Add `RunArgvInput` and `ArgvError` with unchanged error text, `docs.fences.<lang>` config with validation and `docgen:keys` rows, and `Scan.CheckFences` with dedupe, the worker pool, and `line N:` mapping, called from `check.Docs` outside fast mode; update `docs/reference/config.md`, `docs/concepts/living-docs.md`, and the `docs` skill copies, and add **Fence check** to `GLOSSARY.md`
- [x] Add `good-vibes docs fences`, which checks every doc as changed and exits non-zero on errors; regenerate the command tables and describe it in `docs/reference/commands.md`

Phase totals: 2 checkpoints, 10m12s, $0.30, 11209562 input / 50900 output / 10615158 cache read / 0 cache write tokens

Checkpoints: task-3, task-4 Review fixes: 0 Integration checks: 0

#### Done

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

### Phase 3: Check this repo's TOML and shell samples

Tasks:

- [x] Add `config.LoadLayer` and `docgen sample toml`, which loads stdin as one layer over the embedded defaults and prints `line N:` for syntax errors
- [x] Add `docgen sample sh`, which splits each `good-vibes` line into shell words, swaps placeholders for typed values, and parses it against `cli.New(cli.App{})` with `Find`, `ParseFlags`, and the validators, never calling `RunE`

Phase totals: 2 checkpoints, 9m20s, $0.24, 5422024 input / 63779 output / 4987196 cache read / 0 cache write tokens

Checkpoints: task-5, task-6 Review fixes: 0 Integration checks: 0

#### Done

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

### Phase 4: Pull samples from Go Example tests

Tasks:

- [x] Add `docgen example <dir> <ExampleName>` and `ExampleCodeSpans` in `internal/markdown/example_test.go`, splice it into `docs/concepts/living-docs.md` as the `example-code-spans` region with its `[docs.generated]` table, add `internal/**/example_test.go` to the `docs-generated` final check paths, and describe test-sourced regions in the same doc

Phase totals: 1 checkpoints, 3m27s, $0.20, 2901875 input / 24279 output / 2388238 cache read / 0 cache write tokens

Checkpoints: task-7 Review fixes: 0 Integration checks: 0

#### Done

### Task 7: Add `docgen example <dir> <ExampleName>` and `ExampleCodeSpans` in `internal/markdown/example_test.go`, splice it into `docs/concepts/living-docs.md` as the `example-code-spans` region with its `[docs.generated]` table, add `internal/**/example_test.go` to the `docs-generated` final check paths, and describe test-sourced regions in the same doc

- `docgen example <dir> <ExampleName>` parses a package's `_test.go` files with `go/parser`, finds the example with
  `go/doc.Examples`, and prints its body in a `go` fence followed by its expected output in a `text` fence. The body
  keeps comments, drops the outer braces and one indent level, and drops the `Output:` comment that `go/doc` already
  read. An example with no `// Output:` comment is an error.
- `ExampleCodeSpans` in `internal/markdown/example_test.go` feeds `markdown.CodeSpans` a body with a direct path, a
  wrapped span, a fenced block, and an HTML comment, then prints the spans at their line numbers. `go test
  ./internal/markdown` runs it.
- `docs/concepts/living-docs.md` has the `example-code-spans` region under `## Names in code spans` and a paragraph in
  `## Generated regions` explaining test-sourced regions.
- `good-vibes.toml` registers `[docs.generated.example-code-spans]` and adds `internal/**/example_test.go` to the
  `docs-generated` final check paths.
- Tests cover the known example, the short name without the `Example` prefix, an unknown name, bad arguments, a missing
  `Output:` comment, comments kept in the body, and an empty expected output.

### Phase 5: Turn it on for this repo

Tasks:

- [x] Declare `[docs.fences.toml]` and `[docs.fences.sh]` and a `docs-fences` final verify check in `good-vibes.toml`, then fix every sample `good-vibes docs fences` reports, or mark it `good-vibes:unchecked` with a reason when it is wrong or foreign on purpose

Phase totals: 2 checkpoints, 2m57s, $0.14, 1322459 input / 12876 output / 917356 cache read / 0 cache write tokens

Checkpoints: task-8, final Review fixes: 0 Integration checks: 0

#### Done

### Task 8: Declare `[docs.fences.toml]` and `[docs.fences.sh]` and a `docs-fences` final verify check in `good-vibes.toml`, then fix every sample `good-vibes docs fences` reports, or mark it `good-vibes:unchecked` with a reason when it is wrong or foreign on purpose

- `good-vibes.toml` declares `[docs.fences.toml]` and `[docs.fences.sh]`, each running
  `go run ./tools/docgen sample <lang>` with a 120s timeout, and adds a `docs-fences` check to
  `[implement.final.verify]` beside the names and generated checks.
- `good-vibes docs fences` reported three samples. The `mise.toml` fence in `docs/guides/install.md` is foreign on
  purpose and now carries `<!-- good-vibes:unchecked a mise.toml, not good-vibes config -->`.
- The `implement.effort` samples in `docs/reference/config.md` and
  `docs/concepts/orchestrated-runs.md` mapped ratings to profiles the sample never declared. Both now declare the
  profiles they map to, and the config reference says a value must name a profile defined under
  `implement.profiles`.
- `docs fences`, full `check`, `docs lint`, `docs generate --check`, `docs names`, `go test ./...`, and
  `golangci-lint run ./...` are clean on this worktree.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Docs checked

- docs/concepts/change-lifecycle.md — still true: it covers the lifecycle and the high-level doc guard, and nothing in it contradicts the new fence check or marker rule. (claude@claude-sonnet-5-5)
- docs/guides/agent-access.md — still true: it describes the `guide` command and the stub skills, and never describes the contents of the docs skill that gained a section. (claude@claude-sonnet-5-5)
- docs/guides/git-hooks.md — updated
- docs/guides/markdown.md — still true: it says a fence names its language and covers rumdl only, and it makes no claim about how fences are read or checked. (claude@claude-sonnet-5-5)
- docs/reference/doc-front-matter.md — updated
