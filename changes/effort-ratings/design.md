# Design: Rate changes and phases by effort

## Context

This design builds on `change-review-cadence`. After it, a `PhaseLineup` carries `Cadence`, the start screen edits it
per phase, and `runview`, the feed, the panel, `watch`, and the TUI dashboard show per-phase review timing.

- **Proposal front matter.** `change.Meta` (`internal/change/proposal.go`) is decoded strictly, so an unknown key such
  as `effort` fails to load today.
- **Design.** `design.md` has no front matter. `change.ParseTodo` (`todo.go`) reads `###` phases, task lines, and a
  `Parallel: <name>` line placed under a phase heading before its tasks. Prose in the TODO is ignored.
  `docs/concepts/change-lifecycle.md` documents this grammar.
- **Check.** `internal/check` validates groups and `depends_on`.
- **Profiles.** `config.Load` lays a named profile over the plain settings. `implement.profile` names the default, and
  `--profile` overrides it. The CLI builds `profiles map[string]config.Config`. `startChoices` (`cli/implement.go`)
  turns it into `tui.StyleChoice` values (single session, current config, and one per profile), each with `Roles` and
  `Final`. The form's `rebuildRoster` fills every phase from the chosen style's `Roles`. `defaultSelection` is the same
  choice when the start screen is skipped (`--no-pick`, `--print`, no terminal).
- **Run state.** `Run.Profile` saves the profile name, and `RunSettings` saves its values. `Run.Roster` saves each
  phase's lineup. A resume uses what was saved.
- **Templates and skills.** `internal/templates/files/{proposal,design}.md` scaffold new files.
  `internal/templates/files/skills/` ships the skills to other projects. `.agents/skills/` is this repo's copy, and
  `.claude/skills` links to it.

## Approach

### The scale

```go
// Effort is an author's rating of how hard a change or phase is.
type Effort string

const (
	EffortEasy   Effort = "easy"
	EffortMedium Effort = "medium"
	EffortHard   Effort = "hard"
)

func ParseEffort(s string) (Effort, bool) // trims, folds case; "" is valid and means unrated
func (e Effort) Badge() string             // "easy", "med", "hard", or ""
```

### Where ratings are written

- **Proposal:** front matter `effort: medium`. `Meta` gains `Effort Effort \`yaml:"effort,omitempty"\``. The skill asks
  for one sentence in the Decision that says why.
- **Design:** an `Effort: hard (rewrites the run loop)` line directly under `## TODO`, before the first phase.
- **Phase:** the same line under a phase heading, before its tasks, next to `Parallel:` in any order.

The first word is the level, and the rest is the reason. `ParseTodo` stores the raw level on `Todo.Effort` and
`Phase.Effort`, and the reason on `EffortReason`. It never fails on a bad level, which matches how it reads `Parallel:`.
`check` reports the bad level instead. Two helpers give the effective ratings:

```go
func (t *Todo) PhaseEffort(p Phase) Effort // the phase's own rating, else the design's
func EffectiveEffort(design *Todo, meta Meta) Effort // the design's rating, else the proposal's
```

`Todo` and `Phase` also keep the 1-based line of each rating line, so `check` can name it.

A design written after the proposal replaces the proposal's guess. Neither file is rewritten to match the other.

### Ratings pick profiles

`[implement]` gains a map from rating to profile name:

```toml
[implement.effort]
easy = "quick"
medium = "steady"
hard = "careful"
```

`config` validation rejects a key that is not a level and a value that names no profile. A profile cannot set `effort`.
Unmapped levels and unrated changes fall through to the next source.

The **run's profile** comes from, in order: `--profile`, the change's rating mapped through `implement.effort`,
`implement.profile`, then plain settings. This differs from the proposal, which ranked `implement.profile` above the
rating. If it stayed above, setting any default profile would silently switch ratings off, and the rating is the more
specific signal for this change. The CLI reads the change's rating from the change store, then reloads config with the
chosen profile name. `Run.Profile` saves it, so a resume never re-reads ratings.

The **phase roster** comes from a new style choice. `effortChoice(cfg, profiles, brief)` in the CLI builds a
`tui.StyleChoice` labeled `by effort`. Its `Roles` and `Final` come from the run's profile. It also carries a prefilled
`Roster`: each phase takes the worker, reviewers, and cadence from its own rating's profile, or from the run's lineup
when the phase's rating is unmapped. `StyleChoice` gains `Roster []orchestrate.PhaseLineup`. `rebuildRoster` uses it
when set and falls back to the uniform fill. This choice is the initial selection whenever `implement.effort` maps at
least one rating used by the change and `--profile` is not set. `defaultSelection` returns the same choice, so
`--no-pick` and `--print` match the screen. `--worker`, `--reviewer`, and `--no-reviewers` still fill every phase and
override it.

`PhaseLineup` gains `Profile string` (`json:"profile,omitempty"`), the profile that prefilled the row. An edit on the
start screen clears it. It is display data only. The run never reloads a profile from it.

`NeedsFinalReview` from `change-review-cadence` sees the prefilled cadences, so a change whose easy phases defer review
still gets the final gate.

### Showing ratings

The binary computes the effective ratings once in `runview`, and every view reads them from there:

- `runview.View` gains `Effort change.Effort`. `runview.Phase` gains `Effort` (effective), `EffortInherited bool`, and
  `EffortReason`. `runview.Segment` gains `Effort`, `EffortInherited`, and `EffortReason`, set only when every phase
  in it shares one rating.
- The feed adds `effort` to each change, and `effort`, `effort_inherited`, and `effort_reason` to each phase and
  segment. The fields are additive, so `feed.Version` stays at 3.
- `status` gains an `EFFORT` column after `STATUS`, using the badge. `status <slug>` and `--print` add
  `effort hard → profile careful` and the badge on each roster line, plus `from careful` when a profile prefilled it.
- Start screen: the header shows the change's badge, each phase row's title line shows its badge (muted when inherited),
  and the metadata line shows `from <profile>` or `edited`.
- Herdr panel: a badge chip in the change switcher and next to the lifecycle pill on the card header, a badge on each
  phase card and expanded phase row, and a badge on a folded segment row when `segment.effort` is set. The reason shows
  as the chip's hover text. `hard` uses the warning tone (`ansi3`), and the other levels are muted.
- `watch` and the TUI dashboard: the badge in the plan header and on each phase row.

### Templates and skills

- The proposal template gains a commented `# effort: easy | medium | hard` line in its front matter. The design
  template's TODO comment mentions the `Effort:` lines.
- The propose skill asks for an `effort` rating and a one-sentence reason. The design skill asks for a design rating
  under `## TODO` and a rating on any phase that differs from it, each with a reason. Update both `.agents/skills/` and
  `internal/templates/files/skills/`.

### Rejected options

- **Design front matter.** It would add a second front matter format to a file that has none, only to hold one key. An
  `Effort:` line follows the `Parallel:` pattern the parser already knows.
- **A settings block per rating.** Profiles already name a set of run settings. A second block would duplicate every key
  and its validation.
- **Mapping ratings to a profile per phase for every setting.** Round limits and final gate settings are run-wide. A
  phase rating only reaches the roster fields: worker, reviewers, and cadence.

## Verification

- `ParseTodo`: design-level and phase-level `Effort:` lines in either order with `Parallel:`, a reason after the level,
  case folding, an `Effort:` line after the first task read as prose, and a bad level kept raw.
- `check`: a bad level in the proposal, the design, or a phase is an error naming the file and line. An unrated change
  passes.
- Config: an unknown level key and an unknown profile name are both rejected with the key path.
- Profile precedence table: every mix of `--profile`, a change rating with and without a mapping, and
  `implement.profile`.
- The `by effort` roster: a `hard` phase in an `easy` change gets the `hard` profile's worker, reviewers, and cadence,
  an unrated phase inherits the design's rating, and an unmapped rating uses the run's lineup. `--worker` overrides
  every phase. `--print` and `--no-pick` produce the same roster as the screen.
- Resume: a run started from ratings keeps its saved profile and roster after the ratings or the mapping change.
- An end-to-end run with an `easy` design and one `hard` phase under the default cadence: only the `hard` phase gets a
  phase review (when its profile sets `phase`), and the final review runs.
- Views: the `status` column, the feed golden file with change, phase, and segment effort, panel tests for the switcher
  chip, header chip, phase badges, and folded row, and the dashboard and watch render tests.
- Unit tests, `golangci-lint run ./...`, and `good-vibes docs lint` pass.

## Risks

- **Ratings drift from reality.** An author can call a hard phase easy. The rating only prefills the roster, and the
  start screen shows the result before the run starts, so a person can still correct it.
- **A surprising profile.** A change rating can now pick a profile when `implement.profile` names another. The start
  screen header and `--print` name the chosen profile and its source, so the switch is visible.
- **Strict front matter.** A typo such as `efort:` fails the proposal load. This is the existing strict-key behavior,
  and `check` names the key.
- **Panel space.** Another chip on narrow cards can push titles to truncate. The badge is short text and stays a fixed
  chip, so the title truncates before the badge and can lose more text than before.

## TODO

Effort: medium (new parsing and config are small; the roster prefill touches the start screen and every view)

### Phase 1: Write and check ratings

- [x] Add `change.Effort`, `ParseEffort`, and `Badge`, the proposal `effort` key, the `Effort:` lines in `ParseTodo`
      with `EffortReason`, `Todo.PhaseEffort`, and `ChangeEffort`, plus `check` errors for bad levels. Cover them with
      parser, proposal, and check tests.
- [x] Update the proposal and design templates, the propose and design skills in `.agents/skills/` and
      `internal/templates/files/skills/`, and `docs/concepts/change-lifecycle.md` for the rating lines.

### Phase 2: Pick run settings from ratings

Effort: hard (profile precedence and the prefilled roster cross config, CLI, and the start screen)

- [x] Add `implement.effort` with validation, choose the run's profile from `--profile`, the change rating,
      `implement.profile`, then plain settings, and show the chosen profile and its source in `--print`. Add the
      precedence table test and a resume test that ignores later rating changes.
- [x] Add the `by effort` style choice with its per-phase `Roster`, `StyleChoice.Roster` in `rebuildRoster`,
      `PhaseLineup.Profile`, the same roster from `defaultSelection`, and badges with `from <profile>` on the start
      screen header and rows. Cover the screen, `--no-pick`, and `--print` with tests.
- [x] Docs: update `docs/reference/config.md` and `docs/concepts/orchestrated-runs.md` (profiles and picking agents).

### Phase 3: Show ratings in every view

- [x] Add the effort fields to `runview` (view, phase, segment) and the feed, the `EFFORT` column and rating lines in
      `status`, and the badges in the panel, `watch`, and the TUI dashboard. Update the feed golden file and the status,
      panel, watch, and dashboard tests.
- [x] Docs: update `docs/reference/commands.md` (status column, feed fields) and `docs/guides/herdr.md` (badges).
