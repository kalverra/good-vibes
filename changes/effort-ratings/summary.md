---
slug: effort-ratings
run: 20261105-041516-effort-ratings
outcome: done
generated: 2026-11-05T05:35:11Z
---

# Run summary: effort-ratings

## Outcome

- Status: done
- Branch: effort-ratings
- Final verdict: opencode:top approved (blockers: 0, nits: 8)

## Totals

- Tasks: 7 of 7
- Phases: 3
- Checkpoints: 8
- Duration: 56m46s
- Cost: $—
- Input tokens: 0
- Output tokens: 0
- Cache read tokens: 0

## Phases

### Phase 1: Write and check ratings

Tasks:

- [x] Add `change.Effort`, `ParseEffort`, and `Badge`, the proposal `effort` key, the `Effort:` lines in `ParseTodo` with `EffortReason`, `Todo.PhaseEffort`, and `ChangeEffort`, plus `check` errors for bad levels. Cover them with parser, proposal, and check tests.
- [x] Update the proposal and design templates, the propose and design skills in `.agents/skills/` and `internal/templates/files/skills/`, and `docs/concepts/change-lifecycle.md` for the rating lines.

Phase totals: 2 checkpoints, 10m47s, $—, 0 input / 0 output / 0 cache tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

- `internal/change/effort.go` adds `Effort` with `easy`, `medium`, and `hard`, `ParseEffort`, and `Badge`. `ParseEffort`
  trims, folds case, treats an empty string as unrated, and returns an unknown level trimmed but otherwise unchanged so
  the error can show what the author wrote. `Badge` maps medium to `med`.
- `change.Meta` gains `Effort` behind the strict `effort` front matter key. `LoadProposal` normalizes a known level, and
  leaves an unknown one in place for `check`.
- `ParseTodo` reads a design-level `Effort: <level> (<reason>)` line under `## TODO` before the first phase, and a
  phase-level line under a phase heading before its tasks. Either line can come before or after `Parallel:` in any
  order. It stores the raw level, the reason, and the 1-based line on `Todo` and `Phase`. A line after the first task,
  or one with no level, stays prose.
- `Todo.PhaseEffort` falls back from the phase rating to the design rating. `change.EffectiveEffort` falls back from the
  design rating to the proposal rating.
- `check` reports an unknown level with rule `effort`, the file path, and the line for the proposal front matter, the
  design rating, and each phase rating. An unrated change passes.
- Tests cover the effort parser and badge, proposal load and round trip with case folding, an unknown proposal level
  surviving load, design and phase lines with both orders against `Parallel:`, prose after tasks, a missing level, a bad
  level kept raw, `PhaseEffort`, `EffectiveEffort`, and check findings for each of the three rating positions.
- The proposal template gains the commented `effort` line, the design template's TODO comment describes the rating
  lines, and the propose and design skills in `.agents/skills/` and `internal/templates/files/skills/` ask for the
  ratings and reasons. The template golden files match.
- `docs/concepts/change-lifecycle.md` documents the proposal key, the design and phase syntax, inheritance, and where a
  line stops being a rating.

### Phase 2: Pick run settings from ratings

Tasks:

- [x] Add `implement.effort` with validation, choose the run's profile from `--profile`, the change rating, `implement.profile`, then plain settings, and show the chosen profile and its source in `--print`. Add the precedence table test and a resume test that ignores later rating changes.
- [x] Add the `by effort` style choice with its per-phase `Roster`, `StyleChoice.Roster` in `rebuildRoster`, `PhaseLineup.Profile`, the same roster from `defaultSelection`, and badges with `from <profile>` on the start screen header and rows. Cover the screen, `--no-pick`, and `--print` with tests.
- [x] Docs: update `docs/reference/config.md` and `docs/concepts/orchestrated-runs.md` (profiles and picking agents).

Phase totals: 3 checkpoints, 25m23s, $—, 0 input / 0 output / 0 cache tokens

Checkpoints: task-3, task-4, task-5 Review fixes: 0 Integration checks: 0

#### Done

- `config.ImplementConfig` gains `Effort map[string]string` for `[implement.effort]`. Validation rejects a key that is
  not `easy`, `medium`, or `hard`, an empty profile name, and a name that no profile defines. A profile still cannot
  set `effort`; the unknown-setting check covers it. `defaults.toml` documents the map.
- `implement.Brief` carries `Effort` (the change's effective rating) and `DesignEffort`, plus `PhaseEffort` for the
  phase's own rating with the design fallback. `Inspect` fills them from `change.EffectiveEffort` and the parsed TODO.
- `withRunProfile` runs on a new orchestrated run and on `--print`. It reads the change rating from the store and
  chooses the profile through `runProfile`: `--profile`, then the mapped rating, then `implement.profile`, then the
  plain settings. When the choice differs from the initially loaded profile it reloads config with that profile and
  pins `implement.profile` so a `--set implement.profile` cannot win the scalar back. Resumes skip this path.
- `--print` prints `profile <name> (from <source>)`, with sources `--profile`, `effort <level>`, and
  `implement.profile`. Roster lines end in `; from <profile>` when a profile prefilled them.
- `effortChoice`, `effortRoster`, and `mappedProfile` build the `by effort` style. Its run lineup and final gate come
  from the chosen profile; its roster prefills each phase from that phase's rating's profile. An unmapped rating keeps
  the run lineup. The style is offered and selected initially when the mapping covers a rating the change uses and
  `--profile` is unset. `defaultSelection` returns the same choice, so `--no-pick` and `--print` match the screen.
- `tui.StyleChoice` gains `Roster`. `initRoster` adopts it for a new run and `rebuildRoster` refills every phase from it
  when the style changes. `orchestrate.PhaseLineup` gains the display-only `Profile` field.
- The start screen header shows the change's effort badge and `Profile: <name> (from <source>)`. Phase rows show a
  badge (muted when inherited), `from <profile>` for a prefilled row, and `edited` after a person changes the row.
  Editing a row, changing its cadence, or applying the lineup to every phase clears the prefilled profile.
- `--worker`, `--reviewer`, and `--no-reviewers` disable the per-phase prefill so they still fill every phase, while the
  run profile keeps its run-wide settings.
- Tests cover the profile precedence table, config validation for the map, the per-phase roster (hard phase, inherited
  easy phase, unmapped phase), the `by effort` choice in the start screen, `--no-pick`, `--print` from a design and a
  proposal rating, `--profile` and `--worker` overrides, resume after the rating and mapping change, and the TUI header,
  badges, profile clearing, and style switch.
- `docs/reference/config.md` and `docs/concepts/orchestrated-runs.md` document the map, precedence, `by effort` roster,
  and resume behavior.

### Phase 3: Show ratings in every view

Tasks:

- [x] Add the effort fields to `runview` (view, phase, segment) and the feed, the `EFFORT` column and rating lines in `status`, and the badges in the panel, `watch`, and the TUI dashboard. Update the feed golden file and the status, panel, watch, and dashboard tests.
- [x] Docs: update `docs/reference/commands.md` (status column, feed fields) and `docs/guides/herdr.md` (badges).

Phase totals: 3 checkpoints, 20m36s, $—, 0 input / 0 output / 0 cache tokens

Checkpoints: task-6, task-7, final Review fixes: 0 Integration checks: 0

#### Done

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

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open blockers: none

## Open nits

### final review

- `docs/concepts/change-lifecycle.md` was edited but keeps `last_verified: 2026-11-04`; the other four docs updated here moved to 2026-11-05, and this doc's `internal/change/*.go` and `internal/check/*.go` sources changed. Bump it or run `good-vibes docs stale`.
- `docs/reference/commands.md` says `status <slug>` prints the `depends on:` lines before the `effort <level> → profile <name>` line; `printStatus` prints the effort line first.
- `docs/concepts/orchestrated-runs.md` says the `by effort` style appears only when `implement.style = "orchestrated"`; `docs/reference/config.md` and `startChoices` also add it under the session style.
- the phase 1 task text in `changes/effort-ratings/design.md` still names `ChangeEffort`, while the approach and code use `change.EffectiveEffort`.
- `Brief.PhaseEffort` reimplements `Todo.PhaseEffort`'s phase-else-design fallback, and `DesignEffort` duplicates `todo.Effort` when the brief comes from `Inspect`. Delegate when `brief.todo` is set, or set `todo` on the hand-built print brief, so the fallback rule has one implementation.
- switching to the `by effort` style after startup on a single-phase design drops its prefilled roster because `changeStyle` gates planning on `canPlan()` (>1 phase), which clears `f.roster`; a style with a non-empty `Roster` should keep planning on.
- the start-screen `Profile: <name> (from <source>)` line is captured once from the initial choice, so switching to a named profile entry or the single-session style leaves a stale profile label (already noted in the phase 2 handoff).
- the effort scale is hardcoded in `internal/config/config.go` as well as `internal/change/effort.go` (and the panel JS), so the three-level list can drift; a tiny dependency-free package would give it one home.
- the `internal/runview/testdata/project/.good-vibes/` fixture and the `.gitignore` exception are unrelated to ratings and were carried through this change (noted in the phase 1 handoff); consider splitting them.
- `docs/concepts/change-lifecycle.md` still says `last_verified: 2026-11-04` after its content changed; the other four docs updated here moved to 2026-11-05, and this doc's `internal/change/*.go` and `internal/check/*.go` sources changed. Bump it so `good-vibes docs stale` does not flag it.
- `Brief.PhaseEffort` repeats `Todo.PhaseEffort`'s phase-else-design fallback, and `Brief.DesignEffort` repeats `Todo.Effort` when the brief comes from `Inspect`. Delegate when `brief.todo` is set, or set `todo` on the hand-built print brief, so the fallback rule has one implementation.
- switching to the `by effort` style after startup on a single-phase design drops its prefilled roster because `changeStyle` gates planning on `canPlan()` (>1 phase); a style with a non-empty `Roster` should keep planning on.
- the start-screen `Profile: <name> (from <source>)` line is captured once from the initial choice, so switching to a named profile entry or the single-session style leaves a stale label (already noted in the phase 2 handoff).
- the effort scale is hardcoded in `internal/config/config.go` as well as `internal/change/effort.go` (and the panel JS); a small dependency-free package would give the three-level list one home.
- the `internal/runview/testdata/project/.good-vibes/` fixture and the `.gitignore` exception are unrelated to ratings and were carried through this change; consider splitting them.
