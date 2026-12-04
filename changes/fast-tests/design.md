# Design: Make the test suite fast

## Context

The suite's wall time is the number of git processes the tests start. Each one costs 6 to 7 ms to start on macOS,
whatever it does, and more parallelism does not help because process start-up is the shared limit. `orchestrate` tests
start about 28,000 git processes per package run, and 225 tests that drive a whole run hold 97% of that package's time.
`adr-fast-test-suites` already cut setup and staging calls. This change goes after what remains, which sits in
production code that the tests drive.

A trace of every git call back to its Go caller (one `orchestrate` package run, 24,144 calls through `gitx`) puts the
remaining cost here:

| Caller | Calls | What it asks |
| --- | --- | --- |
| `lane.checkpoint` (approve, endPhase, foldSummary, landLane) | ~6,000 | stage, write tree, commit tree, update ref |
| `rev-parse --verify` across callers | 4,087 | a ref's hash: forecast base tip 1,582, setup 1,111, turn HEAD check 624 |
| `lane.snapshotTurn` from a worker turn | 1,326 + probes | stage + write tree before the turn |
| `gate.Run` | 2 per gate | `git status` before and after reading checks |
| `recordChangeCopy` | 2 per start | one `hash-object` per file |

Seams this design touches:

```mermaid
flowchart TD
  LANE[orchestrate lane] -->|takeTurn, takeTurns| TURN[turn guard]
  LANE -->|checkpoint| CP[checkpoint writer]
  CP -->|refreshForecast| FC[forecast]
  TURN --> GITX[gitx: Repo, Worktree]
  CP --> GITX
  FC --> GITX
  LANE -->|verifyAttempt| GATE[gate.Run]
  GATE -->|status before and after readers| GIT[(git process)]
  GITX -->|every call| GIT
```

Constraints:

- The turn guard's contract (`adr-role-turn`): a worker (`touchWork`) may change anything but TODO ticks and the branch.
  A path turn and a reviewer batch compare trees. Only those two kinds read `turnGuard.before`; closeout reads it
  through a path turn. Worker turns never read it.
- The binary ticks the design between a reviewer batch and the task checkpoint, so the checkpoint's stage is needed. The
  proposal's "three back-to-back stages" was wrong on this point: only the worker turn's pre-turn tree is unused.
- `gitx` shells out to real git so behavior matches the user's git (`adr-fast-test-suites`). Phase 3 reads ref files
  directly, which narrows that rule for one read-only question. It falls back to git whenever the layout is not the
  plain one.
- `adr-fast-test-suites` rejected a `-short` tier because agents would skip the tests most likely to break. This design
  answers that objection with a scoped check (Phase 4): whole-run tests still run in every task gate that touches
  run-loop code.
- The final gate pins `GOFLAGS=-count=1` and runs `go test -race ./...`. CI runs `go test ./...`. Neither changes.

## Approach

### Hermetic, sleep-free tests (Phase 1)

The cli test harness's `discover` hook stays nil unless a test sets it, so the `models` command test runs real model
discovery, which starts `agy` and `opencode`. `newHarness` will default `discover` to a fake that returns a fixed
catalog. A test that wants a failure or a specific catalog still sets its own. No cli test then reaches an installed
agent binary.

`implement.RunPreChecks` measures a check's time with the wall clock against `SlowPreCheckThreshold`, so its two tests
sleep for 2 seconds. `PreCheckOptions` gains `Now func() time.Time`, with nil meaning `time.Now`. Orchestrate passes its
own `Options.Now`, and cli passes nil. The tests advance a fake clock inside `Exec` instead of sleeping.

```mermaid
sequenceDiagram
  participant T as test
  participant P as RunPreChecks
  T->>P: Exec advances fake clock by threshold + 20ms
  P->>P: elapsed = Now() - start
  P-->>T: Warn("slow pre-check ...")
```

A run with a fixed `Now` measures every check at zero and never warns. Production `Now` is `time.Now`, so production
behavior does not change.

### Skip git calls whose answer nobody reads (Phase 2)

```mermaid
flowchart LR
  subgraph before[Before]
    W1[worker turn] --> S1[stage + write tree]
    G1[gate] --> ST1[status] --> R1[readers] --> ST2[status]
    C1[change copy] --> H1[hash-object a] --> H2[hash-object b]
  end
  subgraph after[After]
    W2[worker turn] --> D2[read design only]:::changed
    G2[gate] --> Q{a reader runs?}:::changed
    Q -->|yes| ST3[status] --> R2[readers] --> ST4[status]
    Q -->|no| SKIP[no status]
    C2[change copy] --> H3[one hash-object for both]:::changed
  end
  classDef changed fill:#fde68a,stroke:#b45309
```

- **Worker turn guard.** `snapshotTurn` writes a tree only for `touchPath` and `touchNothing`. A `touchWork` guard keeps
  the head and the design text and leaves `before` empty. `turnResult.before` is then documented as set for path turns
  and reviewer batches only.
- **Gate moved-file snapshots.** `gate.Run` takes the before and after `Snapshot` only when at least one reading check
  runs. With no reader, `Moved` stays nil, as it already does when the snapshot fails.
- **Change copy.** `recordChangeCopy` hashes every file in one `git hash-object -- <paths...>` call and maps the output
  lines back to the paths in order.
- **Run-level budget.** A new non-parallel orchestrate test puts a counting `git` shim first on `PATH` (with
  `t.Setenv`), drives one fixed single-phase, two-task run, and asserts the total git count stays under a pinned budget.
  The shim counts every git process, including the gate's own calls that bypass `gitx`. The budget is the measured count
  after this phase, and Phase 3 lowers it. Skip the test on Windows.

Rejected: reusing a staged tree across the gate, between `changedSince` and the review's `DiffSince`. Fixing checks and
readers may write, and proving they did not costs the same `git status` the reuse would save.

### Read refs without starting git (Phase 3)

`gitx` gains an internal ref reader that answers "what hash does this ref point at" from the git directory. It handles
only the plain files layout:

```mermaid
flowchart TD
  Q[RefHash name / Head] --> K{name is HEAD or refs/...<br/>and not per-worktree?}
  K -->|no| GIT[git rev-parse --verify --quiet]
  K -->|yes| L{reftable dir present?}
  L -->|yes| GIT
  L -->|no| F[read loose file]
  F -->|ref: target| F
  F -->|hash| OK[return hash]
  F -->|not found| P[scan packed-refs]
  P -->|found| OK
  P -->|absent| MISS[ok=false]
  F -->|unexpected content, IO error,<br/>symref depth > 5| GIT
```

- `HEAD` is read from the Repo's git dir (a linked worktree has its own). Every other ref is read from the common dir.
  One memoized `git rev-parse --git-dir --git-common-dir` per Repo supplies both paths, replacing the existing
  `commonDir` lookup.
- Per-worktree refs (`refs/bisect/`, `refs/worktree/`, `refs/rewritten/`), anything not starting with `refs/` other than
  `HEAD`, and every revision expression go to git.
- In `packed-refs`, the reader skips the header and peeled (`^`) lines. A loose ref wins over a packed one, matching
  git's own read order. Git writes refs with a lock file and a rename, so a read sees either the old value or the new
  one.
- `RefHash`, `Head`, `Worktree.Head`, and `refExists` use the reader. `CurrentBranch` reads the `HEAD` symref and
  returns its `refs/heads/` suffix, or "" when detached. Any other shape falls back to git.
- Nothing is cached. Every lookup reads the files again, so a ref moved by a person or another process is seen at once.

Rejected: a long-lived `git cat-file --batch-check` per Repo. It keeps real git, but `Repo` has no lifetime to close it
against, so idle processes would pile up across a test binary and inside long runs. Rejected: caching the forecast tip.
A person may move the base branch at any time.

### The `-short` tier with a scoped whole-run check (Phase 4)

A **whole-run test** drives a whole orchestrated run, or a whole `implement`, `ship`, or `pr` flow, through a real
repository. Each one calls a helper in a new test-support package, `internal/testkit`, as its first line:

```go
// testkit.WholeRun marks a whole-run test. Under -short it skips.
func WholeRun(t testing.TB) {
	t.Helper()
	if testing.Short() {
		t.Skip("whole-run test: runs without -short and in the test-runs check")
	}
}
```

`orchestrate` calls it from `newRunProjectWithDesign`, which every whole-run test there uses. In `cli`, each whole-flow
test calls it directly, because those tests share no single setup helper. The starting set is the tests over 1 s in the
baseline run, each checked against the definition.

```mermaid
flowchart LR
  TASK[task gate] --> T[test: go test -short ./...]
  TASK --> R{changed files match<br/>run-loop packages?}
  R -->|yes| TR["test-runs: go test (no -short) on<br/>packages with whole-run tests"]
  R -->|no| SKIP[skipped]
  FINAL[final gate] --> RACE["race: go test -race ./... (-count=1)"]
  CI[CI] --> FULL[go test ./...]
  HOOK[pre-push] --> T
```

`good-vibes.toml` keeps the `test` check and adds `test-runs`. Its `run` lists the packages that hold whole-run tests
(today `./internal/orchestrate/` and `./internal/cli/`). Its `paths` cover the Go files of the packages those runs
exercise most: orchestrate, cli, gitx, gate, ship, implement, runner, harness, closing, and publish, plus `go.mod` and
`go.sum`. A change confined to another package still gets every unit test each round and the whole-run tests at the
final gate.

A guard test in `testkit` scans the module's `_test.go` files for `testkit.WholeRun(`. It fails when a package that
calls it is missing from the `test-runs` check's `run` or `paths`, so a new whole-run package cannot slip out of the
scoped check.

### Merge duplicate whole-run tests (Phase 5)

Two whole-run tests merge when they build the same project and drive the same run path, and differ only in what they
assert afterwards. The merged test drives the run once and checks every former assertion in its own `t.Run`, keeping the
old test name as the subtest name. Tests that differ in a config value, an injected failure, or a resume point stay
separate, because each one is its own run. Candidates come from the slowest families: the
`*ResumesWithMaxRoundsOverride` variants, `TestRunParallelGroup*`, `TestRunFinalReview*`, and the cli `TestPR*` and
`TestImplement*` flows. The worker lists every merge in its handoff, with the old names and the subtests that replace
them.

## Verification

- `go test ./...`, `go test -race ./...`, `golangci-lint run ./...`, `good-vibes docs lint`, and
  `good-vibes check fast-tests` pass after every phase.
- **Phase 1.** Run `go test -count=1 ./internal/cli/` with a `PATH` holding failing `agy` and `opencode` stubs that
  record their calls: no stub is called. `TestRunPreChecksWarnsAboutSlowCheck` and
  `TestEachTurnPreCheckReportsSlowCheck` each finish in under 200 ms and still assert the warning text.
- **Phase 2.** Worker turn guard tests still prove that a worker's tick and commit are reverted. A path turn still
  resets a stray edit, and a reviewer batch still detects and resets a change. A gate with only fixing checks, or with
  every reader skipped, reports no `Moved` and takes no snapshot. A gate whose reader writes a file still reports it in
  `Moved`. `recordChangeCopy` records the same hashes as before for one file, two files, and a file with a space in its
  name. The run-level budget test passes, and it fails when an extra `git` call is added to the task loop.
- **Phase 3.** A differential test builds real repositories in each state and compares the reader's answer with
  `git rev-parse --verify --quiet` for `HEAD`, branches, `refs/good-vibes/...`, and missing refs. The states: loose
  refs, packed refs only, a loose ref shadowing a packed one, a detached `HEAD`, a symbolic `HEAD` to an unborn branch,
  a linked worktree's own `HEAD`, a ref updated by a separate git process between two reads, and a ref deleted after
  packing. The reftable case (`git init --ref-format=reftable` where the installed git supports it) proves the fallback
  path runs. `gitx` budget tests drop by the lookups they made.
- **Phase 4.** `go test -short ./...` skips every whole-run test and runs every other test. `go test ./...` runs them
  all. The guard test fails on a fixture package that calls `WholeRun` but is missing from `test-runs`.
  `good-vibes verify` on a change touching only `internal/docs` skips `test-runs`, and one touching `internal/gitx` runs
  it.
- **Phase 5.** The count of `assert`/`require` calls in the merged files is the same or higher, and every removed test
  name appears as a subtest name.
- **Overall.** Repeat the baseline measurement: `go test -count=1 ./...` wall time and the git-call count for
  `./internal/orchestrate/` (a counting shim on `PATH`), plus `go test -short -count=1 ./...`. Record before and after
  in the closeout. Baseline on the measuring machine: 100 s full, 27,519 orchestrate git calls. The `-short` prototype
  ran in 11 s.

## Risks

- **A guard misses a forbidden change.** Phase 2 changes what the worker guard records. If some caller needed a worker's
  `before`, it would read an empty string. Only closeout reads `before`, through a path turn; the compiler cannot prove
  that, but the turn and closeout tests do. Noticed by: turn guard tests, closeout reset tests.
- **The ref reader returns a stale or wrong hash.** A wrong forecast is advisory, but a wrong `Head` would rewind a
  worker commit incorrectly or base a worktree on the wrong commit. Mitigated by falling back on anything unusual, no
  caching, and the differential test across git states. Noticed by: the differential test; restoreHead and setup tests
  in orchestrate.
- **Reftable or a future ref backend.** The reader detects only the `reftable` directory. A repository using another
  backend would have neither loose files nor `packed-refs` and would read as "missing". Mitigation: when a loose and a
  packed lookup both miss for `HEAD`, which always exists in a repository with commits, fall back to git.
- **Whole-run regressions surface later.** A change outside the `test-runs` paths that breaks a whole run is caught at
  the final gate, not in the task round. This is the trade `adr-fast-test-suites` warned about, narrowed by the scoped
  check. Noticed by: final gate failures pointing at whole-run tests. Widen `paths` if that happens.
- **The full-suite target falls short.** The proposal set "at least a third faster" for the full suite. Phases 2 and 3
  remove about 23% of orchestrate's git calls. Phase 5's share depends on how many true duplicates exist. The closeout
  reports the measured number against the target.
- **The budget test flakes.** The count is deterministic for a fixed scenario and git version, but a git upgrade that
  changes internal spawning (for example, `git add` starting a hook helper) could move it. The shim counts only
  processes named `git` that tests start, not git's own children.

## TODO

### Phase 1: Make tests hermetic and sleep-free

Complexity: low (two local seams with a clear pattern: a default fake in a test harness and an injected clock)

Risk: low (test-side change plus a nil-safe option; production keeps `time.Now`, and the suite fails loudly on mistakes)

- [x] Default the cli test harness's model discovery to a fake catalog so no cli test starts `agy` or `opencode`, and
      keep tests that set their own `discover` working
- [x] Add `Now` to `implement.PreCheckOptions`, pass orchestrate's `Options.Now` through both pre-check call sites, and
      replace the two slow-check sleeps with a fake clock

### Phase 2: Skip git calls whose answer nobody reads

Complexity: high (the turn guard's may-touch contract and the gate's moved-file rule must hold for every turn kind and
check mix)

Risk: high (the turn guard protects the branch and the worktree from agents; a wrong skip lets a forbidden change
through, caught only by turn and gate tests)

- [x] Write the pre-turn tree only for path turns and reviewer batches, document `turnResult.before` accordingly, and
      update the worker policy test
- [x] Take the gate's before and after status snapshots only when a reading check runs, and hash the change copy's files
      in one `hash-object` call
- [x] Add the run-level git budget test with a counting `git` shim on `PATH`, pinned to the measured count

### Phase 3: Read refs without starting git

Complexity: high (git's ref storage rules: loose versus packed order, symrefs, per-worktree refs, linked worktree git
dirs, and fallback conditions)

Risk: high (`Head` and `RefHash` feed worktree creation, the turn guard's head check, landing, and sync; a wrong hash
corrupts run state)

- [x] Add the `gitx` ref reader with git fallback, route `RefHash`, `Head`, `Worktree.Head`, `refExists`, and
      `CurrentBranch` through it, and prove it with the differential test across repository states
- [x] Lower the `gitx` and run-level budgets to the new counts, and note the narrowed shell-out rule in the `gitx`
      package doc

### Phase 4: Add the -short tier and the scoped whole-run check

Complexity: medium (spans test helpers in two packages, the project config, and a guard test that ties them together)

Risk: medium (a missed test or a wrong path pattern weakens per-round coverage without failing anything; the guard test
and the final gate catch most of it)

- [x] Add a new `internal/testkit` package with `WholeRun`, call it from orchestrate's run project helper and from each
      cli whole-flow test, and add "whole-run test" to `GLOSSARY.md`
- [x] Add the `test-runs` check to `good-vibes.toml` with the run-loop `paths`, and add the guard test that ties
      `WholeRun` callers to that check

### Phase 5: Merge duplicate whole-run tests

Complexity: medium (judging which tests share one run path needs reading each test's setup, fakes, and assertions)

Risk: medium (a merge that drops an assertion loses coverage silently; the assertion-count and subtest-name checks catch
most of it)

- [x] Merge whole-run tests in orchestrate that share one run path into one run with a subtest per former test, and list
      every merge in the handoff
- [x] Do the same for cli whole-flow tests, and record the before-and-after suite timings and git counts in the handoff

## Reviews

- [x] Final review: claude@claude-opus-5-5
