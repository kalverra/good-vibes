# Task 2: Add the Markdown and configured-fixer steps

## Done

- Added `markdown` and `checks` steps between `adr-dates` and `generated`. `markdown` reflows the changed `*.md` files
  and every change document with `rumdl check --fix` under the same optional-tool gate as `check.Markdown`; `checks`
  runs the project's `fix = true` checks through `gate.Run` with no store, in config order, and adds each fixer's writes
  to the next.
- Added `Options.Changed` and `Options.NoChecks`. A nil changed set means no filter; a filtered set scopes the Markdown
  step to changed Markdown plus change documents and scopes the configured fixers through the gate's path guard.
- Added `good-vibes fix --no-checks`. The CLI derives the changed set from `gitx.Repo.ChangedFiles`, and passes no
  filter in a project that is not a git repository.
- A failing fixer ends the step with the failed names but does not stop `Run`, so the generated and index steps still
  write.
- Tests cover a missing `rumdl.toml`, a missing `rumdl` binary, a failing fixer that still lets a generated region
  write, and a configured fixer whose rewritten doc the index step then reads.
- Docs: extended the `fix` paragraph and the `covers` budget reason in `docs/reference/commands.md`, regenerated its
  command row, and added the `fix` bullet to the Markdown guide's "Where it runs".

## Deviations

- The design does not say what a nil changed set means for Markdown. Nil walks every non-hidden Markdown file in the
  project, which keeps "no filter" true for both steps; a project that is not a git repository therefore gets the
  whole-tree Markdown pass rather than an error.

## Open issues

None.

## Next-phase notes

- `--stage` is still missing. `changedPaths` in `internal/cli/fix.go` is the seam that must switch to the staged set
  when the flag is added.
- The gate step should call `fix --fast --no-checks`, or the built-in check will run the configured fixers a second
  time.
- The `checks` step runs fixers with the process environment, because `gate.Options.Env` is unset. The gate wrapper
  later runs `fix` as a check command, so it inherits the gate's environment from there.

## Commit

Run Markdown and configured fixers from fix

The fix command left Markdown reflow and the project's own formatters to the commit hook, so a gate turn could read
unfixed prose. Running both inside the same ordered pass lets the index step read their output.
