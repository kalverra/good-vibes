## Done

- Removed legacy `effort` types, fields, parsing, validation, and tests from `internal/change`, `internal/config` (including `defaults.toml`), `internal/check`, `internal/implement`, and `internal/tui` test comments.
- Removed the remaining `Effort` fields, helpers, and legacy effort tests from `internal/runview` and `internal/cli` (`implement_internal_test.go`, `implement_test.go`) that depended on the removed types.
- Migrated all active `changes/*/proposal.md` and `changes/*/design.md` files from `effort` to `complexity` and `risk` (removing design-level `Effort:` lines and adding per-phase `Complexity:` and `Risk:` ratings).
- Regenerated the `config-keys` region in `docs/reference/config.md` to match the updated `internal/config/defaults.toml`.

## Deviations

- Also removed legacy `Effort` fields and tests in `internal/runview` (`runview.go`, `runview_test.go`) and `internal/cli` (`implement_internal_test.go`, `implement_test.go`), and regenerated `docs/reference/config.md` `config-keys` early, because dropping `change.Effort`, `config.ImplementConfig.Effort`, and `implement.Brief.Effort` would otherwise break compilation and `config-keys` generation checks.

## Open issues

- `go run ./cmd/good-vibes check` passes all active `changes/` validation, but still exits non-zero on `docs/reference/config.md` (`names-config-keys` and `fences-toml` for `implement.effort`) until Task 12 updates `docs/`.

## Next-phase notes

- Task 11 can update proposal/design templates and propose/design skills, and Task 12 can clear the remaining `implement.effort` doc references and warnings in `docs/`, `README.md`, and `docs/llms.txt`.

## Commit

Remove legacy effort and migrate active changes

Drop the single-axis effort types, config tables, validation, and tests now that complexity and risk are wired across every layer. Migrating active proposals and designs in the same step keeps strict YAML front matter and design TODO checks passing.
