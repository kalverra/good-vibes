# Phase 3: Phase 3: Show the stack a review will apply

## Done

### Task 5: Add `good-vibes standards [path...]` with `--rev`, `--full`, `--write`, and `--force`…

- Added `good-vibes standards [path...]`, which lists the configured standards, the root `REVIEW.md`, and the nested
  `REVIEW.md` files that cover the named paths, in prompt order. Each row carries the source label, its origin, the
  path it matched, and its line count, and a standards entry inherited from a non-default layer reads
  `embedded (via @default in <origin>)`.
- `--rev` reads `REVIEW.md` at another revision and adds the resolved short hash to the header. An explicit `--rev`
  outside a repo, or one that names no revision, fails; the default `HEAD` on an unborn branch still lists the
  configured standards.
- `--full` prints each body under a heading instead of the table. `--write <path>` copies the built-in standards out,
  refuses an existing file, and overwrites only with `--force`. Paths go through `review.ResolvePath`, so `~/` works.
- Long `REVIEW.md` files print the same warning the run report uses. Added `review.LineCount` so the command and the
  warning share one count.
- Pointed at the command from "Reviewer standards and prompts" in `defaults.toml` (and regenerated
  `docs/reference/config.md`) and from "Reviewer prompts" in `docs/concepts/orchestrated-runs.md`. Regenerated
  `docs/reference/commands.md`. Tests cover path selection, the no-path listing, `--full`, `--rev`, `--write`/`--force`,
  the inherited built-in origin, and an unborn `HEAD`.

## Deviations

### Task 5

- The command carries the `setup` group for help and the generated command reference, though the design called it a
  top-level command with no group. It stays unavailable as a `config` or `docs` subcommand. Without a group the
  generator omits it from `docs/reference/commands.md`.
- `--write` takes no paths and `--force` requires `--write`; the design did not name either combination.
- `docs/concepts/orchestrated-runs.md` was at its 250-line concept budget, so the added sentence required trimming a
  redundant description of the built-in standards and reflowing the paragraph.

## Open issues

### Task 5

- `standards` reads the merged config's `implement.profile`, like other commands. It has no `--profile` flag; a profile's
  stack is visible with `--set implement.profile=<name>`.
- The listing reads `REVIEW.md` from the given revision, not the working tree, so an uncommitted edit is invisible until
  committed. That matches the run's base-read rule.

## Next-phase notes

### Task 5

- This is the last TODO task. The close-out risk note still applies: this repo's user config names the coding-standards
  skill file, which replaces the built-in standards until someone switches to `@default`.
- Regenerate `docs/reference/commands.md` or `docs/reference/config.md` with `good-vibes docs generate commands config`
  after a later change to the command help or the reviewer prose.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `internal/cli/cli.go`
- `internal/cli/standards.go`
- `internal/cli/standards_test.go`
- `internal/config/defaults.toml`
- `internal/review/review.go`

## Run log

- Mode: 
- Checkpoints: task-5
- Verify: verify passed: gv-fix 600ms, lint 9.5s, markdown 100ms, test 1m37.7s, test-runs 2m38.7s, tidy 0s, docs 300ms; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 4; verify failures: 0
