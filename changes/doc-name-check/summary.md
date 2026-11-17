---
slug: doc-name-check
run: 20261117-005329-doc-name-check
outcome: done
generated: 2026-11-17T01:49:49Z
---

# Run summary: doc-name-check

## Outcome

- Status: done
- Branch: doc-name-check
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 3 of 3
- Phases: 3
- Checkpoints: 4
- Duration: 27m18s
- Cost: $0.48
- Fresh input tokens: 787530
- Cache read tokens: 19070360
- Cache write tokens: 0
- Output tokens: 110910

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 19968800 | $0.48 |

## Phases

### Phase 1: Check paths in code spans

Tasks:

- [x] Add `markdown.CodeSpans`, the `names-path` lint rule, `docs.names.exclude`, and `docs.names.path_ignore`; update `docs/reference/config.md`, `docs/concepts/living-docs.md`, and the `docs` skill in `internal/templates/files/skills` and `.agents/skills`

Phase totals: 1 checkpoints, 9m58s, $0.21, 8171803 input / 36300 output / 7785952 cache read / 0 cache write tokens

Checkpoints: task-1 Review fixes: 0 Integration checks: 0

#### Done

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

### Phase 2: Check names against project vocabularies

Tasks:

- [x] Add `docs.names.vocab.<name>` config, the vocab rule in `check` outside fast mode, and `good-vibes docs names`, sharing the argv runner from `generated-docs`; update `docs/reference/config.md` and `docs/reference/commands.md`

Phase totals: 1 checkpoints, 8m15s, $0.16, 8857718 input / 48448 output / 8706312 cache read / 0 cache write tokens

Checkpoints: task-2 Review fixes: 0 Integration checks: 0

#### Done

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

### Phase 3: Turn it on for this repo

Tasks:

- [x] Add `docgen names commands|flags|config-keys`, declare the vocabs and a final verify check in `good-vibes.toml`, and fix every path and name finding across `docs/`

Phase totals: 2 checkpoints, 9m4s, $0.12, 2828369 input / 26162 output / 2578096 cache read / 0 cache write tokens

Checkpoints: task-3, final Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add `docgen names commands|flags|config-keys`, declare the vocabs and a final verify check in `good-vibes.toml`, and fix every path and name finding across `docs/`

- Added `docgen names commands|flags|config-keys`. Commands are visible command paths without the `good-vibes ` prefix,
  including parents, `help`, and cobra's completion tree. Flags come from every local and persistent flag, including
  `--help` and completion's flags. Config keys come from `config.Keys()`. Tests cover all three lists and bad arguments.
- Declared `commands`, `flags`, and `config-keys` under `[docs.names.vocab]` in `good-vibes.toml`, with a `docs-names`
  final verify check that runs `go run ./cmd/good-vibes docs names`.
- Made `prefix` matching accept a key's own prefix path, so a doc may name a table such as `implement.verify` or
  `implement.profiles.<name>.*` while the list holds leaves. Updated the reference doc and the defaults comment.
- Fixed every finding from `docs names` and `docs lint`: stale `good-vibes close`, `good-vibes man`, and
  `good-vibes version 0.3.0` mentions; removed code spans around another tool's flags, generated file names, and the
  removed `implement.mode` family.
- Added repo `path_ignore` globs for git internals and the user-project examples in the guides (a generated workflow, a
  site home page, ADR paths), so the path rule does not report files that only exist after `init` or on a user's
  machine.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none
