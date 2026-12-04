# Phase 6: Phase 6: Generate the config, run-state, and front-matter references

## Done

### Task 10: Generate `docs/reference/config.md` whole from the embedded defaults and schema, moving its prose into the defaults file's comments and the layering narrative into `docs/concepts/living-docs.md` or a new concept link.

- `docs/reference/config.md` is now `generated: true` with one whole-body `config` region. `tools/docgen config` renders
  it from the prose block in `internal/config/defaults.toml` plus the key table from `config.Keys()`.
- The prose that used to be hand-written in the reference now lives in a marked comment block in `defaults.toml`, beside
  the settings it describes. The generator strips the comment prefix and fills the key-table placeholder from the schema
  and the existing key comments.
- `[docs.generated.config-keys]` is replaced by `[docs.generated.config]` in `good-vibes.toml`. The `config-keys` name
  vocabulary still works because it calls `docgen names config-keys`, not the generator.
- The config layering narrative moved to a new `docs/concepts/configuration.md`. The config reference links to it, and
  the new concept covers `internal/config`.
- The duplicated `## Generated doc regions` section left the config reference; `living-docs.md` already owns those rules.
  The `docs generate` help text in `internal/cli/reference.go` now links there.

### Task 11: Generate `docs/reference/run-state.md` from the run record's fields and `docs/reference/doc-front-matter.md` from the front-matter fields and lint rules, moving their prose into doc comments.

- `docs/reference/run-state.md` is `generated: true` with one `run-state` region. `docgen run-state` renders the prose
  block in `internal/orchestrate/doc.go` and builds the cursor, command, gate-check, pair, sync, forecast, and blocker
  tables from the structs' JSON tags and field doc comments.
- `docs/reference/doc-front-matter.md` is `generated: true` with one `doc-front-matter` region. `docgen
  doc-front-matter` builds the field table from `FrontMatter`, the doc-type and budget tables from the embedded
  defaults, and the lint-rule list from the new `docs.LintRules` registry.
- Added `config.Defaults()` so generators render the embedded baseline without a project or user layer, and registered
  both generators under `[docs.generated]` in `good-vibes.toml`.
- Added field doc comments where the old tables held the only description, so the generated tables keep the same facts.
- Added generator tests, a lint-registry test, a source scan that keeps `LintRules` and the code that reports findings in
  step, and a `config.Defaults` test.

## Deviations

### Task 10

- The design said the layering narrative could move into `living-docs.md` or a new concept link. I created
  `docs/concepts/configuration.md` because `living-docs.md` is close to its 250-line concept budget. The config doc
  declares `related: [configuration]`, which quiets the cross-type `covers-overlap` finding for `internal/config`.
- The design said to move the config prose into defaults comments. I also removed the `## Generated doc regions` section
  instead of moving it, because `living-docs.md` states the same rules and already links to the source. That is the
  one-home-per-fact rule, not a dropped fact; the keys stay in the generated table.
- `writeConfig` now reads `defaults.toml` once and passes the source to `renderConfig`, so the key table does not read the
  file a second time. This also lets the test render from `tools/docgen`'s working directory.

### Task 11

- The design said the run-state prose moves into doc comments on the fields. Field-level prose did, but the section
  narrative sits in a marked comment block in `internal/orchestrate/doc.go`, beside the record, as the config reference's
  prose sits in `defaults.toml`. The tables are still generated from the fields and their doc comments; this keeps the
  reference's flow without turning a long concept narrative into Go package docs.
- The long status-feed JSON example remains hand-maintained inside that prose block. It is part of the generated region,
  but no source type prints it, so a feed schema change can still drift from the example.
- `docs/reference/change-files.md` is still hand-written and still warns `hand-reference`. The task named only run-state
  and doc-front-matter.

## Open issues

### Task 10

- Fences and code spans inside a `generated: true` doc are skipped by `docs fences`, `docs names`, and the hand rules.
  The config reference's TOML samples and prose names are therefore unchecked. The key table is still checked against
  `config.Keys()`; a future generator could run the fence sample check over the prose block.
- The prose block is about 900 comment lines in `defaults.toml`, so the file is now much longer. If that hurts editing, a
  later change could move it to a sibling embedded file, but the design named defaults comments.
- The `config-keys` generator subcommand is now only used by its own tests; the vocabulary uses `docgen names
  config-keys`. A cleanup pass could simplify it.

### Task 11

- The status-feed example has no generator; see the deviation. A later pass could build it from `feed.Document` or a
  golden fixture.
- The lint registry covers fixed rule names. Dynamic families (`names-<vocab>`, `fences-<lang>`) are registered once, and
  the source-scan test skips their prefixes.
- `docs/reference/run-state.md` now lists cursor fields that the old bullet list omitted, such as `phase_review`,
  `note_asked`, `in_flight`, and `nits`. That is deliberate: the table is the saved record, not a selected view.

## Next-phase notes

### Task 10

- Phase 6 still owns the `run-state.md` and `doc-front-matter.md` generators.
- Keep the defaults prose block and the key comments in step; the `docs-generated` final check catches a stale `config`
  region, but it cannot catch prose that no longer matches behavior.
- `docs generate --check`, `docs names`, `docs fences`, `docs lint`, `check --fast`, `rumdl check`, `golangci-lint run`,
  and `go test -short ./...` pass. The only `docs lint` warnings are the pre-existing `summary-short` and three
  `hand-reference` ones on `change-files`, `doc-front-matter`, and `run-state`.

### Task 11

- Phase 7 can link into the generated run-state sections instead of restating their fields. New fields in `Cursor`,
  `CommandStat`, `CheckTally`, `PairRecord`, `SyncState`, `Forecast`, or `Blocker` must carry a doc comment or `docgen
  run-state` fails; the same is true for `FrontMatter` fields.
- Run `good-vibes docs generate` after changing those structs, `LintRules`, or the embedded doc defaults. `docs generate
  --check` catches drift.
- `docs generate --check`, `docs lint`, `docs names`, `docs fences`, `rumdl check .`, `golangci-lint run ./...`, `go test
  -short ./...`, `go mod tidy -diff`, and `go test ./internal/docs ./tools/docgen ./internal/orchestrate
  ./internal/config` pass. `docs lint` keeps the two pre-existing warnings on `build-version` and `change-files`.

## Files touched

- `docs/concepts/configuration.md`
- `docs/concepts/living-docs.md`
- `docs/llms.txt`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `docs/reference/doc-front-matter.md`
- `docs/reference/run-state.md`
- `good-vibes.toml`
- `internal/cli/reference.go`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/docs/doc.go`
- `internal/docs/docgen.go`
- `internal/docs/rules.go`
- `internal/docs/rules_test.go`
- `internal/orchestrate/doc.go`
- `internal/orchestrate/pair.go`
- `internal/orchestrate/state.go`
- `tools/docgen/main.go`
- `tools/docgen/main_test.go`

## Run log

- Mode: 
- Checkpoints: task-10, task-11
- Verify: verify passed: gv-fix 300ms, lint 1.5s, markdown 0s, test 23s, test-runs 2m0.5s, tidy 0s, docs 300ms; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
