# Phase 2: Phase 2: Last-used and suggested pairs on the start screen

## Done

### Task 3: Add the history source and `SuggestPairs` with `PairCandidate` built from `tui.Catalog`, move the family keywords into a shared `Family` helper, and list each resolved pair as a `StartChoice` in resolve order in place of `by rating`.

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

### Task 4: Open the form with header focus when the initial choice is a pair, let `enter` in the header submit, add the `Pair:` header line with source and reason, and hide change-cadence reviewers in `runPills`. Update the picking agents section of `docs/concepts/orchestrated-runs.md` and the Run button note in `docs/guides/herdr.md`.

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

### Task 3

- Pair choices occupy the former `by rating` slot after single session, not before it as the approach prose said. The
  task's "in place of `by rating`" wins; the design bullet is corrected in place.
- A config, history, or suggested pair opens only an orchestrated run. A configured session keeps its single-session
  initial choice. A flag or profile pair still opens regardless, as before.
- `Pair` and `PairRecord` gained a non-saved `Reason` field so a suggestion's reason survives to the next phase's header
  line. The design's saved schema is unchanged.
- `PairInput` also carries an installed-harness set. History cannot check installation from candidates alone, because a
  history pair may name a harness with no priced or scored models.

## Open issues

### Task 3

- Phase 2's last task still owns header focus on a pair, the `Pair:` header line, and hiding change-cadence reviewers in
  `runPills`. It can read the reason from `StartChoice.Pair.Reason`.
- A profile pair still adds a pair choice beside that profile's own choice. The next task should collapse them.
- `--print` builds candidates from the cached catalog only, so with an empty cache only configured favorites can become
  suggestions.
- `PairCandidates` treats favorites as available when discovery never probed, so an offline screen still offers them. A
  probed missing harness contributes nothing.

### Task 4

- A profile pair still adds a pair choice beside that profile's own choice. Collapsing them is still open.
- The All phases row takes its cadence from the first phase lineup, so a mixed roster whose first phase is change
  cadence hides the row's reviewers even when a later phase reviews.

## Next-phase notes

### Task 3

- `pairSourceName` maps `history` to `last used`; labels are already `Pair · <name> · <source>` with no name for a
  suggestion.
- `pairOpens` decides the initial pair choice. `selectInitialChoice` skips pair choices when `--profile` was passed.
- `Draft` already carries a suggestion record through `StartChoice.Pair`; editing run-wide still replaces it with
  `Source = "edited"` and drops the name and reason.
- Tests cover history ordering, an uninstalled history harness, a run with no pair record, suggestion dedupe, the IQ
  floors, family preference and fallback, the cheapest/strongest worker pairs with their best and cheapest reviewers,
  tier fallback, candidate building, and start-choice labels.

### Task 4

- Phase 3's warnings belong under the pair and review header lines. `pairLine` only renders the pair summary.
- `PairSourceLabel` is the shared mapping for `history` to `last used`; use it for any new source display.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/implement-sessions.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/guides/herdr.md`
- `docs/reference/config.md`
- `docs/reference/run-state.md`
- `internal/cli/implement.go`
- `internal/cli/implement_internal_test.go`
- `internal/cli/implement_test.go`
- `internal/cli/start_plan_characterization_test.go`
- `internal/orchestrate/draft_test.go`
- `internal/orchestrate/pair.go`
- `internal/orchestrate/pair_test.go`
- `internal/orchestrate/startplan.go`
- `internal/orchestrate/startplan_test.go`
- `internal/orchestrate/suggest.go`
- `internal/orchestrate/suggest_test.go`
- `internal/templates/files/rumdl.toml`
- `internal/tui/catalog.go`
- `internal/tui/form.go`
- `internal/tui/model_display.go`
- `internal/tui/pair_candidates_test.go`
- `internal/tui/tui_test.go`
- `rumdl.toml`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: lint reused, markdown 0s, test 1m7.6s, tidy 0s, docs 2.3s; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 1
