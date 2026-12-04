# Task 2: Refuse unfilled files at every gate

## Done

- `accept` now refuses a proposal whose core sections or proposal-stage lens sections hold only guidance comments, lists each gap by section title, and writes nothing.
- The `design` confirm path refuses an empty proposal or design section, a missing or empty design lens section, and a starter TODO before it changes the status.
- `implement.Validate` refuses the same proposal and design gaps through `change.UnfilledError`, so sessions, orchestrated starts, `--print`, and the start screen all stop.
- CLI and implement fixtures now fill template-built proposals and designs through `fillChange`, with `fillProposal` and `fillDesign` kept for targeted cases.
- `propose` prints the real slug in its `Next:` line, and `accept`, `design`, the lifecycle steps, and getting started describe the new refusals.

## Deviations

The design named one shared fixture helper. I added `fillChange` for whole-fixture filling, plus a narrower `fillSections` helper so a lens test can leave one lens gap open. The design also did not fix the order between TODO grammar and unfilled checks; `design` and `implement` still report a grammar error first, which keeps the existing bad-TODO tests focused.

## Open issues

- `docs/reference/change-files.md` and `GLOSSARY.md` still say only `check` reports an unfilled section. Task 1's note directed leaving that wording alone, but it now understates the refusal in `accept`, `design`, and `implement`.
- `good-vibes check` in the repo still warns that `docs/decisions/release/build-version.md` has a short summary; that predates this task.

## Next-phase notes

Phase 1 is complete. A later docs pass can broaden the change-files and glossary wording to name every refusing command.

## Commit

feat(change): refuse unfilled change files

Templates let an empty proposal or design reach acceptance, confirmation, and implementation. The shared empty-section rule now stops each gate and names the sections to fill, so a scaffolded change cannot move forward by accident.
