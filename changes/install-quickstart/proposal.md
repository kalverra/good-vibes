---
slug: install-quickstart
status: proposed
created: 2026-12-04
complexity: low
risk: low
depends_on: [skills-scope, uninstall]
amends: [readme]
area: release
---

# Clean install and try-out flow in the README quickstart

## Context

People discovering good-vibes for the first time land on the README quickstart. Right now that section shows Homebrew
and `go install`, hides `mise` behind a link, assumes global skills install first, and does not mention how to try the
tool with minimal footprint or remove it cleanly afterward.

The install guide also shows `mise` only through its Go backend, which requires a Go toolchain even though GitHub
releases already ship prebuilt binaries that `mise` can install directly.

```mermaid
flowchart LR
  R[README Quickstart] -->|shows| BG[brew and go install]
  R -.->|links away| M[mise in install guide]
  R -->|shows| GS[global skills install]
  R -.->|missing| U[try-out and uninstall path]
```

## Goals and non-goals

**Why now:** preparing for a public release means making the first five minutes frictionless—easy to install with the
tool manager someone already uses, easy to try without committing system-wide, and easy to rip out if it does not fit.

**Success looks like:**

- The README quickstart shows clean one-line install commands for Homebrew, Go, and `mise` side by side.
- Release packaging is verified to work cleanly with Homebrew, `go install`, and `mise` (including prebuilt release
  binaries).
- The README quickstart presents the three skill choices clearly: print from the CLI (`skills print` / `guide`), install
  per repo (`skills install`), or install globally (`skills install --global`).
- The README quickstart and install guide include the single-command uninstall path (`uninstall` for a repo,
  `uninstall --all` for everything plus binary removal commands).

**Non-goals:**

- Adding new package managers beyond Homebrew, Go, and `mise`.
- Rewriting the top-level positioning or architecture sections of the README.

## Decision

Update the README quickstart and install guide to lead with Homebrew, Go, and `mise` installs, the three skill delivery
modes, and the single-command uninstall ramp, and verify release archives work cleanly with `mise`.

```mermaid
flowchart LR
  subgraph Before
    B1[README Quickstart] --> B2[brew + go only]
    B1 --> B3[global skills only]
  end
  subgraph After
    A1[README Quickstart] --> A2[brew, go, and mise]:::new
    A1 --> A3[skills: print, repo, or global]:::new
    A1 --> A4[uninstall / uninstall --all]:::new
  end
  classDef new stroke-width:3px
```

Putting all three install methods, all three skill scopes, and the uninstall command right in the quickstart keeps the
README a Diátaxis front door while removing the hesitation to try the tool. Using the prebuilt GitHub release backend
for `mise` lets non-Go users install cleanly without a Go toolchain, with the Go backend kept in the install guide for
teams pinning source builds.

**Amends `readme`.** This change rewrites the Quickstart section of `README.md` to cover `mise`, the repo-default skills
modes, and the uninstall path.

**Why this beats alternatives.** Leaving `mise` and uninstall buried in sub-guides forces evaluators to hunt for how to
install with their tool manager or how to back out before they will run anything.

**Why `low` complexity.** The work is scoped to quickstart docs, the install guide, and verifying existing release
archive layout, with no multi-package logic or state transitions.

**Why `low` risk.** Mistakes in command examples, flag names, or links fail loudly under automated doc linting, shell
fence checks, and release config validation.
