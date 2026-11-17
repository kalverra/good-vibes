---
slug: configure-skill
status: implementing
created: "2026-11-17"
accepted_by:
    - adam
accepted_at: "2026-11-17T21:30:31Z"
effort: easy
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
