# Design: Sign commits on the landing screen

## Context

`internal/cli/land.go` (`landSession`) drives the interactive landing flow after an orchestrated `implement` run
finishes:

```mermaid
flowchart LR
  DONE[run finishes] -->|checkpoint mode| REPLAY[replayForLanding: sign=false]
  DONE -->|unsigned or sign mode| OPEN
  REPLAY --> OPEN[landSession.open]
  OPEN --> TUI[tui.Land]
  TUI -->|p: cycle| CYCLE[landSession.cycle: sign=false]
  CYCLE --> TUI
  TUI -->|merge / switch / keep| END[land or exit]
```

Key constraints in the current code:

- `internal/tui/land.go` (`landModel`) has two views: the ready view (`Merge`, `Switch`, `Keep`, plus `p` for `Cycle`)
  and the recovery view (`Overwrite`, `Stash`, `Switch`, `Recheck`, `Keep`). `s` is bound to `LandStash` in the recovery
  view and unbound in the ready view.
- `landSession.cycle` hardcodes `sign = false` when calling `repo.Replay`.
- `landSession.canCycle()` returns `false` when `implement.commit` is `unsigned` or `sign`, even though
  `run.Checkpoints` still holds the trees needed for `repo.Replay` (the same trees `good-vibes sign <slug>` replays in
  `internal/cli/commit.go`).
- `gitx.Repo.Replay(..., sign=true)` runs `git commit-tree -S`, which may invoke `gpg` or `ssh-keygen` passphrase
  prompts on the TTY. Running that while Bubble Tea holds raw mode on `stdin` conflicts with terminal input unless
  Bubble Tea releases the terminal.

## Approach

Add a `Sign` callback and `Signed` state to `tui.LandOptions`, backed by `landSession.sign` in `internal/cli/land.go`,
and add a signing screen to `internal/tui/land.go` that releases the terminal with `tea.Exec` while replaying signed
commits.

### Module seams and state

```mermaid
sequenceDiagram
  actor User
  participant TUI as tui.landModel
  participant Exec as tea.Exec
  participant CLI as cli.landSession
  participant Git as gitx.Repo

  User->>TUI: press s (ready view)
  TUI-->>User: show signing screen (branch, count, grouping)
  User->>TUI: press enter / s (confirm)
  TUI->>Exec: suspend TUI, release TTY
  Exec->>CLI: opts.Sign(grouping)
  CLI->>CLI: removeWorktreeForReplay + CommitPlans
  CLI->>Git: Replay(branch, base, plans, sign=true)
  Git-->>CLI: head / error
  CLI-->>Exec: count, err
  Exec-->>TUI: signDoneMsg{commits, err}
  alt success
    TUI-->>User: ready view (signed badge + note)
  else error
    TUI-->>User: signing screen (error note, retry or back)
  end
```

### TUI state transitions

```mermaid
stateDiagram-v2
  [*] --> Ready: Signed=false or true
  Ready --> Signing: s / Sign every commit (when Sign != nil and !Signed)
  Signing --> Ready: b / esc (cancel)
  Signing --> Ready: signDoneMsg (err == nil -> Signed=true)
  Signing --> Signing: signDoneMsg (err != nil -> show error)
  Ready --> Ready: p / cycle grouping (preserves Signed)
  Ready --> Recovery: Apply returns LandProblem
  Recovery --> Ready: Recheck clears blockers
  Ready --> [*]: Merge / Switch / Keep
  Recovery --> [*]: Overwrite / Stash / Switch / Keep
```

Details:

- **Header status**: `landModel.View` appends `signed` or `unsigned` to the branch metadata line
  (`branch  ·  N commit(s)  ·  per task  ·  unsigned`).
- **Ready view option**: when `opts.Sign != nil && !m.signed`, `landModel.options()` includes `LandSign`
  (`Sign every commit`, key `s`). In `m.problem != nil` (recovery view), `s` remains bound to `LandStash`.
- **Signing screen**: when `m.signing` is true, `landModel` renders the branch name, commit count, and grouping, and
  offers `Sign every commit` (`enter`/`s`) and `Back` (`b`/`esc`). Confirming sets `m.busy = true` and returns a
  `tea.Exec` command wrapping `opts.Sign(m.grouping)` in a small `tea.ExecCommand` adapter so GPG/SSH prompts have full
  TTY access.
- **Session state (`landSession`)**:
  - `signed bool` starts `true` when `cfg.Implement.Commit == config.CommitSign`, and `false` otherwise.
  - `canSign()` returns `len(s.run.Checkpoints) > 0 && s.cfg.Implement.Commit != config.CommitSign`. This allows signing
    for both `checkpoint` and `unsigned` runs.
  - `sign(grouping string)` calls `removeWorktreeForReplay`, computes `CommitPlans(s.run, grouping)`, runs
    `repo.Replay(s.run.Branch, s.run.Base, plans, true)`, sets `s.signed = true` and `s.run.CommitPer = grouping`, and
    saves the run via `orchestrate.NewStore(s.dir).Save(s.run)`.
  - `cycle(grouping string)` passes `s.signed` to `repo.Replay` instead of `false`, keeping signatures intact if the
    user changes grouping after signing.

Trade-off: running `opts.Sign` via `tea.Exec` instead of a plain goroutine briefly suspends the alt-screen/raw mode
during signing, which is required for interactive `pinentry` or SSH passphrase prompts and is harmless when signing is
non-interactive.

## Verification

- Deferred (`checkpoint`) run opens the landing screen with `unsigned` status and `Sign every commit`; confirming on the
  signing screen calls `Sign`, updates the header to `signed`, and `Merge` lands signed commits.
- `implement.commit = "unsigned"` run opens the landing screen with `Sign` enabled even though `Cycle` is disabled, and
  `sign` removes the run worktree before replaying.
- `implement.commit = "sign"` run opens the landing screen with `signed` status and omits `Sign every commit`.
- Cycling grouping (`p`) after signing replays with `sign = true` and keeps the `signed` status.
- Signing error stays on the signing screen with the error message and allows retrying or returning (`b`/`esc`) to the
  ready view.
- Recovery view (`m.problem != nil`) still routes `s` to `LandStash`.
- Run `go test ./internal/tui/... ./internal/cli/...`, `good-vibes docs lint`, and
  `good-vibes check sign-commits-on-land`.

## Risks

- **Leftover worktree on `unsigned` runs**: `git update-ref` fails if a worktree has `run.Branch` checked out.
  `landSession.sign` calls `removeWorktreeForReplay` before `Replay`, matching `cycle` and `replayRun`.
- **Non-TTY test harnesses**: tests driving `landModel` without a real TTY must exercise `tea.Exec` cleanly; wrapping
  `opts.Sign` in a `tea.ExecCommand` with no-op `SetStdin`/`SetStdout`/`SetStderr` keeps `go test` deterministic.

## TODO

Effort: medium (coordinates across the landing TUI, CLI landSession, and git replay/signing, including Bubble Tea
terminal release via tea.Exec and preserving signed state across grouping changes)

### Phase 1: Add commit signing to the landing flow

- [x] Add `Signed` and `Sign` to `tui.LandOptions` and implement `landSession.sign` (removing any worktree before replay
      and preserving `s.signed` in `landSession.cycle`) in `internal/cli/land.go`, with tests in
      `internal/cli/land_test.go`.
- [x] Add the `signed`/`unsigned` status indicator, `LandSign` option (`s` in ready view), and signing
      confirmation/execution screen using `tea.Exec` in `internal/tui/land.go`, with tests in
      `internal/tui/land_test.go` covering signing, cancellation, errors, and recovery-view `s` isolation.
- [x] Docs: update `docs/concepts/orchestrated-runs.md` (`The landing screen` section) to document the sign option and
      commit status indicator.

## Reviews

- [x] Final review: agy@gemini-4-hydrogen-high
