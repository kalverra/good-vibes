---
id: adr-macos-config-path
title: Use ~/.config for user config on macOS
type: decision
summary: Add a small macOS-aware config-directory helper and keep the rest of the config layers unchanged.
area: agents
closed: "2026-11-02"
---

# Use ~/.config for user config on macOS

## Context

On macOS, `os.UserConfigDir()` returns `~/Library/Application Support`. good-vibes uses it for the per-user config, so
it reads `~/Library/Application Support/good-vibes/config.toml`. The README, the generated project config, and the
configuration reference all tell people the file is `~/.config/good-vibes/config.toml`. A config placed where the docs
say it goes is silently ignored.

The documented path is also what people expect from a terminal tool, especially one that already follows `GOOD_VIBES_*`
and `--set` conventions.

## Goals and non-goals

On macOS, default the user config to `$XDG_CONFIG_HOME/good-vibes/config.toml` when `XDG_CONFIG_HOME` is set, and to
`~/.config/good-vibes/config.toml` otherwise. Leave the other platforms on `os.UserConfigDir()`, where Linux already
uses `~/.config` and Windows uses `%AppData%`, and make the code match the existing docs.

Non-goals: no automatic migration of an existing `~/Library/Application Support/good-vibes/config.toml`, no change to
cache locations, config keys, or file format, and no Windows or Linux behavior change.

## Decision

Add a small macOS-aware config-directory helper and keep the rest of the config layers unchanged. This is a deliberate
breaking move: after it lands, the old Application Support path is no longer read, so an existing user file must move to
`~/.config/good-vibes/config.toml`.

## Consequences

On macOS, the user config now lives at `~/.config/good-vibes/config.toml`, or under `XDG_CONFIG_HOME` when set. The code
matches what the README and configuration reference already said, so a config placed where the docs point is finally
read.

The move is breaking. A Mac with a config at `~/Library/Application Support/good-vibes/config.toml` will not read it
until the file moves. Linux and Windows keep their existing `os.UserConfigDir()` paths.

A `0600` user config is now a sensible home for the Artificial Analysis key. The key can also come from
`GOOD_VIBES_QUALITY__API_KEY`; project config remains the wrong place.

## Alternatives considered

- **Keep Application Support and fix the docs.** Rejected: the documented `~/.config` path is what terminal users
  expect, and the docs already promised it.
- **Read the new path first and fall back to Application Support.** Rejected: it keeps a second hidden path alive and
  makes the origin line ambiguous for no lasting benefit in a PoC.
- **Move the file automatically at startup.** Rejected: silently rewriting a user's config directory is more surprising
  than a clear one-line move.
- **Use `os.UserConfigDir()` on every platform.** Rejected: that is the current behavior and the source of the mismatch
  on macOS.

## Implementation notes

- `userConfigDir` special-cases `darwin`; other platforms are untouched, so Linux still honors XDG through
  `os.UserConfigDir()`.
- The macOS branch checks `XDG_CONFIG_HOME` before `~/.config`. An empty or unset value uses the home directory.
- The existing config on this machine was moved by hand and set to mode `0600`. Other machines need the same move.

## Follow-ups

- Add a one-time migration hint or `good-vibes config migrate` if enough people hit the stale Application Support path.
  The current change intentionally does not guess or move files.
- Consider offering the API key from the macOS Keychain if storing it in a `0600` file feels too exposed.
