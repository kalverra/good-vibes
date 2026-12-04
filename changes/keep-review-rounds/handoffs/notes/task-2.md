## Done

- Widened `finalFilePattern` to `^final-review-(?:r(\d+)-)?(\d+)\.md$` and set each final finding's round from the first group, so `final-review-r<k>-<n>.md` verdicts now carry `k`.
- Final findings now take part in `countRepeats`, giving `repeated_next_round` final-scope evidence while legacy `final-review-<n>.md` files stay at round 0 and out of the count.
- Added parser, cluster, and build tests covering new and legacy names, a final round-1 finding that repeats in round 2, and coverage counting every round's verdict file.
- Updated `docs/guides/analyze-reviews.md` to say final rounds count toward repeats and that runs from before this change kept only the last final verdict, so their final findings are partial.

## Deviations

None.

## Open issues

- `go run ./cmd/good-vibes docs lint` still reports a pre-existing `summary-short` warning in `docs/decisions/release/build-version.md`; it is unrelated to this task.

## Next-phase notes

- No later task follows in this phase. The change is ready for closeout.
- Legacy runs keep the old final verdict name and remain readable, but their final repeats cannot be recovered.

## Commit

feat(analyze): count final review rounds

Final verdicts were named only by reviewer, so every round overwrote the previous one and the analysis could never see a final finding repeat. Teaching the parser the round in `final-review-r<k>-<n>.md` makes those rounds countable without breaking legacy runs.
