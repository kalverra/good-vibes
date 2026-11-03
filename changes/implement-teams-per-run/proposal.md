---
slug: implement-teams-per-run
status: implementing
created: "2026-11-03"
accepted_by:
    - Adam
accepted_at: "2026-11-03T17:26:01Z"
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
