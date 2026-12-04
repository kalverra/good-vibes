# Task 3 note

## Done

- Added a Docs section to the `close` skill: run `good-vibes docs impact --base <change base>` before the close-out,
  update the stale docs, and record each verdict under `## Docs checked`. It skips the pass when a run summary exists.
- `done` now falls back to the close-out's `## Docs checked` when there is no run summary, so a session's verdicts reach
  the ADR. Added a test for the fallback.
- Updated `docs/concepts/change-lifecycle.md`: Step 4 now says manual runs edit only the docs a task names, Step 5 adds
  the session docs pass, and the Decisions section records either a summary's or a close-out's `Docs checked`.
- Confirmed `AGENTS.md` and the `agents.md` template already carry the planner-scoped `docs for` rule from Task 1;
  `good-vibes update` reported `AGENTS.md` unchanged.
- Ran `good-vibes update` to refresh `.agents/skills/gv-close/SKILL.md`.

## Deviations

- The design named only the close skill and the concept doc, but `done` dropped any close-out section outside the five
  required ones. Added the fallback so the recorded verdicts are not lost, and added one sentence to the design's
  Approach saying so.
- A pre-existing `unparam` failure in `internal/check/check_test.go` failed the lint check. Removed the unused `version`
  parameter from the test helper so the gate passes.

## Open issues

- `related` provenance still reads doc verdicts from the run summary only, not the close-out. A doc judged `still true`
  at session close will not appear in the ADR's `related` list unless the change also edited it. Phase 3 may touch
  provenance when it rewires the final gate.
- The living-docs **Stay true** row and the `docs` skill's Stay true principle still credit the final reviewer with
  judging docs; Phase 3 replaces them.
- `docs/concepts/living-docs.md` remains near its concept budget, so later phases should trim before adding prose.

## Next-phase notes

- Phase 3 adds the final gate docs pass with `prompts/final-docs.md` and the `docs-final` session. The `done` fallback
  stays for session changes; a run's summary still wins.
- After editing any skill template, rerun `good-vibes update` so the repo copies under `.agents/skills/` stay in step.

## Commit

feat(close): record session doc verdicts

Workers no longer sweep doc impact, so a manual change needed one place to judge its docs before closing. The close
skill now runs the pass and `done` carries its verdicts into the ADR instead of dropping them with the change folder.
