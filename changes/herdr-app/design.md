# Design: Integrate with the Herdr desktop app

## Context

Two packages talk to Herdr today, both through the older `herdr` multiplexer CLI:

- `internal/herdr` is the run's display. `Reporter` writes pane metadata (`herdr pane report-metadata`) and a stop toast
  (`herdr notification show`). It is inert unless `HERDR_ENV=1` and `HERDR_PANE_ID` are set. `orchestrate` builds it in
  `newDisplay` behind the `herdr.Display` interface.
- `internal/runner` hosts worker and reviewer turns. `client` wraps `herdr pane split`, `agent start`,
  `agent prompt --wait`, `agent wait`, `agent get`, and `agent read`. `roleAdapter` holds the turn logic: find or start
  the agent, settle an earlier turn, prompt, stop on `blocked`, copy a transcript, and resume. `New` refuses to start
  without `HERDR_ENV=1`.

The desktop app sets neither variable. Its terminals run on herdr-core, `hc`, and carry `HC_TERMINAL_ID` (for example
`t16`) and `HC_TERMINAL_SOCKET`. Facts about `hc` that shape the design:

- A program reports its own status by writing OSC 7501 to its terminal. States are `idle`, `working`, `done`, `blocked`,
  and `error`, with optional `app`, `msg`, `title`, `kind`, and `progress`. There is no `hc` command to report for
  another terminal. The app shows blocked agents with its own toast and sound.
- `hc run --bg --name <n> --cwd <dir> --label k=v -- <argv>` starts a child of the calling terminal. Names are 1-32 of
  `a-z 0-9 - _`, unique among live terminals, so `gv-w-3f2a1c` fits. Children end when the parent terminal ends, appear
  as sub-agents in the parent's tab, and get no pane unless a person keeps one.
- `hc get <t> --json` returns `status.state`, `cwd`, `argv`, `labels`, and `state` (`live` or `finished`).
- `hc send --wait <t> <text>` submits a turn and waits for it. It refuses a blocked agent without `--force`.
  `hc wait <t>` ends on any non-working status, including `blocked`. Both check in after `--timeout` seconds (default
  180) with `reason: timeout` and `ended: false`. A send that never started reports `not_started`.
- `hc read <t> --lines N` prints screen and history as text.

## Approach

**Pick the target from the environment.** `HC_TERMINAL_ID` set means the desktop app (core). Else `HERDR_ENV=1` with a
pane id means the multiplexer (legacy). Else nothing. Core wins when both are set. One small function in
`internal/herdr` decides; the display and the runner both call it, so they always agree. `runner = "herdr"` keeps its
meaning: host agents in whatever Herdr this run sits in. No new config key.

**Display.** Add a core display beside `Reporter`, behind the existing `herdr.Display` interface. It writes OSC 7501
records to the controlling terminal, `/dev/tty`, not to stdout, so the dashboard's renderer never sees the bytes. Each
record is one `write` call.

| Event | Record |
|---|---|
| `Progress` | `state=working`, `app=good-vibes`, `title=gv <slug>`, `msg=p<phase> t<task> r<round>` |
| `Stopped` | `state=blocked`, `msg=<reason>` |
| `Done` | `state=done` |

It also sets `gv.change` and `gv.run` labels on its own terminal once, with `hc label`, so a later Herdr panel can find
runs. No toast of our own: the app raises one for `blocked`. A failed write or label warns once, like `Reporter`.
`newDisplay` returns the core display, the legacy reporter, or an inert one by target.

**Runner.** Split `client` into a `host` interface that `roleAdapter` uses, with two implementations:

```go
type host interface {
    probe(ctx context.Context) error
    get(ctx context.Context, name string) (agentInfo, bool, error)
    start(ctx context.Context, name string, cmd harness.Command, harnessName string) (agentInfo, error)
    prompt(ctx context.Context, name, text string) (agentInfo, error) // settled or blocked
    wait(ctx context.Context, name string) (agentInfo, error)
    read(ctx context.Context, name string, lines int) (string, error)
}
```

The legacy host is today's `client` plus pane split and close, moved behind the interface with no behavior change. The
core host maps:

- `start` →
  `hc run --bg --json --name <n> --cwd <worktree> --label gv.run=<id> --label gv.harness=<harness> -- <bin> <args...>`.
  No task in `run`: the prompt goes through `prompt` so the existing dialog and resume logic still applies.
- `get` → `hc get <n> --json`. Missing or `finished` is "not found". `Kind` comes from the `gv.harness` label, so
  `checkAgent` keeps rejecting a name that runs the wrong harness.
- `prompt` → `hc send --wait --json --timeout <s> <n> <text>`, then `hc wait` again while `ended` is false and the
  context has time left. `not_started` reads status: `blocked` is a blocked turn; anything else is an error naming the
  agent.
- `wait` → `hc wait` with the same timeout loop.
- `read` → `hc read <n> --lines N`.
- `error` status maps to a turn error that names the agent and tells the person to inspect it and resume.

One behavior differs: `hc wait` ends on `blocked`, where `herdr agent wait` kept waiting. Under core, a dialog that
appears during a settle stops the run like any other block. The stop reason and resume flow are unchanged.

`herdr_split` applies only to the legacy host. Core agents are sub-agents of the run's terminal; a person opens one from
the agents list, or keeps it as a pane.

## Verification

Run integration and OSC reporter tests:

```sh
go test ./internal/herdr/...
```

## Risks

- **The OSC 7501 payload is not documented in the app's files.** The `hc` binary shows `ESC ] 7501 ;` with `key=value`
  fields and a query form. Phase 1 starts by confirming the exact syntax against a live core and records it in a code
  comment and test. If it cannot be confirmed, the display ships labels only and the guide says so.
- **Status may clear when good-vibes exits.** The schema says status is null "after it exited", and a stop exits the
  process. If the blocked badge vanishes with the process, the app's toast still fired at the transition. Phase 1 checks
  this by hand and the guide states what a person sees.
- **Children die with the parent terminal.** Closing the run's tab ends its agents; a resume then starts fresh agents,
  as a missing pane does today. That is the intended trade for not leaving orphans.
- **The app changes fast (0.1.x).** All core calls go through one `hc` command function with JSON decoding in one place.
  A changed field shows as a decode error naming the `hc` command, not a silent wrong state.

## TODO

### Phase 1: Report run status to the desktop app

- [x] Confirm the OSC 7501 syntax and whether status survives process exit, using a live `hc` terminal; record both in a
      comment in `internal/herdr/core.go`
- [x] Add target detection in `internal/herdr/target.go` with table tests for core, legacy, both, and neither
- [x] Add the core display in `internal/herdr/core.go`: OSC records to an injected tty writer, labels through an
  injected `hc` command, one warning on failure
- [x] Add `internal/herdr/core_test.go` covering progress, stop, done, multi-line reasons, and failed writes
- [x] Make `orchestrate.newDisplay` choose the display by target and cover it in `internal/orchestrate/run_test.go`
- [x] Docs: update `docs/guides/herdr.md` with a desktop-app section for status

### Phase 2: Put the runner behind a host interface

- [ ] Add the `host` interface and move `client` and pane handling into a legacy host in `internal/runner/legacy.go`
- [ ] Make `roleAdapter` and `Runner` use `host`; `New` picks the host from the target and keeps today's errors for the
      legacy path
- [ ] Run `go test ./internal/runner ./internal/orchestrate` with no test expectation changes
- [ ] Docs: none (refactor only; behavior is unchanged)

### Phase 3: Run agents through herdr-core

- [ ] Add the core host in `internal/runner/core.go`: `hc` command, JSON decoding, timeout loop, and status mapping
- [ ] Add `internal/runner/core_test.go` with a fake `hc` covering start, resume of a live agent, wrong harness, startup
      dialog, blocked during settle, `not_started`, `error`, timeout check-ins, and transcript reads
- [ ] Report the core runner at setup in `internal/orchestrate/run.go` without the split direction
- [ ] Docs: update `docs/guides/herdr.md` for agents as sub-agents, and `docs/reference/config.md` to say `herdr_split`
      applies to the multiplexer only
