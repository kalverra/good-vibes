# Design: Check that names in docs still exist

## Context

Lint lives in `internal/docs/lint.go`. `Scan.Lint` walks parsed docs and applies `lintDoc`; `severityFor` picks `error`
for docs in `LintOptions.Changed` and `warn` for the rest. Lint runs in the pre-commit hook and the per-turn `docs`
verify check, so it must stay fast and must not run commands.

`internal/markdown` is line-based (no Markdown library). `isFence` already tracks fenced blocks, which code spans must
skip.

`generated-docs` adds `good-vibes:generated` regions, the `docs.generated` config table with argv commands, the `check`
rule that runs them outside `--fast`, and this repo's `tools/docgen`. This change reuses the argv runner, skips
generated regions (they are right by construction), and adds vocabulary subcommands to `docgen`.

```mermaid
flowchart LR
  S[Tree.Scan] --> L[Scan.Lint<br/>front matter, sections]
  S --> G[generated rule<br/>runs argv, not fast]
  CK[check.Docs] --> L
  CK --> G
```

## Approach

### Code spans

A new `markdown.CodeSpans(body string) []Span` returns inline code spans with their line numbers. It skips fenced
blocks, HTML comments, and `good-vibes:generated` regions, and handles multi-backtick spans. A span may wrap onto the
next line inside a paragraph, since the formatter reflows prose; the span keeps its first line number and the line break
becomes a space, as CommonMark specifies. Example snippets belong in fences, which are skipped; that is the rule the
docs skill states.

```go
type Span struct {
    Line int
    Text string
}
```

### Rule 1: paths (lint, no setup)

```mermaid
flowchart TD
  S[span] --> A{looks like a path?<br/>no spaces, no &lt; * { $ ~,<br/>not a URL, has / or a dot-extension}
  A -->|no| SKIP[skip]
  A -->|yes| T[strip :line or #anchor suffix]
  T --> F{first segment exists<br/>at project root?}
  F -->|no| SKIP
  F -->|yes| X{path exists?}
  X -->|yes| OK[ok]
  X -->|no| FIND[finding: path does not exist]
```

Requiring the first segment to exist at the root keeps spans like `owner/repo` or `llms.txt` out. Paths are resolved
from the project root, then from the doc's folder for relative ones like `../reference/config.md`. The rule is
`names-path` and uses the lint levels, so it runs in pre-commit with the rest of lint.

Docs also name paths that exist only at run time or only in a user's project, such as an example change folder or a run
directory. `docs.names.path_ignore` holds globs the path rule skips. Its default covers the change folder and run state,
from the configured `change.dir`, so `changes/rate-limit-api/proposal.md` in a guide is not a finding.

### Rule 2: vocabularies (check, from config)

```toml
[docs.names]
# Globs under the project root that the name rules skip. ADRs are history.
exclude = ["docs/decisions/**"]
# Path globs the path rule never checks. Empty uses the default: the change
# folder and .good-vibes/.
path_ignore = []

[docs.names.vocab.flags]
# Anchored regex. The first capture group, or the whole match, is the name to look up.
pattern = '^(--[a-z][a-z0-9-]*)'
# Argv that prints valid names, one per line.
list = ["go", "run", "./tools/docgen", "names", "flags"]
# exact: the name must be listed. prefix: a listed name must equal the name or
# start it at a word boundary (for commands with arguments).
match = "exact"
timeout = "60s"
```

Matching treats any `<...>` segment as a wildcard on both sides, so `implement.profiles.<name>.worker` in a doc matches
the same entry in the list, and `tickets.jira.fetch` matches `tickets.<system>.fetch`. Prefix matching also accepts a
name that stops at a dot boundary in a listed key, so a table such as `implement.verify` covers its leaf keys and
`implement.profiles.<name>.*` covers everything under that table.

```mermaid
sequenceDiagram
  participant C as check.Docs (not fast)
  participant V as names.Vocab
  participant R as argv runner
  C->>V: Load(cfg.Names.Vocab)
  loop each vocab
    V->>R: run list command once
    R-->>V: names (or error → one finding per vocab)
  end
  loop each doc not excluded, each span
    V->>V: first vocab whose pattern matches
    V->>V: lookup with exact/prefix + wildcards
    alt missing
      V-->>C: finding names-<vocab>, severity by lint level
    end
  end
```

A span is checked against the first vocab whose pattern matches it, in name order, so overlapping patterns stay
predictable. A list command that fails gives one finding for the vocab, not one per span.

The vocab rule runs in `check` outside `--fast`, and on demand with `good-vibes docs names`, which exits non-zero on
errors. The argv runner from `generated-docs` is shared; if it is still private to that package, this change moves it
into `internal/docs` or `internal/fsx`.

### Code layout

- `internal/markdown`: `CodeSpans`.
- `internal/docs/names.go`: path rule (called from `lintDoc`), `Vocab` loading, matching, and findings.
- `internal/config`: `docs.names.exclude`, `docs.names.vocab.<name>` with `pattern`, `list`, `match`, `timeout`; the
  allow-list; validation that `pattern` compiles and `match` is known.
- `internal/check`: call the vocab rule from `check.Docs` outside fast mode.
- `internal/cli/docs_cmds.go`: `docs names`.

### This repo

`tools/docgen names commands|flags|config-keys` prints the vocabularies from `cli.New(cli.App{})` and `config.Keys()`.
`good-vibes.toml` declares three vocabs:

| Vocab | Pattern (sketch) | Match |
|---|---|---|
| `commands` | `^good-vibes ([a-z][a-z -]*)` | prefix |
| `flags` | `^(--[a-z][a-z0-9-]*)` | exact |
| `config-keys` | `^((?:change\|docs\|flow\|harness\|herdr\|implement\|quality\|tickets)\.[a-z0-9_.<>*-]+)` | prefix |

Add `good-vibes docs names` to `[implement.final.verify]` and fix every finding the first run reports, rewriting or
deleting stale mentions. The repo's `path_ignore` also lists the user-project examples the guides name (a generated
workflow, a site home page) and git internals, because those paths exist only after `init` or on a user's machine.

The repo's `docs` verify check runs `go run ./cmd/good-vibes docs lint`, and the new final check runs `go run
./cmd/good-vibes docs names`, so both read the worktree's config schema instead of an older installed binary that does
not know the `docs.names` keys.

### Rejected

- **Guess symbols from any backticked identifier.** Without a list, every example name is a false positive.
- **Parse source code for symbols.** Language-specific, and the project's own command already knows what is public.
- **Run vocab commands in lint.** Breaks the fast, side-effect-free lint that pre-commit relies on.

## Verification

- `go test ./...` and `golangci-lint run ./...` pass.
- `CodeSpans`: skips fences, HTML comments, and generated regions; reads double-backtick spans that contain a backtick;
  joins a span that wraps across lines; reports correct line numbers.
- Path rule: a missing `internal/nope.go` is a finding; `owner/repo`, `llms.txt`, `changes/<slug>/design.md`,
  `https://x/y`, `~/.config/x`, `changes/rate-limit-api/proposal.md`, and `.good-vibes/runs/x` are skipped; `file.go:42`
  and `doc.md#heading` resolve; a relative `../x.md` resolves from the doc's folder; a changed doc fails and an
  untouched one warns.
- Vocab rule: exact and prefix matching, wildcard segments on either side, first-matching-vocab order, one finding when
  a list command fails or times out, excluded globs skipped, bad regex or unknown `match` rejected at config load.
- `check --fast` runs the path rule and not the vocab rule; full `check` runs both.
- This repo: after the last phase, `good-vibes docs names` and `good-vibes check` are clean. Renaming a flag in a
  scratch branch makes `docs names` fail on every doc that mentions it.

## Risks

- **False positives** erode trust the way stale warnings did. Mitigations: the root-segment heuristic, wildcards, the
  exclude list, and opt-in vocabs. The first run in this repo is the calibration; if it needs many excludes, tighten the
  heuristics before closing.
- **Slow full check.** One `go run` per vocab. Go's build cache makes repeats cheap; `docgen` could print all
  vocabularies in one call later if needed.
- **Prefix matching hides a bad subcommand** when the parent exists (`good-vibes docs nonsense` passes on `docs`).
  Accepted for now; args and subcommands look alike in a span.

## TODO

Effort: medium (extends lint with Markdown span parsing and a command-backed check, and needs judgment to keep false
positives low across placeholders, examples, and relative paths)

### Phase 1: Check paths in code spans

- [x] Add `markdown.CodeSpans`, the `names-path` lint rule, `docs.names.exclude`, and `docs.names.path_ignore`; update
      `docs/reference/config.md`, `docs/concepts/living-docs.md`, and the `docs` skill in
      `internal/templates/files/skills` and `.agents/skills`

### Phase 2: Check names against project vocabularies

- [x] Add `docs.names.vocab.<name>` config, the vocab rule in `check` outside fast mode, and `good-vibes docs names`,
  sharing the argv runner from `generated-docs`; update `docs/reference/config.md` and `docs/reference/commands.md`

### Phase 3: Turn it on for this repo

Effort: easy (adds three list subcommands following the existing docgen pattern, then fixes the findings the check
reports)

- [x] Add `docgen names commands|flags|config-keys`, declare the vocabs and a final verify check in `good-vibes.toml`,
  and fix every path and name finding across `docs/`

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
