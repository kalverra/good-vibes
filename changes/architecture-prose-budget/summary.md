---
slug: architecture-prose-budget
run: 20261209-163623-architecture-prose-budget
outcome: done
generated: 2026-12-09T16:58:29Z
---

# Run summary: architecture-prose-budget

## Outcome

- Status: done
- Branch: architecture-prose-budget
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)
- Final verdict: docs:claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 3 of 3
- Phases: 2
- Checkpoints: 4
- Duration: 17m8s
- Cost: $1.12
- Fresh input tokens: 364341
- Cache read tokens: 13593344
- Cache write tokens: 156942
- Output tokens: 86675

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-sonnet-5-5 | 1501576 | $0.84 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 12699726 | $0.28 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 8m25s | 49% |
| Worker commands | 5m12s | 30% |
| Worker other | 1m28s | 9% |
| Gate checks | 31s | 3% |
| Review | 50s | 5% |
| Other | 43s | 4% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `good-vibes verify test-runs` | other | 1 | 1m19s |
| `good-vibes verify test` | other | 3 | 1m14s |
| `go test -short ./...` | test | 4 | 1m11s |
| `good-vibes verify lint` | other | 3 | 39s |
| `go run ./cmd/good-vibes docs generate --check` | other | 2 | 6s |

Duplicate work:

- `go test -short ./...`: 4 runs, 1m11s; the gate ran `test` 1 time, 28s.
- `go run ./cmd/good-vibes docs generate --check`: 2 runs, 6s; the gate ran `docs-generated` 2 times, 9s.
- `go run ./cmd/good-vibes fix --no-checks`: 2 runs, 6s; the gate ran `gv-fix` 4 times, 12s.
- `go run ./cmd/good-vibes docs lint`: 4 runs, 2s; the gate ran `docs` 1 time, 0s.
## Phases

### Phase 1: Count visible prose per heading and cap total words

Tasks:

- [x] Add `markdown.ProseSections` beside `visibleLines`, counting visible lines and words under each heading of any level and excluding headings, fences, HTML comments, generated regions, and indented code. Move the high-level `prose` lint to it so `max_prose_lines` applies per heading, and delete `ProseLines` if nothing else calls it. Update the `prose` entry in `docs.LintRules` and the high-level text in `internal/docs/docgen.go`. Table tests cover the counter, and lint tests cover findings moving from `##` to per-heading.
- [x] Add `max_prose_words` to `config.HighLevelDoc` with negative-value validation, and report one `prose` finding when a doc's total visible words exceed it. Add the key to every live high-level table and the commented example in `defaults.toml` (architecture 700, glossary and readme 0), plus its `docgen:keys` row, and reword the `max_prose_lines` row. Tests cover the 700/701 boundary, `0` off, and the validation error.

Phase totals: 2 checkpoints, 10m5s, $0.18, 9304994 input / 48450 output / 9093442 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `markdown.ProseSections` beside `visibleLines`, counting visible lines and words…

- Added `markdown.ProseSection` and `markdown.ProseSections` beside `visibleLines`. They reuse the visible-text filter
  (fences, HTML comments, generated regions, indented code) and split at every heading of any level, keeping heading
  lines out of the line and word counts. Text before the first heading becomes a section with an empty heading.
- Moved the high-level `prose` lint to `ProseSections`, so `max_prose_lines` applies to each heading's own prose. The
  unnamed leading section reports as `text before the first heading`.
- Deleted `markdown.ProseLines`, which had no other caller, and its test.
- Updated the `prose` description in `docs.LintRules`, the high-level text in `internal/docs/docgen.go`, and the
  `config.HighLevelDoc.MaxProseLines` comment, then regenerated `docs/reference/doc-front-matter.md`.
- Added table tests for the counter (levels 1-4, fences, multi-line and inline comments, generated regions, indented
  code, leading text, empty doc) and lint tests for a subsection over the cap, a `##` whose subsections each fit, and
  the leading-text name.

### Task 2: Add `max_prose_words` to `config.HighLevelDoc` with negative-value validation, and…

- Added `MaxProseWords` to `config.HighLevelDoc` with a doc comment, and `validateHighLevelDocs` now rejects a negative
  value as `docs.high_level.<name>.max_prose_words must not be negative`.
- The high-level lint pass sums `ProseSection.Words` from one `ProseSections` call and adds one `prose` finding,
  `doc has N prose words, max M`, when the total exceeds the cap. `0` turns it off.
- Added `max_prose_words` to every live high-level table (architecture 700, glossary and readme 0) and the commented
  example, added its `docgen:keys` row, reworded the `max_prose_lines` row, and described both caps in the comment above
  the tables and the high-level config text.
- Updated the `prose` entry in `docs.LintRules`, the high-level text in `internal/docs/docgen.go`, and
  `docs/concepts/living-docs.md`, then regenerated `docs/reference/config.md` and `docs/reference/doc-front-matter.md`.
- Tests: 701 words reports both numbers, 700 passes, and `0` is off; config load reads the key and rejects a negative
  value; defaults assert architecture 700 and glossary and readme 0.

### Phase 2: Lower the architecture defaults

Tasks:

- [x] Set the embedded architecture default to `max_prose_lines = 12` and `max_prose_words = 700` in the live table and the commented example, with a comment saying the doc is a map. Add the two caps to the guidance comment at the top of `internal/templates/files/architecture.md`. Add a test that a freshly initialized repo's architecture doc passes `docs lint` with no `prose` finding. Run `good-vibes fix` so the generated references pick up the new defaults, and confirm this repo's `ARCHITECTURE.md` passes.

Phase totals: 2 checkpoints, 5m15s, $0.90, 3287849 input / 22670 output / 3032874 cache read / 156942 cache write tokens

Checkpoints: task-3, final Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Set the embedded architecture default to `max_prose_lines = 12` and…

- Set the live `[docs.high_level.architecture]` table to `max_prose_lines = 12` and `max_prose_words = 700`, with a
  comment saying the doc is a map, not an essay. The commented example now matches at 12.
- Added both caps to the guidance comment at the top of `internal/templates/files/architecture.md`, including the
  "raise the caps in config only with a reason" line.
- Added `TestArchitectureTemplateFitsTheEmbeddedProseCaps`: it renders the architecture template, writes it to a temp
  project, loads the embedded defaults, lints the doc as changed, and asserts no `prose` finding. `TestLoadDefaults` now
  asserts 12 lines and 700 words.
- Ran `good-vibes fix --no-checks`, which regenerated `docs/reference/config.md` and
  `docs/reference/doc-front-matter.md`; the architecture example now shows 12 and 700.
- `good-vibes docs lint` reports 0 errors, and `go test -short ./...` passes.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask

## Docs checked

- docs/concepts/configuration.md — still true: it covers config layers, env names, and profiles. The fix only rewords a comment in `defaults.toml` that renders into the config reference; the concept doc names no high-level cap and is not affected. (docs:claude@claude-sonnet-5-5)
- docs/concepts/living-docs.md — updated
- docs/guides/markdown.md — still true: it covers the rumdl rules, how to run the linter, and where linting runs. The diff swaps `markdown.ProseLines` for `markdown.ProseSections`, which are lint-rule counters, not rumdl behavior, and the guide never mentions either one. (docs:claude@claude-sonnet-5-5)
