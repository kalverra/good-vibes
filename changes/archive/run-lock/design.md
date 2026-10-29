# Design: Stop two runs from driving one change

## Context

`orchestrate.Start` reads run state from `.good-vibes/runs/` before it creates or reattaches a worktree. The
only guard is `Store.Unfinished`: it refuses when the newest run for the slug is running or stopped. That is a
read after the fact. Two processes that both read before either calls `Store.New` both proceed, and the state
never says which process owns a run. A process that dies leaves `status: running`, which `--resume` can settle,
so the current design has no stale-owner cleanup.

`implement --print` starts nothing and should not take a claim. `commit`, `sign`, `done`, and `watch` work on
finished or observed runs and are out of scope.

## Approach

The claim is per change, not per run id: the id does not exist until `Store.New` runs, and a resume must take
the same claim. The claim lives beside the run records at `.good-vibes/runs/<slug>.lock`.

Use `flock(2)` with a non-blocking exclusive lock. The kernel owns the claim, so it is released when the process
exits, including Ctrl-C and SIGKILL, and a file left behind is not a claim. That removes pid liveness checks and
stale-lock guessing: a refusal always means a live process. The file stays after release and the next owner
truncates it in place, so there is no unlink or rename race on two inodes. It holds the owner's pid, host, and
start time as JSON for the refusal message.

`internal/orchestrate/lock.go` holds the shared type and error:

```go
type Lock struct{ file *os.File }
var ErrLocked = errors.New("change is locked")
func (l *Lock) Release() error
```

`lock_unix.go` implements `(*Store).Lock(slug)`. `lock_other.go` (`//go:build !unix`) returns a clear "run
locks need a Unix-like system" error so the package still builds; releases target Linux and macOS only.

`Start` takes the claim after the git checks and before it loads or creates a run, and defers release on every
return path. A refusal wraps `ErrLocked` and names the owner. The existing `Unfinished` messages stay for a free
claim, which is the crash-with-`running`-state case.

Trade-offs:

- The claim is advisory. Another tool or a person can still write the worktree; it stops good-vibes processes,
  which is the actual failure.
- The project folder has to support local file locks. On NFS flock is emulated and usually works; on a
  filesystem without locks the claim is a no-op, not an error.
- Claims are per project copy. Starting from another checkout of the same repo is a separate claim. The run
  worktree is already project-local, so this is not a new limit.

## Risks

- A test that starts two runs in one process could behave differently from two processes. flock conflicts across
  separate open descriptions even within one process; test that directly.
- An early return that skips release holds the claim until process exit. A deferred release and the concurrent
  test cover it.
- The slug becomes a file name. Validate it with the same rule as run records before joining.
- A live second start now sees the lock error instead of "already running; use --resume", which was unsafe
  advice anyway. A fabricated running state with no live process still reaches the state message, so that test
  keeps its meaning.

## TODO

### Phase 1: Add the claim

- [x] Add `internal/orchestrate/lock.go`: `Lock`, `LockOwner`, `ErrLocked`, and `Release`.
- [x] Add `internal/orchestrate/lock_unix.go`: a non-blocking exclusive `flock` on `<runs root>/<slug>.lock`,
      owner JSON written in place, and the refusal error.
- [x] Add `internal/orchestrate/lock_other.go` so non-Unix builds compile with a clear error.
- [x] Add `internal/orchestrate/lock_test.go`: a second claim is refused and names the owner, release lets the
      next claim in, a leftover file is reused, and an invalid slug is rejected.
- [x] Docs: none (the claim is not reachable from the CLI yet).

### Phase 2: Hold the claim for a run

- [x] Take the claim in `orchestrate.Start` after the repository checks and before the run is loaded or
      created, and release it on every return path.
- [x] Return the owner in the refusal and keep `Store.Unfinished` messages for a free claim.
- [x] Add a `Start` test: a concurrent second run is refused with the owner, and a run that stops releases the
      claim.
- [x] Docs: `docs/concepts/orchestrated-runs.md` (replace the "no lock file" limit) and
      `docs/reference/commands.md` (the `implement` paragraph).
