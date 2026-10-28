# Phase 1 handoff

## Done

- `change.LatestHandoff` returns the handoff with the highest `phase-<n>.md` number and reads its body. Missing folder or no matching files return nil.
- `change.Phase` carries `Number`, its 1-based position in the TODO, so handoff names no longer parse the heading text.
- `internal/implement` with `Prepare` and `Plan.MarkStarted`. `Prepare` is read-only and refuses a missing design, a bad TODO, an unconfirmed status, a rejected acceptance gate, a finished task list, and an empty harness name.
- The prompt builder renders the phase heading and tasks, the rules, the whole design, and the latest handoff.
- Tests cover handoff ordering, phase numbers, harness resolution, every refusal, prompt parts, and idempotent `MarkStarted`.

## Deviations

- The design said `Prepare` would validate the harness name through the registry. It resolves the name only; the command will call `harness.Lookup` before printing or launching. This keeps `internal/implement` free of process code and lets `--print` work without a harness installed. The design's **Session plan** section was updated.
- Added `Phase.Number` instead of a new TODO method, so the prompt and handoff name come from the parsed position.

## Open issues

- `Prepare` does not reject an unknown harness name. Phase 2 must call `harness.Lookup` on every path, including `--print`, so a typo fails there.
- `MarkStarted` cannot be reached with a status other than `designed` or `implementing`; its default branch is a guard only.

## Files touched

- `internal/change/handoff.go` (new)
- `internal/change/handoff_test.go` (new)
- `internal/change/todo.go`
- `internal/change/todo_test.go`
- `internal/implement/implement.go` (new)
- `internal/implement/prompt.go` (new)
- `internal/implement/implement_test.go` (new)

## Next-phase notes

- `Plan.Harness` is a name, not an adapter. The command owns lookup, error reporting, and the streams.
- Prompt tests assert on parts, not exact text, on purpose: the prompt is provisional.
- The handoff name for a phase is `phase-<Phase.Number>.md`.
