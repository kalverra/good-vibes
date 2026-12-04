---
id: adr-build-version
title: Report the real version from every install
type: decision
summary: Keep the ldflags value when it is set.
area: release
touched:
    - cmd/good-vibes
    - internal/config
    - mise.toml
related:
    - commands
    - config
    - install
    - release
closed: "2026-12-04"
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

## Overview

Every path that builds the binary now reports a version a person can trace. GoReleaser still stamps `0.2.0` through
ldflags and that value still wins. When no stamp exists, `main` reads Go's embedded build info, takes the module
version, then the VCS revision, then `dev`.

```mermaid
flowchart LR
  subgraph Before
    B1[GoReleaser ldflags] --> BV1[0.2.0]
    B2[go install @v0.2.0] --> BV2[dev]
    B3[mise install:local, git describe] --> BV3[v0.2.0-3-gabc - sorts below v0.2.0]
  end
  subgraph After
    A1[GoReleaser ldflags] --> AV1[0.2.0]
    A2[go install @v0.2.0] --> AV2[v0.2.0]
    A3[checkout build] --> AV3[v0.0.0-time-hash, +dirty]
    A4[no VCS or -buildvcs=false] --> AV4[dev]
    A3b[VCS revision only] --> AV5[dev-hash]
  end
```

`resolveVersion` is one pure function in `cmd/good-vibes/main.go`. `main` calls `debug.ReadBuildInfo` once and passes
the result to both `cli.App.Version` and `fang.WithVersion`, so `--version` and the `min_version` guard read the same
string. `mise run install:local` no longer passes `git describe` ldflags.

## Consequences

- Easier: a bug report from `go install ...@<tag>` or `go get -tool` names the release instead of `dev`.
- Easier: `min_version` now guards local and `go install` builds, not just GoReleaser builds.
- Easier: `release-cadence` can compare a real version from `cli.App.Version` without new plumbing.
- Easier: the `git describe` pre-release ordering bug is gone with no new code, because Go's pseudo-version sorts above
  the tag it follows.
- Harder: a checkout behind a repo's `min_version` pin now refuses to run where `dev` used to pass. The guard is
  working, but a contributor can be surprised.
- Harder: before the first tag ships, checkout builds report `v0.0.0-...`, which any pin rejects.
- Harder: bug reports quote two spellings, `0.2.0` from GoReleaser and `v0.2.0` from `go install`. They name the same
  tag and the guard treats them alike.
- Revisit: whether `dev-<hash>` is worth keeping now that Go stamps a pseudo-version whenever VCS data exists. It exists
  for builds Go cannot version but that still carry a revision.

## Alternatives considered

- **Strip the leading `v` so every path prints `0.2.0` like GoReleaser.** Rejected: the proposal asks the binary to
  print the tag, `RequireVersion` already ignores the `v`, and normalizing would rewrite pseudo-versions into a form Go
  tooling does not produce.
- **Keep `git describe` in `install:local`.** Rejected: it sorts below the release it follows, so a checkout three
  commits past `v0.2.0` fails `min_version = "0.2.0"`. Go already stamps the same information correctly.
- **Pass ldflags to `go install`.** Rejected as impossible. Users cannot pass flags through `go install pkg@version`,
  and dropping `go install` support would remove the simplest install path.
- **Move the resolver into an `internal/` package.** Rejected: only `main` reads build info, and `release-cadence` will
  read the resolved string from `cli.App.Version`. A package would add a seam with one caller.
- **Make `dev-<hash>` valid semver so the guard checks it.** Rejected: it is deliberately invalid so `RequireVersion`
  skips it exactly as it skips `dev`, and `RequireVersion` table tests pin that contract.

## Implementation notes

- The design's fallback order held. One correction came from testing rather than planning: a plain `go build` in this
  repo already reports a pseudo-version, so the VCS-revision branch is reached only when Go records VCS data but no
  module version, not on every checkout build as the design's table implied.
- `docs lint` enforces per-doc line budgets. The two reference docs grew past theirs, so `commands.md` and `config.md`
  budgets were raised (777 to 782, 930 to 936). A doc change that needs real explanation may have to justify a budget
  bump instead of trimming meaning.
- The post-tag `go install ...@<tag>` check in `docs/runbooks/release.md` cannot run until a tag is published. Until
  then the pseudo-version path is the only one exercised end to end.
- A dirty checkout prints a `+dirty` pseudo-version. Build metadata is ignored in semver comparison, so a dirty tree
  compares the same as a clean one at that commit.

## Follow-ups

- Run the release runbook's `go install github.com/kalverra/good-vibes/cmd/good-vibes@<tag>` check after the first tag
  ships, and confirm the binary prints the tag.
- In `release-cadence`, read the resolved version from `cli.App.Version` to drive the upgrade notice, and define what it
  does with `dev` and `dev-<hash>`.
- Decide whether to add the pre-tag `min_version` failure to the contributor guide as a known first-run surprise, or
  leave it to the error message.
