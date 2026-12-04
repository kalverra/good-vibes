# Task 11: Generate the run-state and front-matter references

## Done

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

- The design said the run-state prose moves into doc comments on the fields. Field-level prose did, but the section
  narrative sits in a marked comment block in `internal/orchestrate/doc.go`, beside the record, as the config reference's
  prose sits in `defaults.toml`. The tables are still generated from the fields and their doc comments; this keeps the
  reference's flow without turning a long concept narrative into Go package docs.
- The long status-feed JSON example remains hand-maintained inside that prose block. It is part of the generated region,
  but no source type prints it, so a feed schema change can still drift from the example.
- `docs/reference/change-files.md` is still hand-written and still warns `hand-reference`. The task named only run-state
  and doc-front-matter.

## Open issues

- The status-feed example has no generator; see the deviation. A later pass could build it from `feed.Document` or a
  golden fixture.
- The lint registry covers fixed rule names. Dynamic families (`names-<vocab>`, `fences-<lang>`) are registered once, and
  the source-scan test skips their prefixes.
- `docs/reference/run-state.md` now lists cursor fields that the old bullet list omitted, such as `phase_review`,
  `note_asked`, `in_flight`, and `nits`. That is deliberate: the table is the saved record, not a selected view.

## Next-phase notes

- Phase 7 can link into the generated run-state sections instead of restating their fields. New fields in `Cursor`,
  `CommandStat`, `CheckTally`, `PairRecord`, `SyncState`, `Forecast`, or `Blocker` must carry a doc comment or `docgen
  run-state` fails; the same is true for `FrontMatter` fields.
- Run `good-vibes docs generate` after changing those structs, `LintRules`, or the embedded doc defaults. `docs generate
  --check` catches drift.
- `docs generate --check`, `docs lint`, `docs names`, `docs fences`, `rumdl check .`, `golangci-lint run ./...`, `go test
  -short ./...`, `go mod tidy -diff`, and `go test ./internal/docs ./tools/docgen ./internal/orchestrate
  ./internal/config` pass. `docs lint` keeps the two pre-existing warnings on `build-version` and `change-files`.

## Commit

docs: generate run-state and front-matter docs

The two reference docs were the last hand-written pages in the reference set, so their tables could drift from the
record and rule registry. Generating them gives the saved fields, doc types, budgets, and lint rules one home in the
code, while the prose stays beside the record it describes.
