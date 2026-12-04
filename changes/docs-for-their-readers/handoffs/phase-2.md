# Phase 2: Phase 2: Move doc upkeep to the planner and one pass

## Done

### Task 2: Narrow the `design` skill's doc rule to edits a person or planner reads, never a generated doc, a local why, or list syncing. Drop the high-level doc read, the `docs for` step, the impact sweep, and the handoff doc lines from the `implement` skill. Docs: update `docs/concepts/implement-sessions.md`.

- Narrowed the `design` skill's doc rule: schedule a doc edit only when the change alters something a person or planner
  reads, and never for a generated doc or region, a local why, or a list kept in sync by hand.
- Removed the `ARCHITECTURE.md`/`GLOSSARY.md` read, the `docs for` step, the phase-end `docs impact` sweep, and the doc
  lines from the handoff **Done** section in the `implement` skill. It now says to work from the design and the code and
  edit only the docs a task names.
- Added a Docs section to `docs/concepts/implement-sessions.md` and changed the living-docs session bullet to the close
  step's one `docs impact` pass.
- Ran `good-vibes update`, which refreshed the repo's `gv-design` and `gv-implement` skills.

### Task 3: Add the session docs pass to the `close` skill: `docs impact --base <change base>`, judge, fix, and list verdicts in the close-out. Scope the `docs for` rule in `AGENTS.md` and the `agents.md` template to planners. Docs: update `docs/concepts/change-lifecycle.md`. Run `good-vibes update`.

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

### Task 2

- The design named only `docs/concepts/implement-sessions.md`, but the removed session sweep was described in the
  living-docs **Doc impact** section. Updated that section's session bullet so it does not stay stale.
- The close pass itself is Task 3's work. The new wording names it ahead of that task, so the close skill and
  `docs/concepts/change-lifecycle.md` must catch up next.

### Task 3

- The design named only the close skill and the concept doc, but `done` dropped any close-out section outside the five
  required ones. Added the fallback so the recorded verdicts are not lost, and added one sentence to the design's
  Approach saying so.
- A pre-existing `unparam` failure in `internal/check/check_test.go` failed the lint check. Removed the unused `version`
  parameter from the test helper so the gate passes.

## Open issues

### Task 2

- Task 3 must add the docs pass to the `close` skill and update `docs/concepts/change-lifecycle.md`, whose Step 4 still
  says manual runs update the docs each phase invalidates.
- The living-docs **Stay true** row still credits the final reviewer with judging docs; Phase 3 replaces it.

### Task 3

- `related` provenance still reads doc verdicts from the run summary only, not the close-out. A doc judged `still true`
  at session close will not appear in the ADR's `related` list unless the change also edited it. Phase 3 may touch
  provenance when it rewires the final gate.
- The living-docs **Stay true** row and the `docs` skill's Stay true principle still credit the final reviewer with
  judging docs; Phase 3 replaces them.
- `docs/concepts/living-docs.md` remains near its concept budget, so later phases should trim before adding prose.

## Next-phase notes

### Task 2

- `docs/concepts/living-docs.md` is 276 lines and close to its concept budget, so trim elsewhere before adding prose.
- After editing a skill template, rerun `good-vibes update` so `.agents/skills/` matches.

### Task 3

- Phase 3 adds the final gate docs pass with `prompts/final-docs.md` and the `docs-final` session. The `done` fallback
  stays for session changes; a run's summary still wins.
- After editing any skill template, rerun `good-vibes update` so the repo copies under `.agents/skills/` stay in step.

## Files touched

- `.agents/skills/gv-close/SKILL.md`
- `.agents/skills/gv-design/SKILL.md`
- `.agents/skills/gv-implement/SKILL.md`
- `docs/concepts/change-lifecycle.md`
- `docs/concepts/implement-sessions.md`
- `docs/concepts/living-docs.md`
- `internal/change/done.go`
- `internal/change/done_test.go`
- `internal/check/check_test.go`
- `internal/templates/files/skills/close/SKILL.md`
- `internal/templates/files/skills/design/SKILL.md`
- `internal/templates/files/skills/implement/SKILL.md`

## Run log

- Mode: 
- Checkpoints: task-2, task-3
- Verify: verify passed: gv-fix 500ms, lint reused, markdown reused, test reused, tidy 0s, docs reused; skipped: test-runs (no matching files), mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
