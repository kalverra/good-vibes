---
id: adr-release-cadence
title: A steady, safe release cadence
type: decision
summary: Add a scheduled workflow that tags the next patch version weekly when there is something to release, and a manual dispatch for patch or minor releases.
area: release
touched:
    - .github/workflows
    - AGENTS.md
    - ARCHITECTURE.md
    - GLOSSARY.md
    - internal/cli
    - internal/config
    - internal/templates
    - internal/templates/files
    - internal/upgrade
    - tools/nexttag
related:
    - architecture
    - commands
    - config
    - configuration
    - docs-site
    - getting-started
    - glossary
    - install
    - release
closed: "2026-12-07"
builds_on:
    - adr-build-version
    - adr-release-notes-from-adrs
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

## Overview

```mermaid
flowchart LR
  subgraph Before
    B1[main moves daily] -.->|manual tag, never done| B2[release]
    B2 --> B3[Homebrew]
    B3 -->|silent| B4[teammate on old version]
  end
  subgraph After
    PR[every PR and push to main] -->|goreleaser check + snapshot build| RC[release-check.yml]
    CRON[weekly, Tuesday 14:00 UTC] --> CUT[cut-release.yml]
    DISP[dispatch: patch or minor, dry_run] --> CUT
    CUT --> NEXT[tools/nexttag]
    NEXT -->|HEAD at last tag| NONE[nothing to release]
    NEXT --> GATE{test, lint, release-check green on SHA?\npatch cut: no Breaking ADR in range?}
    GATE -->|no| STOP[schedule skips, dispatch fails]
    GATE -->|yes| TAG[push annotated tag with GITHUB_TOKEN]
    TAG -->|workflow_call with tag| REL[release.yml: GoReleaser + ADR notes]
    HAND[person pushes v* tag] --> REL
    REL --> BREW[Homebrew cask]
    INIT[init] -->|min_version = minor floor| CFG[good-vibes.toml]
    CFG --> RV[RequireVersion]
    BIN[binary] -->|once a day, cached, 300ms bound, opt-out| NOTE[upgrade notice on stderr]
    NOTE --> UPD[good-vibes update]
  end
```

## Consequences

- Easier: Release day holds no surprises. Every PR builds the release config, and a weekly cut ships small releases with
  no one remembering to tag.
- Easier: An urgent or breaking release is one dispatch of `cut-release.yml`, with `dry_run` to preview the tag.
- Easier: A teammate on an old binary hears about a new release, and one on an old minor gets an error that names
  `good-vibes.toml` and the fix.
- Harder: The scheduled cut depends on GitHub Actions behavior: tag rulesets must let Actions push, and GitHub disables
  schedules after 60 days of repo inactivity. The runbook covers both.
- Harder: Version logic now lives in two places, `tools/nexttag` and `config.ReleaseVersion`. Both demand a full
  `vX.Y.Z` tag, and the two rules must stay in step.
- Harder: Every eligible command loads config twice (once for notice eligibility, once for its own work).
- Revisit: Cross-process cache writes are atomic but unlocked, so two commands at once can lose one update. The cost is
  one extra fetch or notice. Add a lock only if it shows up in practice.
- Revisit: The CI gate trusts `gh run list --limit 1` to return the newest run. Re-check it if CI starts re-running on
  the same commit.
- Revisit: The scheduled cut stays `patch` and only refuses on a Breaking section. If weekly cuts often hit that
  refusal, consider a smarter bump.

## Alternatives considered

- Release on every merge: sends many tiny releases to a team that upgrades through Homebrew.
- Conventional-commit release tooling: conflicts with ADR-based notes.
- A personal access token or GitHub App token to push the tag: adds a second secret and actor. Calling `release.yml`
  with `workflow_call` needs neither.
- Running GoReleaser inside `cut-release.yml`: copies release steps that `release-notes-from-adrs` owns.
- A synchronous version check before each command: adds latency to the first command of the day.
- A detached helper process for the check: hard to test and to make portable.
- Polling the Homebrew tap: misses `go install` users.
- Writing the exact patch into `min_version`: locks out a teammate one patch behind. The minor floor is the breaking
  boundary pre-1.0.

## Implementation notes

- `golang.org/x/mod/semver` accepts shorthand such as `v1.2`, so a bare semver check would treat it as a release tag.
  Both `nexttag` and `ReleaseVersion` require a full `vX.Y.Z` with no prerelease or build metadata.
- The design called `internal/upgrade` a leaf. It imports `config.ReleaseVersion` so the "clean release" rule has one
  home.
- `config.ReleaseFloor` was added beside `ReleaseVersion` so `cli` does not import the semver package.
- The breaking-change refusal on a patch cut is skipped when no `v*` tag is merged into `HEAD`. Otherwise the many
  existing `breaking` ADRs would block the first cut. The first tag is always `v0.1.0`.
- `release.yml` reads the tag through an `env:` variable, not inline in the script, so a tag name cannot inject shell.
- `uninstall` accepts both the new `min_version` config and the old commented starter, and ignores only the generated
  `min_version` line when deciding whether the config is untouched.
- `Notify` returns false when no user cache dir exists, since it could not record `notified_at` and would nag on every
  command.
- The notice shows only on a successful command with real terminals on stdout and stderr, no `CI` or `GITHUB_ACTIONS`, a
  clean release build, and a non-nil `App.Environ`. `--help`, `--version`, and failed commands never show it.
- Tag pushes made with `GITHUB_TOKEN` do not start `push: tags` workflows, so the `release` job calls `release.yml`
  directly. A hand-pushed tag still takes the old path but skips the automated gates.
- `cut-release.yml` always checks out `main`, even when dispatched from another branch, so a dispatch cannot tag an
  unmerged commit.
- A pending CI run counts as not green: a dispatch fails and the schedule waits a week.
- `good-vibes check release-cadence` still fails on pre-existing drift in `docs/reference/commands.md` (a missing
  keybinding row). This change did not cause it or touch it.
- The workflows were verified only by `actionlint` and reading. No real dispatch has run: the first cut is the first
  real test of `workflow_call`, the ruleset bypass, and the cask commit.

## Follow-ups

- Run `cut-release.yml` with `dry_run: true`, then a first real dispatch, and confirm the release body is the ADR notes,
  the tap gets a cask commit, and no second `release.yml` run starts from the tag push.
- Fix the missing keybinding row in `docs/reference/commands.md` so `good-vibes check` passes again.
- Raise this repo's own `min_version` as part of the first breaking `minor` release, following the runbook.
- Add a scheduled alert (for example an issue or Slack message) when `cut-release.yml` skips or the schedule stops, so a
  silent stall does not rely on someone reading job summaries.

## Docs checked

- docs/concepts/configuration.md — still true: it covers layer order, env naming, profiles, and file locations. The
  change adds a top-level `upgrade_notice` key and reworks the `min_version` error text and what `init` writes. None of
  that touches layering, and `GOOD_VIBES_UPGRADE_NOTICE` follows the documented env rule. The key list lives in the
  config reference, which the change updated. (docs:claude@claude-sonnet-5-5)
- docs/guides/docs-site.md — still true: the `init.go` change only renders `good-vibes.toml` with a `min_version` value.
  The `--site` flow, the generated files, and the skip-without-`--force` rule are unchanged.
  (docs:claude@claude-sonnet-5-5)
