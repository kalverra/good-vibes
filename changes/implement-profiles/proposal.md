---
slug: implement-profiles
status: implementing
created: "2026-11-03"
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
