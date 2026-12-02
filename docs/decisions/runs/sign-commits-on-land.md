---
id: adr-sign-commits-on-land
title: Sign commits on the landing screen
type: decision
summary: Add a sign option and signing step to the landing screen that replays the run branch with signatures using the current commit grouping, then returns to the landing screen with the updated commit status.
area: runs
closed: "2026-11-18"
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

## Consequences

- **Easier:** Users can check commit signature status (`signed` or `unsigned`) and sign all commits on the run branch
  directly from the landing screen before merging or switching, instead of picking `keep`, exiting `implement`, running
  `good-vibes sign`, and landing by hand. Changing commit grouping (`p`) after signing preserves signatures.
- **Harder:** Signing suspends Bubble Tea's alt-screen and raw mode via `tea.Exec` so `gpg` (`pinentry`) or SSH
  passphrase prompts can use the terminal, even when signing is non-interactive. Signing an `unsigned` run also removes
  the run worktree before replaying so `git update-ref` can update the checked-out branch.
- **What we would revisit:** `landSession.canSign()` only checks `implement.commit` mode and checkpoint presence, so
  `opts.Sign` stays non-nil after signing and the TUI must gate on `!m.signed`. We would also revisit whether to allow
  changing grouping on the signing confirmation screen instead of requiring `p` before `s`.

## Alternatives considered

- **Keep signing as a standalone post-run command (`good-vibes sign`):** Rejected because it forces extra CLI round
  trips after `implement` exits and makes it easy to accidentally merge unsigned commits from the landing screen.
- **Run `opts.Sign` in a plain goroutine instead of `tea.Exec`:** Rejected because `git commit-tree -S` can invoke
  interactive `gpg` or `ssh-keygen` passphrase prompts on the TTY, which conflict with Bubble Tea holding raw mode on
  `stdin`.

## Implementation notes

- `opts.Sign` remains non-nil after a successful signing; `landModel` must gate the `Sign every commit` option on
  `!m.signed` rather than `opts.Sign != nil`.
- In the recovery view (`m.problem != nil`), `s` remains bound to `LandStash`, so signing is only offered in the ready
  view.
- `go test` cannot drive `tea.Exec` end-to-end. The TUI tests call `signRequest().Run()` and feed `signDoneMsg` into
  `Update`, so regressions in Bubble Tea's `tea.Exec` callback wiring are not covered by unit tests.
- CLI signing tests check for a `gpgsig` commit header rather than verifying cryptographic trust (no
  `gpg.ssh.allowedSignersFile` is configured), and skip when `ssh-keygen` is missing.
- `docs/concepts/orchestrated-runs.md` and `docs/reference/commands.md` are at or near their line-count budgets
  (`good-vibes docs lint`), leaving little room for future additions without trimming nearby prose.

## Follow-ups

None.

## Docs checked

- docs/concepts/implement-sessions.md — still true: covers single-session `implement` runs, the start screen, and
  harness adapters, leaving landing and commit signing to `docs/concepts/orchestrated-runs.md`.
  (agy@gemini-4-hydrogen-high)
- docs/guides/herdr.md — still true: covers Herdr setup, OSC progress reporting, the panel, and the agent wall without
  describing the landing screen or commit signing. (agy@gemini-4-hydrogen-high)
