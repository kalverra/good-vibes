## Changes

- Added `runview.Blocker.Summary`, `Next`, and the shared `RoleSummary`, `NextStep`, and `OneLine` helpers. Status,
  watch, the stopped report, and the dashboard now use them, and the local role, next-step, and one-line copies are
  gone. Every surface uses the same `role in Herdr agent <name> needs you` order.
- Cut the concept doc's `### Blocked turns` section to a short paragraph that links to
  `run-state.md#pending-and-blocker`, restored the 1240-line budget and its old reason, and removed state and resume
  detail that the new reference and command reference already own.

## Commit

Share blocker wording across run views

The view layers rebuilt the blocked role, agent, and recovery sentence separately, so their wording drifted between
status, watch, and the dashboard. One set of runview helpers now owns that text, and the concept doc points at the
run-state reference instead of restating the protocol so its original line budget holds.
