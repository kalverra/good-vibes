# Phase 1: Distinguish handoff notes from worker transcripts

## Done

- The handoff worker now writes `.good-vibes/runs/<id>/worker-handoff-p<n>.log`, matching the role-first names of other
  worker transcripts. Handoff content still goes to `changes/<slug>/handoffs/phase-<n>.md`.
- The successful multi-phase run test now checks that phases 1 and 2 create `worker-handoff-p1.log` and
  `worker-handoff-p2.log`, never the old `handoff-p<n>.log` names, while their Markdown handoffs still reach the
  checkpoint.
- A new handoff-turn failure test makes only `StepHandoff` exit non-zero. It checks that the stop reason names
  `worker-handoff-p1.log`, the transcript exists with the harness output, and the old handoff log name is absent.
- `docs/concepts/orchestrated-runs.md` now defines the Markdown handoff and the separate worker transcript, including in
  the stopping-and-observing section.
- `GLOSSARY.md` tightens **Handoff** to the Markdown note and adds **Transcript** for the run-folder debugging output.
- The embedded and `.agents` implement and close skills now tell readers to use `phase-<n>.md` for handoff content and
  reserve run-folder `.log` files for debugging. Each pair is identical. The `.agents` implement copy also picked up the
  template's `--style orchestrated` wording, which had been left behind as `--mode`.

## Deviations

None. The design named one call-site rename and the adjacent docs, and that is all the implementation needed.

## Open issues

None. The historical `handoff-p<n>.log` files in older run folders stay untouched on purpose.

## Files touched

- `internal/orchestrate/lane.go`
- `internal/orchestrate/run_test.go`
- `internal/templates/testdata/golden/skills/implement/SKILL.md`
- `internal/templates/testdata/golden/skills/close/SKILL.md`
- `docs/concepts/orchestrated-runs.md`
- `GLOSSARY.md`
- `internal/templates/files/skills/implement/SKILL.md`
- `internal/templates/files/skills/close/SKILL.md`
- `.agents/skills/implement/SKILL.md`
- `.agents/skills/close/SKILL.md`

## Next-phase notes

None. This was the change's only phase.
