## Done

- Added `ComplexityConfig` (`worker`, `max_rounds`) and `RiskConfig` (`reviewers`, `review_cadence`, `final`) plus `ImplementConfig.Complexity` and `ImplementConfig.Risk` maps in `internal/config/config.go`.
- Added `validateComplexity`, `validateRisk`, `validateRatingLevel`, and shared `FinalConfig.validate` in `internal/config/config.go`, keeping `ImplementConfig.Effort` intact for the staged cutover.
- Added commented `[implement.complexity.*]` / `[implement.risk.*]` examples and `# docgen:keys` rows (`implement.complexity.<level>.*`, `implement.risk.<level>.*`) in `internal/config/defaults.toml`.
- Added unit tests in `internal/config/config_test.go` verifying schema keys, loading, validation errors, omitted (`nil`) vs explicit empty (`reviewers = []`) slices, and multi-layer config merging.

## Deviations

None.

## Open issues

- `docs/reference/config.md` is not regenerated yet; `docs generate` and legacy `implement.effort` removal happen in Phase 5.

## Next-phase notes

- Phase 2 (`internal/implement`, `internal/orchestrate`, `internal/cli`) can read `cfg.Implement.Complexity` and `cfg.Implement.Risk` directly; `RiskConfig.Reviewers != nil` distinguishes an explicit `reviewers = []` override from an omitted field.

## Commit

Add complexity and risk config tables and validation

Define `implement.complexity` and `implement.risk` tables in `internal/config` so orchestrated runs can map phase and change ratings directly to worker, reviewer, cadence, round-budget, and final-gate settings. Preserving `reviewers = []` as a non-nil empty slice across config layers lets a risk level explicitly disable reviewers rather than inheriting base defaults.
