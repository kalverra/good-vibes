# Phase 3: Show ratings in every view

## Done

- `runview` computes the change's effective rating once in `fill`, from the design's `Effort:` line else the proposal's
  `effort` key. Each design phase gets its effective rating, an `EffortInherited` flag, and the reason that supplied it.
  A phase that only a lane names falls back to the change rating.
- `runview.Segment` carries `Effort`, `EffortInherited`, and `EffortReason`, set only when every phase in the segment
  shares one rating. Mixed segments leave all three empty. A segment is inherited only when every phase inherited.
- The feed adds `effort` to each change and `effort`, `effort_inherited`, and `effort_reason` to each phase and segment.
  The fields are additive, so `feed.Version` stays at 3. The golden file and the feed fixtures carry ratings.
- `status` gains an `EFFORT` column after `STATUS` and shows the badge (`easy`, `med`, `hard`) or a blank cell. `status
  <slug>` and `implement --print` show `effort <level> → profile <name>` when a run has a profile, or `effort <level>`
  alone. Saved roster lines carry the phase badge and `; from <profile>` when a profile prefilled the row.
- `watch` shows the change badge in the header, the current phase badge on the phase line, and each lane's phase badge
  on its row.
- The TUI dashboard shows the change badge in the header and focus summary, and each phase badge in the compact plan
  and the phase line.
- The Herdr panel adds effort chips to the change switcher, the card header, folded done and queued segment rows, phase
  cards, and expanded phase rows. Labels are `easy`, `med`, and `hard`; inherited ratings are dim; hard uses the warning
  tone; the reason is the hover text. `phaseEntries` copies the feed's phase effort fields.
- Tests cover runview change, phase, inherited, and segment values; feed change, phase, and segment effort plus the
  updated golden file; the `status` table and detail output; the watch header, phase, and lane badges; the dashboard
  header and phase badges; and the start-screen roster badges.
- `docs/reference/commands.md` documents the `EFFORT` column, the detail line, and the feed fields with an example.
  `docs/guides/herdr.md` documents the switcher chip, header chip, phase and segment badges, tones, and hover text.

## Deviations

- The panel has no JavaScript test harness, so there are no panel render tests to update. The "panel tests" item in the
  design's verification is covered indirectly by the feed tests and the golden file, which prove the fields the panel
  reads. The chip drawing itself needs a person or a future JS harness.
- The design says `hard` uses the theme's warning tone. The Herdr theme has no warning token, so the chip uses `ansi3`,
  the tone the panel already uses for an in-progress change and other warning-like labels.
- The design's approach named only `Effort` for `runview.Segment`. The panel and feed need the inherited flag and reason
  too, so the segment carries all three. The design's approach now says so.
- `status <slug>` and `--print` print `effort <level> → profile <name>` whenever an effort and a profile are present.
  The profile can come from `--profile` or `implement.profile` rather than the rating, so the arrow describes the
  active profile, not always the rating's choice.

## Open issues

- The panel's effort chip is `flex-none`, so a narrow card truncates the title before it drops the chip. The design's
  panel-space risk has been corrected to say that.
- The panel change has no render tests, as above. Nothing yet guards the chip drawing; only the feed data behind it is
  tested.
- A phase that only a lane names takes the change rating and the design's reason. If a design is edited mid-run to drop
  that phase, the fallback labels it with the design's current rating rather than the rating it ran under.

## Next-phase notes

- Phase 3 is the last phase. The change is ready for close-out after the binary's checks pass.
- Feed `version` stays 3 because the effort fields are additive. A future breaking change to the feed still bumps it.
- Keep the badge and reason mapping in `runview`; views should not re-read the proposal or design for display. The panel
  reads the feed, `watch` and the dashboard read `runview`, and `status` reads both through `runview`.
- If a panel JS test harness is added, start with the switcher chip, card header chip, phase card, expanded phase row,
  and folded segment row, including the inherited and hover-text behavior.

## Files touched

- `docs/guides/herdr.md`
- `docs/reference/commands.md`
- `internal/cli/change_cmds.go`
- `internal/cli/implement.go`
- `internal/cli/implement_test.go`
- `internal/feed/feed.go`
- `internal/feed/feed_test.go`
- `internal/feed/testdata/document.golden.json`
- `internal/feed/testdata/project/changes/designed-change/design.md`
- `internal/feed/testdata/project/changes/designed-change/proposal.md`
- `internal/feed/testdata/project/changes/running-change/design.md`
- `internal/feed/testdata/project/changes/running-change/proposal.md`
- `internal/feed/testdata/project/good-vibes-worktrees/running-change/changes/running-change/design.md`
- `internal/feed/testdata/project/good-vibes-worktrees/running-change/changes/running-change/proposal.md`
- `internal/herdr/mod/panel.js`
- `internal/runview/runview.go`
- `internal/runview/runview_test.go`
- `internal/runview/testdata/project/.good-vibes/worktrees/parallel-change/changes/parallel-change/design.md`
- `internal/runview/testdata/project/.good-vibes/worktrees/parallel-change/changes/parallel-change/proposal.md`
- `internal/tui/dashboard_render.go`
- `internal/tui/tui_test.go`
- `internal/watch/render.go`
- `internal/watch/render_test.go`

## Run log

- Mode: 
- Checkpoints: task-6, task-7
- Verify: verify passed: docs 0s; skipped: lint (no matching files), test (no matching files)
- Rounds used: 1 of 2; verify failures: 0
