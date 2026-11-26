# Task 5

## Done

- Added `good-vibes docs dates`, which fills `closed` on every ADR that lacks one from the UTC author date of the commit
  that first added the file. `gitx.Repo.FirstAddedDate` follows renames and reports a path with no add commit as absent.
- `docs dates --check` prints `would date <path> <date>` lines and exits `1` without writing while a date is available,
  and exits `0` when the only undated ADRs are ones git cannot date.
- An ADR with no history (uncommitted, unborn HEAD, or outside a git repository) is reported as skipped and the command
  still succeeds. An ADR that already carries a date is never listed or rewritten.
- `docs.Scan.SetClosedDates` reads every target before writing any and changes only the `closed` key, so a read failure
  leaves the tree alone and the body and other keys stay byte for byte.
- Added gitx and CLI tests for UTC conversion, a later edit, a rename, an uncommitted ADR, an outside path, a non-repo,
  never overwriting an existing date, the before/after `--check` exit codes, and the skipped output. Updated
  `reference/commands.md` prose and regenerated its command table.

## Deviations

The design says `--check` "lists ADRs that lack one and exits `1`". It exits `1` only when it can date a missing ADR.
Its own verification has an uncommitted ADR left over and expects `--check` to exit `0` afterward, and failing on a date
no command can supply would leave the check permanently red. Undatable ADRs are printed as skipped in both modes.

## Open issues

`closed` is written through `setFrontMatterKey`, whose YAML scalar encoder quotes date-like strings, so backfilled ADRs
carry `closed: "2026-01-02"`. `RenderDecision` quotes the same value at close, so the format matches new ADRs; existing
hand-written dates without quotes still parse.

## Next-phase notes

The repo still has 134 `closed` warnings. The next task runs `docs dates` here, then `docs lint --fix`, hand rewrites for
`summary-short`, and `docs index`. `docs dates` writes files only; it never refreshes the generated maps.

## Commit

Add docs dates to backfill ADR close dates

Existing ADRs carry no close date, so the maps, lookup filters, and lint cannot sort or check them. The new command
fills only the missing dates from each file's first commit and leaves every existing date alone.
