## Done

- A start choice with a pair opens the form on the header. `enter` there submits the run, and the footer names it beside
  `s`.
- The header adds a `Pair:` line with the configured name, source, worker, reviewers, and a suggestion's reason. A
  run-wide edit updates it to `edited`, and a resume has no pair line.
- `runPills` hides reviewers at change cadence and names the final review, matching phase rows. A phase-cadence run still
  shows its reviewers.
- `orchestrate.PairSourceLabel` now exports the source label so the form and choice labels share `last used`.
- Updated the picking agents section of `docs/concepts/orchestrated-runs.md` and the Run button note in
  `docs/guides/herdr.md`.

## Deviations

None.

## Open issues

- A profile pair still adds a pair choice beside that profile's own choice. Collapsing them is still open.
- The All phases row takes its cadence from the first phase lineup, so a mixed roster whose first phase is change
  cadence hides the row's reviewers even when a later phase reviews.

## Next-phase notes

- Phase 3's warnings belong under the pair and review header lines. `pairLine` only renders the pair summary.
- `PairSourceLabel` is the shared mapping for `history` to `last used`; use it for any new source display.

## Commit

Start pair runs from the header

A resolved pair is a whole-run choice, so the screen opens where enter starts it and the header explains which pair and
why. The All phases row stops offering change-cadence reviewers that only run at the final gate.
