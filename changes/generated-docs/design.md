# Design: Check generated doc regions against their generators

## Context

`DocsConfig` in `internal/config/config.go` holds `root`, `nav`, `lint`, and `types`. Config keys are validated against
an allow-list built by `allowedKeys()`, so a new table needs schema entries, including a `<name>` wildcard like
`tickets.<system>.*`. `TicketSystem.Fetch` is the existing precedent for an argv command with a timeout.

`check.Docs` scans the tree, lints, and (unless `--fast`) runs the slower checks: staleness and the `llms.txt` match.
`docs index` rewrites `llms.txt`. `init` already manages a marked block in `AGENTS.md` with `<!-- good-vibes:begin -->`
and `<!-- good-vibes:end -->`, so the repo has a marker convention.

For this repo, the CLI tree comes from `cli.New(cli.App{})` (cobra under fang). Defaults live in the embedded
`internal/config/defaults.toml`, with a comment above each key; the key list lives in the unexported `allowedKeys()`.
`commands.md` has hand-written tables per group (Setup, Change flow, ...), and `config.md` has one `## Keys` table.

```mermaid
flowchart LR
  CFG[DocsConfig: root, nav, lint, types] --> CD[check.Docs]
  CD --> L[lint]
  CD -->|not fast| S[stale + index]
  IDX[docs index] --> LL[llms.txt]
```

## Approach

### Markers and config

A region is two HTML comments on their own lines, invisible in rendered Markdown:

```markdown
<!-- good-vibes:generated commands-setup -->
| Command | What it does |
...
<!-- good-vibes:end commands-setup -->
```

The name ties the region to config:

```toml
[docs.generated.commands-setup]
# Argv, run from the project root. Stdout replaces the region body.
run = ["go", "run", "./tools/docgen", "commands", "--group", "setup"]
timeout = "60s"
```

Several regions may share a generator command with different arguments. Names match `[a-z0-9-]+`. A marker inside a
code fence or an indented code block is an example, not a region, so the docs can show the marker grammar.

### Package `internal/docs/generated`

```go
// Region is one marked span in a doc.
type Region struct {
    Name      string
    Path      string // project-relative doc path
    File      string // absolute doc path
    StartLine int
    EndLine   int
    Body      string
}

// Find returns every region in the docs tree, in path order, plus a problem for
// each broken marker, duplicate name, or region whose name has no generator.
func Find(scan docs.Scan, cfg map[string]config.Generated) ([]Region, []Problem)

// Render runs each distinct generator once and returns the expected body.
func Render(ctx context.Context, dir string, cfg map[string]config.Generated, regions []Region) ([]Result, error)

// Compare reports a problem for every region that failed or is out of date.
func Compare(results []Result) []Problem

// Write replaces region bodies in place, leaving every byte outside the markers alone.
func Write(results []Result) ([]string, error)
```

```mermaid
flowchart TD
  F[Find regions] --> P{marker problems?}
  P -->|unclosed, nested, duplicate name,<br/>name not in config| E[finding]
  P -->|ok| R[Render: run argv per region]
  R --> X{exit 0?}
  X -->|no / timeout| E2[finding: generator failed + stderr tail]
  X -->|yes| C{body == stdout?}
  C -->|yes| OK[ok]
  C -->|no| D[finding: region out of date,<br/>run good-vibes docs generate]
  C -->|generate cmd| W[Write new body]
```

Output is normalized before comparing: trailing whitespace trimmed per line and exactly one trailing newline, so editor
settings do not cause false diffs. A configured generator with no region in any doc is a warning, so a renamed region
does not silently stop being checked.

### Commands and check

- `good-vibes docs generate [name...]` runs generators and rewrites regions; with no names it does all of them. It
  prints each changed path. `--check` compares without writing and exits non-zero on drift, for CI and verify configs.
- `check.Docs` adds a `generated` rule outside `--fast`, since generators may compile code. Out-of-date regions are
  errors: unlike prose, a generated region has one right answer.
- Lint gains nothing; the rule lives in `check` and `docs generate`, because lint must stay fast and never run commands.

Generated text runs in the user's own repo with the user's own config, the same trust as `implement.verify` commands.

### This repo's generators

`tools/docgen/main.go` is a repo-only program, not part of the release build:

- `docgen commands --group <id>` walks `cli.New(cli.App{})`, keeps commands in that doc table's CLI group (or groups:
  the Changes table covers Change flow and Orchestrated runs, and the Git hooks table selects `hooks` by name), skips
  hidden ones, and prints `| \`good-vibes <use> <flag summary>\` | <Short> |` rows under the table header.
- `docgen config-keys` prints the `## Keys` table: key, default, and meaning from the comment above each key in
  `defaults.toml`. Keys with no default line (wildcards like `tickets.<system>.fetch`) come from an exported
  `config.Keys()` that wraps `allowedKeys()`, with their meaning from a small comment block in `defaults.toml`.

Generated rows are terser than some hand-written ones today. Detail that does not fit a row moves to the prose under the
table, which stays hand-written. The phase compares old and new tables and keeps any lost fact in prose.

`good-vibes.toml` registers the regions and adds a `docs-generated` check to `[implement.final.verify]` that runs
`go run ./cmd/good-vibes docs generate --check`, so the gate checks the worktree's source instead of a binary installed
earlier. The per-turn `docs` check runs only `docs lint`, which stays fast and never runs generators.

### Rejected

- **Whole-file generation.** Loses the prose that explains the tables.
- **Built-in cobra and TOML generators in good-vibes.** Only helps Go projects; the argv seam serves any stack.
- **Run generators in lint.** Lint runs in pre-commit and must stay fast and side-effect free.

## Verification

- `go test ./...` and `golangci-lint run ./...` pass.
- `generated` package: unclosed, nested, and duplicate markers each give a finding; a region whose name has no config
  gives a finding; an unused config entry warns; a failing or timed-out generator gives a finding with the stderr tail;
  `Write` leaves bytes outside markers unchanged; normalization ignores trailing spaces.
- `check`: editing a row inside a region makes `good-vibes check` fail with the region name and the fix command;
  `--fast` skips it; `docs generate` then clears it.
- This repo: `good-vibes docs generate` followed by `git diff --exit-code docs/` is clean after the last phase. Adding a
  throwaway flag to a command makes `check` fail until `docs generate` runs.
- Manually read the regenerated `commands.md` and `config.md` against the old versions and confirm no fact was lost.

## Risks

- **Slow check.** `go run` compiles; several regions sharing one binary compile once only if cached. Go's build cache
  handles repeats; if it is still slow, build `docgen` once per `check` run.
- **Generators that depend on the environment** (dates, absolute paths) cause flapping diffs. The guide says generators
  must be deterministic; the flapping shows up at once in `check`.
- **Lost nuance in tables.** Hand-written cells carry caveats. The phase moves them to prose; a reviewer compares.
- **Markers break a docs site.** HTML comments render as nothing in MkDocs and Starlight; the site guide says so.

## TODO

Effort: medium (a small mechanism, but it adds a config table, a marker grammar, a command-running check, and generators
that must reproduce today's reference tables without losing facts)

### Phase 1: Add generated regions to good-vibes

- [x] Add `docs.generated.<name>` with `run` and `timeout` to config, defaults, and the key allow-list, and add the
  `internal/docs/generated` package with find, render, compare, and write; update `docs/reference/config.md`
- [x] Add `good-vibes docs generate [name...] [--check]` and the `generated` rule in `check` outside fast mode; update
  `docs/reference/commands.md`, `docs/concepts/living-docs.md`, and the `docs` skill in
  `internal/templates/files/skills` and `.agents/skills`

### Phase 2: Generate this repo's reference tables

- [x] Add `tools/docgen` with `commands --group` and `config-keys`, export `config.Keys()`, mark the command tables in
  `docs/reference/commands.md` and the key table in `docs/reference/config.md` as regions, register them in
  `good-vibes.toml` with a `docs-generated` final verify check, run `good-vibes docs generate`, and move any detail
  the tables lose into prose

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
