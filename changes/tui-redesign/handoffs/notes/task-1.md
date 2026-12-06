# Task 1 notes

## Done

- Replaced the neon palette in `internal/tui/styles.go` with a calm base: default text,
  two grays, one accent, muted semantic `ok`/`warn`/`fail`, and quiet `read`/`edit`/`run`
  stream labels.
- Kept the old color identifiers as aliases to the new roles so the other TUI surfaces
  keep compiling until their phases migrate.
- Added shared helpers: `contentWidth`, `renderHeaderBar`, `renderFooterHints`,
  `riskStyle`/`riskBadge`, and `statusStyle`/`statusBadge`.
- Added `internal/tui/styles_test.go` covering narrow and wide widths, empty input,
  header truncation, footer clipping, and semantic risk/status mapping.
- Updated the hardcoded old accent/line hex values in
  `TestRoleFormFocusedPaneHasAccentBorder`.

## Deviations

- The task names only `styles.go`, but one existing test asserted the old palette hex
  values directly. Updating that assertion in `tui_test.go` was required; its behavioral
  intent is unchanged.

## Open issues

- `riskStyle`/`riskBadge` coexist with `ratingStyle`/`ratingBadge` in `form.go`. Today
  `ratingBadge` still renders low risk in `okStyle`, while the new risk helper renders it
  quiet. Phase 2 should reconcile the two so low risk stays quiet everywhere.
- `colorPink` and `colorCyan` now both alias the single accent. Remove them as each
  surface moves off the old names.
- `statusStyle` treats `running`/`working` as accent, `waiting`/`pending` as quiet, and
  `hold` as warn. Phase 3 can use those mappings for agent rows.
- The legacy `toolBadge` helper still renders uppercase verbs at width 5; only the colors
  are quiet now. Phase 3 owns the label casing and alignment change.

## Next-phase notes

- Call `contentWidth(termWidth, 88)` for single-column layouts and `96` for the phase
  customizer table.
- `renderHeaderBar` returns two lines (title/meta plus a full-width `─` rule). It keeps
  the meta when it fits and truncates the title first.
- `renderFooterHints` takes the existing `[]KeyHelp`, drops pairs that overflow, and
  clips a partial first pair with `…`; every output line stays within the given width.

## Commit

refactor(tui): calm palette and framing helpers

The old neon colors made every surface compete for attention and made status hard to
scan. A single quiet palette with one accent and reserved semantic tones gives the rest
of the TUI redesign a consistent base.
