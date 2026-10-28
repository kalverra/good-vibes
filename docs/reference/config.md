---
id: config
title: Configuration
type: reference
summary: The config layers, keys, defaults, and override rules.
tags: [config]
sources: ["internal/config/*.go", "internal/config/defaults.toml"]
last_verified: 2026-10-28
---
# Configuration

good-vibes reads TOML from several layers. Later layers win. `good-vibes config show --origin` prints
the merged values and the layer that supplied each one.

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
| `flow.require_accept` | `false` | Require acceptance audit fields before design |
| `docs.root` | `docs` | Living docs folder |
| `docs.nav` | `""` | Optional generated nav file |
| `docs.lint.existing` | `warn` | Lint level for untouched docs |
| `docs.lint.changed` | `error` | Lint level for docs this change touched |

Folders must be relative and stay inside the project. Unknown keys, wrong types, bad lint levels, and
escaping paths fail before any command runs.

## Doc types

```toml
[docs.types.runbook]
dir = "runbooks"
required_sections = ["Purpose", "Preconditions", "Steps", "Rollback", "Verify"]
template = "runbook.md"
```

Add a type by adding a table. `template` names one of the embedded starter files; `docs template` prints
it. Removing a type does not delete docs, but lint reports docs whose type is no longer configured.

## Pinning

Project config can pin a minimum binary version:

```toml
min_version = "0.2.0"
```

Pin the binary itself with Go's `tool` directive, [mise](https://mise.jdx.dev), or aqua.
