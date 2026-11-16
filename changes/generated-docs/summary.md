---
slug: generated-docs
run: 20261116-220204-generated-docs
outcome: done
generated: 2026-11-16T22:37:58Z
---

# Run summary: generated-docs

## Outcome

- Status: done
- Branch: generated-docs
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 3 of 3
- Phases: 2
- Checkpoints: 4
- Duration: 28m7s
- Cost: $0.59
- Fresh input tokens: 590755
- Cache read tokens: 32392406
- Cache write tokens: 0
- Output tokens: 178306

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 33161467 | $0.59 |

## Phases

### Phase 1: Add generated regions to good-vibes

Tasks:

- [x] Add `docs.generated.<name>` with `run` and `timeout` to config, defaults, and the key allow-list, and add the `internal/docs/generated` package with find, render, compare, and write; update `docs/reference/config.md`
- [x] Add `good-vibes docs generate [name...] [--check]` and the `generated` rule in `check` outside fast mode; update `docs/reference/commands.md`, `docs/concepts/living-docs.md`, and the `docs` skill in `internal/templates/files/skills` and `.agents/skills`

Phase totals: 2 checkpoints, 13m7s, $0.25, 10538674 input / 84312 output / 10236326 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `docs.generated.<name>` with `run` and `timeout` to config, defaults, and the key allow-list, and add the `internal/docs/generated` package with find, render, compare, and write; update `docs/reference/config.md`

- Added `docs.generated.<name>` with `run` and `timeout` to `DocsConfig`, plus `config.Generated`,
  `Generated.TimeoutDuration()` (default `60s`), `DocsConfig.GeneratedNames()`, and load-time validation for the name
  pattern, empty argv entries, and the timeout. The key allow-list picks up `docs.generated.*.run` and
  `docs.generated.*.timeout` from the struct tags, so it needed no hand edit.
- Added a commented `[docs.generated.<name>]` example to `internal/config/defaults.toml`.
- Added `internal/docs/generated` with `Region`, `Problem`, `Result`, `Find`, `Render`, `Compare`, `Normalize`, and
  `Write`: marker scanning, one run per distinct argv, per-run timeout with a stderr tail, normalized comparison, and
  in-place body replacement that leaves every byte outside the markers alone.
- Added tests for config load and validation, every marker problem, the unused-generator warning, shared and distinct
  argv, failure and timeout output, normalization, write fidelity, CRLF, and stale snapshots.
- Documented the two keys and a `## Generated doc regions` section in `docs/reference/config.md`.

### Task 2: Add `good-vibes docs generate [name...] [--check]` and the `generated` rule in `check` outside fast mode; update `docs/reference/commands.md`, `docs/concepts/living-docs.md`, and the `docs` skill in `internal/templates/files/skills` and `.agents/skills`

- Added `good-vibes docs generate [name...] [--check]` in `internal/cli/docs_cmds.go`. With no names it runs every
  region; names select `docs.generated` tables; an unknown name fails and lists the configured ones. Write mode rewrites
  stale regions and prints each changed path. `--check` compares without writing and exits `1` on drift.
- Added the `generated` rule to `check.Docs` after the `--fast` return, so the full `check` reports marker problems,
  unused-generator warnings, failed generators, and out-of-date regions. `--fast` still skips it.
- A generator failure or broken marker makes `docs generate` exit `1`, but other stale regions are still written. Marker
  problems are reported before rendering, so one broken region does not stop the rest.
- Updated `docs/reference/commands.md` (command row, `check` rule, `--fast`, exit codes), `docs/concepts/living-docs.md`
  (generated regions), `docs/reference/config.md` (command cross-reference), and `docs/guides/git-hooks.md` (`--fast` and
  pre-push wording).
- Updated the `docs` skill in both `.agents/skills/docs` and `internal/templates/files/skills/docs`, plus its template
  golden. Added CLI tests for drift, write, name selection, and unknown names, and a check test for full versus fast.

### Phase 2: Generate this repo's reference tables

Tasks:

- [x] Add `tools/docgen` with `commands --group` and `config-keys`, export `config.Keys()`, mark the command tables in `docs/reference/commands.md` and the key table in `docs/reference/config.md` as regions, register them in `good-vibes.toml` with a `docs-generated` final verify check, run `good-vibes docs generate`, and move any detail the tables lose into prose

Phase totals: 2 checkpoints, 14m59s, $0.33, 22444487 input / 93994 output / 22156080 cache read / 0 cache write tokens

Checkpoints: task-3, final Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add `tools/docgen` with `commands --group` and `config-keys`, export `config.Keys()`, mark the command tables in `docs/reference/commands.md` and the key table in `docs/reference/config.md` as regions, register them in `good-vibes.toml` with a `docs-generated` final verify check, run `good-vibes docs generate`, and move any detail the tables lose into prose

- Added `tools/docgen` with two generators: `commands --group <table>` walks `cli.New(cli.App{})` and prints a
  command/description table for the Setup, Changes, Docs, or Git hooks table, and `config-keys` prints the full config
  key table. It also has focused tests for comment scraping, wildcard coverage, missing and unused rows, and the command
  tables.
- Exported `config.Keys()` from the config allow-list. `config-keys` renders one row per schema key in schema order;
  concrete keys take their default and the comment above them from `internal/config/defaults.toml`, and keys with no
  uncommented line come from a `# docgen:keys-begin` block at the end of that file. The generator fails when a schema key
  has no row or a block row covers no key, so a new setting cannot quietly disappear from the docs.
- Marked the four command tables in `docs/reference/commands.md` and the key table in `docs/reference/config.md` as
  generated regions, registered them under `[docs.generated]` in `good-vibes.toml`, and added a `docs-generated` check
  to `[implement.final.verify]`.
- Ran `good-vibes docs generate` and moved the detail the terser tables lost into prose: what `init` writes, `--site`
  values, the accept front matter, `docs lint` coverage, `docs index` output, the required `--id` of `docs template`, and
  the hook managers and no-argument behavior. Added a sentence about the two gate tables under the key table.
- Added a few comments to `internal/config/defaults.toml` that the key table now uses, and corrected the
  `implement.final.reviewers` comment to say that an empty list falls back to the run's reviewers rather than turning the
  final review off.

## Final gate

- Rounds used: 2; verify failures: 0
- Final verify: passed
- Open issues: none
