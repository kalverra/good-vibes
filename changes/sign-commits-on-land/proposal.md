---
slug: sign-commits-on-land
status: implementing
created: "2026-11-18"
accepted_by:
    - Adam Hamrick
accepted_at: "2026-11-18T13:11:11Z"
amends: [readme]
effort: medium
---

# Sign commits on the landing screen

## Context

When an orchestrated `implement` run finishes, `good-vibes` replays the run branch with unsigned commits and opens the
landing screen. The landing screen offers merge, switch, keep, and commit grouping, but no way to sign the commits.

```mermaid
flowchart LR
  RUN[run finishes] --> REPLAY[replay unsigned commits]
  REPLAY --> LAND[landing screen: merge, switch, keep, grouping]
  LAND -->|merge or switch| TARGET[unsigned commits on target branch]
  LAND -->|keep| EXIT[exit implement]
  EXIT --> SIGN[manual good-vibes sign]
  SIGN --> COMMIT[manual good-vibes commit --merge]
```

Anyone who wants signed commits must pick keep, exit `implement`, run `good-vibes sign`, and then land the branch by
hand. Merging straight from the landing screen leaves unsigned commits on the target branch.

## Goals and non-goals

Goals:

- Let a person sign every commit on the run branch from the landing screen before landing or keeping it.
- Show whether the branch currently holds unsigned or signed commits, and keep that status accurate if commit grouping
  changes.
- Handle interactive signing prompts and signing errors cleanly so the user returns to the landing screen instead of
  losing their place.

Non-goals:

- Changing how commits are created during an active run or altering `good-vibes sign` as a standalone command.
- Configuring git signing keys, GPG agents, or SSH signers.

## Decision

Add a sign option and signing step to the landing screen that replays the run branch with signatures using the current
commit grouping, then returns to the landing screen with the updated commit status.

### Before

```mermaid
flowchart LR
  LAND[landing screen] -->|merge / switch / keep| DONE[end]
  LAND -->|p: cycle grouping| REPLAY_U[replay unsigned]
  REPLAY_U --> LAND
```

### After

```mermaid
flowchart LR
  LAND[landing screen] -->|merge / switch / keep| DONE[end]
  LAND -->|p: cycle grouping| REPLAY[replay with current sign state]
  REPLAY --> LAND
  LAND -->|s: sign commits| SIGN[sign screen / replay signed]
  SIGN -->|success or error| LAND
```

Putting signing inside the landing flow beats leaving it as a separate post-run command because a person finishes the
entire run in one place without extra CLI round trips, and it signs only after they settle on a commit grouping.

The `medium` effort rating fits because the change spans the landing TUI, CLI session state, and git replay/signing,
including suspending or handing off the terminal for signing prompts and keeping grouping and signed state in sync.
