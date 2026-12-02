---
id: adr-implement-profiles
title: Replace implement modes with profiles
type: decision
summary: Replace implement modes with profiles that layer over defaults and resume cleanly.
area: orchestration
closed: "2026-11-03"
---

# Replace implement modes with profiles

## Context

An orchestrated run starts from a named mode. Four are built in: `simple`, `balanced`, `intense`, and `extreme`. Each
one hard-codes a worker tier, a reviewer list, and a round limit. Custom modes must extend one of the four. The mode
name is also how a person asks for an orchestrated run at all: no mode means one interactive session.

This shape causes three problems:

1. **Modes look like different ways of working.** The names suggest that `extreme` runs a different process from
   `balanced`. Today they differ only in a few values, but the names invite new behavior to hang off them. The
   `review-cadence` proposal already plans per-mode behavior: phase reviews for `balanced`, task reviews for `careful`,
   and a lower round limit for `balanced` only. Each such rule makes the loop harder to predict and to test, because its
   behavior then depends on a mode name.
2. **Settings are split between modes and plain config.** Agents and `max_rounds` live in modes. Reviewer prompts,
   review context, and reviewer session scope live in `[implement]`. A person cannot save "my careful setup" with three
   reviewers, strict review standards, and long reviewer sessions as one named choice.
3. **The presets are someone else's taste.** Built-in tiers and reviewer counts suit one person's harness setup. Every
   user who wants different defaults has to learn the presets and `extends` first.

## Goals and non-goals

**Goals:**

- One orchestrated loop. No setting name or preset name changes the order of steps. Each setting is a value the loop
  reads, such as the agents, the round limit, or the reviewer prompts.
- Plain defaults. Every run setting has a value in `[implement]`. With no profile at all, an orchestrated run works.
- Profiles are saved preferences. A profile is a name for a set of run settings, such as the worker, the reviewers,
  `max_rounds`, the reviewer prompts, the review context, and the reviewer session scope. It overrides the plain
  defaults and nothing else.
- No built-in profiles. good-vibes ships plain defaults; people write their own profiles.
- Choosing an orchestrated run no longer needs a mode name.

**Non-goals:**

- Changing what the loop does. Verify, review, checkpoints, and resume work as they do today.
- Changing the interactive single-session flow beyond how a person picks it.
- Keeping `--mode`, `implement.mode`, or `implement.modes` working. This is a PoC; the old keys go away.
- Per-phase profiles. The per-phase roster still changes agents only.

## Decision

Replace modes with profiles. The run settings that modes and `[implement]` hold today become one set of keys in
`[implement]`, with plain embedded defaults. A profile is a table of the same keys under a name. Picking a profile lays
it over the defaults, and flags override both. Config layering stays as it is, so a user can define profiles in the user
config and use them in every project. The run saves its resolved settings, so a resume does not depend on a profile that
has since changed. The profile name is only a label in status output and on the dashboard.

Running orchestrated becomes its own choice: a run style with two values, single session or orchestrated. The start
screen offers single session, orchestrated with the defaults, and one entry per profile. Passing a profile or any agent
flag implies orchestrated.

The alternative is to keep the four presets and stop adding behavior to them. That keeps the names that invite per-mode
behavior, and it keeps settings split across two places. Renaming modes to profiles, with no built-ins, makes the rule
clear from the name: a profile changes values, never the flow. Later changes that add a setting, such as review cadence,
add a plain key with a default, and any profile can set it.

## Consequences

An orchestrated run is one loop over plain settings. Modes are gone, and no built-in profile decides a lineup for
anyone: `[implement]` defaults to a `mid` worker, one `top` reviewer, and three rounds, and profiles only overlay
values. The loop never reads a profile name.

Easier: a person can save a named setup and pick it from the start screen, tune one key of a user-level profile in a
project file, and see which keys a profile set with `config show --origin --profile`. Starting orchestrated no longer
needs a name. Resume reads the settings and lineup saved with the run, so editing or deleting a profile does not change
a stopped run.

Harder: with no built-ins, a new user gets one default lineup and must write profiles to get anything else. A profile
beats env, so someone who sets `GOOD_VIBES_IMPLEMENT__MAX_ROUNDS` and also picks a profile may be surprised; origins
show why. Old config keys fail loudly instead of migrating. Custom reviewer templates that print `{{.Mode}}` no longer
render.

Revisit first: task-scoped reviewers now skip the handoff review in every case. With modes gone there is no name to
re-enable it, so a profile with several task-scoped reviewers gets less phase-level coverage than `intense` and
`extreme` did.

## Alternatives considered

- **Keep the four presets and stop adding behavior to them.** Rejected: the names still invite per-mode behavior and
  keep settings split between presets and `[implement]`.
- **Keep `extends` for profiles.** Rejected: config layering already gives inheritance, and a second rule for the same
  thing is one too many.
- **Overlay a typed profile in `orchestrate`, as `ResolveMode` did.** Rejected: it loses per-key origins and duplicates
  the layering rules.
- **Use the profile name as the signal for an orchestrated run.** Rejected: it ties starting the loop to having a
  profile and keeps "no name means a session" implicit. `implement.style` says it directly.
- **Keep `--mode`, `implement.mode`, and `implement.modes` working during a transition.** Rejected: this is a PoC, and a
  loud unknown-key error points at the replacement.
- **Re-resolve the profile on resume.** Rejected: a run must keep the settings it started with, so the run saves them.
- **Per-phase profiles.** Rejected: the per-phase roster already changes agents, and profiles would add another layer to
  the same decision.

## Implementation notes

- Handoff review lost its mode-name special case. The old rule skipped it for `simple` and `balanced` and ran it for
  `intense` and `extreme`. It now runs only when `implement.reviewer_session` is not `task`, so a task-scoped profile
  with several reviewers also skips it.
- Resume prefers the saved `Run.Roles` and falls back to config roles only when none were saved. The design required
  saved settings but did not say what to do about roles; using saved roles keeps a stopped run's lineup stable.
- A profile choice on the start screen reloads the whole config with that profile, not just the lineup, so its prompts,
  review context, and reviewer session reach the loop.
- `--run` rejects `--style` and `--profile`, and resume rejects agent flags and `--max-rounds`, so resume cannot
  silently ignore new-run flags. The design did not specify this.
- `config.Validate` accepts `max_rounds = 0` while `Roles.Validate` requires at least 1. Such a config loads and then
  fails when a run resolves roles.
- Several Mode-named plumbing fields remain and carry profile labels: `orchestrate.Options.Mode`, `Event.Mode`,
  `RoleRequest.Mode`, `tui.DashboardOptions.Mode` (a deprecated fallback), `watch.Snapshot.Mode`, and the internal form
  mode. Watch still prints the label as `mode`, and the run log still writes `- Mode:`.
- An old `state.json` with a `"mode"` key loses that label because the field is now `"profile"`. A run saved before this
  change has empty settings and resumes with the current config.

## Follow-ups

- Make `max_rounds = 0` fail at config load, matching `Roles.Validate`, or relax the role check. One rule should own the
  minimum.
- Rename or remove the remaining Mode-named plumbing and the watch `mode` label, so the code and output say profile
  everywhere.
- Decide whether a task-scoped profile with several reviewers should still run the phase handoff review, for example by
  reviewer count or a new setting, to restore coverage the old `intense` and `extreme` modes had.
