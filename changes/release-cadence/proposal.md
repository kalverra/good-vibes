---
slug: release-cadence
status: implementing
created: "2026-12-01"
accepted_by:
    - adam
accepted_at: "2026-12-01T23:01:23Z"
depends_on:
    - build-version
    - release-notes-from-adrs
area: release
complexity: medium
risk: medium
amends:
    - architecture
    - glossary
---

# A steady, safe release cadence

## Context

A release happens when someone tags by hand, and nobody ever has. The GoReleaser config only gets tested on a release
day. The project's rule is to break compatibility whenever that improves quality. That rule is fine with one user. With
a team on Homebrew, a breaking release can leave a repo half-migrated and nobody knowing why `check` started failing.

The pieces for a safer cadence exist but are not wired together:

- `good-vibes update` refreshes managed files after an upgrade, but nothing tells a person to run it.
- `min_version` can make an old binary fail fast, but `init` leaves it commented out.
- Nothing tells a person that a newer release exists.

```mermaid
flowchart LR
  DEV[main moves daily] -.->|manual tag, never done| REL[release]
  REL --> BREW[Homebrew]
  BREW -->|silent| USER[teammate on old version]
  USER -.->|no prompt| UPD[good-vibes update]
```

## Goals and non-goals

**Why now:** the team release starts the first stream of upgrades other people depend on.

**Success looks like:**

- A release goes out on a fixed schedule when `main` has changed and CI is green, with no manual step.
- A person can still cut a release by hand, for urgent fixes or a breaking change.
- Every PR proves the release config still builds, so release day has no surprises.
- A breaking change bumps the minor version (pre-1.0), appears under "Breaking" in the notes, and either migrates
  through `update` or says what to do by hand.
- `init` writes a `min_version`, and a repo that needs a newer binary says so clearly.
- The binary tells a person, at most once a day and never in CI, that a newer release exists and to run `update` after
  upgrading. It can be turned off.

**Non-goals:**

- Release notes content. That is `release-notes-from-adrs`.
- Windows builds or macOS signing.
- A 1.0 compatibility promise.

## Decision

```mermaid
flowchart LR
  subgraph After
    PR[every PR] -->|release config check and snapshot build| CI[CI]:::new
    CRON[weekly schedule]:::new -->|main changed and green| TAG[patch tag]
    MAN[manual dispatch]:::new -->|patch or minor| TAG
    TAG --> REL[GoReleaser + ADR notes]
    REL --> BREW[Homebrew]
    BIN[binary] -->|daily, cached, opt-out| NOTICE[newer version notice]:::new
    NOTICE --> UPD[good-vibes update]
    CFG[min_version from init]:::new --> BIN
  end
  classDef new stroke-width:3px
```

Add a scheduled workflow that tags the next patch version weekly when there is something to release, and a manual
dispatch for patch or minor releases. Check the release config on every PR. Write a breaking-change rule into the
release runbook and the contributor guidance. Have `init` set `min_version`. Add an upgrade notice that checks GitHub
releases at most once a day, caches the answer, and stays silent in CI and non-interactive output.

**Why this way.** A schedule keeps releases small and regular without anyone remembering. Releasing on every merge would
send many tiny releases to a team that upgrades through Homebrew. Release tooling that needs conventional commits
conflicts with ADR-based notes.

**Why `medium` complexity.** It spans CI workflows, `init`, config checks, and a network call that must never slow or
break a command.

**Why `medium` risk.** Workflow and network behavior are only partly covered by tests, and a broken scheduled release
reaches every teammate's Homebrew.
