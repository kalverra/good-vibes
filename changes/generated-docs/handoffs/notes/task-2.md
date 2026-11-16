# Task 2 handoff

## Done

- Added `good-vibes docs generate [name...] [--check]` in `internal/cli/docs_cmds.go`. With no names it runs every
  region; names select `docs.generated` tables; an unknown name fails and lists the configured ones. Write mode rewrites
  stale regions and prints each changed path. `--check` compares without writing and exits `1` on drift.
- Added the `generated` rule to `check.Docs` after the `--fast` return, so the full `check` reports marker problems,
  unused-generator warnings, failed generators, and out-of-date regions. `--fast` still skips it.
- A generator failure or broken marker makes `docs generate` exit `1`, but other stale regions are still written. Marker
  problems are reported before rendering, so one broken region does not stop the rest.
- Updated `docs/reference/commands.md` (command row, `check` rule, `--fast`, exit codes), `docs/concepts/living-docs.md`
  (generated regions), `docs/reference/config.md` (command cross-reference), and `docs/guides/git-hooks.md` (`--fast` and
  pre-push wording).
- Updated the `docs` skill in both `.agents/skills/docs` and `internal/templates/files/skills/docs`, plus its template
  golden. Added CLI tests for drift, write, name selection, and unknown names, and a check test for full versus fast.

## Deviations

- Write mode reports only render failures as findings; out-of-date regions are written and not reported as errors. The
  design's flowchart shows `docs generate` writing them, so this follows the command rather than the check contract.
- `docs generate --check` also runs `Find` for every configured generator before applying name filters. A warning about an
  unused generator outside the requested names still prints, because the docs tree is scanned as a whole.

## Open issues

- No generator is registered in this repo yet, so `good-vibes docs generate` is a no-op here and `check` has no generated
  findings. Phase 3 owns `tools/docgen`, the `good-vibes.toml` tables, the markers in `commands.md` and `config.md`, and
  the verify check.
- The full `check` runs every distinct generator argv. `Render` caches by exact argv, so two names that share a command
  with different arguments run twice, as intended.
- `Find` reads each doc again after `docs.Scan`; phase 3 should watch `check` time if the docs tree grows.

## Next-phase notes

- Register `[docs.generated.commands-setup]` and `[docs.generated.config-keys]`, add `tools/docgen`, and wrap the
  hand-written tables with the markers. Run `good-vibes docs generate` immediately after wrapping so the first diff is
  the generated body, then compare the old tables against the new ones for lost facts.
- Add the `docs-generated` verify check that runs `good-vibes docs generate --check`; per-turn `docs` still runs lint
  only.
- A marker with no config table is an error and a table with no marker warns, so rename them together. The fenced example
  in `docs/reference/config.md` is intentional and stays an example.
