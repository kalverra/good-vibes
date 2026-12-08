# Close-out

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
