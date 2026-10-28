# Design: Harness adapters for batch runs

## Context

`internal/harness` has one interface and one adapter. `Request` carries a directory, a prompt, and three
streams. `Result` carries an exit code. `Lookup(name)` knows only `claude`, and the Claude adapter always runs
`claude <prompt>`, which is an interactive session.

The orchestrator needs three things this seam cannot give it: a run that exits when the agent is done, a way
to keep a reviewer from editing files, and a way to continue the same conversation on the next round. The plan
names three more adapters and a generic command template.

`internal/config` already accepts arbitrary tables keyed by name for doc types. The same shape fits harness
settings: `[harness.claude.tiers]` and `[harness.generic] command = [...]`.

## Approach

### Request and Result

Extend the existing interface. One `Run` handles both modes; no second interface.

```go
type Mode int
const (
    Interactive Mode = iota // terminal attached, user watches
    Batch                    // no terminal, exits when the turn ends
)

type Permissions int
const (
    Edit     Permissions = iota // file edits and shell
    ReadOnly                    // reads and verify commands
    Yolo                        // no permission checks; explicit opt-in
)

type Request struct {
    Dir         string
    Prompt      string
    Mode        Mode
    Model       string
    Session     string // resume this session; empty starts a new one
    Permissions Permissions
    Stdin       io.Reader
    Stdout      io.Writer
    Stderr      io.Writer
}

type Result struct {
    ExitCode int
    Session  string // session id reported by the harness, for the next call
}
```

`Mode` zero value is `Interactive`, so the default `implement` command keeps working unchanged. `Permissions`
zero value is `Edit`, which matches today's behavior.

### Adapters

`Lookup(name, Options)` returns an adapter. `Options` carries the per-harness config:

```go
type Options struct {
    Tiers   map[string]string // tier name -> model
    Command []string          // generic adapter argv template
}

func (o Options) Model(tier string) string
```

An unknown tier returns an empty model, which adapters omit, so a harness uses its own default.

Each adapter maps the abstract request onto its CLI:

| Harness | Interactive | Batch | Resume | Read-only |
|---|---|---|---|---|
| `claude` | `claude <prompt>` | `claude -p --output-format json <prompt>` | `--resume <id>` | `--permission-mode plan` |
| `opencode` | `opencode --prompt <prompt>` | `opencode run --format json <prompt>` | `--session <id>` | no write tools; `--agent` when configured |
| `agy` | `agy -i <prompt>` | `agy -p --output-format json <prompt>` | `--conversation <id>` | `--mode plan` |
| `generic` | same argv template | same argv template | `{session}` | template's choice |

Batch runs add `--model <model>` when the request names one. `Yolo` adds `--dangerously-skip-permissions` for
Claude and `agy`, and `--auto` for OpenCode. `Edit` adds `--permission-mode acceptEdits` for Claude and
`--mode accept-edits` for `agy`. Adapters append the prompt as the last argv element, never through a shell.

Batch output is JSON. Each adapter reads the session id from it when the harness reports one, accepting
`session_id`, `sessionId`, `conversation_id`, `conversationId`, or `id`. A harness that reports nothing returns
the requested session, so a caller that generates ids still keeps them. The raw output stays on the request's
streams; the caller tees it to a transcript.

The generic adapter expands `{prompt}`, `{dir}`, `{model}`, and `{session}` in its argv template. An unknown
`{...}` placeholder or a missing `{prompt}` is an error, so a typo fails before a process starts. It has no JSON
contract, so it supports no resume on its own; the template can place `{session}` itself.

### Registry and config

`Lookup` stays the only registry function, now with options. The CLI builds options from the merged config and
passes the same options for every lookup:

```toml
[harness.claude.tiers]
fast = "claude-haiku-4-5"
mid = "claude-sonnet-4-5"
top = "claude-opus-4-1"

[harness.generic]
command = ["my-agent", "--prompt", "{prompt}"]
```

`Config` gains `harness: map[string]HarnessConfig` with `tiers` and `command` leaves. The config schema learns
`harness.*.tiers.*` and `harness.*.command` through the existing reflection walk. A harness name with no table
uses empty options.

### Command

`cli.App.Harnesses` becomes `func(string, harness.Options) (harness.Adapter, error)`. The default wraps
`harness.Lookup`. `implement` builds `harness.Options` from the loaded config once and passes `Interactive`,
`Edit`, and no model or session. Its behavior and prompt do not change.

## Risks

- Harness flags move. Each adapter owns its argv, so a change stays in one file, and a fake binary in tests
  pins the contract.
- `opencode` JSON is a stream of events, not one object. The adapter tolerates a stream by scanning lines for a
  session id; a missing id is not an error.
- A read-only reviewer still needs `verify` commands. Claude's plan mode and `agy`'s plan mode allow reads and
  safe shell, but a project whose verify command writes to the repo could fail. That is a visible failure, not
  a silent edit.
- `Yolo` is a bypass. It is opt-in, prints a warning in the orchestrator, and is never the default.
- The generic adapter can run anything. It is the user's own config, and it is the documented escape hatch.

## TODO

### Phase 1: Request, options, and registry

- [x] Extend `harness.Request` and `Result` with mode, model, session, permissions, and session reporting
- [x] Add `Options` with tier lookup and change `Lookup` to take options
- [x] Add `harness` config leaves for tiers and the generic command, with tests
- [x] Update `cli.App.Harnesses` and `implement` to pass options, keeping interactive behavior
- [x] Docs: none (the user-facing behavior lands with the orchestrator)

### Phase 2: Claude, OpenCode, and Antigravity adapters

- [x] Add batch and permission flags to the Claude adapter and parse its JSON session id
- [x] Add the OpenCode adapter with session resume and JSON session parsing
- [x] Add the Antigravity adapter with conversation resume and permission modes
- [x] Test every adapter against a fake binary: argv, mode, permissions, resume, and exit codes
- [x] Docs: update docs/concepts/implement-sessions.md and docs/reference/config.md

### Phase 3: Generic adapter and close-out

- [x] Add the generic adapter with argv template expansion and clear errors
- [x] Test template expansion, unknown placeholders, cwd, and exit codes
- [x] Run the full suite, lint, `check`, and `docs index`
- [x] Write the phase-3 handoff and finish with `good-vibes done harness-adapters`
- [x] Docs: document the generic command, regenerate docs/llms.txt, and review the generated ADR
