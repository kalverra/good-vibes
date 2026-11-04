# Design: Review once per change by default

## Context

This design assumes `lane-ownership` (and through it `resume-plan`) and `tui-run-view` (and through it `run-view`) have
landed. After them, a lane owns its lineup (`l.lineup()` reads lane fields, `lane.useRoles` switches it), resume
planning lives in `orchestrate.PlanResume`, and `status`, `watch`, the feed, and the TUI dashboard all read
`runview.View`.

Where cadence lives today:

- **Config.** `implement.review_cadence` and `implement.profiles.<name>.review_cadence` are strings validated as `phase`
  or `task` in `config.go` (`validate`, `validateProfiles`). `defaults.toml` sets `phase`.
- **Run settings.** `RunSettings.ReviewCadence` (`orchestrate/state.go`) saves the value at start, and
  `applyRunSettings` lays it over config on resume. Cadence is run-wide.
- **Lane.** Four helpers read `Config.Implement.ReviewCadence`: `reviewsPerTask`, `reviewsPhase`, `reviewerSessionKey`,
  and `clearTaskReviewerSessions` (`lane.go`). `shouldReviewHandoff` decides the handoff review. The group integration
  round in `integrate.go` always reviews with `reviewScopeTask`.
- **Roster.** `PhaseLineup{Phase, PhaseName, Worker, Reviewers}` (`roster.go`) is one phase's agents.
  `Roles{Worker, Reviewers, MaxRounds}` is the lane's lineup. `Roles.ForPhase` and `PhaseLineup.Roles` convert between
  them. `Roles.Equal` decides whether a lineup switch keeps saved sessions.
- **Final gate.** It is on when `final.verify` is non-empty or the saved `Run.Final.Reviewers` is non-empty
  (`beginFinalGate`, `finalGate`). `ResolveFinalRoles(cfg, last)` reads only `implement.final.reviewers`. The CLI
  resolves the lineup in `finalLineupFor` for each start screen style, and the runner saves it in `resolveFinalLineup`.
- **Views.** `runview.View` has no final gate data. The feed and panel draw a review pill per lane and one run-wide pill
  in the telemetry strip. `--print` writes each phase with `orchestrate.LineupSummary` and the gate with
  `writeFinalPlan`. The start screen draws roster rows with `renderRowBlock` (`tui/form.go`). `A` copies one phase's
  lineup to all phases, and the key `c` is free in the roster pane.
- **Flags.** `--no-reviewers` sets `implement.reviewers = []` only. Configured final reviewers still run.

## Approach

### Cadence values

`config` gains the constants `CadenceChange = "change"`, `CadencePhase = "phase"`, and `CadenceTask = "task"`.
Validation accepts all three, both in `[implement]` and in profiles. `defaults.toml` sets `review_cadence = "change"`.
The setting keeps its name and now means "the default cadence for each phase".

### Cadence on the lineup

`PhaseLineup` and `Roles` gain `Cadence string` (`json:"cadence,omitempty"`). `ForPhase` and `PhaseLineup.Roles` copy
it, `CloneLineups` keeps it, and `Validate` accepts empty or one of the three values. `ResolveRoles(cfg)` sets `Cadence`
from `cfg.Implement.ReviewCadence`. `Roles.Equal` still compares only agents and rounds: a cadence change does not throw
away a reviewer conversation.

The lane reads cadence through one helper:

```go
// cadence is the current phase's review cadence. A lineup saved before
// per-phase cadence has none and uses the run setting.
func (l *lane) cadence() string {
	if c := l.lineup().Cadence; c != "" {
		return c
	}
	return l.r.opts.Config.Implement.ReviewCadence
}
```

`reviewsPerTask` returns `cadence() == task`. `reviewsPhase` returns `cadence() == phase`. `reviewerSessionKey` and
`clearTaskReviewerSessions` switch on `cadence()`. `shouldReviewHandoff` returns false under `change`: no reviewer saw
the phase, so there is nothing for a reviewer session to carry into the handoff. Under `change`, a task goes from verify
straight to `approve` with no verdicts, and the phase goes straight to its handoff.

The group integration round reviews only when the integration lineup's cadence is `phase` or `task`. That lineup is the
last group phase's lineup, as it is today. Under `change`, it runs the worker and verify, and the final review covers
the merged work.

### The final review always runs

`orchestrate` gains:

```go
// NeedsFinalReview reports whether any phase defers its review to the end.
// An empty roster uses the default cadence for every phase.
func NeedsFinalReview(defaultCadence string, roster []PhaseLineup) bool

// FinalLineup gains ReviewersFrom: "final" when implement.final.reviewers set
// them, "run" when they fell back to the run's reviewers.
type FinalLineup struct {
	// ...existing fields
	ReviewersFrom string `json:"reviewers_from,omitempty"`
}
```

`ResolveFinalRoles(cfg, last, fallback []Role)` takes the reviewers to use when `implement.final.reviewers` is empty.
Callers pass the run's reviewers (`ResolveRoles(cfg).Reviewers` for the chosen style, or the flags' list) when
`NeedsFinalReview` is true, and nil otherwise. The function marks `ReviewersFrom`. `finalLineupFor` returns a lineup
when final verify is set, final reviewers are set, or the fallback is non-empty. This puts the decision in one place, so
the start screen, `--print`, and the runner agree. The runner's `resolveFinalLineup` and `beginFinalGate` stay as they
are and read the saved lineup. A resume uses the saved `Run.Final` through `PlanResume`, so a later config edit cannot
drop the review.

`--no-reviewers` also sets `implement.final.reviewers = []`, so it turns off every reviewer. `--print` then writes
`review none`.

### Start screen

The form keeps the style's resolved final lineup, plus a fallback lineup built with the run's reviewers. It recomputes
the `Final gate` row whenever a phase's cadence changes. The row is shown when final verify or final reviewers are set,
or when `NeedsFinalReview` is true for the current roster.

- Each phase row's metadata line adds the cadence: `review at end`, `review per phase`, or `review per task`.
- A `change` row shows only the worker pill. Its reviewer pills are hidden but kept in the lineup, so switching back to
  `phase` restores them.
- `c` on a phase row cycles its cadence: `change` → `phase` → `task` → `change`.
- `A` copies the worker, reviewers, and cadence to every phase.
- When the final row's reviewers came from the run, its metadata line reads `reviewers from run`. Editing them sets
  `ReviewersFrom` to `final`.

### Print and status

`LineupSummary` appends the cadence, for example `Phase 2 · claude:mid · review at end`. A phase with `phase` or `task`
cadence still lists its reviewers. `writeFinalPlan` writes `final gate · claude:mid, reviewers claude:top (from run)`.
`status <slug>` prints the same lines from the run view.

### Run view, feed, panel, and watch

`runview.Phase` gains `Cadence string`, read from the run's roster, or from `RunSettings.ReviewCadence` for a phase with
no entry, or from config when the change never ran. `runview.View` gains:

```go
type FinalGate struct {
	Stage         string        // "" until the gate starts, then verify, fix, review, or approved
	Reviewers     []orchestrate.Role
	ReviewersFrom string
	Review        *Review // newest final-review-<n>.md
}
```

`View.Final` is nil when the run has no saved final lineup. The feed adds `cadence` to each phase and a nullable `final`
object to the run, with the same fields in snake case. These fields are additive, so `feed.Version` stays at 3. The
panel:

- On a phase card under `change` cadence, it draws a muted `review at end` chip in place of the review pill. A
  sequential run's telemetry strip drops its review pill while the current phase uses `change`.
- After the last phase in the stream, it draws a `Final gate` card when `run.final` is set. The card shows the stage as
  a status dot, the reviewer pills, and a review pill that opens the newest final verdict.
- Folded summary rows count only phases whose reviews ran.

`watch` and the TUI dashboard render the same three things from the view: the per-phase chip, the final gate row, and
the final verdict.

### Rejected options

- **A run-wide `change` cadence only.** Simpler, but it forces one choice on every phase. The roster already sets agents
  per phase, so cadence follows the same path.
- **Reviewing handoffs under `change`.** The handoff review checks notes against code a reviewer already saw. With no
  phase reviewer, it would be a cold read of every phase's diff, which is the final review's job.
- **Leaving the final gate optional and warning when it is off.** A warning on an unattended run is easy to miss. The
  fallback reviewers make the safe outcome the default.

## Verification

- A three-phase run with default config: no reviewer turns before the final gate, three handoffs with no
  `## Reviewer check` section, one final review over the full diff, and a final verdict in the run folder.
- A final blocker sends the change to the final worker, verify runs again, and the final reviewers see the new diff.
- A roster with phase 2 set to `phase`: only phase 2 gets a phase review, and the final review still runs.
- A roster with every phase on `phase` and no final config: no final gate, as today.
- `implement.final.reviewers` set: the final gate uses them, and `ReviewersFrom` is `final`. When unset, it uses the
  run's reviewers, and the row and `--print` say `from run`.
- `--no-reviewers`: no phase, task, integration, or final reviewer turns. `--print` says `review none`.
- A parallel group under `change`: lanes skip lane review, the combined verify runs, the integration round skips review,
  and the final review covers every lane.
- Resume: a run stopped mid-phase keeps each phase's saved cadence and the saved final lineup after config changes. A
  run saved before this change, with no lineup cadence, uses its saved `RunSettings.ReviewCadence`.
- Start screen: `c` cycles the cadence, `A` copies it, the final row appears when the first phase goes to `change` and
  disappears when the last one leaves it (with no final config), and hidden reviewers come back on `phase`.
- Feed golden test: `cadence` on every phase and `final` on the run. Panel: `review at end` chip and final gate card.
- Unit tests, `golangci-lint run ./...`, and `good-vibes docs lint` pass.

## Risks

- **Late, large reviews.** A whole-change diff above 200 KB is not inlined, so the reviewer works from the stat and the
  diff file. We would notice it as shallow final verdicts on big changes. Per-phase `phase` cadence is the fix.
- **Rework after a late blocker.** A design flaw found at the end can touch every phase. The final fix loop keeps its
  own budget, and a stop names the final gate, so the person sees where it failed.
- **Old runs change behavior.** A run saved before `review_cadence` existed has no saved cadence and now resumes under
  `change`. good-vibes is a PoC, and this only affects runs saved before `review_cadence` existed. The resume preview
  shows the cadence, so it is visible before confirming.
- **Views disagree on cadence.** Every view reads cadence from `runview.Phase`, never from config, which avoids drift.
  The feed golden test catches a missing field.

## TODO

### Phase 1: Review the whole change by default

- [ ] Add the `change` cadence and per-phase cadence: config constants and validation, `defaults.toml` default,
      `Cadence` on `Roles` and `PhaseLineup` (copied by `ForPhase`, `PhaseLineup.Roles`, `CloneLineups`, checked by
      `Validate`), `ResolveRoles` filling it, and `lane.cadence()` behind `reviewsPerTask`, `reviewsPhase`,
      `reviewerSessionKey`, `clearTaskReviewerSessions`, `shouldReviewHandoff`, and the integration review. Add run
      tests for a `change` run with no reviewer turns before the gate, a mixed roster where only the `phase` phase
      reviews, a group under `change`, and an old run with no lineup cadence.
- [ ] Make the final review always run under `change`: `NeedsFinalReview`, the `fallback` argument and `ReviewersFrom`
      in `ResolveFinalRoles`, `finalLineupFor` and `resolveFinalLineup` passing the run's reviewers, and
      `--no-reviewers` clearing `implement.final.reviewers`. Add tests for final reviewers from config, from the run,
      and none, plus a resume that keeps the saved final lineup after config changes.
- [ ] Docs: update `docs/concepts/orchestrated-runs.md` (review cadence, handoff reviews, final gate) and
      `docs/reference/config.md` for the new default and the fallback reviewers.

### Phase 2: Show review timing on the start screen and in print

- [ ] Start screen: cadence on each phase row, hidden reviewer pills for `change` rows, `c` to cycle, `A` copying
      cadence, and the final gate row recomputed from `NeedsFinalReview` with its `reviewers from run` note. Selection
      returns the roster with cadence and the final lineup. Cover it with form tests.
- [ ] `--print` and `status <slug>`: cadence in `LineupSummary`, the reviewer source in `writeFinalPlan`, and
      `review none` for `--no-reviewers`. Update the CLI golden tests and `docs/reference/commands.md`.

### Phase 3: Show review timing in the run view and the panel

- [ ] Add `Cadence` to `runview.Phase` and `FinalGate` to `runview.View`, carry both in the feed as `cadence` and
      `final`, and render them in the panel (the `review at end` chip, telemetry pill rule, final gate card, folded row
      counts), `watch`, and the TUI dashboard. Update the feed golden file and the panel, watch, and dashboard tests.
- [ ] Docs: update `docs/guides/herdr.md` for the chip and the final gate card, and the dashboard section of
      `docs/concepts/orchestrated-runs.md`.
