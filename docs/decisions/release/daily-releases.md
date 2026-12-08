---
id: adr-daily-releases
title: Cut a stable release daily and compute the bump from ADRs
type: decision
summary: Cut a stable release daily when main has green changes, computing patch or minor from the ADR range.
area: release
touched:
    - .github/workflows
    - AGENTS.md
related:
    - release
closed: "2026-12-08"
---

# Cut a stable release daily and compute the bump from ADRs

## Context

Releases are cut once a week. The scheduled cut tags the head of `main` every Tuesday at 14:00 UTC, and two rules narrow
it: the schedule always cuts a patch, and the cut refuses when the ADR range holds a breaking change, because the
schedule cannot tell a break from a fix. So a week of merges ships as one release, and a week with a breaking change
ships nothing until a person dispatches a minor by hand.

The first release has not shipped yet. That makes this the cheapest moment to fix the cadence: there is no upgrade
history to preserve, and the first tag is `v0.1.0` either way.

The cost is batch size and stalled cuts. This repo merges changes daily, and every close writes an ADR, so one week of
`main` bundles many changes together before teammates see them. Worse, any breaking change silently freezes the weekly
schedule until someone remembers to dispatch a minor by hand.

The [release cadence ADR](../../docs/decisions/release/release-cadence.md) rejected releasing on every merge to avoid
flooding Homebrew users with tiny releases. That still holds, and as a solo maintainer serving a small team of
teammates, a full multi-channel canary pipeline is more machinery than the team needs. A daily cut when `main` has new
green commits—matching the rhythm of tools like Claude Code—keeps batches small without adding prerelease channels. This
change revises the cadence and breaking-change dispatch rule of that ADR; the release config check, the `min_version`
floor, the upgrade notice, and manual dispatch stay.

## Goals and non-goals

**Why now:** The first release has not shipped, and the weekly schedule with a manual breaking-change gate is the
weakest part of the flow. Fix it before `v0.1.0` instead of after large batches or stalled weeks reach the tap.

**Success looks like:**

- The scheduled workflow runs once a day and cuts a stable release only when `main` has green commits since the last
  tag.
- When there are no new commits since the last tag, the scheduled run exits cleanly without tagging or publishing.
- The scheduled run computes the bump from the ADR range: a breaking ADR yields a `minor`, otherwise a `patch`. No hand
  dispatch is needed to unblock a breaking change.
- Manual dispatch stays available to cut an urgent release sooner, override the bump, or run a dry run.
- Contributor guidance and the release runbook reflect the daily cadence and automatic minor bumps.

**Non-goals:**

- A canary or prerelease channel, soak windows, or separate Homebrew casks. Revisit only if a broader user base needs
  pre-stable testing.
- Releasing on every merge.
- A 1.0 promise or major bumps.
- Auto-updating the binary in place. The upgrade notice stays, and each person chooses when to upgrade.
- Changing what release notes contain, or how they are derived from ADRs.

## Decision

```mermaid
flowchart LR
  M[merge to main] --> W[wait up to 7 days]
  W --> T[weekly tag<br/>always patch]
  T --> S[stable release + tap]
  B[breaking ADR in range] -.->|schedule refuses| H[hand dispatch minor]
  H --> T
```

```mermaid
flowchart LR
  M[merge to main] --> D[daily schedule<br/>skip if no changes]:::new
  D --> G{CI green?}
  G -->|yes| CMP[compute bump from ADRs<br/>breaking -> minor, else patch]:::new
  CMP --> S[stable release + tap]
  MAN[manual dispatch<br/>urgent fix or dry run] --> S
  classDef new stroke-width:3px
```

Run the scheduled release cut every day and derive the version bump from the ADR range. If `main` has no commits since
the last release tag, do nothing. If CI is green and the release notes for the range include a breaking change, cut a
`minor`; otherwise cut a `patch`. Keep manual dispatch for urgent fixes, explicit bump overrides, and dry runs.

The obvious alternative is a canary channel on every merge with a soak window before promoting to stable. I am not
choosing it because this is a one-person project with a small team of users: there is no separate canary audience to
produce soak signal, and I already dogfood `main` locally. A canary channel would add prerelease tag management,
promotion logic, and version-alignment edge cases for little gain.

The other alternative is keeping the manual gate on breaking changes while moving to a daily schedule. I am not choosing
it because `good-vibes` already requires the breaking note and migration guidance at proposal and ADR time before merge;
blocking the schedule on top of that only stalls daily cuts until someone intervenes by hand. Breaking changes are rare
enough—and upgrades are opt-in via Homebrew—that shipping them on the daily cadence in small releases is easier for
teammates to absorb than batching them behind a manual gate.

Why `low` complexity: it narrows to updating the schedule trigger, computing `patch` versus `minor` from the existing
ADR release notes check, and refreshing the release docs, with no new channels or binary behavior. Why `medium` risk:
the cut workflow publishes directly to Homebrew and workflow changes are only partially covered by automated checks,
though dry runs preview the tag and a bad release is reversible.

## Overview

```mermaid
flowchart LR
  subgraph Before
    B1[merge to main] --> B2[weekly cron<br/>Tue 14:00 UTC, always patch]
    B2 --> B3{breaking ADR in range?}
    B3 -->|yes| B4[cut refused]
    B4 --> B5[hand dispatch minor]
    B3 -->|no| B6[tag and release]
    B5 --> B6
  end
  subgraph After
    A1[merge to main] --> A2[daily cron<br/>14:00 UTC]:::new
    A1 -.->|urgent fix, override, dry run| A4[dispatch<br/>auto, patch, minor]
    A2 --> A3[Resolve bump<br/>breaking range: minor, else patch]:::new
    A4 --> A3
    A3 --> A5[tools/nexttag]
    A5 -->|HEAD at last tag| A6[nothing to release]
    A5 -->|tag| A7[CI gate]
    A7 -->|green| A8[push tag, release.yml]
  end
  classDef new stroke-width:3px
```

## Consequences

- Easier: Releases ship a day of `main` instead of a week, so a teammate sees changes in small batches.
- Easier: A breaking change no longer freezes the schedule. The daily cut resolves `minor` from the release notes on its
  own, with no hand dispatch.
- Easier: One step reads the release notes for both bump resolution and the explicit-`patch` refusal, so the two rules
  cannot drift apart.
- Harder: Bump correctness now rests on the ADR notes. A breaking change whose proposal lacks a `breaking` note ships as
  a `patch` and breaks users quietly.
- Harder: A day is short. A breaking change split across two PRs merged on either side of 14:00 UTC can ship a `minor`
  before the second half lands.
- Harder: A scheduled run reports only through its job summary, so a skipped or stalled day needs the documented
  `gh run list` check rather than failing anything visible.
- Revisit: If daily cuts start feeling noisy for Homebrew users, drop to weekdays or skip days with no release-worthy
  ADRs. The cadence is one cron line now.
- Revisit: `tools/nexttag` still refuses `major`, so every breaking change stays a `minor` bump until that is extended.

## Alternatives considered

- A canary or prerelease channel with a soak window: there is no separate canary audience for a solo maintainer with a
  small team, and it would add prerelease tag management, promotion logic, and version-alignment edge cases for little
  signal.
- Keep the manual gate on breaking changes and only change the schedule: `good-vibes` already forces the breaking note and
  migration at proposal and ADR time, so a second gate only stalls daily cuts until a person intervenes.
- Push ADR parsing into `tools/nexttag`: it would duplicate `good-vibes release notes` and couple a standalone git/semver
  helper to `internal/docs`.
- Leave `Refuse a breaking patch` in place beside `Resolve bump`: two steps would read the same notes and could disagree
  after a note-format change. The guard moved into the resolver instead.

## Implementation notes

- The plan did not anticipate shellcheck (through `actionlint`) flagging a bare `patch` assignment as a command reference
  (SC2209), since `patch` is also an executable. The resolver quotes `resolved="patch"`.
- An explicit `minor` short-circuits before the first-tag check, so dispatching `minor` on an untagged `HEAD` is accepted
  but still yields `v0.1.0`, because `tools/nexttag` returns that for any bump when no tag is merged into `HEAD`.
- The resolver runs before `tools/nexttag` and before the CI gate, so a no-change day (notes empty, resolved `patch`,
  `nexttag` prints nothing) exits without gating or pushing.
- Scheduled runs carry no inputs, so the job env uses `inputs.bump || 'auto'` and `DRY_RUN` stays empty, which the push
  step's `!= 'true'` check treats as a real cut.
- Both the auto-minor rule and the explicit-`patch` refusal match the exact heading `## Breaking changes`. Renaming that
  heading in the notes generator would silently disable both, so the match and the generator must move together.
- The workflow is proven only by `actionlint`; no cut has run on the daily schedule yet. The first dry-run dispatch and
  the first scheduled run are the live test.
- `docs/decisions/release/release-cadence.md` keeps its weekly wording as history. The daily cadence and the automatic
  `minor` now live in `docs/runbooks/release.md` and `AGENTS.md`.

## Follow-ups

- After merge, run `gh workflow run cut-release.yml --field dry_run=true` against `main` and confirm `auto` resolves the
  expected bump and previews the expected tag. Repeat on an already-tagged `HEAD` to confirm the "nothing to release"
  path.
- Add an alert (issue, Slack, or a check) when `cut-release.yml` skips or the schedule stops, so a silent stall does not
  depend on someone reading job summaries.
- Extend `tools/nexttag` to accept `major` before any 1.0 work, so a major release does not need a hand-pushed tag.
- Add a test or check that ties the `## Breaking changes` heading match in `cut-release.yml` to the notes generator, so a
  format change fails loudly instead of quietly downgrading a breaking release to a `patch`.
