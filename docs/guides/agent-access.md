---
id: agent-access
title: Agent access
type: guide
summary: Point an agent at the good-vibes flow with the guide command and thin user-level skill stubs.
tags: [agents, skills, setup]
related: [getting-started, install, commands]
sources:
  - "internal/cli/guide.go"
  - "internal/cli/skills.go"
  - "internal/templates/templates.go"
  - "internal/templates/files/agents.md"
  - "internal/templates/files/skills/*/SKILL.md"
last_verified: 2026-11-10
---

# Agent access

An agent can run the whole flow in a repo that never ran `init`. The rules live in the binary, and two paths carry them
to the agent: `good-vibes guide` prints them, and a thin user-level skill stub tells the agent to run it.

## Before you start

You need `good-vibes` on `PATH` and a harness with a user-level skills folder. No repo setup is required.

## The guide

Print the flow overview:

```sh
good-vibes guide
```

The overview is the same text `init` writes into the `AGENTS.md` block, pointed at `guide` instead of repo skills, so
the two cannot drift. Print one step's rules instead:

```sh
good-vibes guide propose
good-vibes guide design
good-vibes guide implement
good-vibes guide docs
good-vibes guide close
```

Each step prints its embedded skill without the front matter. An unknown step fails and lists the valid ones. `guide`
reads no config and works outside a repo; outside one it also skips the repo notes below.

The scaffolding commands meet the agent halfway. After `propose` or `design` scaffolds a file, or `design` confirms one,
it prints one `Next:` line that points at the matching guide step and the command to run after it. A repo with its own
skill for that step gets the old output, so scripts and orchestrated runs see no extra line.

## Install the stubs

An agent only runs `guide` if it knows the command exists. Install a stub skill into each harness's user folder:

```sh
good-vibes skills install
```

With no flags, `install` writes into every harness whose user folder already exists. Name harnesses to narrow it, or
point at a folder directly:

```sh
good-vibes skills install --harness claude,codex
good-vibes skills install --dir ~/.config/my-harness/skills
```

`--harness` and `--dir` are mutually exclusive. `--dir` is the escape hatch for harnesses the table does not cover; it
accepts `~` and relative paths. Each folder comes from the harness's own docs:

| Harness | User skills folder |
|---|---|
| `claude` | `~/.claude/skills` |
| `codex` | `~/.agents/skills` (`~/.codex/skills` is the legacy location) |
| `opencode` | `~/.config/opencode/skills` |
| `agy` | `~/.gemini/config/skills` |

OpenCode also reads `~/.claude/skills` and `~/.agents/skills` for compatibility. The table uses its own global folder so
one install does not write the same stub twice.

Each stub is a `good-vibes-<step>/SKILL.md` file. Its front matter copies the embedded skill's description unchanged, so
the trigger text stays in one place. Its body carries a managed marker and one instruction: run
`good-vibes guide <step>` and follow the output. If the repo has `.agents/skills/<step>/SKILL.md`, the stub says to read
that instead. The `good-vibes-` prefix keeps a stub out of the way of a repo's own `propose` skill.

The stub holds no flow text, so a binary upgrade never makes it wrong and a stale install cannot teach old rules.
Rerunning `install` only refreshes descriptions.

Install reports one line per file:

| Output | Meaning |
|---|---|
| `created` | The file was absent and now holds a stub |
| `unchanged` | The stub already matches the embedded text |
| `updated` | A managed stub held older text and was refreshed |
| `skipped` | A file without the managed marker was left alone |
| `replaced` | `--force` replaced a file without the marker |

## Repo skills win

A repo that ran `init` or wrote its own skills keeps control. When `.agents/skills/<step>/SKILL.md` exists,
`guide <step>` names that file on the first line and says it takes precedence, then prints the embedded text below for
reference. The stub says the same. A repo skill also silences that step's `Next:` hint, so `init`'d repos see the output
they saw before.

On an `install` or `remove`, the rule applies per file. A hand-written `good-vibes-propose/SKILL.md` without the marker
is never touched; only `--force` replaces it.

## Remove

Delete the stubs you installed:

```sh
good-vibes skills remove
good-vibes skills remove --harness claude
good-vibes skills remove --dir ~/.config/my-harness/skills
```

`remove` takes the same selectors as `install`. It deletes only files that carry the managed marker, prunes their empty
`good-vibes-*` folders, and reports a foreign file while leaving it in place. Removing stubs does not affect a repo's
own skills or the `guide` command.

## The loop in a bare repo

1. The person asks the agent, "use good-vibes to propose rate-limit-api".
2. The stub's description matches, so the agent runs `good-vibes guide propose` and reads the rules.
3. The agent runs `good-vibes propose rate-limit-api`, fills in the proposal, and follows the `Next:` hint to
   `good-vibes check rate-limit-api`.
4. The change waits for a person to accept it, then continues through design, implement, docs, and close.

Without the stub, the person's sentence still names good-vibes, and the agent can find the flow through
`good-vibes --help`, which points at `guide` first.

## Check your work

```sh
good-vibes guide propose
good-vibes skills install --harness claude
good-vibes skills install --harness claude
```

The first install prints `created` for each step; the second prints `unchanged`. Then `good-vibes skills remove` deletes
them and prints `removed`. See [getting started](getting-started.md) for the full flow and
[commands](../reference/commands.md) for the flags.
