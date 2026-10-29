# Design: Herdr progress and notifications

## Context

`orchestrate.runner.report` is the single place a run writes progress. The run record already holds the change,
run id, mode, phase, task, round, and status. Herdr sets `HERDR_ENV=1` and `HERDR_PANE_ID` inside a managed
pane and exposes `herdr pane report-metadata` and `herdr notification show`.

The herdr *runner* (agents in panes) is milestone 6. This change only displays.

## Approach

### Package

Add `internal/herdr` with a small `Display` interface and one implementation:

```go
type Event struct {
    Change, Run, Mode string
    Phase, Task, Round int
}
type Display interface {
    Progress(Event)
    Stopped(Event, string)
    Done(Event)
}
```

`herdr.New(Options{Environ, Command, Stderr})` returns a reporter that is inert unless `HERDR_ENV=1` and
`HERDR_PANE_ID` are set. `Command` is injectable for tests; the default runs `herdr` with a short timeout.
Failures are warnings on stderr, once per run, and never returned.

### Reports

`Progress` calls:

```sh
herdr pane report-metadata "$HERDR_PANE_ID" --source good-vibes \
  --title "gv <change>" --state-label "working=p<phase> t<task> r<round>" \
  --token change=<change> --token run=<run> --token mode=<mode>
```

`Stopped` clears state labels, sets `blocked=<reason>` (shortened to fit the 80-character cap), and runs
`herdr notification show "good-vibes: <change> stopped" --body "<reason>" --sound request`.

`Done` clears state labels and sets `done=complete`. No toast: completion is not a stop.

`--seq` is omitted. A resumed process restarts its counter, and a lower sequence would make Herdr ignore the new
reports. One source per pane is enough ordering.

### Wiring

`orchestrate.Options` gains `Display herdr.Display`; nil builds one from `os.Environ` and names the package's
implementation. The runner calls `Progress` when a run starts, before each task round, and at phase changes;
`Stopped` in `stop`; `Done` in `finish`. The reporter bounds each call with a short timeout, so a canceled
run never waits on a toast.

The display never reads run files and never changes state. A failing `herdr` is invisible to the run result.

## Risks

- Herdr may change the metadata flags. Report failures are warnings, so the run survives; the guide points at
  `herdr pane report-metadata --help`.
- Long task text and stop reasons exceed the 80-character cap. Both are shortened before the call.
- Notifications during a headless CI run are impossible because `HERDR_ENV` is unset.
- Tests could depend on the developer's Herdr pane. `Options.Environ` and `Options.Command` are explicit in
  every test.

## TODO

### Phase 1: Reporter

- [x] Add `internal/herdr` with the event types, environment gating, and command assembly
- [x] Test disabled, progress, stopped, done, truncation, and command failure
- [x] Docs: none (internal API, documented with the run changes in phase 2)

### Phase 2: Run wiring

- [x] Add `orchestrate.Options.Display` and call it at start, task, stop, and finish
- [x] Add an orchestrate test with a fake display
- [x] Docs: update docs/concepts/orchestrated-runs.md

### Phase 3: Guide and reference

- [x] Add docs/guides/herdr.md with what the sidebar and toast show
- [x] Regenerate docs/llms.txt
- [x] Docs: add the guide, update README.md, and link it from the orchestrated-runs concept
