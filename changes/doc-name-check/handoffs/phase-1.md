# Phase 1: Phase 1: Check paths in code spans

## Done

### Task 1: Add `markdown.CodeSpans`, the `names-path` lint rule, `docs.names.exclude`, and `docs.names.path_ignore`; update `docs/reference/config.md`, `docs/concepts/living-docs.md`, and the `docs` skill in `internal/templates/files/skills` and `.agents/skills`

- Added `markdown.CodeSpans`, which returns inline code spans with their opening line and skips fenced blocks, HTML
  comments, and `good-vibes:generated` regions. It reads multi-backtick spans, joins a span that wraps inside a
  paragraph, and drops an unclosed span.
- Added the `names-path` lint rule in `internal/docs/names.go`. It strips `:line` and `#anchor` suffixes, resolves paths
  from the project root and then from the doc's folder for `./` and `../`, requires the first segment to exist at the
  root, and skips placeholders, globs, URLs, home paths, and flags.
- Added `docs.names.exclude` and `docs.names.path_ignore` to config, with doublestar validation and duplicate/blank
  checks. An empty `path_ignore` uses `<change.dir>/**` and `.good-vibes/**`.
- Wired the rule into `Scan.Lint`, so `docs lint`, pre-commit, fast `check`, and full `check` all run it with the normal
  changed/existing lint levels.
- Updated the config key table and prose in `docs/reference/config.md`, added a names section to
  `docs/concepts/living-docs.md`, and updated the docs skill in `.agents/skills` and the embedded template plus its
  golden file.

## Deviations

None.

## Open issues

### Task 1

- Seven existing docs warn under `names-path` (`.github/workflows/*.yml`, `.git/hooks`, `docs/guides/index.md`, and
  `docs/decisions/rate-limit-api.md` examples). They do not fail `check` because those docs are untouched; phase 3 must
  rewrite or fence them, or add a path ignore.
- An explicit `docs.names.path_ignore` replaces the default rather than adding to it, the same way every config list
  works. The default only applies when the list is empty.

## Next-phase notes

### Task 1

- `lintNames` in `internal/docs/names.go` is the place to add the vocabulary pass. Reuse `markdown.CodeSpans` and the
  `docs.names.exclude` filtering there.
- `LintOptions` gained `ChangeDir`, which `check.Docs`, `docs lint`, and `docs names` should keep passing so the default
  path ignores follow `change.dir`.
- The path rule lives in lint on purpose; the vocab rule belongs in `check` outside `--fast` and in `docs names`.
- The docs skill now tells writers that a backticked path is a promise, and that examples belong in fences.

## Files touched

- `.agents/skills/docs/SKILL.md`
- `docs/concepts/living-docs.md`
- `docs/reference/config.md`
- `internal/check/check.go`
- `internal/cli/docs_cmds.go`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/docs/docs_test.go`
- `internal/docs/lint.go`
- `internal/docs/names.go`
- `internal/markdown/markdown.go`
- `internal/markdown/markdown_test.go`
- `internal/templates/files/skills/docs/SKILL.md`
- `internal/templates/testdata/golden/skills/docs/SKILL.md`

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: verify passed: lint 6.5s, test 44.4s, docs reused; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
