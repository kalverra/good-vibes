# Task 5 note

## Done

- `matchTerminal` in `internal/herdr/mod/panel.js` now skips a terminal labeled `gv.warm=1`, so the panel joins a role
  only to its live agent. Agent pills and the blocked-agent banner therefore never bind to a spare.
- `docs/guides/herdr.md` names the spare's alternate `-b` name, its `gv.warm=1` label, its temporary pane in the wall,
  and the label clearing on adoption.
- The mod check passes; `good-vibes docs lint` passes.

## Deviations

- The task says to validate with `herdr-app check internal/herdr/mod`. `docs/guides/herdr.md` already warns that
  checking the source folder writes `herdr.d.ts`, `gpui-kit.d.ts`, and `jsconfig.json` into it, where `//go:embed`
  would pick them up. I ran the `mod` check instead, `GOOD_VIBES_HERDR_CHECK=1 go test -count=1 -run
  '^TestCheckEmbeddedMod$' ./internal/herdr/`, which installs the embedded mod into a temp home and runs `herdr-app
  check` on that copy.

## Open issues

- A spare is hidden from role pills but still visible as a pane in the run's wall for the length of verify and review,
  as the design's "Two agents per role on screen" risk says.
- The check against a real OpenCode spare still stands: the spare's session may be read before its first prompt.

## Next-phase notes

- The only panel seam for role agents is `matchTerminal`; any new view that joins roles to terminals should use it (or
  apply the same `gv.warm` filter) or a spare can appear as the role.
- No script test covers the panel JS. Validation for mod changes is the `mod` verify check, not a direct `herdr-app
  check` on the source folder.
