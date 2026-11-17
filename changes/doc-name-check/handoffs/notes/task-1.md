# Task 1 notes

## Done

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

- Seven existing docs warn under `names-path` (`.github/workflows/*.yml`, `.git/hooks`, `docs/guides/index.md`, and
  `docs/decisions/rate-limit-api.md` examples). They do not fail `check` because those docs are untouched; phase 3 must
  rewrite or fence them, or add a path ignore.
- An explicit `docs.names.path_ignore` replaces the default rather than adding to it, the same way every config list
  works. The default only applies when the list is empty.

## Next-phase notes

- `lintNames` in `internal/docs/names.go` is the place to add the vocabulary pass. Reuse `markdown.CodeSpans` and the
  `docs.names.exclude` filtering there.
- `LintOptions` gained `ChangeDir`, which `check.Docs`, `docs lint`, and `docs names` should keep passing so the default
  path ignores follow `change.dir`.
- The path rule lives in lint on purpose; the vocab rule belongs in `check` outside `--fast` and in `docs names`.
- The docs skill now tells writers that a backticked path is a promise, and that examples belong in fences.
