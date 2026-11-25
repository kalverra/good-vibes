# Task 3

## Done

- `orchestrate.ResolvePairs` now resolves a list in priority order: flag, profile, rating config, last-used history,
  then ranked suggestions. `PairInput` gained the run store, installed harnesses, and catalog candidates.
- History reads the newest run whose saved `pair.rating` matches and whose harnesses are still installed. Runs without a
  pair record are skipped.
- `SuggestPairs` ranks scored candidates by an IQ floor per rating, price for workers, and IQ then price for reviewers,
  preferring another family with a same-family fallback. A tier fallback handles catalogs with no IQ data.
- `tui.Catalog.PairCandidates` builds candidates from configured tier favorites plus discovered models with both a price
  and a quality score. `tui.Family` now owns the model-family keywords that `modelColor` and candidates share.
- `PlanStart` lists one `Pair · <name> · <source>` choice per resolved pair, in resolve order, where `by rating` used to
  be. `--no-pick` and `--print` take the first resolved pair.
- Gate fix: `rumdl` excludes `changes/**/handoffs/**` in both config copies, because handoff headings quote design tasks
  and cannot wrap, and the no-change guard already ignores handoff writes.

## Deviations

- Pair choices occupy the former `by rating` slot after single session, not before it as the approach prose said. The
  task's "in place of `by rating`" wins; the design bullet is corrected in place.
- A config, history, or suggested pair opens only an orchestrated run. A configured session keeps its single-session
  initial choice. A flag or profile pair still opens regardless, as before.
- `Pair` and `PairRecord` gained a non-saved `Reason` field so a suggestion's reason survives to the next phase's header
  line. The design's saved schema is unchanged.
- `PairInput` also carries an installed-harness set. History cannot check installation from candidates alone, because a
  history pair may name a harness with no priced or scored models.

## Open issues

- Phase 2's last task still owns header focus on a pair, the `Pair:` header line, and hiding change-cadence reviewers in
  `runPills`. It can read the reason from `StartChoice.Pair.Reason`.
- A profile pair still adds a pair choice beside that profile's own choice. The next task should collapse them.
- `--print` builds candidates from the cached catalog only, so with an empty cache only configured favorites can become
  suggestions.
- `PairCandidates` treats favorites as available when discovery never probed, so an offline screen still offers them. A
  probed missing harness contributes nothing.

## Next-phase notes

- `pairSourceName` maps `history` to `last used`; labels are already `Pair · <name> · <source>` with no name for a
  suggestion.
- `pairOpens` decides the initial pair choice. `selectInitialChoice` skips pair choices when `--profile` was passed.
- `Draft` already carries a suggestion record through `StartChoice.Pair`; editing run-wide still replaces it with
  `Source = "edited"` and drops the name and reason.
- Tests cover history ordering, an uninstalled history harness, a run with no pair record, suggestion dedupe, the IQ
  floors, family preference and fallback, the cheapest/strongest worker pairs with their best and cheapest reviewers,
  tier fallback, candidate building, and start-choice labels.

## Commit

Offer last-used and suggested start pairs

The start screen can now reuse the pair a matching run last saved and rank installed models into suggested pairs. Pair
choices replace the by-rating label so the lineup and its source stay visible before a run starts.
