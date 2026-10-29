# Phase 4: Guide and reference

## Done

- Replaced the Herdr guide. It now covers the zero-config sidebar, the opt-in runner, agent names, blocked turns,
  layout, pane lifetime, and transcripts. The "runner comes later" section is gone.
- Added `implement.runner` and `implement.herdr_split` to the config reference, with a paragraph on pane runners
  and blocked turns.
- The commands reference now says `implement.runner` chooses where turns run and how a blocked Herdr turn resumes.
- The README shows the `runner = "herdr"` config and the resume flow.
- Regenerated `docs/llms.txt`.

## Deviations

- The guide keeps the display and runner in one page. They share the pane, the toasts, and the same failure rules,
  so splitting them would duplicate the requirements.

## Open issues

- The guide says agent panes stay open; there is no command to close a whole run's panes. Users close them one by
  one.
- The guide does not show what a blocked pane looks like. Herdr's own UI already marks it `blocked`.

## Files touched

- `docs/guides/herdr.md`
- `docs/reference/config.md`
- `docs/reference/commands.md`
- `docs/llms.txt`
- `README.md`
- `changes/herdr-runner/design.md`

## Next-phase notes

- The change is ready for an end-to-end dogfood: a small change run through `runner = "herdr"` from a Herdr pane.
