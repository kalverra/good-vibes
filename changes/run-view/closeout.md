# Close-out

## Consequences

- `status` text, `status --json`, `watch`, and the Herdr panel now read one run view from `internal/runview`. Progress,
  phase state, spend, lanes, and reviews therefore agree by construction instead of through four separate readers.
- The panel gets the same numbers as the JSON feed without re-deriving phase state or folding ranges in JavaScript. The
  binary owns those rules, and Go tests cover them.
- `status --json` goes to version 3. An installed panel at version 2 refuses the feed until `good-vibes herdr setup`
  runs, which is the intended upgrade path.
- A done run that has landed now reads the main tree, so `status` stops reporting a run and its land command once the
  work is merged. Before, a stale worktree copy could keep showing `(run)`.
- The feed reads a run once instead of twice, so `status --json` does less work per change.

## Alternatives considered

- **The feed as the shared source, with watch parsing JSON.** Rejected because Go readers would pay for a JSON round
  trip and be limited to the wire fields.
- **The view inside `internal/orchestrate`.** Rejected because it would put a cross-copy file reader into the run loop's
  package. No reader needs the view there.
- **Keeping `watch.Load` as a thin wrapper.** Rejected because it would be a pass-through with renamed types, leaving
  one more loader to update.
- **Keeping phase state and folding in `panel.js`.** Rejected because that leaves the one rule no Go code can test or
  share, and the panel would drift from `status`.

## Implementation notes

- The design's `runview.Lane` omitted the attempt and verify counters the panel's lane round label needs. The
  implementation added them, and `Position` gained `MaxVerifyFails` so `watch` keeps its verify budget without reading
  config.
- A done run with no extra ticks is treated as landed: `status` hides its run line and land command. This preserves the
  old `changeForRun` behavior through the new copy rule.
- A run record that cannot be read makes `runview.Load` fail. The feed reports the error on that change and shows no
  progress, where the old feed still counted the design's ticks.
- The 35-phase segment scenario is a direct view test rather than a checked-in fixture; the parallel fixture covers file
  loading, copy choice, lane ticks, and reviews.

## Follow-ups

- Check the panel by hand in Herdr against a live parallel run: folded ranges, unlanded notes, and active cards should
  match `status --json` segments.
- Consider whether a corrupt run record should degrade to the main copy's tick counts in the feed instead of showing no
  progress.
