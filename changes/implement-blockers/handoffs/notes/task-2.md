## Done

- `runview` now resolves one blocker for every reader: the sequential cursor's blocker, or the first blocked group lane
  in design order with its `-p<n>` role suffix. Each lane also carries its own resolved blocker.
- The status feed adds an optional `blocker` to the run and each lane, and the feed version stays at 9. Old runs with
  only `pending` and `stop_reason` keep the old fallback.
- `status`, the stopped-run report, `watch`, and the dashboard render the blocked role, question, remedy, next step,
  and resume command. The legacy Herdr multiplexer also gets `open: herdr agent focus <agent>`; the desktop leaves
  opening to the panel.
- The dashboard reads `EventStopped.Blocker` for live stops and falls back to the loaded run view, while its existing
  `a` attach key and resume semantics stay unchanged.
- Added `docs/reference/run-state.md` for the saved cursor and blocker, updated `docs/reference/commands.md` and
  `docs/concepts/orchestrated-runs.md`, and amended the architecture's **Storage and read models** section.

## Deviations

- The task named "the run-state reference", but no such doc existed. Added `docs/reference/run-state.md` and linked it
  from the command reference instead of expanding `commands.md` past its budget.
- `watch` now prints the resume command under a saved blocker, because the task asks for resume on every surface.

## Open issues

- The Herdr panel still infers the stopped role from `run.stop_reason`; Task 3 must read `run.blocker` and each
  `lane.blocker` instead.
- `EventStopped.Blocker.Role` is the cursor's unqualified role. The dashboard qualifies it with `event.phase` when
  `event.lane > 0`; the panel must do the same.
- The documented crash window remains: a process death after consuming a request and before saving the blocker leaves
  only the generic hosted block, though the question stays in the transcript.

## Next-phase notes

- Feed fields are `run.blocker` and `lane.blocker` with `role`, `agent`, `question`, `remedy`, `lane`, `phase`, `task`,
  and `step`. `lane` is omitted for the sequential lane, and the field is absent for an older run.
- The run-level blocker is the first blocked lane in design order, matching the existing first-stop-wins rule.
- Status and the stopped report only print the open line for the legacy multiplexer (`HERDR_ENV=1` with
  `HERDR_PANE_ID`). Desktop opening belongs to the panel.

## Commit

Show blocked questions in every run view

Blocked runs save a structured question, remedy, and agent beside the separate prompt-replay marker, but status, watch,
the stopped report, and the dashboard still showed only stop text. Resolve that blocker once in runview and carry it
through the additive feed field so every reader shows the same answer and supported recovery action.
