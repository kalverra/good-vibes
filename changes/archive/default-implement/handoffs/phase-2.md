# Phase 2 handoff

## Done

- `internal/harness` with the `Adapter` interface, `Request`/`Result`, `Lookup`, and `ErrUnsupported`.
- The Claude Code adapter runs `claude <prompt>` in the project directory with the caller's streams and reports the exit code.
- `good-vibes implement <slug>` with `--harness` and `--print`. A real run marks the change `implementing`; `--print` writes the prompt only.
- `App` gains `Stdin` and `Harnesses`, so the command can attach a terminal and tests can use a fake adapter.
- Tests cover the adapter against a fake `claude` script (prompt argv, working directory, exit codes, missing binary) and the command (`--print`, launch, status, exit codes, unknown harness, missing design).
- Docs: `docs/concepts/implement-sessions.md`, `docs/reference/commands.md`, `docs/concepts/change-lifecycle.md`, `docs/guides/getting-started.md`, and the README.

## Deviations

- `Plan.MarkStarted` runs after the harness name resolves, so a typo does not mark the change `implementing`.
- None otherwise.

## Open issues

- `--print` resolves the harness name but does not check that the binary is installed. That is deliberate: the prompt can be read or piped anywhere.
- `claude <prompt>` is interactive only as long as Claude Code treats a positional prompt that way. If that changes, only `internal/harness/claude.go` needs an update.
- The prompt says the agent writes the handoff; the default session does not verify it exists. `check` catches a missing phase handoff only indirectly (it does not check handoffs at all).

## Files touched

- `internal/harness/harness.go` (new)
- `internal/harness/claude.go` (new)
- `internal/harness/harness_test.go` (new)
- `internal/cli/implement.go` (new)
- `internal/cli/implement_test.go` (new)
- `internal/cli/cli.go`
- `internal/cli/cli_test.go`
- `docs/concepts/implement-sessions.md` (new)
- `docs/concepts/change-lifecycle.md`
- `docs/reference/commands.md`
- `docs/guides/getting-started.md`
- `docs/llms.txt`
- `README.md`

## Next-phase notes

- Phase 3 is the close-out: full tests, lint, `check`, `docs index`, then `good-vibes done default-implement`.
- Run `go run ./cmd/good-vibes implement default-implement --print` once more before closing; at that point it should refuse because every task is done, which is the expected edge.
- After `done`, the ADR lands at `docs/decisions/default-implement.md` and the folder moves to `changes/archive/default-implement/`.
