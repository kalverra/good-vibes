---
id: adr-herdr-mmdc-path
title: Pin mmdc for Herdr diagram rendering
type: decision
summary: Extend the existing installation-time binary pinning to mmdc.
area: herdr
closed: "2026-11-17"
---

# Pin mmdc for Herdr diagram rendering

## Context

The Herdr document view renders Mermaid diagrams by executing the bare program name `mmdc`. A desktop app does not
necessarily inherit the interactive shell's tool-search path. In the reported case, the user's shell finds mmdc through
a global mise install, while the running Herdr process has only system program directories. The panel therefore reports
`mmdc not found` even though the tool works in a terminal.

The installer already handles the same desktop-environment problem for the good-vibes binary by writing its absolute
path into the installed mod. Mermaid rendering has no equivalent handling.

## Goals and non-goals

**Success looks like:**

- Running Herdr setup from a shell that can find mmdc installs a mod that can render diagrams regardless of the app's
  launch environment.
- The resolved renderer works with mise, Homebrew, npm, and custom program locations without tool-specific lookup rules.
- When mmdc is absent during setup, the mod keeps its current bare-name fallback and useful missing-renderer error.
- Existing setup, edited-mod detection, rendering, caching, and failure behavior stay unchanged.

**Non-goals:**

- Installing mmdc, mise, Chrome, or Chromium.
- Changing Herdr's process environment or program launcher.
- Discovering mmdc again every time a diagram renders.
- Changing the Mermaid parser or diagram UI.

## Decision

```mermaid
flowchart LR
  subgraph Before
    SETUP[Herdr setup] -->|pins| GV[good-vibes binary]
    SETUP -->|leaves bare| MMDC[mmdc name]
    APP[Desktop app with minimal PATH] -->|cannot resolve| MMDC
  end
  subgraph After
    NEWSHELL[Setup shell finds mmdc] -->|resolve absolute path| PIN[Pin renderer in installed mod]:::new
    PIN --> RENDER[Diagram rendering]
    MISSING[No mmdc during setup] --> FALLBACK[Keep bare-name fallback]
  end
  classDef new stroke-width:3px
```

Extend the existing installation-time binary pinning to mmdc. Setup resolves the renderer through the shell environment
and writes its absolute path plus that shell's tool-search path into the installed mod. Rendering executes the renderer
with those captured paths so package-manager shims and runtime dependencies such as Node still resolve. When setup finds
no renderer, it leaves the bare name and current environment behavior untouched. Re-running setup refreshes both paths
when the installation moves.

This reuses a proven fix already present for the panel's other executable and supports every package manager through the
same search mechanism. Runtime fallback lists would duplicate path logic and still miss custom installations; invoking a
login shell for every render would add shell-specific behavior and startup cost. Changing Herdr itself would make the
panel depend on a particular app release rather than fixing the integration that owns the command.

The `easy` rating fits because this is a local extension of an existing installer transformation and test seam, with no
new process model, configuration, or cross-package state.

## Consequences

Herdr diagrams now render under the app's minimal `PATH`, whichever package manager put `mmdc` on the setup shell's
`PATH`. Setup resolves the renderer once with `LookPath`, pins its absolute path and the setup `PATH` into the installed
`mermaid.js`, and rendering restores that `PATH` before executing the renderer. A mise shim that runs `node` through
`PATH` therefore works, as do npm and Homebrew installs, with no per-manager rules. Re-running setup refreshes both
values. A missing renderer keeps the old bare-name call and the same "mmdc not found" message, and the rest of the
document still works.

The cost is that setup is now environment-sensitive. The installed file's hash includes the pinned `PATH`, so running
setup from a different shell or a different package-manager state reports the mod as outdated even though nothing else
changed. That is the intended refresh signal, but "outdated" now means "tool environment differs" as well as "binary
changed". The absolute path also pins one installation: upgrading or moving `mmdc` can leave a stale path until setup
runs again.

We would revisit two things. First, whether the outdated state should name which pinned value differs, so a person knows
what to repair. Second, whether pinning a versioned renderer path is too brittle compared with resolving through a
stable shim; the current answer is that re-running setup is the contract.

## Alternatives considered

- **Runtime search-path lists per package manager.** Rejected: they duplicate path logic, still miss custom installs,
  and need a branch per tool. One `LookPath` at setup covers every manager through the same mechanism.
- **Invoking a login shell for every render.** Rejected: it adds shell-specific behavior and startup cost to each
  diagram, and puts the fix in the render path rather than installation.
- **Pinning only the renderer's absolute path.** Rejected as insufficient. Package-manager launchers usually execute a
  second program such as `node` through `PATH`, so the renderer can exist while its child lookup fails under the app's
  minimal `PATH`. That case is why the captured `PATH` travels with the renderer.
- **Changing Herdr to launch with the user's shell environment.** Rejected: the panel would depend on a particular app
  release instead of fixing the integration that owns the command, and changing the app's environment was a non-goal.
- **Rediscovering `mmdc` on every render.** Rejected: a non-goal, and it pays discovery cost per diagram instead of once
  per setup.
- **A second pin helper for the new constants.** Rejected in favor of generalizing `pinBinary` into `pinConst`, so
  `feed.js` and `mermaid.js` share one marker-anchored transformation.

## Implementation notes

The design said the fixed script "shifts its two setup parameters away". One `shift` is correct. The script's `$0` is
the label `mmdc`, `$1` is the captured `PATH`, and after one shift `"$@"` is the absolute renderer plus its arguments.
Shifting twice would drop the renderer and `exec` would receive `-p`. The design's approach section was corrected.

`pinConst` cuts the marker line at `" = "`, so each marker must keep that declaration shape. An empty value, or one JSON
cannot quote, leaves the embedded default untouched, which is also the missing-renderer path. Installed hashes still
cover the pinned content, so edited-mod detection, `--force`, and obsolete-file cleanup behave as before. No exported Go
API changed; the mod still ships nine files with `main.js` written last.

Limits a maintainer or user will hit:

- Setup gives no warning when `mmdc` is absent. It silently installs the bare-name fallback, and the failure appears
  only when a diagram renders.
- A renderer moved or removed after setup fails with the existing error until setup reruns. The same applies when a
  package manager changes its shim path.
- `docs/guides/herdr.md` now sits exactly at its 500-line budget override; the next line needs a trim or a new budget
  reason.
- Verification was Go tests plus a node-driven test against a renderer shim, not a live desktop Herdr launched with a
  minimal `PATH`. That test reproduces the mise failure, but the live path is still unconfirmed.
- The patch also carries a test-only edit to `internal/runner/settle_test.go` that changes how the test scripts the
  agent's wake. Runner behavior is unchanged.

## Follow-ups

- Run the live check: from the shell where mise finds `mmdc`, run `good-vibes herdr setup`, reopen a document containing
  a Mermaid fence in the running Herdr app (do not restart it), and confirm the diagram renders. If it fails, read the
  mod error in `herdr-app status`.
- Make setup report a missing renderer. One line from `herdr setup` when `LookPath` fails would tell a person then,
  rather than at the first failed diagram, that diagrams will not render and setup should rerun after installing `mmdc`.
- Decide whether outdated state should name the changed pinned value (renderer or `PATH`). Today the state only says the
  mod is outdated, which conflates the two refresh reasons.
- Trim `docs/guides/herdr.md` or give it a new budget reason before adding another line.

## Docs checked

- docs/concepts/orchestrated-runs.md — still true: it describes the runner's settle behavior (idle report, child-process
  wait, quiet window) and nothing about Mermaid or mod pinning. The `settle_test.go` edit only changes how the test
  scripts the agent's wake, and runner behavior is unchanged. (claude@claude-sonnet-5-5)
