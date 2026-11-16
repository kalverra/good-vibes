# Phase 2: Phase 2: Generate this repo's reference tables

## Done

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

## Deviations

### Task 3

- `docgen commands --group` takes a doc-table name, not a raw cobra group id. The Changes table covers both the Change
  flow and Orchestrated runs groups, the Git hooks table selects `hooks` by name because it shares the Setup CLI group,
  and Setup excludes `hooks` so it is listed once. The design prose now says this.
- The key-table rows for keys without an uncommented default line live in a fenced comment block in `defaults.toml`, as
  the design asks. Concrete keys are scraped from the file itself, so their defaults cannot drift; the block holds the
  wildcard and commented-only rows.
- Command rows are alphabetical, because that is how cobra orders commands and flags, and flags use generic
  placeholders such as `[--site <name>]`. The choices and required flags that this drops moved to the prose.
- The `docs-generated` check runs `go run ./cmd/good-vibes docs generate --check`, not bare `good-vibes`, so it checks the
  worktree's source. The installed binary was older than phase 1 and could not parse `[docs.generated]`, so the run's
  per-turn `docs` check would also have failed on the new project config. I rebuilt and installed the local binary into
  the Go bin folders the run's saved `PATH` uses; that is an environment fix, not a repo change.

## Open issues

### Task 3

- This run's saved `final_verify` was captured before the check existed, so it still holds only `race`. The new
  `docs-generated` check is in `good-vibes.toml` for the next run or a resume that reloads the gate, but this run's final
  gate will not execute it. `good-vibes docs generate --check` and the full `good-vibes check` were run by hand and are
  clean.
- Five regions mean five `go run ./tools/docgen` invocations per full `check` or `docs generate`. The Go build cache makes
  the later ones cheap, but the first is a CLI compile. The final gate accepts that trade; `--fast` still skips the rule.
- `config-keys` reads `internal/config/defaults.toml` relative to the project root, which is where a generator runs. A
  script that starts it from another directory fails with the read error rather than a wrong table.

## Next-phase notes

### Task 3

- This is the last task of the change. Before closing, run `good-vibes docs generate` followed by
  `git diff --exit-code docs/`; with the regions registered, that diff is the proof the tables are current.
- Read the regenerated `commands.md` and `config.md` against the pre-change versions once more for facts that did not
  move to prose. The notable removals are the `implement.verify` and `implement.final.verify` "table" rows, which the new
  sentence under the key table replaces.
- If a future change adds a config field, add its comment (or a `docgen:keys` row) in `defaults.toml`; otherwise
  `docs generate --check` fails. If it adds or renames a command, regenerate the command tables. A renamed region needs
  its `[docs.generated]` table renamed with it.

## Files touched

- `docs/reference/commands.md`
- `docs/reference/config.md`
- `good-vibes.toml`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `tools/docgen/main.go`
- `tools/docgen/main_test.go`

## Run log

- Mode: 
- Checkpoints: task-3
- Verify: verify passed: lint reused, test 38.5s, docs reused; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
