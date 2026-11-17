---
slug: herdr-mmdc-path
status: implementing
created: "2026-11-17"
accepted_by:
    - adam
accepted_at: "2026-11-17T21:30:31Z"
effort: easy
---

# Pin mmdc for Herdr diagram rendering

## Context

The Herdr document view renders Mermaid diagrams by executing the bare program name `mmdc`. A desktop app does not
necessarily inherit the interactive shell's tool-search path. In the reported case, the user's shell finds mmdc through a
global mise install, while the running Herdr process has only system program directories. The panel therefore reports
`mmdc not found` even though the tool works in a terminal.

The installer already handles the same desktop-environment problem for the good-vibes binary by writing its absolute path
into the installed mod. Mermaid rendering has no equivalent handling.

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
