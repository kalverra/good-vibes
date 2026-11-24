## Done

- `ARCHITECTURE.md`'s code map now shows `closing` in both the entry-and-flow and orchestration diagrams, with prose naming it as the one module `cli` and `orchestrate` call to close a change.
- `docs/reference/commands.md` says `done` refreshes an existing docs index, lists the five checks `--force` skips on its `forced:` line, and names the checks `--force` cannot skip.
- `docs/concepts/change-lifecycle.md` step 6 adds the index refresh and the `--force` rules.
- `GLOSSARY.md` gains a `Close state` term, distinct from `Close-out`, with the saved statuses, the run's `close` field, and the saved task counts.

## Deviations

None. The glossary entry is an addition the high-level guard permits without amending `glossary`.

## Open issues

None.

## Next-phase notes

- This is the last task in phase 3. `good-vibes docs lint` and `good-vibes check` both pass with the edited docs.
- `docs/concepts/orchestrated-runs.md` already described auto-close refreshing docs indexes, so it needed no edit.

## Commit

Document the one close module

The code map, commands reference, lifecycle, and glossary still described two
close paths. They now name closing as the shared recipe and record the index
refresh and force rules that done adopted.
