# Design: Default implement and the Claude Code adapter

## Context

Milestone 2 closed the loop after implementation: docs, `check`, `done`, and the archive all work. The step before it is still manual. `default_harness` is documented but unread, and `good-vibes implement` appears in the README as coming next.

The plan leaves the default implement behavior provisional. It launches a harness interactively with a prompt built from the change. Orchestrated modes, worktrees, verify loops, and other adapters are Milestone 4, so this change must not grow into them.

What exists to build on:

- `change.Todo.Next` already returns the first unfinished phase and task.
- `change.Proposal` owns status. `StatusImplementing` exists but nothing sets it.
- `change.Change` knows the change folder and handoff folder, but not the files in it.
- `cli.App` already carries the clock and environment for tests.

## Approach

### Session context

`change` gains one read helper: `Change.LatestHandoff`. Handoffs are named `phase-<n>.md`, so the newest one is the file with the highest phase number. Files that do not match that name are ignored. No handoffs means nil, not an error.

Phase selection stays with the TODO parser. `Todo.Next` already gives the first unfinished task and its phase; `implement` needs nothing new for that.

### Session plan

A new `internal/implement` package turns a change into a session plan. Its interface is one function and one method:

```go
func Prepare(store *change.Store, cfg config.Config, slug, harness string) (*Plan, error)
func (p *Plan) MarkStarted() error
```

`Plan` holds the change, the chosen phase, the resolved harness name, and the prompt. `Prepare` is pure: it reads files and returns an error or a plan. `MarkStarted` is the only write, and it moves the proposal to `implementing`.

`Prepare` refuses before building anything when:

- the change does not exist, or the design is missing;
- the design's TODO does not parse or does not pass the Docs rule;
- the change is `done`, `rejected`, `proposed`, or `accepted` (a valid design must be confirmed with `good-vibes design` first);
- the acceptance gate is on and the audit fields are incomplete;
- every task is already done, so there is no phase to run or the harness name is empty.

The harness name comes from `--harness`, else `default_harness`. `Prepare` only resolves the name; the command asks the harness registry to validate it before printing or launching, so a typo fails even with `--print`. Keeping the registry out of `Prepare` leaves the package free of process concerns.

### Prompt

The prompt is text, not a template file, because it is provisional and sits close to the phase selection it describes. It has four parts:

1. The change slug, the phase name, and a pointer to the `implement` skill.
2. That phase's tasks with their checkbox state, so the agent sees the order.
3. The rules: tick a task only after its tests pass, stop at the end of the phase, write the handoff, run `check`, and leave status, commit, and archive to the binary.
4. The full design body and the latest handoff, verbatim.

The design is included whole rather than section by section. It is one page by the flow's own rule, and an agent that needs the risks or the approach gets them without a second read.

### Harness seam

`internal/harness` owns process startup:

```go
type Request struct {
    Dir    string
    Prompt string
    Stdin  io.Reader
    Stdout io.Writer
    Stderr io.Writer
}

type Result struct {
    ExitCode int
}

type Adapter interface {
    Name() string
    Run(ctx context.Context, req Request) (Result, error)
}
```

`Lookup(name)` returns the adapter for a name and an error listing the supported names. One adapter exists for Claude Code. It runs `claude <prompt>` in the project directory with the caller's terminal attached. The positional prompt opens an interactive session; `claude -p` is print mode and would exit, so it is not used here.

`Run` returns the harness exit code. A missing binary or a non-zero exit is an error. The seam is real because Milestone 4 adds adapters for OpenCode, `agy`, and a generic command template behind the same interface.

### Command

`good-vibes implement <slug> [--harness <name>] [--print]` stays thin:

1. Load config and the change store.
2. Call `implement.Prepare`.
3. With `--print`, write the prompt and stop. Nothing is written and the status does not change.
4. Otherwise call `Plan.MarkStarted`, then run the adapter with `cmd.Context()`.

`cli.App` gains `Stdin` and a `Harnesses` lookup function. `Stdin` goes to the adapter, and `Harnesses` defaults to `harness.Lookup` so tests can use a fake adapter instead of starting a real agent.

## Risks

- The default flow is provisional, so the prompt wording will change. Tests assert that each part is present, not the exact text.
- Interactive harnesses accept an initial prompt differently across versions. If Claude Code changes, only `internal/harness/claude.go` changes.
- The status moves to `implementing` before the process starts. If `claude` is missing, the change stays `implementing` even though nothing ran. Re-running `implement` is safe, and `status` still shows the next task.
- A long design makes a long prompt. That is acceptable at one page per change, and the whole design is the most useful context.
- The harness inherits the terminal. A harness that reads stdin forever keeps the command open; that is the intended interactive behavior.

## TODO

### Phase 1: Session plan and prompt

- [x] Add `Change.LatestHandoff` with phase-number ordering and tests
- [x] Add `internal/implement` with `Prepare`, the prompt builder, and `MarkStarted`
- [x] Cover phase selection, handoff selection, the prompt parts, and every refusal with tests
- [x] Docs: none (internal package; the command and its behavior land in phase 2)

### Phase 2: Harness seam and command

- [x] Add `internal/harness` with the adapter interface, registry, and Claude Code adapter
- [x] Test the Claude adapter against a fake `claude` binary, including argv, working directory, and exit codes
- [x] Add `good-vibes implement <slug>` with `--harness` and `--print`, plus `App.Stdin` and `App.Harnesses`
- [x] Test `--print`, unknown harnesses, status changes, and the prompt handed to a fake adapter
- [x] Run `good-vibes implement default-implement --print` against this change and read the prompt
- [x] Docs: add docs/concepts/implement-sessions.md and update docs/reference/commands.md
- [x] Docs: update docs/concepts/change-lifecycle.md and the README

### Phase 3: Close the change

- [x] Run `docs index`, the full test suite, lint, and `check`
- [x] Write `changes/default-implement/handoffs/phase-3.md`
- [x] Finish this change with `good-vibes done default-implement`
- [x] Docs: regenerate docs/llms.txt and review the generated ADR
