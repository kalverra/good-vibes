# Design: Auto-discover models and harnesses

## Context

The picker catalog (`internal/tui/catalog.go`) is built only from config: hardcoded adapter names plus
`[harness.<name>.tiers]`. Nothing probes PATH or asks a harness what it can run. An unmapped tier silently becomes the
harness default. `opencode models` already prints one `provider/model` id per line; `claude` has no list command, so its
adapter needs a small built-in list. There is no cache directory in use today; run state lives project-locally under
`.good-vibes/`, but model data is user-level, so the cache belongs in `os.UserCacheDir()`.

Constraints: the picker must never block on discovery; TOML keeps working exactly as today for tiers (mode presets
resolve through them); every fallback must land on the current config-only behavior.

## Approach

**Discovery seam.** New optional interface in `internal/harness`:

```go
type Discoverer interface {
    Models(ctx context.Context) ([]string, error)
}
```

- `opencode`: runs `opencode models`, parses one id per line.
- `claude`: returns a built-in known list (no CLI/API dependency).
- `agy`: built-in list if one is known, else no Discoverer.
- `generic`: no Discoverer; config-only as today.

**New `internal/discover` package.** Owns three jobs: probe `exec.LookPath` for each known harness binary (installed
flag), call each installed adapter's `Discoverer` with a short timeout, and read/write a JSON cache at
`<user-cache-dir>/good-vibes/models.json` with a 24h TTL. It returns `[]HarnessInfo{Name, Installed, Models}`.

**Catalog merge.** `tui.NewCatalog(cfg, discovered)` merges:

1. Harnesses: installed discovered harnesses plus configured ones, minus ignored. A configured-but-missing binary is
   marked, not hidden.
2. Models per harness: configured tiers first (pinned favorites, labeled as today), then discovered models, minus the
   ignore list. `(harness default)` and `custom model…` stay last.

**Config shrinks to preferences.** Keep `[harness.<name>.tiers]` as-is (favorites + preset resolution). Add
`[harness.<name>.ignore] = ["model-id", …]` and `implement.ignore_harnesses = ["agy", …]`. Nothing new is required;
absent keys mean "discover everything".

**Async in the picker.** `tui.Pick` opens immediately with the config-only catalog (or fresh cache) and kicks off a
`tea.Cmd` that runs discovery. When it lands, a `catalogMsg` swaps in the merged catalog; an open role editor rebuilds
its model list. Failure shows a subtle "discovery unavailable" hint and keeps the config-only list. Stale cache is used
instantly and refreshed in the background.

**Debug surface.** `good-vibes models` prints the merged catalog (harness, installed, models); `--refresh` bypasses the
cache. This makes discovery testable without driving the TUI.

## Verification

Run unit tests and verify discovery CLI commands:

```sh
go test ./internal/discover/...
good-vibes models --refresh
```

## Risks

- A hung discovery command freezes nothing but wastes a goroutine: bounded by a per-harness timeout; noticed as the
  "discovery unavailable" hint.
- `opencode models` output format changes: parse leniently (skip blank/garbage lines), fall back to config; covered by a
  fixture test.
- Claude's built-in list ages: acceptable; the ignore list and free-text entry cover the gaps, and tiers still work.
- Cache corruption: JSON decode failure is treated as a cache miss.

## TODO

### Phase 1: Discovery plumbing

- [x] Add `Discoverer` to `internal/harness` and implement it for the opencode and claude adapters
- [x] Add `internal/discover`: PATH probe, per-harness model discovery with timeout, and the 24h JSON cache under the
      user cache dir
- [x] Tests: fake exec for probe and discovery, cache hit/miss/corrupt cases
- [x] Docs: none (nothing user-visible yet)

### Phase 2: Preferences in config

- [x] Add `ignore` to `HarnessConfig` and `ignore_harnesses` to `ImplementConfig`, with validation and `defaults.toml`
      comments
- [x] Docs: update docs/reference/config.md

### Phase 3: Picker merge and async refresh

- [x] Change `tui.NewCatalog` to merge discovered harnesses/models with tiers, favorites-first, ignore applied
- [x] Wire async discovery into `tui.Pick` with `catalogMsg`, editor rebuild, and the unavailable hint
- [x] Docs: update docs/concepts/implement-sessions.md

### Phase 4: `good-vibes models` command

- [x] Add the command with `--refresh`, printing the merged catalog
- [x] Docs: update docs/reference/commands.md
