# Phase 4 handoff: `good-vibes models` command

## Done

- `good-vibes models [--refresh]` prints the merged catalog: one harness per line with `installed`, `not installed`, or
  `unknown`, then its models with tier labels.
- `--refresh` calls `discover.Refresh` and bypasses the cache. Without it, discovery reads a fresh cache or probes.
- Discovery failure prints a `discovery unavailable` line on stderr and still prints the config-only catalog.
- The command runs through the injectable `App.Discover` and `App.CachePath` hooks, so CLI tests are deterministic.
- `docs/reference/commands.md` and the README list the command and describe the cache.
- The command is grouped under Setup.

## Deviations

- `unknown` is printed when discovery did not run or did not know a harness. That happens on the config-only fallback,
  where claiming `installed` would be wrong.

## Open issues

- None.

## Files touched

- `internal/cli/models.go`
- `internal/cli/models_test.go`
- `internal/cli/cli.go`
- `internal/cli/cli_test.go`
- `docs/reference/commands.md`
- `README.md`

## Next-phase notes

- Every phase is implemented. Run `good-vibes check discover-models`, then use the close skill to write the close-out.
