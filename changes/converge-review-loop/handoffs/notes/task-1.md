# Task 1 note

## Done

- Added `harness.SessionProbe`; the runner's `roleAdapter` reports a session only while its live agent holds it, and the headless Claude and OpenCode adapters always resume.
- `promptDocs` now takes its adapter, clears a saved session the adapter cannot resume, and falls back to the full prompt for that turn.
- The final docs pass now runs on its own `docs` role and adapter built from reviewer 1's harness and model, including its own wall slot and retirement.
- Added a three-round hosted final-gate test where reviewer 1 and the docs pass each keep one agent, plus a lost-agent case that starts reviewer 1 fresh with the full prompt and standards.
- Updated the reviewer-prompt and final-gate sections of `docs/concepts/orchestrated-runs.md`.

## Deviations

- `roleAdapter.Resumes` also adopts a saved token when this process has no token yet but a live agent exists. That matches `keep`'s adoption rule and avoids replacing a live conversation after a process resume; a different live token or a missing agent still returns false.

## Open issues

None.

## Next-phase notes

- The next task adds `Request.System` and splits the reviewer prompts into system and turn text. `promptDocs` now has the adapter available at every call site, which is the seam that task needs.
- The docs pass prompt still carries the docs map and diff every round. Only the code reviewers use the slim prompt today; the docs-pass prompt split belongs with the later system-text work.

## Commit

feat(gate): give the docs pass its own agent

The docs pass and reviewer 1 shared one hosted role, so alternating between them stopped and restarted the agent even though both sessions looked live. Giving the docs pass its own role keeps each conversation alive, and asking the adapter whether a session still resumes makes a lost agent get the full prompt instead of a slim one.
