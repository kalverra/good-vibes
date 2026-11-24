# Task 5

## Done

- The resume passage in `docs/concepts/orchestrated-runs.md` now names the run policy as the one place saved settings
  meet config, and says the loop, the resume plan, and every view read it.
- The saved verify-budget passage says the policy reads the budget back over config, so a resume and every view keep it
  after a config edit.
- The saved team-count passage says the policy reads the count back over config, so a resume keeps it when config
  changes.
- The doc stays inside its 1240-line budget and `good-vibes docs lint` passes.

## Deviations

None.

## Open issues

`docs/reference/config.md` still says a resume keeps the saved `implement.verify.max_fails` without naming the run
policy. This task was scoped to `docs/concepts/orchestrated-runs.md`.

## Next-phase notes

- This was the last task in the change; no code changed, so the existing checks stand.
- The close-out can describe the run policy as the one seam where saved settings meet config, with the loop, resume
  plan, views, feed, and CLI all reading it.

## Commit

Name the run policy in the resume docs

The loop, the resume plan, views, feed, and CLI now read one policy, so the docs must say where saved settings meet
config. Readers need to know a saved cadence, budget, land mode, or team count survives a config edit.
