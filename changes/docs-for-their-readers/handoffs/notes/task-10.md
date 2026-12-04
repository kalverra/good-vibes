# Task 10

## Done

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

## Deviations

- The design said the layering narrative could move into `living-docs.md` or a new concept link. I created
  `docs/concepts/configuration.md` because `living-docs.md` is close to its 250-line concept budget. The config doc
  declares `related: [configuration]`, which quiets the cross-type `covers-overlap` finding for `internal/config`.
- The design said to move the config prose into defaults comments. I also removed the `## Generated doc regions` section
  instead of moving it, because `living-docs.md` states the same rules and already links to the source. That is the
  one-home-per-fact rule, not a dropped fact; the keys stay in the generated table.
- `writeConfig` now reads `defaults.toml` once and passes the source to `renderConfig`, so the key table does not read the
  file a second time. This also lets the test render from `tools/docgen`'s working directory.

## Open issues

- Fences and code spans inside a `generated: true` doc are skipped by `docs fences`, `docs names`, and the hand rules.
  The config reference's TOML samples and prose names are therefore unchecked. The key table is still checked against
  `config.Keys()`; a future generator could run the fence sample check over the prose block.
- The prose block is about 900 comment lines in `defaults.toml`, so the file is now much longer. If that hurts editing, a
  later change could move it to a sibling embedded file, but the design named defaults comments.
- The `config-keys` generator subcommand is now only used by its own tests; the vocabulary uses `docgen names
  config-keys`. A cleanup pass could simplify it.

## Next-phase notes

- Phase 6 still owns the `run-state.md` and `doc-front-matter.md` generators.
- Keep the defaults prose block and the key comments in step; the `docs-generated` final check catches a stale `config`
  region, but it cannot catch prose that no longer matches behavior.
- `docs generate --check`, `docs names`, `docs fences`, `docs lint`, `check --fast`, `rumdl check`, `golangci-lint run`,
  and `go test -short ./...` pass. The only `docs lint` warnings are the pre-existing `summary-short` and three
  `hand-reference` ones on `change-files`, `doc-front-matter`, and `run-state`.

## Commit

docs(config): generate the whole reference

The config reference mixed a generated key table with hand-written prose that could drift from the defaults. One
whole-body generator now reads both the prose and the key table from `defaults.toml`, so the page and the settings share
one source.
