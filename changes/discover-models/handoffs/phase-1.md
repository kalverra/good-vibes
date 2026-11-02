# Phase 1 handoff: Discovery plumbing

## Done

- Added `harness.Discoverer` with `Models(ctx) ([]string, error)`.
- `opencode` implements it by running `opencode models` and parsing one `provider/model` id per line. Blank, spaced,
  header, and duplicate lines are skipped.
- `claude` implements it with a built-in list (`claude-opus-4-5`, `claude-sonnet-4-5`, `claude-haiku-4-5`,
  `claude-opus-4-1`).
- `harness.Binary` maps a harness name to the binary PATH should contain. The generic adapter uses the first element of
  its command template.
- New `internal/discover` package: `Discover` (cache-first), `Cached`, `Refresh`, a 24h JSON cache at
  `<user-cache-dir>/good-vibes/models.json`, and injectable clock, timeout, PATH lookup, and adapter lookup.
- Tests cover the opencode parser, the claude list, PATH probing, generic command probing, cache hit/stale/corrupt/miss,
  total discovery failure, and harnesses without a `Discoverer`.

## Deviations

- The design did not name a PATH helper. Added `harness.Binary` so discovery and the adapters share one executable-name
  rule.
- `Refresh` returns an error only when every installed harness that has a `Discoverer` fails. Partial failures keep the
  working models and are cached.
- A total failure is not cached, so the next run retries.

## Open issues

- The claude built-in list has to be updated by hand when Anthropic ships a model. Tiers and free-text entry still cover
  gaps.

## Files touched

- `internal/harness/harness.go`
- `internal/harness/opencode.go`
- `internal/harness/claude.go`
- `internal/harness/harness_test.go`
- `internal/discover/discover.go`
- `internal/discover/discover_test.go`

## Next-phase notes

- Config needs `harness.<name>.ignore` and `implement.ignore_harnesses` before the catalog can apply them.
- Discovery deliberately probes ignored harnesses. The catalog applies the ignore lists so changing a preference does
  not need a cache refresh.
