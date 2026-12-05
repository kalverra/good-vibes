---
id: configuration
title: Configuration
type: concept
summary: good-vibes merges TOML from defaults, user, project, local, env, profiles, and flags.
tags: [config]
covers:
  - internal/config
---

# Configuration

good-vibes reads TOML from several layers. Later layers win. `good-vibes config show --origin` prints the merged values
and the layer that supplied each one. [The config reference](../reference/config.md) lists every key and its default.

## Overview

```mermaid
flowchart LR
  D[Embedded defaults] --> U[User config]
  U --> P[Project file]
  P --> L[Local file]
  L --> E[Environment]
  E --> R[Named profile]
  R --> F[--set flags]
```

## Layers

1. Embedded defaults
2. `~/.config/good-vibes/config.toml` (user)
3. `good-vibes.toml` (project, committed)
4. `good-vibes.local.toml` (personal, kept out of git by `.gitignore` after `init`, or by `info/exclude` when
   `implement` starts)
5. `GOOD_VIBES_*` environment variables
6. Named profile (`implement.profile` or `--profile`)
7. `--set key=value` flags

Environment variables are upper-cased, and `__` separates sections: `GOOD_VIBES_FLOW__REQUIRE_ACCEPT=true`.

A named profile overlays `implement.profiles.<name>.*` as plain `implement.*` values. It goes after files and env,
before flags. An explicit profile beats an env value; a `--set` flag still wins. Profiles merge by key across layers, so
a project file can tune one setting of a profile defined in the user config.
`good-vibes config show --origin --profile <name>` shows which keys the profile set. An unknown profile fails and lists
the profiles that are defined.

On macOS the user file is `~/.config/good-vibes/config.toml`. Set `XDG_CONFIG_HOME` to use a different root. Linux
already uses the XDG path, and Windows uses `%AppData%\good-vibes\config.toml`.
