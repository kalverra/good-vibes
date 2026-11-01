---
id: commands
title: Commands
type: reference
summary: Every good-vibes command, its flags, and what it writes.
tags: [cli]
sources: ["internal/cli/*.go"]
last_verified: 2026-11-01
---

# Commands

Every command accepts `--dir` to point at another project and `--set key=value` to override a config setting. Run
`good-vibes <command> --help` for the full text. `good-vibes --version` prints the build version, which the release
stamps into the binary.

## Setup

| Command | What it does |
|---|---|
| `good-vibes init [--harness claude] [--site mkdocs\|starlight] [--force]` | Writes `good-vibes.toml`, `AGENTS.md`, the skills, the `changes/` and `docs/` folders, and an optional docs site starter |
| `good-vibes config show [--origin]` | Prints the merged config, or where each value came from |

`--site` writes generator config that reads the existing `docs/` folder, a GitHub Pages workflow, and the ignore entries
for the generated site. Existing files are skipped unless `--force` is set. It does not write a landing page or change
doc types. See [publish the docs site](../guides/docs-site.md).

## Changes

| Command | What it does |
|---|---|
| `good-vibes propose <slug> [--title <title>]` | Scaffolds `changes/<slug>/proposal.md` |
| `good-vibes accept <slug> --by <names> [--in <url>]` | Records `accepted_by` and `accepted_at`, plus `accepted_in` when given |
| `good-vibes design <slug>` | Scaffolds a missing design, or validates the TODO grammar and marks it designed |
| `good-vibes implement <slug> [--harness <name>] [--mode <name>] [--resume] [--run <id>] [--print]` | Starts one session or an orchestrated run |
| `good-vibes commit <slug> [--per task\|phase\|squash] [--sign]` | Turns a run's checkpoints into real commits |
| `good-vibes sign <slug>` | Replays a run's commits with signing on |
| `good-vibes status [slug]` | Lists active changes, or shows one change's detail |
| `good-vibes watch [slug] [--run <id>] [--once]` | Shows a live, read-only dashboard for one run |
| `good-vibes check [slug] [--fast]` | Validates changes and docs; exits non-zero on errors |
| `good-vibes done <slug> [--force]` | Writes the ADR from the proposal and close-out, then deletes the change folder |

`done` refuses to run while tasks are unchecked or `changes/<slug>/closeout.md` is missing. Write the close-out with the
`close` skill. `--force` closes the change anyway, without a close-out, and replaces an existing ADR. An incomplete
close-out is refused even with `--force`. The ADR lands at `docs/decisions/<slug>.md` with the doc id `adr-<slug>`.

`implement` runs the next phase with an unfinished task. The harness comes from `--harness`, else `default_harness`.
`--print` writes the prompt and leaves the status alone; a real run marks the change `implementing`. See
[implement sessions](../concepts/implement-sessions.md).

With `--mode` or `implement.mode`, `implement` starts an orchestrated run: a worktree, a worker, verify, and reviewers,
task by task. `--resume` continues the newest stopped run; `--run <id>` continues the run with that id, and the stop
reason and `status` print the exact command. `--print` resolves the mode and prints the roles, rounds, and next task
without creating one. `implement.runner` chooses where turns run: headless child processes, or interactive agents in
Herdr panes. A blocked Herdr agent stops the run with its pane named; `--run` settles that turn and continues. Only one
process drives a change at a time: a second start or resume fails and names the process that holds it. See
[orchestrated runs](../concepts/orchestrated-runs.md).

`watch` draws a live dashboard from the run's state, newest transcript, and verdict files: phase, task, round, verify,
checkpoints, latest review, nits, and stop reason. With no slug it follows the only unfinished run, and it asks for a
slug or `--run <id>` when several are active. A terminal redraws every `--interval` (default 1s) until the run is done
or Ctrl-C; `--once` prints one plain frame. It never starts, stops, or resumes a run.

`commit` turns the checkpoints an orchestrated run wrote into real commits. `--per task` writes one commit per approved
task, `--per phase` one per phase, and `--per squash` one for the whole run. Replaying is idempotent: the branch is
rebuilt from the run's base, so a second call with the same grouping leaves the same history. `--sign` signs the
commits; without it, signing follows `implement.commit`. `sign` replays with signing on and keeps the last grouping.
Both refuse while a run is `running`.

## Docs

| Command | What it does |
|---|---|
| `good-vibes docs list [--type <type>] [--tag <tag>]` | Prints id, path, and summary per doc |
| `good-vibes docs get <id>[#heading]` | Prints a doc body, or one section of it |
| `good-vibes docs lint [--all]` | Checks front matter, types, required sections, and sources |
| `good-vibes docs index` | Writes `docs/llms.txt` and, when `docs.nav` is set, the nav file |
| `good-vibes docs stale` | Warns about docs whose sources changed after `last_verified` |
| `good-vibes docs template <type> --id <id> [--title <title>]` | Prints a starter doc for a type |

`docs lint` treats files touched in the working tree as changed. `--all` treats every doc as changed, which is what CI
should use.

## Git hooks

| Command | What it does |
|---|---|
| `good-vibes hooks print [lefthook\|pre-commit\|husky]` | Prints a hook snippet; with no manager, prints all three |

The snippet runs `check --fast` on commit and the full `check` before push. `--fast` skips the git-based stale scan and
the generated index warning, so it stays quick; structure, the Docs rule, and doc lint still run. The command only
prints text and never writes `.git/hooks` or a hook manager's config. See
[git hooks](../guides/git-hooks.md).

## Exit codes

`check` and `docs lint` exit `1` when they find an error. Warnings are printed and exit `0`. Every other command exits
`1` on its own failure.
