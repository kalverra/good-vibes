# Task 7

## Done

- Added the top-level `upgrade_notice` key, defaulting to `true` in `internal/config/defaults.toml`, so the normal
  layers turn it off: project or user TOML, `--set upgrade_notice=false`, or `GOOD_VIBES_UPGRADE_NOTICE=false`.
- Added `App.Latest` and root `PersistentPreRun`/`PersistentPostRun` hooks. `internal/cli/upgrade.go` applies the
  eligibility rules, reads the cache, starts one background refresh when due, waits at most 300ms in the post-run hook,
  and prints the once-a-day line to stderr.
- The notice cache sits beside the discovery cache (`upgrade.json` next to `models.json`) so one test temp dir covers
  both and a caller that leaves `CachePath` empty still uses the user cache dir.
- Tests pin every silent case: nil environment, piped streams, `CI`, `GITHUB_ACTIONS`, a dev or pseudo version,
  `upgrade_notice = false`, a same-version release, and a failed command. The grace test proves a blocked read adds no
  notice and no delay past 300ms.
- Regenerated `docs/reference/config.md` for the new key.

## Deviations

- A `bytes.Buffer` cannot look like a terminal, so the end-to-end hook tests use `/dev/null`, which is a character
  device, and read `notified_at` from the cache to prove the notice showed. The message text itself is pinned by a
  direct hook test with a buffer.
- The design gives `docs/reference/config.md` to Task 8, but adding the key made that generated region fail its check.
  I regenerated it here rather than leave the tree red.
- Task 5's `min_version` paragraph in `defaults.toml` was wrapped narrower than `rumdl` reflows to, so docgen and the
  markdown fixer rewrote it back and forth. I re-wrapped that paragraph to 120 columns so both checks stay green.

## Open issues

- `good-vibes check release-cadence` still fails on one generated region: `docs/reference/commands.md`, the drift
  recorded in Task 4. `docs/reference/config.md` now matches its generator, and `good-vibes docs lint` passes with the
  existing warnings.
- An eligible command loads config twice: once for eligibility, once for its own work. The first load is silent and
  cheap, but it is a second read of every layer.
- Cross-process cache writers can still lose an update, as Task 6 recorded. The notice records its own `notified_at`,
  so the worst case stays one extra fetch or one repeated line.

## Next-phase notes

- Task 8: the config keys table is already current, so `good-vibes docs generate config` should be a no-op. It still
  needs the install guide's Upgrade section and the "Upgrade notice" glossary term.
- Keep the terminal rule strict. A developer piping output or running in CI sees no notice, and that is intended;
  weakening it would put network work behind scripts and agent runs.
- `App.Latest` is a test seam and does not write the cache. `Notify` records the shown notice on its own, so a CLI test
  needs no refresh path.

## Commit

feat(upgrade): show a once-a-day release notice

People who installed good-vibes have no way to learn a newer release exists. The notice reads the latest release at most
once a day, stays off for scripts and CI, and never delays a command past 300ms.
