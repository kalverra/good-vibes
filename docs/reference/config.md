---
id: config
title: Configuration
type: reference
summary: The config layers, keys, defaults, and override rules.
tags: [config]
sources: ["internal/config/*.go", "internal/config/defaults.toml"]
last_verified: 2026-11-01
---

# Configuration

good-vibes reads TOML from several layers. Later layers win. `good-vibes config show --origin` prints the merged values
and the layer that supplied each one.

## Layers

1. Embedded defaults
2. `~/.config/good-vibes/config.toml` (user)
3. `good-vibes.toml` (project, committed)
4. `good-vibes.local.toml` (personal, gitignored)
5. `GOOD_VIBES_*` environment variables
6. `--set key=value` flags

Environment variables are upper-cased, and `__` separates sections: `GOOD_VIBES_FLOW__REQUIRE_ACCEPT=true`.

## Keys

| Key | Default | Meaning |
|---|---|---|
| `min_version` | `""` | Old binaries refuse to run |
| `default_harness` | `claude` | Harness started by `implement` |
| `change.dir` | `changes` | Active change folder |
| `change.branch_prefix` | `gv/` | Branch prefix for orchestrated runs |
| `implement.mode` | `""` | Default orchestrated mode; empty keeps the interactive default |
| `implement.worker_harness` | `""` | Worker harness; empty uses `default_harness` |
| `implement.permissions` | `edit` | `edit` or `yolo` for the worker |
| `implement.reviewer_session` | `phase` | `phase` keeps reviewer sessions for a phase; `task` starts fresh ones |
| `implement.commit` | `checkpoint` | How a run records approved tasks: `checkpoint`, `unsigned`, `sign`, or `none` |
| `implement.runner` | `headless` | `headless` spawns a child process per turn; `herdr` runs each agent in a pane |
| `implement.herdr_split` | `right` | Direction for new agent panes: `right` or `down` |
| `implement.call_timeout` | `30m` | Limit for one harness turn |
| `implement.max_run_duration` | `0s` | Limit for a whole run; `0s` means none |
| `implement.verify` | `[]` | Shell commands the binary runs after each worker turn |
| `implement.modes.<name>.*` | | Custom modes: `extends`, `worker`, `reviewers`, `max_rounds` |
| `flow.require_accept` | `false` | Require `accepted_by` and `accepted_at` before design; `accepted_in` is optional |
| `docs.root` | `docs` | Living docs folder |
| `docs.nav` | `""` | Optional generated nav file |
| `docs.lint.existing` | `warn` | Lint level for untouched docs |
| `docs.lint.changed` | `error` | Lint level for docs this change touched |
| `harness.<name>.tiers.<tier>` | `""` | Model for an abstract tier, per harness |
| `harness.<name>.readonly_agent` | `""` | OpenCode agent a read-only reviewer uses |
| `harness.generic.command` | `[]` | Argv template for the generic harness |

Folders must be relative and stay inside the project. Unknown keys, wrong types, bad lint levels, and escaping paths
fail before any command runs.

## Orchestrated runs

`implement.mode` makes `good-vibes implement <slug>` orchestrated; `--mode` overrides it. Built-in modes are `simple`,
`balanced`, `intense`, and `extreme`. A custom mode extends one preset:

```toml
[implement]
verify = ["go test ./..."]

[implement.modes.review-heavy]
extends = "balanced"
worker = "claude:top"
reviewers = ["claude:top", "claude:mid"]
max_rounds = 5
```

A role is `tier` or `harness:tier`. `permissions = "yolo"` skips the worker's harness permission checks and prints a
warning; reviewers are always reset if they change the worktree. `call_timeout` bounds one turn and stops the run on
expiry; `max_run_duration` bounds the whole run. Both stop resumably.

`implement.runner = "herdr"` runs the worker and each reviewer as an interactive agent in a Herdr pane, inside the run
worktree, instead of spawning child processes. It needs `HERDR_ENV=1`, so start the run inside Herdr. Run a blocked turn
by answering it in its pane and resuming; the prompt is not sent twice. `herdr_split` chooses the pane direction.
Supported harnesses are `agy`, `claude`, and `opencode`; `generic` cannot run in a pane. See
[run inside Herdr](../guides/herdr.md).

## Commits

`implement.commit` decides what an orchestrated run writes when a task is approved:

| Value | What the run writes |
|---|---|
| `checkpoint` | Hidden refs under `refs/good-vibes/<slug>/task-<n>` only |
| `unsigned` | Hidden refs plus an unsigned real commit per task |
| `sign` | Hidden refs plus a signed real commit per task |
| `none` | No refs and no commits |

The default never touches a signing key. Run `good-vibes commit <slug> --per task|phase|squash` afterward to write real
commits, and `good-vibes sign <slug>` to redo them with signatures. Both replay the checkpoints, so repeating them is
safe. `--sign` signs without changing `implement.commit`.

## Harnesses

Tiers are abstract names (`fast`, `mid`, `top`) that orchestrated modes use. Map them to real models per harness:

```toml
[harness.claude.tiers]
fast = "claude-haiku-4-5"
mid = "claude-sonnet-4-5"
top = "claude-opus-4-1"

[harness.opencode]
readonly_agent = "review"
```

An unmapped tier falls back to the harness's own default model. OpenCode has no read-only flag, so a read-only reviewer
needs `readonly_agent` pointing at an agent without write tools; without it the run stops with a clear error.

The generic harness runs any command. Its argv template supports `{prompt}`, `{dir}`, `{model}`, `{session}`,
`{permissions}`, and `{mode}`:

```toml
[harness.generic]
command = ["my-agent", "--print", "{prompt}"]
```

`{prompt}` is required. An unknown placeholder is an error, so a typo fails before a process starts. The generic adapter
has no JSON contract, so it reports no session id unless the template handles `{session}` itself.

## Doc types

```toml
[docs.types.runbook]
dir = "runbooks"
required_sections = ["Purpose", "Preconditions", "Steps", "Rollback", "Verify"]
template = "runbook.md"
```

Add a type by adding a table. `template` names one of the embedded starter files; `docs template` prints it. Removing a
type does not delete docs, but lint reports docs whose type is no longer configured.

## Pinning

Project config can pin a minimum binary version:

```toml
min_version = "0.2.0"
```

Pin the binary itself with Go's `tool` directive, [mise](https://mise.jdx.dev), or aqua.
