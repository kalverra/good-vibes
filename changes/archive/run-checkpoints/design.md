# Design: Run state, worktrees, and checkpoints

## Context

`internal/gitx` wraps `git status` and `git log`. It has one `Repo` rooted at a directory and a private `run`
helper. Nothing creates a worktree, writes a commit object, or updates a ref.

No command knows that an orchestrated run exists. `change.branch_prefix` is a documented setting with no
reader, and there is no `good-vibes commit` or `good-vibes sign`.

The loop itself arrives in the next change. This change builds the floor it stands on: persistent run state,
a managed worktree, snapshots that cost no signing touch, and the replay that turns those snapshots into real
commits.

## Approach

### Run state

A new `internal/orchestrate` package owns one JSON file per run:

```go
type Run struct {
    ID         string
    Slug       string
    Mode       string
    Status     Status // running, stopped, done
    StopReason string
    Branch     string
    Worktree   string
    Base       string // commit the run started from
    Phase      int
    Task       int
    Round      int
    Started    string
    Updated    string
    Sessions   map[string]string
    Checkpoints []Checkpoint
    CommitPer  string
    Nits       []string
}

type Checkpoint struct {
    Name      string // task-3
    Ref       string // refs/good-vibes/<slug>/task-3
    Commit    string
    Tree      string
    Phase     int
    PhaseName string
    Task      int // global task number, 1-based
    Message   string
    At        string
}

type Store struct{ Root string } // <project>/.good-vibes/runs
```

`NewStore(projectDir)` fixes the root. `New(slug, mode, now)` creates an id from the timestamp and the slug,
creates the folder, and returns a run. `Save` writes `state.json` atomically. `Load(id)` reads one run,
`Latest(slug)` returns the newest by `Started`, and `Active(slug)` reports a run whose status is `running`.
The folder is gitignored, so the state never enters a commit.

`Save` is the only writer. The loop calls it after every decision, so a crash loses at most the turn in
flight.

### Worktrees

`gitx` gains a `Worktree` value and three operations:

```go
func (r *Repo) EnsureWorktree(dir, branch, base string) (*Worktree, error)
func (w *Worktree) Remove(deleteBranch bool) error
func (w *Worktree) Snapshot(ref, message string) (Snapshot, error)
```

`EnsureWorktree` reuses `dir` when it is already a worktree of this repo on `branch`. It checks out an
existing branch when there is one and creates the branch from `base` otherwise. A directory on another branch
and a branch checked out somewhere else are errors, not silent overwrites. A repo with no commits is an error,
because every run starts from a commit.

`Snapshot` runs `git add -A`, `git write-tree`, `git commit-tree`, and `git update-ref`. The commit's parent
is `HEAD`, and the branch does not move: the ref is `refs/good-vibes/<slug>/task-<n>`. Snapshots are
cumulative trees, so a later snapshot does not depend on an earlier one. Staging is the only mutation, and the
binary already owns it.

`DiffSince(base)` stages the tree and returns the cached diff from `base`, so reviewers see tracked and
untracked work. `ChangedSince(base)` returns just the paths. A nil base means the run's start tree.

### Replay

`Repo.Replay(branch, base string, plans []CommitPlan, sign bool)` builds a linear history: for each plan it
runs `git commit-tree <tree> -p <parent> [-S] -m <message>`, then updates `refs/heads/<branch>` to the last
commit. It never checks out or touches the index. Running it again rebuilds the same trees over the same base,
so it is idempotent and a changed signing setting simply produces a new head.

The command runs replay in the run worktree when it still exists, and in the project otherwise. The worktree
keeps HEAD, the index, and the final tree in agreement.

### Commit messages

`orchestrate.CommitPlans(run, per)` turns checkpoints into plans:

- `task`: one commit per checkpoint; subject is the task text, body carries the change and phase.
- `phase`: one commit per phase, using that phase's last tree; subject is the phase heading and the body lists
  its tasks.
- `squash`: one commit with the final tree; subject is the change slug and the body lists every phase.

A checkpoint records the phase and task numbers, so grouping needs no second parse of `design.md`.

### Commands

`good-vibes commit <slug> --per task|phase|squash [--sign]` loads the newest run for the slug, builds plans,
replays, and prints the branch and head. It records `commit_per` in the state so `sign` can reuse the choice.

`good-vibes sign <slug>` replays with signing on regardless of config. Both refuse when the run has no
checkpoints.

Config gains `implement.commit` with four values: `checkpoint` (hidden refs only, default), `unsigned` (also
write an unsigned commit per task), `sign` (also write a signed commit per task), and `none` (no real commits;
the loop still snapshots for review). This change reads it for the signing default; the loop applies the
per-task behavior next.

## Risks

- Replaying while another process writes the worktree could capture a mixed tree. A run and `commit` on the
  same change should not overlap; the loop marks the run active and `commit` refuses while it is `running`.
- `git add -A` stages everything the user already staged. That is the intent during a run; a stray staged file
  becomes part of the checkpoint.
- A worktree inside `.good-vibes/` is ignored by git, so `git add -A` never sees the run folder itself.
- Signing may prompt for a key. `commit` defaults to unsigned replay; only `sign`, `implement.commit = "sign"`,
  or `--sign` asks for one.
- The base commit can be garbage collected only if it is unreachable. It is the run branch's parent until
  replay, and the branch exists from worktree creation, so it stays reachable.

## TODO

### Phase 1: Run state and config

- [x] Add `internal/orchestrate` with `Run`, `Checkpoint`, `Store`, atomic save, load, latest, and active
- [x] Add `implement.commit` to config with enum validation and defaults
- [x] Test round-trip, newest-by-start, active selection, a corrupt file, and a missing folder
- [x] Docs: none (no user-facing command yet)

### Phase 2: Worktrees, snapshots, and diffs

- [x] Add `gitx.Worktree`, `EnsureWorktree`, and `Remove` with reuse and conflict errors
- [x] Add `Snapshot`, `DiffSince`, `ChangedSince`, and `RefHash`
- [x] Make `init` add `.good-vibes/` and `good-vibes.local.toml` to `.gitignore` so run state never enters a snapshot
- [x] Test worktree reuse, branch conflicts, snapshot refs and trees, and diffs including untracked files
- [x] Docs: none (internal only)

### Phase 3: Commit, sign, and close-out

- [x] Add `Repo.Replay` and `orchestrate.CommitPlans` for task, phase, and squash
- [x] Add `good-vibes commit <slug> --per ... [--sign]` and `good-vibes sign <slug>`
- [x] Test replay idempotence, grouping, branch updates, running-run refusal, and both commands
- [x] Run the full suite, lint, `check`, and `docs index`
- [x] Write the phase-3 handoff and finish with `good-vibes done run-checkpoints`
- [x] Docs: update docs/reference/commands.md and docs/reference/config.md, regenerate docs/llms.txt
