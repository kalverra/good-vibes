# Phase 2 handoff: put the runner behind a host interface

## Done

- `internal/runner/runner.go` now defines the `host` interface (`probe`, `get`, `start`, `prompt`, `wait`, `read`) plus
  the shared `agentInfo` type, status constants, `probeTimeout`, and `transcriptLines`.
- `Runner` holds a `host` instead of a `*client`, parent pane, and split direction. `New` still validates the run id and
  worktree first, then chooses a host with `newHost`, probes it once, and keeps today's "the herdr CLI is not usable"
  wrapping.
- `newHost` calls `herdr.Detect(opts.Environ)`. A core target is staged for Phase 3 and returns "the Herdr desktop app
  is not supported yet". Every other target goes through the legacy host, so a missing `HERDR_ENV` or `HERDR_PANE_ID`
  still produces today's exact errors.
- `roleAdapter` now makes every Herdr call through `a.runner.host`. It no longer holds a pane, and `ensure` builds the
  start command with `starter.Start` before handing it to `host.start`.
- `internal/runner/legacy.go` replaces `internal/runner/client.go`. It holds the old `client`, JSON envelope handling,
  `legacyHost`, and `newLegacyHost`, which keeps today's `HERDR_ENV`, parent-pane, and split validation plus the
  `Options.Command` injection. `legacyHost.start` splits the pane, starts the agent, maps `agent_not_ready` to a startup
  block that keeps the pane, and closes the pane on other start failures.
- No test files changed. `go test -count=1 ./internal/runner ./internal/orchestrate` passes, as does
  `go test -count=1 ./...`. `gofmt`, `go vet`, and `golangci-lint` are clean.
- Docs: none. `good-vibes docs lint` is `ok`; the behavior is unchanged, so the Herdr guide stays accurate for now.

## Deviations

- The two code bullets of this phase landed together in the first task. Moving `client` behind `legacyHost` while
  `roleAdapter` still called `client` would not compile, so the interface and its callers changed in one step. The
  remaining tasks were verification only.
- Pane-split errors now name the agent (`gv-w-…`) instead of the role. The design's `host.start` signature has no role
  parameter, and no test asserts the old text. Turn semantics are unchanged.
- `starter.Start` now runs before the pane split. A harness that fails to build its command leaves no pane open; before,
  a pane was split and immediately closed. The end state is the same.
- A core target now fails with "the Herdr desktop app is not supported yet" instead of the old "HERDR_ENV is not 1".
  That is the staged Phase 3 seam. `newHost` sends non-core targets, including `TargetNone`, through the legacy host on
  purpose so `HERDR_ENV=1` without a pane still reports `HERDR_PANE_ID` and test expectations stay unchanged.
- `host.start` receives the whole `harness.Command`, but the legacy host passes only `cmd.Args` to `agent start`. The
  multiplexer identifies the harness with `--kind`, so this matches today's behavior. The core host will use `cmd.Bin`.

## Open issues

- Phase 3 must replace `newHost`'s `TargetCore` error branch with the core host. The legacy branch should stay the
  default so today's errors survive.
- `Options` has no terminal field. The core host needs `herdr.Detect(opts.Environ).Terminal` for `start` labels and `hc`
  calls, or a new option carrying it. Calling `Detect` again agrees with the display path.
- `Options.Command` is legacy-shaped: one stdout stream, no stderr, and it runs `herdr`. The core host needs its own
  injected `hc` command that returns stdout, stderr, and the exec error, because JSON can arrive on either stream.
- `checkAgent` compares `Kind` and `Cwd` for every host. The core host must fill `Kind` from the `gv.harness` label and
  `Cwd` from `hc get` so a wrong harness or wrong worktree is still rejected.
- `agentInfo.Pane`, `Options.ParentPane`, and `Options.Split` are legacy-only. The core host ignores them, but
  `orchestrate` still passes and reports the split direction at setup; Phase 3 fixes that report.

## Files touched

- `internal/runner/runner.go`
- `internal/runner/legacy.go` (new, replaces `internal/runner/client.go`)
- `internal/runner/client.go` (deleted)
- `changes/herdr-app/design.md` (Phase 2 checkboxes, owned by the binary)

## Next-phase notes

- Add `internal/runner/core.go` implementing the existing `host` interface with `hc`, and return it from `newHost` for
  `TargetCore`.
- `start` is
  `hc run --bg --json --name <n> --cwd <worktree> --label gv.run=<id> --label gv.harness=<harness> -- <cmd.Bin> <cmd.Args...>`.
  Send no task in `run`; the prompt stays in `prompt`.
- `get` is `hc get <n> --json`; treat a missing or `finished` terminal as not found, and fill `Kind` from the
  `gv.harness` label so `checkAgent` keeps working.
- `prompt` and `wait` need the timeout loop: while the reply says `ended: false` and the context has time left, call
  `hc wait` again. `not_started` should read the status: `blocked` is a blocked turn, anything else is an error naming
  the agent. An `error` status is a turn error that tells the person to inspect the agent and resume.
- `read` is `hc read <n> --lines N`.
- `hc wait` ends on `blocked`, unlike `herdr agent wait`. That is the one intended behavior change; `roleAdapter`
  already treats a blocked settle as a stop, so no turn-logic change should be needed.
- Add `internal/runner/core_test.go` with a fake `hc`, then update the setup report in `internal/orchestrate/run.go` and
  the Herdr/config docs.

## Run log

- Mode: balanced
- Checkpoints: task-7, task-8, task-9, task-10
- Verify: passed
- Rounds used: 1 of 3

## Reviewer check

- Reviewer 1 (agy@gemini-3.8-flash-medium): approved
