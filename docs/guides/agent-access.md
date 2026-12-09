---
id: agent-access
title: Agent access
type: guide
summary: Point an agent at the good-vibes flow with the guide command and thin user-level skill stubs.
tags: [agents, skills, setup]
related: [getting-started, install, commands]
covers:
  - internal/cli/guide.go
  - internal/cli/skills.go
  - internal/managed
  - internal/templates/files/agents.md
  - internal/templates/files/guide/bare.md
  - internal/templates/files/skills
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
the two cannot drift. Print one skill's rules instead:

```sh
good-vibes guide propose
good-vibes guide design
good-vibes guide implement
good-vibes guide docs
good-vibes guide docs-prune
good-vibes guide close
good-vibes guide configure
good-vibes guide areas
good-vibes guide analyze
```

Each one prints its embedded skill without the front matter. `guide` takes the bare name or the name a harness shows, so
`good-vibes guide propose` and `good-vibes guide gv-propose` print the same text. An unknown name fails and lists the
valid names. `configure`, `docs-prune`, `areas`, and `analyze` are not lifecycle steps: they set up checks, compact
living docs, reorganize the ADR area list, and read finished run history. `guide` reads no config and works outside a
repo.

After `good-vibes propose` or `good-vibes design` scaffolds or confirms a file, it prints one `Next:` line that points
at the matching guide step. A repo with its own skill for that step gets no such line, so scripts and orchestrated runs
see nothing extra.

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

`--harness` and `--dir` are mutually exclusive. `--dir` covers harnesses the table does not list. Each folder comes from
the harness's own docs:

| Harness | User skills folder |
|---|---|
| `claude` | `~/.claude/skills` |
| `codex` | `~/.agents/skills` (`~/.codex/skills` is the legacy location) |
| `opencode` | `~/.config/opencode/skills` |
| `agy` | `~/.gemini/config/skills` |

OpenCode also reads `~/.claude/skills` and `~/.agents/skills` for compatibility. The table uses its own global folder so
one install does not write the same stub twice.

Each stub is a `gv-<skill>/SKILL.md` file for one embedded skill. Its front matter carries the embedded skill's name and
description, so the trigger text stays in one place. Its body carries a managed marker and one instruction: run
`good-vibes guide gv-<skill>` and follow the output, or read `.agents/skills/gv-<skill>/SKILL.md` when the repo has one.
A stub and a repo skill share one name on purpose, so an agent asks for one thing; a harness that finds both should
prefer the project copy, as Claude Code does.

The stub holds no flow text, so a binary upgrade never makes it wrong. Rerunning `install` only refreshes descriptions.

Install reports one line per file:

| Output | Meaning |
|---|---|
| `created` | The file was absent and now holds a stub |
| `unchanged` | The stub already matches the embedded text |
| `updated` | A managed stub held older text and was refreshed |
| `skipped` | A file without the managed marker was left alone |
| `replaced` | `--force` replaced a file without the marker |

## Repo skills win

A repo that ran `init` or wrote its own skills keeps control. When `.agents/skills/gv-<skill>/SKILL.md` exists,
`guide <skill>` names that file on the first line and says it takes precedence, then prints the embedded text below for
reference. The stub says the same, and the step's `Next:` hint goes quiet.

On `install` or `remove`, a hand-written `gv-propose/SKILL.md` without the marker is never touched; only `--force`
replaces it.

## Claude Code imports AGENTS.md

A repo set up with `good-vibes init --harness claude`, or refreshed with `good-vibes update --harness claude`, gets a
managed block in `CLAUDE.md`:

```text
<!-- good-vibes:begin -->
<!-- Managed by good-vibes v0.5.0. Edits inside this block are overwritten. -->

@AGENTS.md
<!-- good-vibes:end -->
```

`@AGENTS.md` is Claude Code's import line, so Claude reads the block init owns in `AGENTS.md` instead of a second copy
that could drift. Text outside the block is never rewritten. A missing `CLAUDE.md` is created holding only the block, a
file with a hand-written `@AGENTS.md` line is left alone, and a symlink to `AGENTS.md` is skipped. Half a block stops
the command with an error. Without `--harness claude`, neither `init` nor `update` touches `CLAUDE.md`.

## Version stamps

A repo skill carries an HTML comment, `<!-- good-vibes v0.5.0 -->`, on the first line after its front matter. The
`AGENTS.md` and `CLAUDE.md` blocks carry the version in their managed notice. The comments are inert in rendered
Markdown.

`good-vibes check` decides whether a repo skill or the `AGENTS.md` block is out of date by comparing its text with the
running binary's. Equal text is current whatever the stamp says. Only a differing body reads the stamp, to say which
side is newer; a build Go cannot stamp, such as `dev`, reports that the copies differ. `good-vibes update` writes a new
stamp when it changes the text. See [managed copy](../../GLOSSARY.md#managed-copy).

## Remove

Delete the stubs you installed:

```sh
good-vibes skills remove
good-vibes skills remove --harness claude
good-vibes skills remove --dir ~/.config/my-harness/skills
```

`remove` takes the same selectors as `install`. It deletes only files that carry the managed marker, prunes their empty
`gv-*` folders, and reports a foreign file while leaving it in place. It does not affect a repo's own skills or the
`guide` command; to remove those too, see [remove good-vibes](getting-started.md#remove-good-vibes).

## The loop in a bare repo

1. The person asks the agent, "use good-vibes to propose rate-limit-api".
2. The stub's description matches, so the agent runs `good-vibes guide gv-propose` and reads the rules.
3. The agent runs `good-vibes propose rate-limit-api`, fills in the proposal, and follows the `Next:` hint to
   `good-vibes check rate-limit-api`.
4. The change waits for a person to accept it, then continues through design, implement, docs, and close.

Without the stub, the agent can still find the flow through `good-vibes --help`, which points at `guide` first.

## Check your work

```sh
good-vibes skills install --harness claude
good-vibes skills install --harness claude
```

The first run prints `created` for each skill; the second prints `unchanged`. `good-vibes skills remove` then deletes
them. See [getting started](getting-started.md) for the full flow and [commands](../reference/commands.md) for the
flags.
