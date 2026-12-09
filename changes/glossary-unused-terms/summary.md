---
slug: glossary-unused-terms
run: 20261209-182830-glossary-unused-terms
outcome: done
generated: 2026-12-09T18:55:25Z
---

# Run summary: glossary-unused-terms

## Outcome

- Status: done
- Branch: glossary-unused-terms
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)
- Final verdict: docs:claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 4 of 4
- Phases: 3
- Checkpoints: 5
- Duration: 21m37s
- Cost: $1.21
- Fresh input tokens: 500891
- Cache read tokens: 20403623
- Cache write tokens: 138290
- Output tokens: 130924

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-sonnet-5-5 | 1595937 | $0.80 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 19577791 | $0.41 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 12m9s | 56% |
| Worker commands | 3m58s | 18% |
| Worker other | 1m31s | 7% |
| Gate checks | 2m5s | 10% |
| Review | 1m2s | 5% |
| Other | 52s | 4% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `go test -short ./...` | test | 6 | 2m5s |
| `go test ./internal/templates/ ./internal/managed/ ./internal/cli/` | test | 1 | 16s |
| `go test ./internal/config/ ./internal/docs/ && go test -short ./internal/cli/ ./internal/check/` | test | 1 | 15s |
| `go run ./cmd/good-vibes check glossary-unused-terms` | other | 1 | 7s |
| `go run ./cmd/good-vibes docs names` | other | 1 | 5s |

Duplicate work:

- `go test -short ./...`: 6 runs, 2m5s; the gate ran `test` 3 times, 1m34s.
- `go run ./cmd/good-vibes docs names`: 1 run, 5s; the gate ran `docs-names` 2 times, 7s.
- `go run ./cmd/good-vibes fix --fast --no-checks`: 4 runs, 4s; the gate ran `gv-fix` 6 times, 13s.
- `go run ./cmd/good-vibes docs generate --check`: 2 runs, 3s; the gate ran `docs-generated` 1 time, 4s.
- `go run ./cmd/good-vibes docs lint`: 2 runs, 1s; the gate ran `docs` 4 times, 1s.
## Phases

### Phase 1: Add the glossary lint rules

Tasks:

- [x] Add `max_entry_words` to the high-level doc config (default 60 for the glossary, 0 elsewhere, negative rejected), its `docgen:keys` row, and the `entries-length` rule in `lintHighLevelDoc` as a warning that skips the `_Avoid:_` line. List the rule in `docs.LintRules`, regenerate the config and rule reference, and add tests for the cap, the zero value, and file-guarded docs.
- [x] Add the `entries-unused` tree-wide rule as a `Scan` method: build the use text from non-ADR, non-generated docs with generated regions, comments, and fences masked; match terms case-insensitively with hyphen-space and plural tolerance; count anchor links from any doc, ADRs included; warn once per unused term on the entries doc. List it in `docs.LintRules` and cover the matcher, link, and severity cases from Verification in tests, including the pre-trim glossary yielding the twelve cut terms.

Phase totals: 2 checkpoints, 11m36s, $0.26, 14284207 input / 76239 output / 13999290 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `max_entry_words` to the high-level doc config (default 60 for the glossary, 0…

- Added `MaxEntryWords` / `max_entry_words` to `config.HighLevelDoc`, rejected negative values in `Validate`, and set the
  default to 60 for the glossary and 0 for architecture and readme.
- Added the `entries-length` warning in `lintHighLevelDoc`: it cuts each entry at `_Avoid:_`, counts `strings.Fields`, and
  always reports at warn level so a changed glossary does not turn the finding into an error.
- Registered `entries-length` in `docs.LintRules`, regenerated `docs/reference/config.md` and
  `docs/reference/doc-front-matter.md`, and added tests for the cap, the zero off switch, file-guarded docs, and severity.

### Task 2: Add the `entries-unused` tree-wide rule as a `Scan` method: build the use text from…

- Added `Scan.lintEntriesUnused`: for every doc whose high-level config has `guard = "entries"`, it builds one use text
  from the visible prose of non-ADR, non-generated docs and matches each term case-insensitively with hyphen/space and
  plural tolerance, then counts anchor links from any doc. It warns once per unused term on the entries doc and skips
  when that doc's lint level is `off`.
- Added `markdown.VisibleText`, which reuses `visibleLines` to strip HTML comments, fenced code, generated regions, and
  indented code while keeping inline code spans.
- Registered `entries-unused` in `docs.LintRules` and regenerated `docs/reference/doc-front-matter.md`, including a
  sentence in the generated entries prose that points a code-only term at a code comment.
- Added matcher, use-text, anchor-link, severity, dedupe, file-guard, and pre-trim real-world tests. The pre-trim fixture
  is `internal/docs/testdata/glossary-pretrim/glossary.txt` plus `use.txt`, and the test asserts exactly the twelve terms
  that trim-high-level-docs cut.

### Phase 2: Teach the keep test

Tasks:

- [x] Put the keep sentence in the `AGENTS.md` block template and the design, implement, and docs skills, and the sentence plus the 60-word cap in the glossary template's guidance comment. Rewrite docs-prune step 8 to read the `entries-unused`, `entries-length`, and `prose` findings and draft a proposal that amends the doc. Run `good-vibes update` so the repo's `.agents/skills`, `AGENTS.md`, and `CLAUDE.md` copies match, and confirm `check` reports no differing managed copy.

Phase totals: 1 checkpoints, 3m33s, $0.07, 2638528 input / 19678 output / 2543960 cache read / 0 cache write tokens

Checkpoints: task-3 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Put the keep sentence in the `AGENTS.md` block template and the design, implement, and…

- Put the keep sentence in the embedded `AGENTS.md` block and in the design, implement, and docs skills.
- Added the sentence and the default 60-word cap to the docs skill's `GLOSSARY.md` rule and step 6, and to the glossary
  template's guidance comment.
- Rewrote docs-prune step 8 to read `entries-unused`, `entries-length`, and `prose` findings on high-level docs and
  draft an amending proposal from the finding counts instead of editing the doc.
- Ran `good-vibes update`, which refreshed the repo's `AGENTS.md` block and the four changed `.agents/skills/gv-*`
  copies; `.claude/skills` follows by symlink. `good-vibes check` reports no differing or missing managed copy.
- Updated `TestDocsAndDocsPruneSkills` to assert the keep sentence and the 60-word cap instead of the removed
  "internal helper or struct names" phrase.

### Phase 3: Clear this repo's unused-term warnings

Tasks:

- [x] Run `good-vibes docs lint --all`, and for each `entries-unused` warning name the term as a plain word in the living doc that covers what a person sees. Leave `GLOSSARY.md` untouched. List any term with no reader in the handoff for a later glossary change.

Phase totals: 2 checkpoints, 5m49s, $0.87, 3905390 input / 31029 output / 3665857 cache read / 138290 cache write tokens

Checkpoints: task-4, final Review fixes: 0 Integration checks: 0

#### Done

### Task 4: Run `good-vibes docs lint --all`, and for each `entries-unused` warning name the term…

- Named all eleven `entries-unused` terms as plain words in the living doc that covers the output a reader meets:
  `Unfilled section` and `Reviews checklist` in `docs/concepts/change-lifecycle.md`, `Upgrade notice` in
  `docs/guides/install.md`, `Doc budget`, `Doc verdict`, `Derived file`, and `Fence check` in
  `docs/concepts/living-docs.md`, `Base sync`, `Suggested cadence`, and `Resume plan` in
  `docs/concepts/orchestrated-runs.md`, and `Hosted dashboard` in `docs/guides/herdr.md`.
- Left `GLOSSARY.md` untouched; every term already had a reader in the docs.
- `good-vibes docs lint --all` now reports no `entries-unused` or `entries-length` warning. The only warnings left are
  the two pre-existing ones: `summary-short` on `docs/decisions/release/build-version.md` and `area-size` on the
  orchestration area.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask

## Docs checked

- docs/concepts/configuration.md — still true: it covers config layers and merge order. The change adds one key (`max_entry_words`) to the high-level doc table and changes no layer, env, or profile rule. The key is documented in `docs/reference/config.md`. (docs:claude@claude-sonnet-5-5)
- docs/concepts/living-docs.md — updated
- docs/guides/agent-access.md — still true: the fix rewords step 6 and the glossary bullet in the embedded `docs` skill. The guide covers how `guide` prints skills and how stubs install, and none of that changes. The r1 docs pass already approved it. (docs:claude@claude-sonnet-5-5)
- docs/guides/markdown.md — still true: it covers the Markdown standard, rumdl, and where linting runs. The new `markdown.VisibleText` is an internal helper for the glossary lint and changes no rule, config, or lint path this guide describes. (docs:claude@claude-sonnet-5-5)
