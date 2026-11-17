# Task 5 notes

## Done

- `config.LoadLayer(data, label)` in `internal/config/config.go` merges the embedded defaults with one TOML layer, then
  uses the same allow-list, decode, and `Validate` path as `Load`. It reads no user file, project file, profile, or
  environment layer.
- A TOML syntax error from `LoadLayer` renders as `line N: reason` with the sample's own row. Unknown keys, type
  mismatches, and validation errors keep their existing messages.
- `DecodeError.Key()` now prefixes type-mismatch decode errors with the dotted key, so `Load` and `LoadLayer` name the
  setting instead of only the Go struct field.
- `docgen sample toml` reads stdin, calls `LoadLayer`, and fails with its reason. A `findingsError` makes `main` print
  those lines without the `docgen:` prefix, so the fence runner sees `line N:` at the start of the line.
- Tests cover a passing one-table sample, unknown keys, wrong types, a bad `review_cadence`, a syntax-error line, a bad
  language, and a `GOOD_VIBES_*` variable that must not change the result.

## Deviations

- The design's verification says a one-table `[implement.effort]` snippet passes. It does not over today's defaults:
  `implement.effort` values must name profiles under `implement.profiles`, and the defaults ship none. The tests use a
  `[implement]` table instead. Validation is unchanged, as the design intends; the two real effort fences in the docs
  are phase 5's work.
- The wrong-type error text changed for every `Load`, not only `LoadLayer`: `decode` now prefixes the `DecodeError` key
  so `docgen` can name the setting. The design only required the name, not where it came from.

## Open issues

- `docgen sample toml` reports unknown-key errors with the layer origin, such as `project: sample: unknown setting ...`.
  A fence finding on the opening fence also includes `go run`'s `exit status 1`, because the check argv is `go run`.
  Both are harmless; a `line N:` failure still matches first and becomes a finding at the sample line.
- The two TOML fences that fail today are `docs/concepts/orchestrated-runs.md` line 195 and `docs/reference/config.md`
  line 220. Both map `easy`/`medium`/`hard` to profiles that are not defined, and both are `implement.effort` examples.
- Empty stdin passes, because `LoadLayer` is defaults plus an empty layer.

## Next-phase notes

- Task 6 (`docgen sample sh`) can extend `runSample` with a `sh` case. `findingsError` already carries text with
  multiple lines, and `run` already takes an `io.Reader` for stdin; keep each failure at the start of its own
  `line N: reason` line.
- Phase 5 can wire the TOML check with
  `check = ["go", "run", "./tools/docgen", "sample", "toml"]` in `[docs.fences.toml]`. No core change is needed.
- The effort samples need real profiles in their own snippet or an `unchecked` marker with a reason; they cannot pass
  over defaults alone.
- `go test ./...`, `golangci-lint run ./...`, and `go run ./cmd/good-vibes docs lint` are clean on this worktree.
