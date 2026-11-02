# Phase 3 handoff: Picker merge and async refresh

## Done

- `tui.NewCatalog(cfg, discovered)` merges discovery with the config tiers. Tiers come first and keep their `(tier)`
  labels, then discovered models sorted by id, with duplicates and ignored ids removed.
- A nil discovery result keeps the old config-only catalog, so every fallback path is unchanged.
- A harness is shown when discovery found it installed or the person configured it. A configured harness whose binary is
  missing stays visible and is marked `(not installed)` on the form row and in the editor.
- `Catalog.First` prefers an installed harness, so an absent default does not become the first choice when another
  harness is installed.
- `PickOptions.Refresh` starts discovery in the background. `catalogMsg` replaces the catalog, rebuilds an open editor,
  and keeps the chosen harness and typed custom model. A failure or an empty result shows
  `discovery unavailable · using config` and keeps the current list.
- The CLI builds the initial catalog from the cache and passes a refresh to the start screen, the resume screen, and the
  per-phase picker. The dashboard gets the cached catalog.
- `docs/concepts/implement-sessions.md` describes discovery, the cache, the markers, and the ignore rules.

## Deviations

- The design did not name a cache-first entry point for the picker. Added `discover.Cached`, and the CLI uses a stale
  cache for the first screen while the refresh runs.
- The dashboard's own picker does not start its own refresh; it uses the catalog computed when the run starts. The start
  screen and per-phase picker do refresh. This keeps the dashboard loop free of extra state.
- An empty catalog from discovery is treated like a failure so the picker never goes blank.

## Open issues

- Role positions are not moved off a missing harness automatically. The marker is the warning; a person can pick another
  harness in the editor.

## Files touched

- `internal/tui/catalog.go`
- `internal/tui/form.go`
- `internal/tui/picker.go`
- `internal/tui/tui_test.go`
- `internal/cli/cli.go`
- `internal/cli/catalog.go`
- `internal/cli/implement.go`
- `docs/concepts/implement-sessions.md`

## Next-phase notes

- The `models` command should call `command.discoverModels` so tests can inject results, and pass `nil` to
  `tui.NewCatalog` when discovery fails.
