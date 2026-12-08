---
slug: daily-releases
status: implementing
created: "2026-12-07"
summary: Cut a stable release daily when main has green changes, computing patch or minor from the ADR range.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-08T00:36:58Z"
area: release
complexity: low
risk: medium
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
