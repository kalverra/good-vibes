# Phase 2 handoff: Preferences in config

## Done

- `implement.ignore_harnesses []string` hides harnesses from the picker and `good-vibes models`.
- `harness.<name>.ignore []string` hides model ids for one harness.
- Validation rejects blank or duplicate entries, and unknown harness names in `ignore_harnesses`. Tiers, presets, and
  flags still resolve ignored values.
- `defaults.toml` documents both keys.
- `docs/reference/config.md` lists the keys and explains what they do.

## Deviations

- `config` now imports `internal/harness` to validate harness names against `harness.Names()`. There is no import cycle
  and it keeps one source of truth.
- Ignore entries are trimmed when matching, so `" claude "` and `"claude"` are the same harness. Validation still
  rejects an entry that is only whitespace.

## Open issues

- The down-stream merge is not wired yet, so these keys parse but change nothing until phase 3.

## Files touched

- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `docs/reference/config.md`

## Next-phase notes

- `tui.NewCatalog` takes a second `[]discover.HarnessInfo` argument. A nil slice keeps the config-only behavior.
- Apply harness and model ignores while building the catalog, not during discovery.
