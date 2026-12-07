## Commit

Fix fresh-once gate reuse and hand-run nudge

Resync could reuse a cached pass against a moved base, and a `fresh_paths` change
could still hit a matching stored pass, so both paths now prove the check fresh.
The hand-run nudge now names where it sits in the prompt and stops echoing the
full suite back to the final worker.
