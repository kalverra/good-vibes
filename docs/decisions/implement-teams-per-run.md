---
id: adr-implement-teams-per-run
title: Choose the team count per implement run
type: decision
summary: Treat the team count as a run setting, like agents and max rounds.
area: orchestration
closed: "2026-11-03"
---

# Choose the team count per implement run

## Context

A design can mark parallel groups, and `implement.teams` caps how many phases of a group run at once. The default is
one, so parallel work is opt-in. Today the only ways to set it are config files, a `GOOD_VIBES_IMPLEMENT__TEAMS`
variable, or a saved profile.

That is the wrong level for this choice. How many teams to run depends on the run in front of you: how wide the design's
groups are, how much harness quota is left today, and whether you want to watch one lane or three. Agents already work
that way. A person picks the worker and reviewers per run on the start screen or with `--worker` and `--reviewer`, and
changes them in the resume preview. Teams have none of that:

1. **No flag.** To try a run with three teams, a person edits config or exports a variable, then has to remember to undo
   it so the next change does not run wide by accident.
2. **The start screen hides it.** It shows the change, the style, and max rounds, but not whether the design has
   parallel groups or how many teams will run them. A person learns the team count from the first group's log line.
3. **A resume forgets it.** The run does not save its team count. A resume reads whatever config says now, so a run
   started with three teams and resumed from a fresh shell drops back to one. The `adr-parallel-phases` follow-ups
   already name this gap.

The `herdr-panel` design now uses three parallel groups and needs `teams = 3` to run at full width, which makes the gap
concrete.

## Goals and non-goals

**Goals:**

- A person can set the team count for one run without touching config: a `--teams` flag, and a control on the start
  screen when the design has a parallel group.
- The start screen shows the design's groups and the team count that will run them, so the choice is made before the run
  starts.
- A run saves its team count, and a resume uses the saved value. The resume preview can change it, the same way it can
  change agents.
- Config, profiles, and the env variable keep working as the default the flag and the start screen start from.

**Non-goals:**

- Changing the team count while a run is going. It applies at start and at resume.
- Per-group team counts. One number caps every group in the run.
- Any change to how groups run, land, or verify.
- Choosing the team count automatically from quota or group width.

**Success looks like:** a person runs `good-vibes implement herdr-panel --teams 3`, or sets three on the start screen,
stops the run, resumes it from a new shell, and the groups still run three wide, with no config edit.

## Decision

Treat the team count as a run setting, like agents and max rounds. It is chosen when a run starts, saved with the run,
and can be changed in the resume preview. The flag sits in the same layer as the other run-setting flags, so it beats
files, env, and profiles. The start screen shows the team count only when the design has a parallel group; for a design
without groups the number has no effect and would only add noise.

Saving the count with the run fixes resume without a separate mechanism. It also matches how the run already treats
reviewer session, review cadence, and prompts, which a resume does not re-read from config.

The alternatives are weaker. A flag alone would fix the first problem but leave the start screen silent and resume
broken. Profiles already carry `teams`, but a profile is a saved bundle of agents and settings; making one per team
count is busywork for a number a person wants to pick on the spot. Reading config again on each resume, as today, makes
a run's behavior depend on the shell it resumes in.

## Consequences

A person can now choose the team width for one run with `--teams` or on the start screen, and the choice sticks across
resumes. The count sits beside the other run settings, so the flag beats files, env, and profiles, and the start screen
shows the design's groups and the width that will run them before anything starts. Grouped phases carry their group name
in the roster, so the number is tied to visible work.

The cost is that the count lives in two places. Config is the default for a new run; the saved count is what a resume
uses. Editing `implement.teams` no longer changes a run that already started, which is the point of the change but also
a new thing to learn. The resume preview shows the saved count, and `--teams` or `+`/`-` change it, so the escape hatch
is in front of the person.

The control only appears when the design has a parallel group. For a design without one, a non-1 `implement.teams` is
invisible and has no effect. That is honest but easy to forget when reading config.

A resume in the middle of a group sees only the phases still ahead, so its upper bound is the remaining width, not the
group's original size. With fewer teams than the group started with, the extra lanes wait for a free slot rather than
losing their work. We would revisit this only if a partial group ever needs its original width back.

## Alternatives considered

- **A flag alone, read through config layers.** This fixes choosing a width for a new run, but a resume would re-read
  config from whatever shell it started in, which is the bug being fixed. The saved setting is what makes resume
  reliable.
- **Profiles only.** Profiles already carry `teams`, but a profile bundles agents and several settings. Making one per
  team count is busywork for a number a person wants to pick on the spot.
- **Map the flag only through config on resume.** `applyRunSettings` would overwrite it with the saved value. Applying
  an explicit option after the saved settings is clearer than reordering the config layers for one flag.
- **Show the count for every orchestrated run.** Without a group the number does nothing, so it would add noise to every
  start screen.
- **Cap `--teams` at the widest group.** The flag is validated before the design is read on some paths, and a high count
  is harmless because lanes cap at the group width. Only the start screen clamps to what the design can use.
- **Run the two phases in parallel.** Both change `internal/cli/implement.go`, and the start screen needs fields the
  first phase adds. The change is small, so one phase after the other was cheaper than an integration round.

## Implementation notes

The design had the resume order as saved, then config, then the flag. The resume preview uses an explicit flag first,
then the saved value, then config, because `--teams` is the documented way to pick a different width on a resume and
must seed and win. The design text was corrected to match.

The design also said only the keys clamp. The initial value clamps too. A config or saved count above the widest group
would otherwise show a number the control cannot return to and that starts no extra lanes.

Phase 1 assumed the selection always supplies the count, but `Selection.Teams` did not exist until Phase 2. Phase 1
passed the flag directly; Phase 2 made the selection the single source and kept the flag as the value that seeds it and
as the fallback when no selection exists.

Limits a maintainer will hit: the per-phase picker and the dashboard picker still omit the count; it is set at start and
resume only. A run created before this change has no saved count and resumes with config. `--print` on a resume shows
the saved count and falls back to config for those older runs. Two CLI tests observe the saved count by stopping resume
setup at a fixed point; if resume setup changes, keep a way to observe the count after the preview returns.

## Follow-ups

- Show the saved team count in `good-vibes status` beside the roster, so a person can see a run's width without opening
  the resume preview.
- Decide whether the per-phase picker should show the count for a group that starts later, so a run continued with
  `--pick-phases` can adjust width at the boundary instead of only on resume.
- Revisit hiding the count for orchestrated runs that have no parallel group. Either keep hiding it and document that a
  non-1 `implement.teams` is inert there, or show it greyed with the reason.
