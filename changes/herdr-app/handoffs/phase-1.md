# Phase 1 handoff: report run status to the desktop app

## Done

- Confirmed OSC 7501 against a live herdr-core (`hc` 0.1.17). A report is `ESC ] 7501 ; key=value(:key=value)* ESC \`;
  `state` is required; `msg` and `title` are standard base64 of UTF-8; a report with bad base64 or a control character
  is dropped whole. `hc label <t> k=v` sets labels. A blocked report fired the app's own note.
- Confirmed status lifetime: `hc get <t> --json` returns `status: null` after the program exits for every state, `done`
  included. `reported` stays true. So the working badge shows while good-vibes runs, the stop fires the app's note and
  sound at the transition, and no badge outlives the process.
- `internal/herdr/target.go`: `Detect` reads `HC_TERMINAL_ID` (desktop app, wins) then `HERDR_ENV=1` with
  `HERDR_PANE_ID` (multiplexer), else none. Table tests cover core, legacy, both, neither, and the malformed cases.
- `internal/herdr/core.go`: `CoreDisplay` writes one OSC record per event to an injected `io.Writer` (default
  `/dev/tty`), sets `gv.change` and `gv.run` labels through an injected `hc` command once, and warns once on a failed
  write or label. Progress shows `working` with `gv <slug>` and `p<phase> t<task> r<round>` (or `starting`), stop shows
  `blocked` with the reason on one line, finish shows `done`.
- `internal/herdr/core_test.go` covers progress, stop, done, multi-line and control-character reasons, the protocol's
  decoded and encoded size limits, labels-once, failed writes, failed labels, and inertness without a terminal.
- `internal/herdr/herdr.go`: the legacy reporter now asks `Detect` first, so it stays quiet when the desktop app wins.
- `internal/orchestrate/run.go`: `newDisplay` builds the core display for `TargetCore`, the legacy reporter otherwise,
  and the injected display when one is given.
- `docs/guides/herdr.md` now covers both products: how the target is chosen, the desktop-app status behavior and its
  lifetime, the multiplexer sidebar, and separate runner requirements. `docs/llms.txt` regenerated.

## Deviations

- The design named `internal/orchestrate/run_test.go` for the `newDisplay` test. That file is `package orchestrate_test`
  and cannot call the unexported function, so the test lives in `internal/orchestrate/display_test.go` in
  `package orchestrate`. It asserts the core/legacy/none choice and that an injected display wins.
- Every core record repeats `app` and `title`, not just `Progress`. The protocol replaces a record whole, so a bare
  `state=done` would drop the app grouping and title.
- The legacy reporter is inert when `HC_TERMINAL_ID` is also set, matching `Detect`'s precedence. Previously it only
  checked `HERDR_ENV`.

## Open issues

- The app's runner still refuses to start in the desktop app. `runner = "herdr"` and `herdr_split` are multiplexer-only
  until Phase 3; the guide says so.
- `done` does not outlive the process either, not just `blocked` as the design guessed. The guide states the badge
  clears on exit and the stop note remains. If a lasting badge matters later, it needs a kept terminal or an app panel,
  both outside this change.
- Phase 2's `host` seam should call `herdr.Detect`, not read `HERDR_ENV` directly, so the display and the runner cannot
  disagree on the target.

## Files touched

- `internal/herdr/target.go`, `internal/herdr/target_test.go`
- `internal/herdr/core.go`, `internal/herdr/core_test.go`
- `internal/herdr/herdr.go`, `internal/herdr/herdr_test.go`
- `internal/orchestrate/run.go`, `internal/orchestrate/display_test.go`
- `docs/guides/herdr.md`, `docs/llms.txt`
- `changes/herdr-app/design.md` (Phase 1 checkboxes)

## Next-phase notes

- Phase 2 is a pure refactor: the legacy host keeps today's commands and errors, and no test expectations change.
- Phase 3's core host needs the terminal address from `herdr.Detect` for `start`, and should keep the `gv.harness` label
  so `checkAgent` can reject a wrong harness. `hc wait` ends on `blocked`, which is the one intentional behavior change.
- Live checks ran from inside the desktop app (`HC_TERMINAL_ID=t18`): `hc get` showed the decoded status, the labels,
  and the app's blocked note.
