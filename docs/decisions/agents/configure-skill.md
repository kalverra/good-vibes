---
id: adr-configure-skill
title: Guide agents to write focused project config
type: decision
summary: Add one embedded configuration skill alongside the existing skills.
area: agents
closed: "2026-11-17"
---

# Guide agents to write focused project config

## Context

The starter project config contains commented Go lint, test, and race-check examples. An agent can uncomment those
examples or copy the full configuration reference instead of discovering what the repository actually uses. That
produces broad configuration, placeholder commands, irrelevant checks, and incomplete path filters. Existing
repositories have the same problem but should not have their configuration overwritten just to receive better guidance.

## Goals and non-goals

**Success looks like:**

- A discoverable `gv-configure` skill teaches an agent to configure good-vibes for the repository in front of it.
- The agent inspects existing manifests, scripts, tool configuration, and CI before choosing commands.
- The resulting config contains only intentional project overrides, preserves existing settings, and uses no placeholder
  commands in active checks.
- Fast, relevant checks run after worker turns; slower or broader checks belong in the final gate.
- Check guidance covers useful quick forms, complete path filters, fixing checks, and validation through the binary.
- New repositories get the skill through `init`; existing ones can receive it through the proposed update path.
- The starter config points to the skill instead of teaching configuration through a long Go-specific example.

**Non-goals:**

- Detecting a language or generating configuration in the binary.
- Running an agent automatically during `init` or `update`.
- Changing the configuration schema, gate behavior, or the five-step change lifecycle.
- Rewriting an existing project's config during a skill or binary upgrade.

## Decision

```mermaid
flowchart LR
  subgraph Before
    TEMPLATE[Go-specific starter comments] -->|copy or adapt| AGENT[Agent]
    REFERENCE[Full config reference] -->|copy or adapt| AGENT
    AGENT --> BROAD[Broad or placeholder project config]
  end
  subgraph After
    TRIGGER[Setup or config task] --> SKILL[gv-configure]:::new
    STARTER[Short starter pointer] --> SKILL
    SKILL --> INSPECT[Inspect repo tools and existing config]:::new
    INSPECT --> FOCUSED[Minimal config and appropriate gates]:::new
    FOCUSED --> VALIDATE[Validate config and run checks]:::new
  end
  classDef new stroke-width:3px
```

Add one embedded configuration skill alongside the existing skills. Its trigger covers setting up good-vibes, editing
its project config, and choosing verification checks. Its procedure starts with repository evidence and the current
config, then writes minimal project overrides, separates per-turn and final checks, and validates the result with the
existing config and verify commands. Replace the starter's long toolchain example with a short pointer to that skill and
the configuration reference.

A skill fits better than comments alone: harnesses can surface it when configuration is requested, it reaches existing
repositories without touching their config, and it can encode the inspection and validation sequence rather than only
showing examples. Reusing the embedded-skill distribution avoids a new config generator or agent integration. Keeping
binary detection out of scope avoids encoding shallow language heuristics in the CLI.

The `easy` rating fits because the existing template discovery, guide, repo installation, harness linking, and
user-level stub mechanisms already handle a new embedded skill; the judgment lives in one focused instruction document
and its tests.

## Consequences

Setting up checks got easier. A new repo now gets a `gv-configure` skill from `init`, and the starter config points at
it instead of teaching configuration through commented Go commands. An agent with a setup or config task has a
procedure: read the config and its origins, inspect the repo, write minimal overrides, split per-turn from final checks,
then validate. The skill reaches every distribution surface through `templates.SkillNames()`, so there is no new
registry, command, or flow step. Terminal users still reach the same rules with `good-vibes guide configure`.

Two things got harder. The embedded skill set is now six names, pinned in template discovery, init, harness linking,
guide, migration, and stub tests, so adding or removing a skill touches more expectations. And the word "step" no longer
fits everything the binary distributes: the `guide` help and command reference now say skill, while the managed
five-step lifecycle text is deliberately unchanged. Text that calls every embedded skill a step will drift again.

The open question is whether the skill changes what agents write. Unit tests assert the contract's phrases, not an
agent's output. If agents still copy examples, the next fix is stronger triggering or a behavioral eval, not more prose.

## Alternatives considered

**Leave the comments, just make them shorter.** Rejected. Comments are read only when someone opens the config, cannot
be surfaced by a harness on request, and cannot encode the inspect-then-validate order.

**Put the setup procedure in the configuration reference.** Rejected. The reference exists to look up keys, and it
already existed while the problem persisted. A procedure buried in a key reference does not trigger when an agent is
asked to set up checks.

**Detect the language or generate config in the binary.** Rejected. Detection needs shallow heuristics, repos rarely
declare their real check layout in a readable form, and it would add a CLI surface that has to track every ecosystem.
The judgment stays with the agent, which can read the same manifests and ask when they are unclear.

**Run an agent automatically from `init` or `update`.** Rejected. It surprises people, costs tokens at install time, and
invites rewriting hand-maintained config.

**Add a step or a registry entry for configure.** Rejected. `configure` is not part of the change lifecycle, and a
registry would duplicate the folder-walking discovery that already feeds init, linking, guide, migration, and stubs.

**Migrate existing projects' configs to the new guidance.** Rejected. Existing configs are hand-maintained. Existing
repos can get the skill from `init` or `skills install` and keep their settings untouched.

## Implementation notes

The design scoped docs work without code changes, but `guide`'s prose and the generated commands table would have
contradicted each other if help still said "one step". `guide [step]` became `guide [skill]` and the table was
regenerated. That is why the wording changed beyond docs.

`gv-configure` spreads by discovery, not by installation. This repo's own `.agents/skills/` still holds only the five
lifecycle skills, so an agent working inside good-vibes does not see the new skill until someone installs it there. That
is a consequence of the chosen path, not a miss in the change.

The starter pointer hardcodes the config reference URL on GitHub. A repository rename or a default-branch change breaks
it for every newly initialized repo, and the fix has to move with the docs links.

Nothing in the binary enforces the fast-versus-slow split. Both gates hold the same kind of check, with no timeout or
cost signal. A user can still put a full suite in the per-turn gate; the skill advises, it does not block.

Content tests cannot show that an agent picks executable commands or complete path filters. Everything checkable lives
in the contract (evidence first, no placeholders, full fixer paths, validation before reporting), but the real quality
bar is a person reviewing the first configs the skill produces.

## Follow-ups

- Give this repo its own `gv-configure` stub under `.agents/skills/`, which currently holds the five lifecycle skills,
  so agents working on good-vibes get the guidance it ships. Decide whether the repo commits that stub or leaves the
  folder generated.
- Replace the starter config's hardcoded GitHub URL with something that cannot rot, such as the
  `good-vibes guide configure` command plus a repository-relative docs path, then refresh the config golden.
- Now that the managed lifecycle block does not mention non-step skills, an agent that never runs `init` or reads the
  starter config may never learn `gv-configure` exists. Propose one pointer line in the managed block, or a separate
  non-step skill list, without adding a lifecycle step.
- Add a behavioral eval for the skill: run a cheap agent against a Go module, a Node package, and a Make-based repo, and
  check that the configs it writes use discoverable commands and complete paths. Keep it out of the unit suite.
- Watch the trigger. If agents do not reach for `gv-configure` on "set up verification" or "fix my checks", revise the
  description rather than adding more body text.
