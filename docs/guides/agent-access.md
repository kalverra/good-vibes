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
valid names unprefixed. `configure` is the setup skill, `docs-prune` compacts living docs across the repo, `areas`
reorganizes the ADR area list, and `analyze` reads the finished run history; none is a lifecycle step. `guide` reads no
config and works outside a repo; outside one it also skips the repo notes below.

The scaffolding commands meet the agent halfway. After `good-vibes propose` or `good-vibes design` scaffolds a file, or
`good-vibes design` confirms one, it prints one `Next:` line that points at the matching guide step and the command to
run after it. A repo with its own skill for that step gets the old output, so scripts and orchestrated runs see no extra
line.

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

Each stub is a `gv-<skill>/SKILL.md` file for an embedded skill: the five lifecycle steps plus `gv-configure` for
project setup, `gv-adopt` for fitting an existing repo, `gv-docs-prune` for whole-tree doc pruning, `gv-areas` for ADR
area reorganization, and `gv-analyze` for review-history analysis. Its front matter carries the same name and
description as the embedded skill, so the trigger text stays in one place. Its body carries a managed marker and one
instruction: run `good-vibes guide gv-<skill>` and follow the output. If the repo has
`.agents/skills/gv-<skill>/SKILL.md`, the stub says to read that instead.

A stub and a repo skill share one name on purpose: the skill is `gv-propose` in both places, so an agent asks for one
thing. A harness that finds both should prefer the project copy, as Claude Code does, and both point at the same rules,
so either one works.

An older install wrote stubs named `good-vibes-<step>`. `install` and `remove` delete such a stub when it carries the
managed marker and prune the empty folder. One without the marker is left alone and reported, like any other foreign
file.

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

A repo that ran `init` or wrote its own skills keeps control. When `.agents/skills/gv-<skill>/SKILL.md` exists,
`guide <skill>` names that file on the first line and says it takes precedence, then prints the embedded text below for
reference. The stub says the same. A repo skill also silences that step's `Next:` hint, so `init`'d repos see the output
they saw before.

On an `install` or `remove`, the rule applies per file. A hand-written `gv-propose/SKILL.md` without the marker is never
touched; only `--force` replaces it.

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
that could drift. The same markers and the same rule apply: text outside the block is never rewritten. A missing
`CLAUDE.md` is created holding only the block, a file that already has a hand-written `@AGENTS.md` line is left alone,
and a `CLAUDE.md` symlink to `AGENTS.md` is skipped because it already holds the instructions. Half a block stops the
command with an error naming `CLAUDE.md`. Without `--harness claude`, neither `init` nor `update` touches `CLAUDE.md`.

## Version stamps

A repo copy records the release that wrote its text. A repo skill carries one HTML comment on the first line after its
front matter, `<!-- good-vibes v0.5.0 -->`. The `AGENTS.md` and `CLAUDE.md` blocks carry the version in their managed
notice, `<!-- Managed by good-vibes v0.5.0. Edits inside this block are overwritten. -->`. Both comments are inert in
rendered Markdown, and the embedded skill text and `good-vibes guide` output carry no stamp.

The stamp is a fallback, not the first test. To decide whether a repo skill or the `AGENTS.md` block is out of date,
`good-vibes check` compares the text above the stamp with the running binary's text. Equal text is current whatever the
stamp says, so a commit build and a release that ship the same wording never warn. Only a differing body reads the
stamp, to say which side is newer: a release tag, a pseudo-version, and the binary's own version are compared as
semantic versions. A build Go cannot stamp, such as a commit hash or `dev`, reports that the copies differ instead of
guessing a direction. `check` does not inspect the `CLAUDE.md` block; `init --harness claude` and
`update --harness claude` keep it current.

`good-vibes update` writes a new stamp when it changes the text, creates a missing copy, or finds a matching copy with
no stamp. A release whose skill text did not change leaves an existing stamp in place, so the stamp names the version
that last changed the copy or first stamped it.

## Remove

Delete the stubs you installed:

```sh
good-vibes skills remove
good-vibes skills remove --harness claude
good-vibes skills remove --dir ~/.config/my-harness/skills
```

`remove` takes the same selectors as `install`. It deletes only files that carry the managed marker, prunes their empty
`gv-*` folders, and reports a foreign file while leaving it in place. An old marked `good-vibes-<step>` stub goes with
it. Removing stubs does not affect a repo's own skills or the `guide` command; to remove those repo files as well, run
`good-vibes uninstall` as described in [remove good-vibes](getting-started.md#remove-good-vibes).

## The loop in a bare repo

1. The person asks the agent, "use good-vibes to propose rate-limit-api".
2. The stub's description matches, so the agent runs `good-vibes guide gv-propose` and reads the rules.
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

The first install prints `created` for each skill; the second prints `unchanged`. Then `good-vibes skills remove`
deletes them and prints `removed`. See [getting started](getting-started.md) for the full flow and
[commands](../reference/commands.md) for the flags.
