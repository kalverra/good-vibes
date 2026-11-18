# Task 2: Signing screen, status indicator, and `LandSign` option

## Done

- The landing header now ends its branch metadata line with `signed` or `unsigned`, seeded from `LandOptions.Signed`.
- The ready view lists `Sign every commit` (`s`) only when `opts.Sign` is set, the branch is unsigned, and no problem is
  on screen; the recovery view keeps `s` for `LandStash`.
- `s` opens a signing screen that names the branch, commit count, and grouping and offers `Sign every commit`
  (`enter`/`s`) or `Back` (`b`/`esc`). Confirming sets `busy` and runs `opts.Sign(grouping)` through `tea.Exec` with a
  `signCommand` adapter, so GPG/SSH prompts get the terminal.
- A successful run returns to the ready view, sets `signed`, updates the commit count, hides the option, and leaves a
  `signed N commit(s) <grouping>` note. A failed run stays on the signing screen with the error and can be retried or
  left. A later `p` keeps the signed state the CLI already preserves in `landSession.cycle`.
- All landing screen tests now live in `internal/tui/land_test.go` (moved out of `tui_test.go`), plus new tests for the
  status header, signing success, back/cancel, retry after an error, and recovery-view `s` isolation.
- Updated `docs/concepts/orchestrated-runs.md`, `docs/reference/commands.md`, `docs/reference/config.md`, and
  `README.md` for the new key, status, and signing screen.

## Deviations

None.

## Open issues

- `go test` cannot drive `tea.Exec` itself. The tests exercise the same seam the screen uses (`signRequest().Run()`) and
  feed `signDoneMsg` back through `Update`, so a break in Bubble Tea's exec callback wiring would not be caught here.
- The signing screen's grouping is fixed at the current `m.grouping`; the design does not offer a grouping change on that
  screen. Use `p` before `s` to change it.
- `signRequest` and `signOptions` are the test seams. Keep them when adding choices to the signing screen.

## Next-phase notes

- `opts.Sign` stays non-nil after a successful signing because the CLI's `canSign` only knows the config mode. The screen
  must keep gating on `m.signed`; do not gate on `opts.Sign != nil`.
- The success note is cleared by the next keypress, like every other note on the screen.
- Run `go test ./internal/tui/ ./internal/cli/` and `go run ./cmd/good-vibes docs lint` after any further screen change;
  `docs/reference/commands.md` sits exactly at its 600-line budget, so trim elsewhere when adding landing prose.
