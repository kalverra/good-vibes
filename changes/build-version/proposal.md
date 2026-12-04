---
slug: build-version
status: implementing
created: "2026-12-01"
accepted_by:
    - adam
accepted_at: "2026-12-01T23:01:23Z"
area: release
complexity: low
risk: low
---

# Report the real version from every install

## Context

Only GoReleaser builds stamp a version. A binary from `go install github.com/kalverra/good-vibes/cmd/good-vibes@v0.2.0`
or `go get -tool` prints `good-vibes version dev`. Go records the module version in every binary it builds, but the
binary never reads it.

That hurts more once the tool leaves one laptop:

- A teammate's bug report says `dev`, so nobody can tell which release they run.
- `min_version` in `good-vibes.toml` cannot protect a repo from an old binary that calls itself `dev`.
- An upgrade notice, planned in `release-cadence`, needs a real version to compare.

```mermaid
flowchart LR
  GR[GoReleaser build] -->|ldflags| V1[v0.2.0]
  GI[go install @v0.2.0] -->|no ldflags| V2[dev]
  LOCAL[mise install:local] -->|ldflags| V3[git describe]
```

## Goals and non-goals

**Why now:** the team release is the first time binaries come from more than one install path.

**Success looks like:**

- `go install ...@<tag>` and `go get -tool` builds print that tag.
- A local checkout build still prints something a person can trace to a commit.
- `min_version` compares against the same value `--version` prints.

**Non-goals:**

- Changing how GoReleaser stamps releases.
- Upgrade notices. That is `release-cadence`.

## Decision

```mermaid
flowchart LR
  subgraph Before
    BL[ldflags] -->|else| BD[dev]
  end
  subgraph After
    AL[ldflags] -->|else| AB[module version from build info]:::new
    AB -->|else| AV[VCS revision from build info]:::new
    AV -->|else| AD[dev]
  end
  classDef new stroke-width:3px
```

Keep the ldflags value when it is set. Otherwise read Go's embedded build info: the module version first, then the VCS
revision and dirty flag, and `dev` only when neither exists.

**Why this way.** Build info is already in every binary and needs no build step. Asking users to pass ldflags to
`go install` is not possible, and dropping `go install` support loses the simplest install path.

**Why `low` complexity.** One small function with a clear fallback order, following a standard Go pattern.

**Why `low` risk.** It only changes the printed version, and table tests cover every fallback.
