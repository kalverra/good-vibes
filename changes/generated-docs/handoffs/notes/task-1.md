# Task 1 notes

## Done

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

## Deviations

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

## Open issues

- Nothing calls the package yet. Phase 2 owns `docs generate`, the `generated` rule in `check.Docs`, the `docs`
  skill, and `docs/reference/commands.md`, so `good-vibes check` does not report drift today.
- `Render` caches by exact argv only. Two config tables with the same argv share one run and one output, and the first
  table's timeout decides. Phase 2's `--check` must not assume one run per region name.
- Generators inherit the process environment and run with cwd set to the project dir. A generator that prints dates or
  absolute paths will flap, as the design's risks say.
- `Find` reads each doc file again after the docs scan already parsed it. That keeps byte offsets exact; revisit only if
  a large docs tree makes `check` slow.

## Next-phase notes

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
