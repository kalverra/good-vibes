# Design: Try good-vibes without committing anything

## Key decisions

**Approach:** Keep the trial folder under `.good-vibes/trial/`, redirect `ChangesDir` and `DecisionsDir` there in trial
mode, keep a run's own copy in its worktree, and strip only private paths when replaying the branch. Putting it under
`.git/` would break agent sandboxes, and pointing `change.dir` at it would lose ticks on a reset.

**Touches:** The path methods in `internal/config`, `orchestrate`, `gitx` tree replay, `closing`, `cli` (`trial`,
`propose`, `status`, `done`, `pr-body`), and the skills. The tracked layout and runs with trial off must behave exactly
as today.

**Done when:** With trial on, a full run lands code only, `git status` in the main checkout stays clean, and `promote`
moves the change and its ADR into the tracked layout so `check` passes.

## Context

Two config methods decide where the flow's files live, and nearly every reader goes through them:

- `config.Config.ChangesDir(projectDir)` joins the project dir and `change.dir`. Its callers are `cli` (the change
  store, `prbody`, `publish`, `land`, `init`), `check`, `closing`, `implement/depends.go`, `feed`, `runview`, and
  `orchestrate` (run start, resume, resync).
- `config.Config.DecisionsDir(projectDir)` joins `docs.root` and the decision type's folder. Its callers are `closing`,
  `check`, `cli` (`done`, `check`, `prbody`, `docs for`, `change_cmds`), `implement/depends.go`, `feed`, and
  `orchestrate.snapshotRunMetadata`.

Some sites join `cfg.Change.Dir` by hand onto a worktree dir (`orchestrate/run.go`, `progress.go`, `resync.go`,
`group.go`, `integrate.go`). Two call `ChangesDir` with a worktree dir and mean the run's own copy: `orchestrate/run.go`
(`runChange`) and `runview.go` (`inRun`). `closing.Tree` calls both methods on `tree.Dir`, which is the main checkout
for `done` and the run worktree for auto-close.

A run's change folder travels inside git trees, not beside them:

```mermaid
flowchart LR
  MAIN["main checkout<br/>changes/slug (maybe untracked)"] -->|copyTree at run start| WT["run worktree<br/>.good-vibes/worktrees/slug<br/>changes/slug"]
  WT -->|"StageAll + write-tree<br/>(change folder included)"| CP["checkpoint trees<br/>refs/good-vibes/slug/*"]
  CP -->|"read-tree --reset<br/>(turn guard, close rollback, lane landing)"| WT
  CP -->|"group base snapshot"| LANE[lane worktrees]
  CP -->|"gitx.Replay: commit-tree per plan"| BR["branch slug<br/>code + changes/slug or ADR"]
  BR -->|commit --merge / PR| MAIN
```

Resets, lane bases, and close rollback all restore the change folder from checkpoint trees. So the run's copy must stay
inside the worktree tree. Moving it out would break those, and it would lose ticks on a reset. The one place a tree
becomes a commit someone else sees is `gitx.Repo.Replay`. `orchestrate.Materialize` calls it from the runner
(real-commit modes), from `Store.Materialize` (`commit`), and from `ship`.

Constraints:

- **Config layers.** `config.Load` reads `good-vibes.local.toml` from the project dir it loads. A run worktree has no
  copy of that file, so commands an agent runs inside the worktree never see the main checkout's local settings.
- **Ignore rules.** `StageAll` keeps `.good-vibes/` out of snapshots whether git ignores it or not. Without `init`,
  nothing ignores `.good-vibes/` or `good-vibes.local.toml`, so both show in `git status` today.
- **Agent sandboxes.** Agents write proposals, designs, and close-outs by hand. Codex's workspace-write sandbox keeps
  `.git/` read-only, and Claude Code asks before it writes there.
- **Commit trailers.** `orchestrate.formatTrailers` writes an `ADR: <path>` trailer from `Run.ADRPath`.
- **Session prompt.** `implement/prompt.go` hard-codes `changes/<slug>/` in the session prompt, and the embedded skills
  name `changes/<slug>/` too.
- **Sibling change.** `adr-area-folders` replaces `DecisionsDir` path building with one resolver, `docs.DecisionsFor`,
  that is still rooted at `config.DecisionsDir`.

## Approach

### Where the trial folder lives

The trial folder is `<project>/.good-vibes/trial/`, with `changes/` and `decisions/` inside it. `trial on` hides it by
adding `/.good-vibes/` and `/good-vibes.local.toml` to the repo's private ignore file,
`$(git rev-parse --git-common-dir)/info/exclude`. It adds each entry only when `git check-ignore` says the path is not
ignored yet, and prefixes the project's path inside the repo. Git never shares that file, so this is not a `.gitignore`
edit, and every worktree of the repo reads it.

```mermaid
flowchart TD
  subgraph repo[project checkout]
    LOCAL["good-vibes.local.toml<br/>[trial] enabled = true"]:::new
    subgraph gv[".good-vibes/ (excluded)"]
      TRIAL["trial/changes/slug/<br/>trial/decisions/slug.md"]:::new
      RUNS["runs/id/"]
      WTS["worktrees/slug/ (run worktree)"]
    end
  end
  EXCL["git-common-dir/info/exclude<br/>/.good-vibes/<br/>/good-vibes.local.toml"]:::new -.->|hides| gv
  EXCL -.->|hides| LOCAL
  classDef new stroke-width:3px
```

Rejected options:

- **Under the git common dir** (`.git/good-vibes/trial/`). Git can never see it, and it survives `git clean -fdx`. But
  agents must write proposals and close-outs there, and agent sandboxes guard `.git/`. Runs also do not need it, because
  worktrees never read the trial folder (see below).
- **A self-ignoring `.good-vibes/.gitignore`.** That hides `.good-vibes/` but not `good-vibes.local.toml`, so it needs
  `info/exclude` anyway. One mechanism is simpler.
- **Pointing `change.dir` at the trial folder.** A run worktree would then put its copy under `.good-vibes/`, which
  `StageAll` keeps out of checkpoints, and resets would lose ticks.

### The switch

The switch is a new key, `trial.enabled` (bool, default `false`), in the existing local layer. `config.Load` rejects it
from any other layer, because a trial belongs to one person and one checkout. A project file that sets it is an error
naming `good-vibes trial on`. Because only the main checkout has `good-vibes.local.toml`, commands run inside a run
worktree never see trial mode. They use the in-tree `changes/` copy, which is the truth during a run.

When the key is on, `Load` sets `Config.Trial.Root` to `<absDir>/.good-vibes/trial`. That is the project dir the config
was loaded from. Two methods change, and one is added:

```go
// TrialConfig is the trial switch. Root is set by Load, not by a file.
type TrialConfig struct {
    Enabled bool   `toml:"enabled"`
    Root    string `toml:"-"` // absolute; "" when off
}

// ChangesDir is the main copy of the change folder: the trial folder's
// changes/ in trial mode, else <dir>/<change.dir>. In trial mode the dir
// argument is ignored, so a caller holding a worktree still reaches the
// project's trial folder.
func (c Config) ChangesDir(projectDir string) string

// DecisionsDir is where done writes ADRs: the trial folder's decisions/ in
// trial mode. ok is false with no decision doc type, in both modes.
func (c Config) DecisionsDir(projectDir string) (string, bool)

// TreeChangesDir is a checkout's own change folder, <dir>/<change.dir>, never
// redirected. A run worktree keeps its copy here.
func (c Config) TreeChangesDir(treeDir string) string
```

`ChangesDir(worktree)` returns the project's trial folder in trial mode. So every site that means "the run's copy" moves
to `TreeChangesDir`: `orchestrate/run.go` (`runChange`), `runview.go` (`inRun`), `cli/init.go` (`keepDir`), and
`closing` when `Tree.Worktree` is set. The hand-joined `cfg.Change.Dir` sites already mean the in-tree copy and stay as
they are.

Display paths use the project dir, so in the main checkout a trial path prints as `.good-vibes/trial/changes/<slug>`.

### Commands

```mermaid
stateDiagram-v2
  [*] --> off
  off --> on: trial on (adds exclude entries, sets enabled = true, makes the folder)
  on --> off: trial off (sets enabled = false, keeps the folder)
  on --> off: trial promote (moves changes and ADRs into the tracked layout)
  on --> on: propose, accept, design, implement, done
```

- `good-vibes trial` prints whether trial mode is on and the trial folder path.
- `good-vibes trial on` refuses outside a git repo. It refuses when `good-vibes.local.toml` is tracked, and when the
  tracked change folder holds active changes, which would drop out of `status`. Then it adds the exclude entries, writes
  `enabled = true` with `config.SetUserKey`'s TOML writer, and creates the folder.
- `good-vibes trial off` refuses while a trial change has an unfinished run. It writes `enabled = false` and prints the
  folder path, which it keeps. Deleting the folder is the person's choice, and the guide shows the `rm -rf` line.
- `good-vibes trial promote` is covered below.
- `status` prints `trial mode: changes and ADRs in .good-vibes/trial (not tracked)` above the change list, and the
  status feed gains `trial: {dir}`. The panel and `watch` read the feed and need nothing more.

`propose`, `accept`, `design`, `check`, `status`, `done`, and `pr-body` follow the redirect with no code of their own.
The session prompt in `implement/prompt.go` names the change's real folder (`change.Dir`) instead of a hard-coded
`changes/<slug>`. The five `gv-*` skill templates say the folder is `.good-vibes/trial/changes/<slug>/` when `status`
reports trial mode.

### Runs: keep the copy in the tree, strip it at replay, write it back

A trial run changes nothing inside the worktree. It adds three things at the edges.

```mermaid
sequenceDiagram
  participant H as trial folder
  participant R as runner
  participant W as run worktree
  participant G as gitx
  R->>W: copy H/changes/slug to W/changes/slug (start)
  R->>R: Run.Private = ["changes/slug"]
  loop every run-lane checkpoint
    R->>G: Snapshot (tree includes changes/slug)
    R->>H: write back changes/slug from the checkpoint tree
  end
  R->>H: auto-close writes ADR to H/decisions/slug.md
  R->>W: auto-close removes W/changes/slug, close checkpoint
  R->>H: write back: folder gone from tree, so remove H/changes/slug
  R->>G: Replay(plans with Private paths stripped)
  G-->>R: branch holds code and docs only
```

**1. Private paths on the run record.** At run start, a trial run saves `Run.Private = ["<change.dir>/<slug>"]` in
`state.json`. Resume, `commit`, `ship`, and `publish` read the rule from the record, not from config. A run started
before trial mode, or with trial mode off, has none and behaves exactly as today.

**2. Replay strips private paths.** `orchestrate.Materialize` passes `run.Private` to replay. A new
`gitx.Repo.TreeWithout(tree, paths)` rewrites a tree without those paths. It uses a temporary `GIT_INDEX_FILE` with
`read-tree`, `rm --cached -r --ignore-unmatch`, and `write-tree`, so it touches no checkout or real index. A plan whose
stripped tree equals its parent's tree is skipped: a `Docs: none` tick, a handoff, and the close checkpoint change only
private paths. `Materialized.Commits` counts what was written. `formatTrailers` drops the `ADR:` trailer when
`run.Private` is set. Hidden checkpoint refs keep the full trees, so resets, lanes, and resume do not change.

```mermaid
flowchart LR
  CP["checkpoint tree<br/>code + changes/slug"] --> TW["TreeWithout(tree, Private)"]:::new
  TW --> SAME{"same tree as parent?"}:::new
  SAME -->|yes| SKIP[skip plan]:::new
  SAME -->|no| CT[commit-tree] --> BR[branch]
  classDef new stroke-width:3px
```

**3. Write-back.** After the run lane records any checkpoint (task, phase fix, handoff, landing, integration, sync,
final, close, or summary), the runner mirrors `changes/<slug>` from that checkpoint's tree into the trial folder. It
writes files that differ and removes files the tree lacks. When the tree has no folder, after a close, it removes the
trial copy. Before it overwrites or removes a trial file that matches neither the run's start copy (`ChangeCopy`) nor
the previous checkpoint's blob, it moves that file to `.good-vibes/runs/<id>/main-backup/` and warns, which is the
landing rule. Group lane checkpoints do not write back, because their work reaches the run lane when it lands.

Writing back at every checkpoint, not at landing, means no way of removing the worktree can lose the prose. That covers
`commit`, real-commit finish, `ship`, `done` cleanup, and a person running `git worktree remove`. The trial copy is a
read-only mirror while the run is unfinished, and `design`, `done`, and `implement` already refuse to edit the main copy
then.

`ChangeCopy` keys become the trial folder's project-relative paths (`.good-vibes/trial/changes/<slug>/...`). Landing
compares only paths the branch touches, and those are never under `.good-vibes/`, so landing's main-tree protection
finds nothing to do in a trial.

**Auto-close.** `closing.Tree` reads changes from `TreeChangesDir(tree.Dir)` when `Worktree` is set, and writes the ADR
to `DecisionsDir`, which is the project's trial folder in trial mode. The ADR is not in the worktree, so no checkpoint
carries it and the docs index refresh sees no new doc. `Plan.Apply` already resets the worktree when the close
checkpoint fails. It now also removes the ADR it wrote when that path is outside `tree.Dir`. `Result.ADRPath`,
`Run.ADRPath`, and the close state keep a path relative to the project dir, `.good-vibes/trial/decisions/<slug>.md`.

```mermaid
flowchart TD
  AC[auto-close in worktree] --> PREP["closing.Prepare<br/>changes: TreeChangesDir(worktree)<br/>ADR: DecisionsDir = trial/decisions"]
  PREP --> APPLY["Apply: write ADR to trial folder,<br/>remove worktree changes/slug"]
  APPLY --> REC{close checkpoint ok?}
  REC -->|yes| WB[write-back removes trial changes/slug]
  REC -->|no| RB["reset worktree (today)<br/>+ remove trial ADR (new)"]:::new
  classDef new stroke-width:3px
```

**PR body and publish.** `cli.recordLayout` marks a trial layout private. `change.RenderPRBody` keeps the proposal's
text but drops the proposal, design, and ADR links, because they point at files no forge has. Publish pushes the
stripped branch.

### Promote

`good-vibes trial promote` turns a trial into the tracked layout:

1. It refuses while any trial change has an unfinished run.
2. It plans every move first: each `trial/changes/<slug>` to `TreeChangesDir(project)/<slug>`, and each trial ADR to the
   tracked decisions folder. With `adr-area-folders` landed, the destination is
   `docs.Decisions.Place(slug, area, replaced)`. If any destination exists with different bytes, it refuses and names
   each clash.
3. It copies each file, checks the copy's bytes, and then removes the source. A crash leaves a slug in both places, and
   rerunning `promote` sees that each destination already matches its source byte for byte, so it finishes the move.
4. It writes `enabled = false` and refreshes the docs indexes that exist, using the same refresh close uses.
5. It prints the moved paths and leaves them uncommitted, because the binary commits only what a run owns.

The `info/exclude` entries stay. They keep run state and local config out of `git status`, and `init` adds the same
entries to `.gitignore`.

### Limits, stated in the guide

- Trial ADRs are outside `docs.root`, so lint, `docs index`, and `docs for` do not see them until `promote`.
- In trial mode, `depends_on` and `replaces` resolve against trial ADRs only.
- `git clean -fdx` deletes `.good-vibes/`, which now includes the trial folder.

## Verification

- `go test ./...`, `golangci-lint run`, and `good-vibes docs lint` pass.
- **Config.** `trial.enabled` loads from the local layer. From the project, user, env, or flag layer it is an error.
  With trial on, `ChangesDir` and `DecisionsDir` return the trial folder for any dir argument, and `TreeChangesDir` does
  not. With trial off, all three match today.
- **Switch.** In a scratch repo with no `init`: `trial on`, then `git status --porcelain` is empty. `info/exclude` gains
  only the missing entries. A second `trial on` adds nothing. `trial on` refuses with a tracked `good-vibes.local.toml`
  and with an active tracked change. `trial off` keeps the folder.
- **Session flow.** With trial on: `propose`, `accept`, `design`, `check <slug>`, `status`, and `done` all work. The ADR
  lands in `.good-vibes/trial/decisions/`, `git status --porcelain` stays empty, and `status` prints the trial line. The
  session prompt names `.good-vibes/trial/changes/<slug>/`.
- **Replay.** A `gitx` test strips a path from a tree without touching the index or a checkout. A `Materialize` test
  with `Private` set writes no commit that holds `changes/<slug>`, skips private-only plans, and drops the `ADR:`
  trailer. A test without `Private` is unchanged.
- **Full run.** With a fake harness, trial on, and a two-phase design: the run ticks tasks in the worktree, the trial
  copy mirrors each checkpoint, auto-close writes the trial ADR and removes the trial change folder, `commit --merge`
  lands code only, and `git status --porcelain` in the main checkout is empty. Run it with
  `implement.commit = "unsigned"`, and with `--teams 2` on a parallel group.
- **Resume and failure.** Stop a trial run mid-phase and resume it: the worktree copy and the trial copy agree. Force
  the close checkpoint to fail: the worktree resets, the trial ADR is removed, and the trial change folder is back.
- **Write-back conflict.** Edit a trial file by hand mid-run: the next checkpoint backs it up to `main-backup/` and
  warns.
- **Promote.** After a closed trial change and an open one: `promote` moves both into `changes/` and the decisions
  folder, turns trial off, and `check` passes. A destination clash refuses before anything moves. A simulated crash
  after one copy finishes on rerun.
- **PR body.** `pr-body <slug>` in trial mode renders text with no proposal, design, or ADR links.

## Risks

- **A missed main-copy site.** A caller that passes a worktree to `ChangesDir` now gets the trial folder instead of the
  run's copy. It reads stale ticks or writes the wrong copy. The design lists every current caller, and the full-run
  test with `--teams 2` exercises run start, landing, resync, status, and close. An `rg 'ChangesDir\('` review in phase
  1 is part of the task.
- **Prose lost on close.** Write-back removes the trial change folder after the close checkpoint. A bug that removes it
  without writing the ADR would lose the change. The ADR is written before the checkpoint and removed only on rollback,
  and the close-failure test covers that order. Removed files go to `main-backup/` when they differ from what the run
  last wrote.
- **Private paths leaking into commits.** If `Run.Private` is missing, the branch carries `changes/<slug>` into a real
  PR, and teammates see it. The full-run test asserts the branch tree, and `Private` is saved at run start before any
  checkpoint.
- **Hidden from search.** `info/exclude` makes `rg` and editor search skip `.good-vibes/trial/`. Agents find the folder
  from the paths `propose`, `status`, and the session prompt print, and the skills name it.
- **`git clean -fdx`.** It deletes the trial folder along with run state. The guide says so, and `promote` is the way to
  keep a trial.
- **Sibling `adr-area-folders`.** Both changes touch how the decisions root is found. This design redirects only the
  root, inside `config.DecisionsDir`. `adr-area-folders` keeps `docs.DecisionsFor` as the one constructor and builds it
  from that root, so a trial gets the resolver for free. Whichever lands second must route through the other's seam. If
  trial mode lands second, `closing`, the ADR rollback, and `promote` call `docs.Decisions.Place` and `Find` instead of
  building `<root>/<slug>.md`. If `adr-area-folders` lands second, its resolver must take the root from `DecisionsDir`
  and never rebuild it from `docs.root`. A `depends_on: [adr-area-folders]` makes the order fixed, and `promote` places
  ADRs by area from the start.
- **Sibling `first-change-tutorial`.** It documents the command names and folder path from this design. Renaming either
  later breaks its `sh` fence checks, which is the alarm.

## TODO

### Phase 1: Trial switch and trial folder

Complexity: medium (adds a seam in config that a dozen callers across cli, check, closing, feed, runview, and
orchestrate rely on, and must split main-copy from in-tree sites without missing one)

Risk: medium (a missed site reads the wrong change copy; config, check, and done tests plus a scratch-repo session-flow
test catch most misses, and trial is off by default)

- [ ] Add `trial.enabled` to the defaults and the config allow-list. Accept it only from the local layer. Set
      `Config.Trial.Root` in `Load`. Redirect `ChangesDir` and `DecisionsDir` in trial mode, add `TreeChangesDir`, and
      move the in-tree sites to it (`orchestrate/run.go` `runChange`, `runview` `inRun`, `cli/init.go`, and `closing`
      when `Tree.Worktree` is set). Include config and `closing` tests for both modes. Document the key in
      `docs/reference/config.md`.
- [ ] Add `good-vibes trial`, `trial on`, and `trial off`, with the `info/exclude` helper in `gitx` (common dir,
      `check-ignore`, idempotent append). Add the `status` trial line and the feed's `trial` field. Make orchestrated
      `implement` refuse in trial mode, naming the interactive session, until phase 2. Test the scratch-repo flow from
      `trial on` through `done` with an empty `git status`. Document the commands in `docs/reference/commands.md`.
- [ ] Make the session prompt name the change's real folder. Add the trial folder line to the `gv-propose`, `gv-design`,
      `gv-implement`, `gv-docs`, and `gv-close` skill templates. Add `Trial mode` and `Trial folder` to `GLOSSARY.md`.
      Write `docs/guides/trial-mode.md` covering on, off, the limits, and deleting the folder.

### Phase 2: Orchestrated runs in trial mode

Complexity: high (git trees, worktree resets, auto-close rollback, and parallel lanes all meet here, and a surface fix
can leak prose into commits or drop it)

Risk: high (touches replay, the main copy, and close, where a mistake loses a change or puts it in a teammate's PR;
covered by a full fake-harness run with real git, but resume and crash paths are only partly exercised)

- [ ] Add `Run.Private` and `gitx.Repo.TreeWithout`. Strip private paths in `orchestrate.Materialize`, skip plans whose
      stripped tree equals the parent's, and drop the `ADR:` trailer for private runs. Test the replay with and without
      `Private`, and document the field in `docs/reference/run-state.md`.
- [ ] Have a trial run copy the change in from the trial folder, save `Private`, and write back `changes/<slug>` after
      every run-lane checkpoint with the `main-backup/` rule. Write the auto-close ADR to the trial folder and remove it
      on rollback. Lift the phase 1 refusal. Test a full fake-harness run (sequential, `unsigned`, and `--teams 2`),
      resume, close failure, and a hand edit mid-run. Update the "Worktree and main tree" and auto-close sections of
      `docs/concepts/orchestrated-runs.md`.
- [ ] Mark the record layout private in trial mode, so `pr-body` and `publish` drop file links. Test `pr-body` in trial
      mode.

### Phase 3: Promote a trial

Complexity: medium (plans moves across two folders and the ADR layout, with crash-safe copy-then-delete)

Risk: medium (moves the person's only copy of their changes and ADRs; a destination clash check, byte checks, and a
crash-resume test cover it)

- [ ] Add `good-vibes trial promote`. It refuses on an unfinished trial run, plans every move and refuses on any clash,
      copies and checks each file, removes the source, turns trial off, and refreshes existing docs indexes. Test a
      closed and an open change, a clash, and a rerun after a partial move. Document it in `docs/reference/commands.md`
      and `docs/guides/trial-mode.md`.
