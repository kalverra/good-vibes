# Design: Ship a finished run in one step, synced with its base

## Context

**Landing.** `FinalConfig.Land` (`ask | merge | checkout | pr | none`) is copied into `RunSettings.Land` at run start and
resolved by `PolicyFor`. `runImplement` calls `cli.applyLand` once, after `orchestrate.Start` and `printRunReport`.
`applyLand` replays a checkpoint run with `replayForLanding` (unsigned), then switches on the mode. `landSession` holds
the landing screen's state and its `sign`, `openPR`, `cycle`, and merge actions. `gitx.Repo.MergeBranch` tries
`--ff-only`, then a merge commit, and aborts on conflict.

**Signing.** `gitx.Repo.Replay` writes each commit with `git commit-tree <tree> -p <parent> [-S]`. `implement.commit =
"sign"` signs during the run without releasing a terminal. The landing screen signs inside `tea.Exec` so pinentry can
read the keyboard. Nothing checks a signing key before it is needed.

**PRs.** `publish.Provider` has `EnsureReady` (`gh` on `PATH` and `gh auth status`), `FindPR`, `CreatePR`, and
`UpdatePR`. `publish.Publish` pushes with `--force-with-lease`. `ResolveBaseLocal` picks the base: explicit, then
`run.BaseBranch`, then the `depends_on` ancestor, then `publish.base`, then the remote default. Auth is checked only
inside `Publish`.

**Base.** `runner.setup` records `Run.Base` (the head commit) and `Run.BaseBranch`, and cuts the worktree there. After
that, `Base` is only a diff anchor (final verify `changedSince`, review `DiffSince`, close prep) and the replay parent.
Nothing compares the branch with the base branch's moving tip.

**Checkpoints.** `Worktree.Snapshot` stores each checkpoint as a commit on a hidden ref with its full **tree**.
`CommitPlans` and `Materialize` replay those trees onto `Run.Base`. A tree is a full snapshot on the old base, so
replaying it onto a newer parent would revert the base's changes.

**Integration.** `landGroup` merges lanes with `gitx.MergeTrees` (`git merge-tree --write-tree`), writes a conflicted
tree into the run worktree with `ResetToTree`, and records `Group.Problem`. `integrateGroup` runs `runRounds` with the
integration prompt, verify scoped to `changedSince(Group.Base)`, and review per cadence, then saves an `integrate-<group>`
checkpoint. `IntegrationProblem` and `runRounds` are generic. `GroupState`, the prompt's group fields, labels, and the
diff scope are lane-specific.

**Final gate order** in `runner.complete`: `beginFinalGate` saves `Gate{Stage: sync}`, then `selectFinalRoles`,
`finalGate` (sync, verify, fixes, reviewers, approve), `writeCloseout`, `writeRunSummary`, `autoClose`, and `finish`.
Resume re-enters on `GateState.Stage`.

**Pre-checks.** `implement.RunPreChecks` runs shell commands from `implement.pre_checks` before the claim and worktree.
It has no slot for a built-in check.

```mermaid
flowchart LR
  SETUP[setup: Base = HEAD] --> PH[phases: checkpoints on Base]
  PH --> FG[final gate: diff since Base]
  FG --> CL[close-out, summary, auto-close, finish]
  CL --> REP[printRunReport]
  REP --> AL[applyLand: one mode]
  AL -->|conflict| ABORT[merge --abort]
```

## Approach

### Ship recipe

`implement.final.ship` replaces `implement.final.land`. It is an ordered list of steps:

```toml
[implement.final]
ship = ["sign", "pr"]       # team project
# ship = ["sign", "merge"]  # personal project
# ship = ["ask"]            # default: the landing screen
# ship = []                 # keep the branch
```

| Step | Does |
|---|---|
| `ask` | Opens the landing screen. Must be the only step. |
| `sign` | Replays the branch signed. Must come first. |
| `merge` | Fast-forwards the base branch in the main checkout to the run branch. |
| `checkout` | Switches the main checkout to the run branch. |
| `push` | Pushes the base branch after `merge`. Only valid after `merge`. |
| `pr` | Pushes the run branch and opens or updates its PR. |

Validation allows at most one of `merge`, `checkout`, and `pr`, and rejects `land` with a message naming `ship`.
`RunSettings.Land` becomes `RunSettings.Ship []string`. A saved run with only `land` reads as `[land]`, and `none`
reads as `[]`, so resuming an old run keeps its behavior.

`cli.applyLand` becomes `cli.ship`. It runs the steps in order through the existing `landSession` actions. Any step that
needs a person, such as a dirty tree in the main checkout, a failed signature, or a push rejection, opens the landing
screen at that point with the remaining steps preselected. Without a terminal it stops, keeps the branch, and prints the
command that finishes the recipe. A stopped run never ships, as today.

```mermaid
sequenceDiagram
  participant CLI as cli.ship
  participant OR as orchestrate
  participant LS as landSession
  CLI->>OR: Resync(run) if the base moved
  OR-->>CLI: run Done on the new base, or stopped
  CLI->>LS: sign (terminal attached)
  CLI->>LS: merge (fast-forward) or pr
  alt a step blocks
    LS-->>CLI: problem
    CLI->>LS: open landing screen at that step
  end
  CLI->>CLI: print the run report with the ship section
```

Signing runs after the run's dashboard has exited, so the terminal is free for pinentry without `tea.Exec`.

### Recipe pre-checks

`implement.PreCheckOptions` gains `Builtin []BuiltinCheck{Name, Remedy, Run func(ctx) error}`, run after the config
checks and reported in the same failure list. `orchestrate` adds checks from the resolved recipe:

| Step | Check | Remedy |
|---|---|---|
| `sign`, or `implement.commit = "sign"` | sign a probe: `git commit-tree -S` on the empty tree, with a timeout | set `user.signingkey` and `gpg.format`, or load the key into the agent |
| `pr` | `Provider.EnsureReady`, a remote exists, `ResolveBaseLocal` finds a base | `gh auth login`, add a remote, set `publish.base` |
| `merge`, `push` | `BaseBranch` exists; for `push`, its upstream exists | check out the base branch, set an upstream |

The signing probe writes one dangling commit object and no ref. On a terminal it may prompt once; with GPG that also
warms the agent cache for the end of the run.

### Base sync before the final gate

A new first gate stage, `sync`, runs before `verify`. `beginFinalGate` saves `Gate{Stage: sync}`, and resume re-enters
it.

The **sync target** is the base branch's tip. For a recipe with `pr`, `gitx.Fetch(remote, base)` runs first and the
remote-tracking ref is the target. A failed fetch warns and uses the local ref. Otherwise the target is the local
`BaseBranch`.

```mermaid
flowchart TD
  S[stage sync] --> T{target is Run.Base or<br/>an ancestor of it?}
  T -->|yes| V[stage verify]
  T -->|no| M["MergeTrees(Run.Base, target, worktree tree)<br/>zdiff3 markers"]
  M -->|clean| RB[rebase checkpoints onto target]
  RB --> W[ResetToTree result, Run.Base = target, save Run.Sync]
  W --> V
  M -->|conflict| C[ResetToTree conflicted tree,<br/>Run.Sync.Problem = conflicts]
  C --> I[integration round: worker, verify]
  I -->|resolved| CP[rebase checkpoints, save sync checkpoint,<br/>Run.Base = target]
  CP --> V
  I -->|budget spent| STOP[stop: resume continues the integration]
```

`MergeTrees` passes `-c merge.conflictStyle=zdiff3`, so conflict markers carry the common ancestor's text. Lane
landings get the same markers.

**Rebasing checkpoints.** `Store.RebaseCheckpoints(old, target)` merges each checkpoint tree with
`MergeTrees(old, target, cpTree)` in order and writes new hidden refs. The first checkpoint whose merge conflicts, and
every one after it, fold into the `sync` checkpoint that the integration round saves. The ones before it keep their own
commits. `Run.Sync{From, To, At, Folded, Problem, Resolved []string}` records the outcome. A rebase conflict whose run
tree merged cleanly folds without a worker turn, because the head tree already carries the right result. A real-commit
run then rematerializes the branch from the rebased checkpoints, as `materialize` already does.

**The integration round.** `integrateGroup`'s lane-free core moves into `integrateTree(scope)`. The scope carries the
label, the diff base for `changedSince`, the budgets, and the prompt context. Lane landings and base sync both call it.
The integration prompt gets an optional sync block: base branch, old and new tips, the conflicted files, and the line
"keep both sides' intent; the base's changes are already reviewed." Review is skipped there, because the final reviewers
run next and see the whole diff since the new base. Their verify summary names the sync and the files it resolved.

**Why no `rerere`.** `rerere` records resolutions from working-tree merges, and this flow merges trees with
`merge-tree`. Using the last sync tip as the merge base gives the same property: the resolved tree is already "ours" in
the next merge, so a re-sync only sees the base's new changes.

### Conflict forecast

After each checkpoint, the runner runs `MergeTrees(Run.Base, baseTip, checkpoint tree)` with `--name-only`. It touches
no tree and reads only the local ref. The result is saved as `Run.Forecast{BaseTip, Conflicts []string, At}`. Views read
the saved value and never run git:

```mermaid
flowchart LR
  CP[checkpoint saved] --> FC[forecast: merge-tree name-only] --> ST[Run.Forecast]
  ST --> RV[runview.View] --> FEED[feed.Run]
  RV --> WATCH[watch Render]
  FEED --> PANEL[herdr panel run card]
  RV --> STATUS[status text]
```

The text reads `⚠ conflicts with main in 2 files: a.go, b.go`, in the warning tone. A clean forecast says nothing.

### Re-sync at ship time

When `cli.ship` starts, the base may have moved since the gate synced. `orchestrate.Resync(ctx, run)` handles that as a
resumable run stage, `Gate.Stage = resync`:

1. Set the run back to running, recreate the worktree from `run.Branch` with `EnsureWorktree`.
2. Run the same sync. A clean sync rebases; a conflict runs one integration round.
3. Run final verify (no review) on the synced tree.
4. Materialize, remove the worktree, and mark the run done again.

When verify fails or the budget runs out, the run stops, nothing ships, and resume continues the stage. A `merge` step
after a resync is a fast-forward. If the base moved again in the meantime, `ship` resyncs once more, then falls back to
the landing screen.

### Ship summary

`orchestrate.BuildReport` gains a ship section: sync (`main a1b2c3 → d4e5f6`, files resolved), commit count and
signature state, and the result (merged hash, pushed, or PR URL). `printRunReport` moves after `ship`, so the run ends
with one card. `summary.md` gets the same lines: the run writes the sync and the planned recipe with the rest of the
summary, and `ship` rewrites the run-folder copy with the result. The change-folder copy keeps the pre-ship lines,
because it is already folded into the branch.

### Rejected options

- **Merge the base into the branch.** One merge commit per run, and `land-batch` wants linear history.
- **Run `git rebase` in the worktree.** It replays commits, but checkpoints are trees on hidden refs, and a rebase stops
  mid-way in a state the resume plan cannot read. Tree merges are atomic and already proven in lane landings.
- **Sync after every phase.** Each sync can cost a worker turn. The forecast warns early, and one sync before the gate
  catches drift where it matters.
- **Skip verify on a clean re-sync.** A clean textual merge can still break a build. Verify is code and cheap next to a
  broken `main`.

## Verification

- `make check` (unit tests, lint, docs lint).
- Config: valid and invalid recipes (two landing steps, `push` without `merge`, `ask` with others, `sign` not first,
  the old `land` key), and an old saved run with `land = "pr"` resolving to `["pr"]`.
- Pre-checks: a repo with an SSH signing key passes the probe; one with a bogus `user.signingkey` fails with the
  remedy; a fake provider whose `EnsureReady` fails stops `pr` recipes before the worktree exists.
- `gitx`: `MergeTrees` conflict output contains the `|||||||` zdiff3 marker; `Fetch` against a local bare remote.
- Sync, in `run_test.go` with `newRunProject`:
  - base unchanged: no sync record, no extra checkpoint;
  - base moved, clean: checkpoints rebased, `Run.Base` moved, final verify diff excludes the base's changes, the
    replayed branch fast-forwards onto `main`, and history has no merge commit;
  - base moved, conflicting: the integration round gets the sync block, a `sync` checkpoint folds the conflicting
    checkpoints, the final reviewers' summary names the resolved files;
  - crash in stage `sync` and mid-integration: resume continues without re-running finished work;
  - a second sync after a resolved one does not re-conflict on the same hunk.
- Forecast: a checkpoint after the base gains a conflicting commit saves the files, and status, watch, feed, and the
  panel test show them.
- Resync at ship: base moves after the run finishes; `ship` with `["merge"]` resyncs, verifies, and fast-forwards; a
  verify failure leaves `main` untouched and the run resumable.
- Ship: `["sign", "merge"]` and `["sign", "pr"]` with the fake provider end with signed history and one report; a
  dirty main checkout opens the landing screen at `merge`; no terminal prints the finishing command.
- End to end in this repo: run two small changes that touch the same file, land the first, and let the second ship with
  `["sign", "merge"]`. Confirm the forecast warned, the gate synced and resolved through an integration round, and
  `main` is linear and signed.

## Risks

- **Rebasing checkpoints loses or reverts work.** Every rebased tree comes from a three-way merge, never a replay of
  an old tree. Tests compare the final rebased tree with a plain `merge-tree` of the run head. The old refs stay until
  the run is closed, so a bad sync can be inspected.
- **Folded checkpoints change commit grouping.** A conflicting sync folds later tasks into one commit. `Run.Sync.Folded`
  records it and the report says so.
- **A resolution breaks behavior that verify misses.** The final reviewers see the resolution with the rest of the
  diff. A ship-time resync gets verify but no review; the report names the files it resolved.
- **Fetch or push needs the network mid-run.** A failed fetch falls back to the local ref with a warning. Push failures
  open the landing screen and keep the branch.
- **The signing probe prompts at an awkward time.** It runs once at start, when the person is present. Without a
  terminal, a probe that needs a passphrase fails with the remedy instead of hanging, guarded by the timeout.
- **Old saved runs.** `land` maps to a recipe on read, and a run without `Gate.Stage = sync` resumes past it.

## TODO

### Phase 1: Ship recipe and its pre-checks

Complexity: high (replaces the landing entry point across config, run settings, landSession, and resume of old runs)
Risk: high (touches the main checkout, signing, and the remote; terminal and network paths are only partly tested)

- [x] Replace `implement.final.land` with `implement.final.ship`: validate the step order, read a saved `land` as a
      recipe, and run the steps in order in `cli.ship` through `landSession`, opening the landing screen at a blocking
      step and printing the finishing command without a terminal. Update `docs/reference/config.md` and the landing
      section of `docs/concepts/orchestrated-runs.md`, add **Ship recipe** to `GLOSSARY.md`, and amend the Overview
      diagram in `ARCHITECTURE.md` so land and publish read as one ship step.
- [x] Add `BuiltinCheck` to `implement.PreCheckOptions` and the recipe checks: the signing probe, provider readiness
      with remote and base, and the base branch and upstream for `merge` and `push`. Document them in the readiness
      checks section of `docs/concepts/orchestrated-runs.md`.

### Phase 2: Base sync before the final gate

Complexity: high (checkpoint trees, run base, integration rounds, and gate resume must stay consistent under git state changes)
Risk: high (rewrites hidden refs and the run branch; a subtle merge mistake could drop work)

- [x] Add the `sync` gate stage with the clean path: `gitx.Fetch`, zdiff3 markers in `MergeTrees`,
      `Store.RebaseCheckpoints`, `Run.Sync`, and the moved `Run.Base`; update `docs/reference/run-state.md`.
- [x] Extract `integrateTree(scope)` from `integrateGroup`, add the prompt's sync block, and route a sync conflict
      through it with the fold into a `sync` checkpoint and the resolved files in the final verify summary. Amend the
      **Integration** term in `GLOSSARY.md` to cover base sync, add **Base sync**, and amend the Git and worktree
      safety section of `ARCHITECTURE.md`. Update the final gate and integration sections of
      `docs/concepts/orchestrated-runs.md`.

### Phase 3: Conflict forecast

Complexity: medium (one saved field threaded through runview, feed, watch, status, and the panel)
Risk: medium (views are covered by snapshot and panel tests; the forecast never changes a run)

- [x] Save `Run.Forecast` after each checkpoint with a name-only `MergeTrees` and show it in `status`, `watch`, the
      feed, and the Herdr panel's run card in the warning tone. Add **Conflict forecast** to `GLOSSARY.md` and update
      `docs/guides/herdr.md` and `docs/reference/run-state.md`.

### Phase 4: Re-sync at ship time and the ship summary

Complexity: high (reopens a finished run as a resumable stage and coordinates it with the ship steps)
Risk: high (decides what lands on main after the last review; covered by integration tests over real repos)

- [x] Add `orchestrate.Resync` as the `resync` gate stage (worktree from the branch, sync, integration round, final
      verify, materialize) and call it from `cli.ship` when the base moved, retrying once before falling back to the
      landing screen.
- [x] Add the ship section to `BuildReport` and `summary.md`, and print the run report once, after `ship`. Update the
      run summary section of `docs/concepts/orchestrated-runs.md`.

## Reviews

- [x] Final review: claude@claude-opus-5-5
