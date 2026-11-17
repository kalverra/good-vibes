## Done

- `PlanDone` refuses a `closeout.md` that still carries `draft: true` with
  `closeout.md is still a draft: read it, delete "draft: true", then close, or pass --force`. The check appends to the
  problem list beside `closeoutSections`, so a batch names it per slug and a change with other problems reports all of
  them.
- `--force` skips the draft check, as it skips the task, review, missing-close-out, final-gate, and existing-ADR
  checks. A forced close prints one `forced: skipped ...` line before the first close, naming each check it bypassed.
  The unfinished-run check and the ADR id clash still run.
- The ADR still contains no front matter from a draft, because the renderer reads sections only.
- `docs/reference/commands.md`, the `done` help text, and the `--force` flag description now describe the draft
  refusal and the notice.
- Tests: `TestDoneRefusesDraftCloseout` in `internal/change` and `internal/cli`, plus
  `TestPlanDoneNamesADraftBesideOtherProblems` for the accumulated-reason path.

## Deviations

- The design named the force message only under Risks, with no form. The task asks for it, so the message is one fixed
  line per command that lists every check `--force` bypasses, not only the ones that would have failed. The approach
  section now records the wording and that the unfinished-run and ADR-id checks are never skipped.

## Open issues

- The forced notice lists the skipped checks even when a listed check would have passed, because it reports what
  `--force` bypassed, not what would have failed. That keeps `PlanDone` from having to run every check twice.
- No test pins the `done` help text or the flag description; only `docs/reference/commands.md` is checked by docs lint.
- `docs/concepts/change-lifecycle.md` still describes `done`'s close-out refusal without the draft marker. The docs
  task owns the concept docs, so this task left it alone.

## Next-phase notes

- Phase 3 is untouched: `landSession.printDone` still prints `next: good-vibes close <slug>`, and `closeHint` does not
  exist yet. It should reuse `change.CloseoutFile` and `CloseoutIsDraft`.
- The close-out draft step still has no prose in `docs/concepts/orchestrated-runs.md`, and the Run summary section has
  no close-out bullet. The docs task owns both, plus `docs/reference/config.md`.
- `CloseoutLine` in `internal/orchestrate` remains the one formatter for the summary and `status`; this task added no
  run-side fields.
