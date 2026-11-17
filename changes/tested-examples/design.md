# Design: Check the code samples in docs, and pull longer ones from tests

## Context

Doc checks come in two speeds. `Scan.Lint` in `internal/docs/lint.go` runs on every commit: front matter, sections, the
high-level guards, and the `names-path` rule. It must stay fast and run no commands. `check.Docs` in
`internal/check/check.go` runs lint, then returns early under `--fast`; after that it checks `llms.txt`, generated
regions, and the name vocabularies, all of which run project commands.

Both command-backed rules call `docs.RunArgv` in `internal/docs/argv.go`. It runs an argv from the project root with a
timeout and returns stdout, or an error that ends with the tail of stderr. It takes no stdin.

`internal/markdown` is line-based. Its fence helper `isFence` toggles on any line that starts with three backticks or
tildes, so a four-backtick `markdown` fence that holds a three-backtick fence confuses it. `generated.Find` has a
stricter `fenceLine` that tracks the fence character and length, and treats a tab or more than three spaces as an
indented code block. `CodeSpans` skips fences, HTML comments, and generated regions.

`Doc.Body` is the file after the front matter, so a line number counted in the body is not a line number in the file.
The `names-*` rules report body lines today, so their line numbers are off by the front matter. This change fixes that.

```mermaid
flowchart LR
  S[Tree.Scan] --> L[Scan.Lint<br/>front matter, sections, names-path]
  CK[check.Docs] --> L
  CK -->|not fast| IDX[llms.txt]
  CK -->|not fast| G[generated regions]
  CK -->|not fast| V[Scan.LintVocab]
  G --> R[docs.RunArgv]
  V --> R
  F[fences] -.->|nobody reads them| X[unchecked]
```

The CLI is a cobra tree built by `cli.New(cli.App{})`. `tools/docgen` already builds it to print the command tables and
the `commands` and `flags` vocabularies, and reads `config.Keys()` for the key table. `config.Load` merges the embedded
defaults, user, project, local, env, profile, and flag layers, rejects unknown keys against the `config.Keys()`
allow-list, decodes with unknown fields disallowed, and runs `Config.Validate`. `Validate` touches no files.

The repo has no `func Example` yet. Living docs hold 77 fences outside diagrams: `sh` in guides and runbooks, `toml` in
`docs/reference/config.md` and `docs/concepts/orchestrated-runs.md`, and some `yaml`, `json`, `markdown`, and `text`.
Some `toml` fences are one table on purpose; one in `docs/guides/install.md` is a `mise` file, not good-vibes config.
`sh` fences mix `good-vibes` lines with `git`, `brew`, `mise`, `goreleaser`, and `herdr`, and use `<slug>` placeholders,
`# comments`, `|`, and `>`.

## Approach

### Two mechanisms

```mermaid
flowchart TD
  D[doc] --> FN[markdown.Fences]:::new
  FN --> IN{inside a generated region?}
  IN -->|yes| SK1[skip: right by construction]
  IN -->|no| ADR{doc type decision?}
  ADR -->|yes| SK2[skip: ADRs are history]
  ADR -->|no| M{good-vibes:unchecked above it?}
  M -->|yes| SK3[skip]
  M -->|no| LANG{docs.fences.lang configured?}
  LANG -->|no| SK4[skip]
  LANG -->|yes| RUN[run check argv<br/>sample on stdin]:::new
  RUN -->|exit 0| OK[ok]
  RUN -->|non-zero| FIND[finding fences-lang<br/>at the file line]:::new
  T[Go Example test] --> GEN[docgen example]:::new
  GEN --> REG[generated region]
  REG --> D
  classDef new stroke-width:3px
```

A short sample stays in the doc and its language's **fence check** reads it. A long sample lives in a test and comes
back through a generated region, which the fence check skips because `docs generate --check` already compares it.

### Reading fences

A new `markdown.Fences` is the one fence reader for doc rules. It returns every fenced block with the line numbers a
finding needs. This change owns it; `doc-principles` depends on this change and reads fence languages through it for its
per-type budget.

```go
type Fence struct {
    Line      int    // 1-based line of the opening fence in the body
    Lang      string // first word of the info string, lower case; "" when bare
    Info      string // the whole info string, trimmed
    Body      string // lines between the fences, the opening fence's indent removed
    Generated bool   // inside a good-vibes:generated region
    Marker    *UncheckedMarker
}

type UncheckedMarker struct {
    Line   int
    Reason string // trimmed; "" when the marker gives none
}

func Fences(body string) (fences []Fence, stray []UncheckedMarker)
```

It follows CommonMark: a closing fence uses the same character, is at least as long as the opening one, and has no info
string. A fence with no close runs to the end of the body. Lines indented by a tab or more than three spaces are
indented code, as in `generated.Find`, so a fence nested deep in a list is skipped. Fences inside a
`good-vibes:generated` region are returned with `Generated` set, so each caller decides: the fence check skips them, and
a budget rule can list every language and skip them the same way. `Fences` holds no policy about languages, ADRs, or
config. `fenceLine` moves from `internal/docs/generated` into `internal/markdown` so both readers share one rule.

The opt-out is an HTML comment on the nearest non-blank line above the opening fence:

````markdown
<!-- good-vibes:unchecked a mise.toml, not good-vibes config -->

```toml
[tools]
```
````

A comment renders as nothing, so readers never see it, and a blank line between it and the fence keeps Markdown
formatters that want blank lines around fences happy. A marker with no fence below it is `stray`.

`Doc` gains `BodyLine`, the file line where the body starts, so findings name the line an editor opens. `Load` counts it
from the bytes `frontmatter.Split` drops, and a doc without front matter starts at line 1. The fence rules use it, and
the `names-path` and `names-<vocab>` rules switch to it in the same task, so every doc finding counts lines the same
way. A test pins a names finding to its file line in a doc with front matter.

### The marker rule (lint, fast)

A new lint rule, `fence-marker`, runs inside `lintDoc` with no commands. It reports a marker with no reason and a stray
marker. It uses the doc's lint level, so a changed doc fails and an untouched one warns, and it runs in pre-commit and
`check --fast`. It runs whether or not the fence's language is configured, so a marker is valid before a project turns a
check on.

### The fence check (check, from config)

```toml
[docs.fences.toml]
# Argv, not a shell string, run from the project root. It reads one sample on
# stdin and exits non-zero to fail it. A stderr line "line N: reason" points at
# line N of the sample; other stderr becomes one finding on the opening fence.
check = ["go", "run", "./tools/docgen", "sample", "toml"]
timeout = "60s"
```

`docs.fences.<lang>` maps a fence language to a check, the way `docs.names.vocab.<name>` maps a pattern to a list. A
language is lower case letters, digits, `_`, `+`, and `-`, so `c++` works and a dot never splits a key. `check` must be
a non-empty argv, and `timeout` must parse. The keys go in the `docgen:keys` block of `defaults.toml`, so the generated
key table lists them. A language with no table is skipped: the proposal's non-goal is inference, and `bash` and `sh` are
separate tables.

```mermaid
sequenceDiagram
  participant C as check.Docs (not fast)
  participant S as Scan.CheckFences
  participant P as worker pool (NumCPU)
  participant R as docs.RunArgvInput
  C->>S: CheckFences(ctx, cfg, opts)
  S->>S: collect fences from non-decision docs:<br/>configured language, no marker
  S->>S: dedupe by language and body
  par each unique sample
    S->>P: job
    P->>R: argv, stdin = body, timeout
    R-->>P: ok, or ArgvError
  end
  alt the command never started
    S-->>C: one finding for the language, at good-vibes.toml
  else a sample failed or timed out
    S-->>C: one finding per "line N:" stderr line,<br/>or one on the opening fence
  end
```

`Scan.CheckFences` lives in a new `internal/docs/fences.go`. It runs each unique sample once, with up to `NumCPU` at a
time, and reports findings in doc order. Two fences with the same language and body share one run. A command that cannot
start, such as a missing binary, gives one finding for that language and stops its runs, like a failed vocab list. A
timeout fails the one sample, since one sample can hang a parser.

The runner gains stdin and a typed error, and keeps its text:

```go
func RunArgvInput(ctx context.Context, dir string, argv []string, stdin string, timeout time.Duration) (string, error)

type ArgvError struct {
    Reason  string // "failed: exit status 1", "timed out after 60s"
    Stderr  string // the tail RunArgv already keeps
    Started bool   // false when the process never ran
}
```

`RunArgv` calls `RunArgvInput` with empty stdin. `ArgvError.Error()` renders exactly what `RunArgv` returns today, so
generated and vocab messages do not change. The fence check reads `Stderr` with `errors.As`. Each stderr line that
matches `^line (\d+): (.+)$` becomes a finding at `BodyLine + fence.Line + N - 1`, the file line of sample line N. A
failure with no such line gives one finding on the opening fence with the stderr tail. Line numbers past the sample end
clamp to the closing fence.

The rule is `fences-<lang>`, at the doc's lint level. It runs in `check` after the `--fast` return, beside the vocab
rule, and on demand with `good-vibes docs fences`, which treats every doc as changed and exits non-zero on errors, as
`docs names` does. ADRs are skipped by doc type `decision`, with no config, because the proposal rules them out.

### This repo's checks

Both checks are `tools/docgen` subcommands, so good-vibes itself stays language-agnostic and `go run` builds them from
the worktree's source.

**`docgen sample toml`** calls a new `config.LoadLayer(data []byte, label string) (Config, error)`: the embedded
defaults plus one layer, the sample, through the same merge, allow-list, decode, and `Validate` as `Load`. It reads no
user file, project file, or env, so a sample passes or fails the same way on every machine. A one-table snippet is a
valid layer. A TOML syntax error carries go-toml's row, printed as `line N:`. Unknown keys and validation errors carry
no position and print as one reason.

**`docgen sample sh`** checks only lines whose first word, after any `NAME=value` words, is `good-vibes`. Other lines
pass untouched.

```mermaid
flowchart TD
  L[line] --> J[join trailing backslash lines]
  J --> W[split shell words: quotes, escapes]
  W --> STOP[stop at an unquoted comment, pipe,<br/>ampersand, semicolon, or redirect]
  STOP --> FIRST{first command word is good-vibes?}
  FIRST -->|no| PASS[pass]
  FIRST -->|yes| FIND[root.Find args]
  FIND --> PH[swap placeholders:<br/>positional to x, flag value by type]
  PH --> PF[cmd.ParseFlags]
  PF --> VA[ValidateArgs, ValidateRequiredFlags,<br/>ValidateFlagGroups]
  VA --> DEP{deprecated command or flag?}
  DEP -->|yes| FAIL[line N: reason]
  DEP -->|no| PASS
  PF -->|error| FAIL
  VA -->|error| FAIL
```

`root.Find` and `ParseFlags` never call `PreRunE` or `RunE`, so nothing runs. A placeholder flag value becomes a value
of the flag's type (`1` for `int`, `1s` for `duration`, `x` for strings and slices), so `--teams <n>` parses. A pipe
ends the command, so `--per task|phase|squash` checks `--per task`. The command prints `line N: <cobra error>` per bad
line and exits 1.

### Samples from Go Example tests

```mermaid
sequenceDiagram
  participant G as docs generate / check
  participant D as docgen example
  participant P as go/parser, go/doc
  G->>D: example ./internal/markdown ExampleCodeSpans
  D->>P: parse the package's _test.go files
  P-->>D: doc.Example: Code, Comments, Output
  alt not found, or no Output comment
    D-->>G: error, region not written
  else
    D-->>G: go fence with the body, then an Output text fence
  end
```

`docgen example <dir> <ExampleName>` parses the `_test.go` files in `dir`, finds the example with `go/doc.Examples`, and
prints its body with `go/printer` (comments kept, braces and one indent level removed) in a `go` fence, then `Output:`
and the expected output in a `text` fence. An example with no `// Output:` comment is an error: `go test` compiles it
but never runs it, so it proves less than the doc would claim.

The first one is `ExampleCodeSpans` in a new `internal/markdown/example_test.go`. It feeds a short body with a fenced
block, an HTML comment, and a span that wraps across lines, and prints the spans the name rule reads. It is spliced into
`docs/concepts/living-docs.md` under `## Names in code spans` as the `example-code-spans` region, where it shows readers
exactly what the rule sees. `go test ./internal/markdown` runs it, and the `docs-generated` final check fails when the
doc drifts from it.

### Code layout

- `internal/markdown`: `Fences`, `UncheckedMarker`, the shared `fenceLine`, and `ExampleCodeSpans`.
- `internal/docs`: `Doc.BodyLine`; `fence-marker` in `lintDoc`; `fences.go` with `Scan.CheckFences`; `argv.go` with
  `RunArgvInput` and `ArgvError`.
- `internal/config`: `DocsConfig.Fences map[string]FenceCheck` with `check` and `timeout`, validation, `LoadLayer`, and
  rows in the `docgen:keys` block.
- `internal/check`: call `CheckFences` after the vocab rule.
- `internal/cli/docs_cmds.go`: `docs fences`.
- `tools/docgen`: `sample toml`, `sample sh`, `example`.

### Rejected

- **One run per language with every sample.** Faster, but it needs a framing protocol, so `jq .`, `taplo check -`, or
  `shellcheck -` could not be a check as they are. Dedupe, the parallel pool, and Go's cached `go run` binaries keep
  per-sample runs cheap.
- **The opt-out in the info string**, such as ```` ```toml unchecked ````. It shows in the source of every renderer that
  prints info strings, and a reason with spaces does not fit.
- **Fence checks in lint or pre-commit.** The repo's checks compile Go. The proposal and the generated-docs ADR keep
  commands out of lint.
- **TOML and shell checks inside good-vibes.** They only help this repo's own language and CLI. The argv seam keeps them
  in the project, the way `docgen` already owns the vocabularies.
- **Executing the CLI with stubbed `RunE`.** `Execute` runs persistent pre-run hooks that load config and touch the
  tree. `Find` plus `ParseFlags` reaches the same flag and argument errors with nothing run.
- **Loading a TOML sample with `config.Load` in a temp dir.** The user's own config and env would leak into the result.

## Verification

- `go test ./...` and `golangci-lint run ./...` pass.
- `markdown.Fences`: a four-backtick fence holding a three-backtick one is one fence; a tilde fence ignores backtick
  lines; an unclosed fence runs to the end; list-item fences lose their indent; a tab- or 5-space-indented fence is
  skipped; fences inside a generated region come back with `Generated` set; info `TOML title="x"` gives `toml` and the
  whole info string; a marker above a blank line then a fence attaches; a marker above prose is stray.
- `Doc.BodyLine`: a doc with a 5-line front matter block reports a `names-path` and a `names-<vocab>` finding at the
  span's file line, and a doc without front matter keeps its old numbers.
- `fence-marker`: a marker with no reason and a stray marker fail a changed doc and warn on an untouched one; the rule
  runs under `check --fast` and in `docs lint`.
- Config: `docs.fences.toml.check` loads; an empty `check`, a bad `timeout`, and a language with a dot or upper case are
  rejected at load; `config show --origin` lists the keys; the generated key table has the two rows.
- Runner: `RunArgv` error text is byte-for-byte unchanged for a failure, a timeout, and a stop, so generated and vocab
  tests pass unedited; stdin reaches the command; `Started` is false for a missing binary.
- Fence check with a fake check script: a passing sample gives nothing; `line 2: bad` on a fence at body line 10 with a
  5-line front matter block names the right file line; a failure with no `line` prefix gives one finding on the opening
  fence; a missing binary gives one finding at `good-vibes.toml` and no per-sample findings; a timeout fails one sample;
  identical samples run once (counted by the script); an unconfigured language, a marked fence, a fence in an ADR, and a
  fence in a generated region never run.
- `check --fast` runs `fence-marker` and not `fences-*`; full `check` runs both; `good-vibes docs fences` fails on an
  untouched doc's failing sample.
- `docgen sample toml`: a one-table `[implement.effort]` snippet passes; an unknown key, a wrong type, and a bad
  `review_cadence` fail with the key named; a syntax error prints `line N:`; `GOOD_VIBES_*` env set in the test does not
  change the result.
- `docgen sample sh`: `good-vibes commit <slug> --merge`, `good-vibes implement x --teams <n>`, `good-vibes --version`,
  a `# comment` tail, a `> file` redirect, a `\` continuation, and `git tag -d v1` pass; an unknown command, an unknown
  flag, a missing required flag, too many arguments, and a deprecated flag fail with `line N:`; no command's `RunE` is
  called (a test command that panics in `RunE` proves it).
- `docgen example`: prints the body and output of a known example; fails on an unknown name and on an example with no
  `// Output:`; `docs generate --check example-code-spans` passes, and editing the example without regenerating fails
  it.
- This repo: after the last phase, `good-vibes docs fences` and full `good-vibes check` are clean, and renaming a flag
  in a scratch branch makes `docs fences` fail on each `sh` fence that uses it.

## Risks

- **Shared files with sibling changes.** `doc-principles` adds per-type fence-language budgets and a
  should-be-generated-table lint, and `doc-coverage` adds a front matter field and an impact command. All three touch
  `internal/docs/lint.go`, `internal/config/config.go` and `defaults.toml`, `docs/reference/config.md`,
  `docs/reference/commands.md`, `docs/concepts/living-docs.md`, the `docs` skill and its golden file, `GLOSSARY.md`, and
  `good-vibes.toml`. `doc-principles` depends on this change and builds its fence-language budget on `markdown.Fences`,
  so a change to the `Fence` fields or to `fenceLine` breaks that rule too; the `Fences` tests are the contract. Its
  budget should skip `Generated` fences, or the `go` fence in the `example-code-spans` region could break a concept
  doc's budget.
- **Slow full check.** One process per unique sample, about 70 in this repo. Go 1.24 and later cache `go run` binaries,
  and the pool runs `NumCPU` at a time, so this should add seconds. If it does not, `docgen` can be built once per
  check, the follow-up the generated-docs ADR already names.
- **A check with side effects.** The project owns the argv and good-vibes cannot sandbox it. The docs and skill say a
  fence check must parse, not run. This repo's `sh` check never calls `RunE`, and its test proves it.
- **Markers become a habit.** An agent may mark a failing sample instead of fixing it. The reason is required, and the
  marker shows up in diffs and review. The last phase is the calibration: if many fences need markers, the checks are
  too strict.
- **The TOML layer differs from a real load.** A sample checked over defaults alone may pass while the same table fails
  next to other project settings, or the reverse. That is the right call for a doc sample, which shows one table on its
  own.
- **Placeholder guessing.** A placeholder swapped to `x` can pass a flag whose real values are an enum, and `Find` stops
  at the first non-command word, so `good-vibes docs nonsense` may read as `docs` with an argument. `ValidateArgs`
  catches that for commands that take no arguments; the rest is accepted, as in the vocab rule's prefix risk.
- **Name findings move.** Switching `names-*` to file lines changes the line in every name finding. Anything that
  matched old line numbers, such as a test fixture or a note in a handoff, sees a new number. The fixed number is the
  one an editor opens, so this is the fix, not a regression.
- **Stale installed binary.** A `good-vibes` older than this change rejects `[docs.fences]` at config load. The repo's
  checks run `go run ./cmd/good-vibes`, as for `docs.names`.

## TODO

Effort: medium (adds a command-backed check seam that mirrors the vocab seam, a CommonMark-correct fence reader shared
with generated regions, and three generators that need care to parse a CLI and a config without side effects)

### Phase 1: Read fences and the unchecked marker

- [x] Add `Doc.BodyLine` and switch the `names-path` and `names-<vocab>` findings to file lines, with a test on a doc
      that has front matter
- [x] Add `markdown.Fences` with the shared `fenceLine` and the `fence-marker` lint rule for a `good-vibes:unchecked`
      marker with no reason or no fence below it; describe the marker in `docs/concepts/living-docs.md` and the `docs`
      skill in `.agents/skills` and `internal/templates/files/skills`, and refresh the skill golden file

### Phase 2: Check fences with configured commands

- [x] Add `RunArgvInput` and `ArgvError` with unchanged error text, `docs.fences.<lang>` config with validation and
      `docgen:keys` rows, and `Scan.CheckFences` with dedupe, the worker pool, and `line N:` mapping, called from
      `check.Docs` outside fast mode; update `docs/reference/config.md`, `docs/concepts/living-docs.md`, and the `docs`
      skill copies, and add **Fence check** to `GLOSSARY.md`
- [x] Add `good-vibes docs fences`, which checks every doc as changed and exits non-zero on errors; regenerate the
      command tables and describe it in `docs/reference/commands.md`

### Phase 3: Check this repo's TOML and shell samples

- [x] Add `config.LoadLayer` and `docgen sample toml`, which loads stdin as one layer over the embedded defaults and
      prints `line N:` for syntax errors
- [x] Add `docgen sample sh`, which splits each `good-vibes` line into shell words, swaps placeholders for typed values,
      and parses it against `cli.New(cli.App{})` with `Find`, `ParseFlags`, and the validators, never calling `RunE`

### Phase 4: Pull samples from Go Example tests

Effort: easy (one generator over `go/doc` and one small example, following the existing docgen and region pattern)

- [x] Add `docgen example <dir> <ExampleName>` and `ExampleCodeSpans` in `internal/markdown/example_test.go`, splice it
      into `docs/concepts/living-docs.md` as the `example-code-spans` region with its `[docs.generated]` table, add
      `internal/**/example_test.go` to the `docs-generated` final check paths, and describe test-sourced regions in the
      same doc

### Phase 5: Turn it on for this repo

Effort: easy (declares two tables and a verify check, then works through the findings one fence at a time)

- [x] Declare `[docs.fences.toml]` and `[docs.fences.sh]` and a `docs-fences` final verify check in `good-vibes.toml`,
      then fix every sample `good-vibes docs fences` reports, or mark it `good-vibes:unchecked` with a reason when it is
      wrong or foreign on purpose

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
