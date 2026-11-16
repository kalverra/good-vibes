# Phase 1: Phase 1: Add generated regions to good-vibes

## Done

### Task 1: Add `docs.generated.<name>` with `run` and `timeout` to config, defaults, and the key allow-list, and add the `internal/docs/generated` package with find, render, compare, and write; update `docs/reference/config.md`

- Added `docs.generated.<name>` with `run` and `timeout` to `DocsConfig`, plus `config.Generated`,
  `Generated.TimeoutDuration()` (default `60s`), `DocsConfig.GeneratedNames()`, and load-time validation for the name
  pattern, empty argv entries, and the timeout. The key allow-list picks up `docs.generated.*.run` and
  `docs.generated.*.timeout` from the struct tags, so it needed no hand edit.
- Added a commented `[docs.generated.<name>]` example to `internal/config/defaults.toml`.
- Added `internal/docs/generated` with `Region`, `Problem`, `Result`, `Find`, `Render`, `Compare`, `Normalize`, and
  `Write`: marker scanning, one run per distinct argv, per-run timeout with a stderr tail, normalized comparison, and
  in-place body replacement that leaves every byte outside the markers alone.
- Added tests for config load and validation, every marker problem, the unused-generator warning, shared and distinct
  argv, failure and timeout output, normalization, write fidelity, CRLF, and stale snapshots.
- Documented the two keys and a `## Generated doc regions` section in `docs/reference/config.md`.

### Task 2: Add `good-vibes docs generate [name...] [--check]` and the `generated` rule in `check` outside fast mode; update `docs/reference/commands.md`, `docs/concepts/living-docs.md`, and the `docs` skill in `internal/templates/files/skills` and `.agents/skills`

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

### Task 1

- `Find` takes the generator config map as well as the scan. The design's flowchart has "name not in config" and the
  unused-generator warning in Find, but its sketch signature passed only the scan. The corrected signature is in the
  design now.
- `Region` gained `File` (absolute path) and `EndLine`. `Write(results)` has no project dir argument, so the region
  carries everything a rewrite needs.
- `Compare(results []Problem)` is a separate function; the design block named only Find, Render, and Write even though
  the task lists compare too. It is in the corrected design block.
- Markers inside a code fence or an indented code block are skipped. Without that, the example in
  `docs/reference/config.md` would become a real region once phase 2 registers `commands-setup`.
- `Write` skips a region whose current body already normalizes to the expected output, so a repeated write reports no
  paths and a concurrent writer that landed the same body is not an error.
- Normalization drops trailing blank lines and accepts CRLF as well as trimming trailing whitespace per line. An LF doc
  stays LF, and a CRLF doc keeps CRLF in the written body.

### Task 2

- Write mode reports only render failures as findings; out-of-date regions are written and not reported as errors. The
  design's flowchart shows `docs generate` writing them, so this follows the command rather than the check contract.
- `docs generate --check` also runs `Find` for every configured generator before applying name filters. A warning about an
  unused generator outside the requested names still prints, because the docs tree is scanned as a whole.

## Open issues

### Task 1

- Nothing calls the package yet. Phase 2 owns `docs generate`, the `generated` rule in `check.Docs`, the `docs`
  skill, and `docs/reference/commands.md`, so `good-vibes check` does not report drift today.
- `Render` caches by exact argv only. Two config tables with the same argv share one run and one output, and the first
  table's timeout decides. Phase 2's `--check` must not assume one run per region name.
- Generators inherit the process environment and run with cwd set to the project dir. A generator that prints dates or
  absolute paths will flap, as the design's risks say.
- `Find` reads each doc file again after the docs scan already parsed it. That keeps byte offsets exact; revisit only if
  a large docs tree makes `check` slow.

### Task 2

- No generator is registered in this repo yet, so `good-vibes docs generate` is a no-op here and `check` has no generated
  findings. Phase 3 owns `tools/docgen`, the `good-vibes.toml` tables, the markers in `commands.md` and `config.md`, and
  the verify check.
- The full `check` runs every distinct generator argv. `Render` caches by exact argv, so two names that share a command
  with different arguments run twice, as intended.
- `Find` reads each doc again after `docs.Scan`; phase 3 should watch `check` time if the docs tree grows.

## Next-phase notes

### Task 1

- `check.Docs` can map `generated.Problem` to `check.Finding` field for field: `Path`, `Severity`, `Message`. The
  `Rule` should be `generated`. Problems carry `Rel` and `Line` for messages, and `Problem.String()` already formats
  `rel:line: message`.
- Run `Find` before `Render` and report `Find`'s problems even when `Render` returns results; an unclosed or duplicate
  region is dropped from the region list on purpose.
- Register only regions whose names appear in `good-vibes.toml`; a marker with no table is an error, and a table with
  no marker warns.
- When adding `docs generate`, pass `scan.Docs` through `docs.Scan` (high-level docs included) and call
  `Write(results)` only for regions that `Compare` flags. `Write` returns project-relative changed paths, already
  sorted, for printing.
- Keep the fenced example in `docs/reference/config.md` as-is; it is what the fence rule exists for.

### Task 2

- Register `[docs.generated.commands-setup]` and `[docs.generated.config-keys]`, add `tools/docgen`, and wrap the
  hand-written tables with the markers. Run `good-vibes docs generate` immediately after wrapping so the first diff is
  the generated body, then compare the old tables against the new ones for lost facts.
- Add the `docs-generated` verify check that runs `good-vibes docs generate --check`; per-turn `docs` still runs lint
  only.
- A marker with no config table is an error and a table with no marker warns, so rename them together. The fenced example
  in `docs/reference/config.md` is intentional and stays an example.

## Files touched

- `.agents/skills/docs/SKILL.md`
- `docs/concepts/living-docs.md`
- `docs/guides/git-hooks.md`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `internal/check/check.go`
- `internal/check/check_test.go`
- `internal/cli/check.go`
- `internal/cli/cli_test.go`
- `internal/cli/docs_cmds.go`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/docs/generated/generated.go`
- `internal/docs/generated/generated_test.go`
- `internal/templates/files/skills/docs/SKILL.md`
- `internal/templates/testdata/golden/skills/docs/SKILL.md`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: lint 3.2s, test 38.1s, docs 0s; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
