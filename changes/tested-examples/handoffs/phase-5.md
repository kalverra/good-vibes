# Phase 5: Phase 5: Turn it on for this repo

## Done

### Task 8: Declare `[docs.fences.toml]` and `[docs.fences.sh]` and a `docs-fences` final verify check in `good-vibes.toml`, then fix every sample `good-vibes docs fences` reports, or mark it `good-vibes:unchecked` with a reason when it is wrong or foreign on purpose

- `good-vibes.toml` declares `[docs.fences.toml]` and `[docs.fences.sh]`, each running
  `go run ./tools/docgen sample <lang>` with a 120s timeout, and adds a `docs-fences` check to
  `[implement.final.verify]` beside the names and generated checks.
- `good-vibes docs fences` reported three samples. The `mise.toml` fence in `docs/guides/install.md` is foreign on
  purpose and now carries `<!-- good-vibes:unchecked a mise.toml, not good-vibes config -->`.
- The `implement.effort` samples in `docs/reference/config.md` and
  `docs/concepts/orchestrated-runs.md` mapped ratings to profiles the sample never declared. Both now declare the
  profiles they map to, and the config reference says a value must name a profile defined under
  `implement.profiles`.
- `docs fences`, full `check`, `docs lint`, `docs generate --check`, `docs names`, `go test ./...`, and
  `golangci-lint run ./...` are clean on this worktree.

## Deviations

### Task 8

- The design says a one-table snippet is a valid config layer. That held for every sample except `implement.effort`,
  whose values must name an existing profile, so those two samples grew the profile tables they reference instead of
  being marked unchecked. They stay one self-contained layer and the reader sees what the mapping needs.

## Open issues

### Task 8

- Only `sh` and `toml` fences are checked. The `yaml`, `json`, `markdown`, and `text` fences in the living docs stay
  unchecked by design, since a language with no table is skipped.
- Both tables use a 120s timeout, not the 60s default, because the first `go run` of `docgen` in a cold cache compiles
  the tool.

## Next-phase notes

### Task 8

- A new `sh` fence whose command never runs on purpose should use `good-vibes:unchecked <reason>` rather than a language
  with no table; the `fence-marker` lint rule requires the reason.
- Renaming a CLI flag or command now fails `docs fences` on each `sh` sample that uses it, and changing a config sample
  fails on the `toml` sample.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `docs/guides/install.md`
- `docs/reference/config.md`
- `good-vibes.toml`

## Run log

- Mode: 
- Checkpoints: task-8
- Verify: verify passed: docs 700ms; skipped: lint (no matching files), test (no matching files), mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
