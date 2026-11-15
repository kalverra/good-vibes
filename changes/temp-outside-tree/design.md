# Design: Keep run temp files out of the module root

## Context

- **Profile.** `internal/orchestrate/env.go` builds a lane's environment profile once, at run start. `BuildEnvProfile`
  sets `PATH`, then `TMPDIR`, `TMP`, `TEMP`, and `GOTMPDIR` to `<worktree>/.good-vibes/tmp` (the `RunTempDir` constant),
  then `GIT_CEILING_DIRECTORIES`, then the gate's `env` pins. `EnsureEnvProfile` returns a saved profile if one exists,
  else builds one, and creates the folder. The run saves the profile in `state.json`, so a resume reuses it.
- **Callers.** A lane gets its profile from `lane.ensureEnv`. `good-vibes verify` gets it from `verifyTarget.prepare` in
  `internal/cli/verify.go`. Both pass the profile to the gate as `Env`, and its pinned part as `KeyEnv`. The profile
  reaches gate checks and `good-vibes verify`. It does not reach a harness turn, so an agent's own shell never sees it.
- **Worktree paths.** `internal/gitx/worktree.go` owns worktree layout and removal. Run worktrees live at
  `.good-vibes/worktrees/<slug>` and lane worktrees at `.good-vibes/worktrees/<slug>-p<n>`. Every removal goes through
  `Repo.RemoveWorktree`: `done`, `commit`, lane cleanup, and `Worktree.Remove` all call it.
- **The Go rule.** `go test` reuses a package's result only if its inputs match. Inputs include every file the test
  opened under the module root. The worktree is the module root, so any file a test creates in `TMPDIR` under it counts,
  and a file that no longer exists changes the key. This was observed on this repo by running the same tests twice; the
  `cmd/go` source was not read. Files outside the module root are not re-checked.
- **Where the final gate stands.** The final gate passes no result store, so the binary never reuses a record for it.
  Go's cache sits below the binary and has no such rule, so once `go test` can hit its cache, the final `race` check
  could report a cached pass.

```mermaid
flowchart LR
  ENV[env.go: BuildEnvProfile] --> LANE[lane.ensureEnv]
  ENV --> VER[cli verify.prepare]
  LANE --> GATE[gate: Env, KeyEnv]
  VER --> GATE
  GATE -->|TMPDIR inside worktree| GO[go test: cache miss]
  GITX[gitx.RemoveWorktree] -.->|removes worktree, and temp today| WT[(worktree)]
```

## Approach

### One rule for the temp folder, owned by `gitx`

`gitx` already owns where worktrees live and how they go away, so it owns the temp folder's path too.

```go
// WorktreeTemp is the run temp folder for a worktree. It is a sibling of the
// worktree, so it is outside the module root. Go's test cache re-checks files
// under the module root, and a folder inside it would miss every run.
func WorktreeTemp(worktree string) string { return filepath.Clean(worktree) + ".tmp" }
```

Examples: `.good-vibes/worktrees/rate-limit` gets `.good-vibes/worktrees/rate-limit.tmp`; lane `rate-limit-p2` gets
`rate-limit-p2.tmp`. A slug has no dot, so no slug can collide with another's temp folder. The rule needs no knowledge
of the project layout, so tests that use a `t.TempDir()` worktree keep working.

```mermaid
flowchart TD
  subgraph "Before: .good-vibes/worktrees/"
    A[rate-limit/ module root] --> AT[.good-vibes/tmp inside]
  end
  subgraph "After: .good-vibes/worktrees/"
    B[rate-limit/ module root]
    BT[rate-limit.tmp/ sibling]
    B2[rate-limit-p2/ lane]
    BT2[rate-limit-p2.tmp/ lane temp]
  end
```

### Profile and creation

`orchestrate.RunTempDir` goes away. `BuildEnvProfile` takes the folder from `gitx.WorktreeTemp(worktree)`, points the
four variables at it, and puts it last in the git ceiling as before. `EnsureEnvProfile` creates that folder with
`fsx.MkdirAll`. Nothing else in the profile changes: order, the inherited-ceiling rule, and `env` pins that override any
variable all stay.

The git ceiling still matters. The temp folder is outside the worktree but inside the project's checkout, so git
discovery from it would otherwise find the project's repository. The ceiling stops it there, as it does today.

### Removal with the worktree

`Repo.RemoveWorktree` removes `WorktreeTemp(dir)` after it removes the worktree, whether or not the worktree directory
still existed. A missing folder is not an error. Because every removal path calls it, a closed change, a landed branch,
and a cleaned lane all leave nothing behind.

```mermaid
sequenceDiagram
  participant C as done / commit / lane cleanup
  participant R as Repo.RemoveWorktree
  participant FS as filesystem
  C->>R: RemoveWorktree(dir)
  R->>FS: git worktree remove --force dir
  R->>FS: git worktree prune
  R->>FS: RemoveAll(WorktreeTemp(dir)) (missing is fine)
```

### Runs already in flight

A saved profile wins, so a resumed run keeps its in-tree temp path and its cache misses. A run started after this change
gets the new path. The change does not rewrite saved profiles: that would change the pinned environment under a run that
already recorded results against it.

### The final gate stays fresh

A passing test from Go's cache is a claim that nothing it read has changed. Go checks files in the module and the env
variables the test read. It does not check a tool on `PATH`, a file under `HOME`, or the clock. Task gates accept that,
since the final gate follows them and reviewers read the result. The final gate does not.

The mechanism already exists: `[implement.final.verify] env` pins variables for the final gate only. This repo sets
`GOFLAGS = "-count=1"` there, which makes `go test` skip its cache. The pin replaces an inherited `GOFLAGS`, which the
docs say. The binary stays language-agnostic and does not set `GOFLAGS` itself. The docs tell Go projects to set it.

```mermaid
flowchart LR
  TASK[task gate: go test] -->|cache allowed| HIT[hit for untouched packages]
  FINAL[final gate: go test -race] -->|GOFLAGS -count=1| FRESH[always runs]
```

Rejected: having the gate add `-count=1` to any command that looks like `go test`. It would rewrite the user's command
and guess at other runners.

## Verification

Standard: `go test ./...`, lint, and `good-vibes docs lint` pass.

- **Profile.** The temp variables point outside the worktree, at its `.tmp` sibling. Two worktrees get two folders. The
  ceiling still ends at the temp folder. A pinned `TMPDIR` still wins. `EnsureEnvProfile` creates the folder and keeps a
  saved profile unchanged.
- **Removal.** `RemoveWorktree` removes the sibling folder, tolerates a missing one, and leaves a neighbouring
  `other.tmp` alone. Lane worktrees remove their own folder only.
- **Cache, end to end.** A fixture Go module has one package whose test writes a file under `t.TempDir()`. The fixture
  carries a nonce in its source so the first run cannot already be cached. Run `go test ./...` twice through
  `CommandEnv(BuildEnvProfile(...))`: the second run prints `(cached)` for the package. The test skips when `go` is not
  on `PATH` or under `-short`. It uses the real `GOCACHE`, so it costs a few seconds, not a cold build of the standard
  library.
- **Control (manual, once).** Point the same fixture's `TMPDIR` inside the module root: the second run misses. This
  shows the test would catch a regression. It stays out of the suite so a future Go release that relaxes the rule does
  not fail it.
- **Final gate.** With `GOFLAGS=-count=1` pinned, a second final-gate run of the fixture reruns and does not print
  `(cached)`.
- **Real run.** Start a run on a Go change. In `verify-*.log`, packages the task did not touch print `(cached)` from the
  second gate on. Count cached against ran per package, as the analysis did: before, 0 of 54 for 20 packages.
- **Sandbox.** In a run with a Claude Code worker and one with an OpenCode worker, `good-vibes verify test` run from the
  agent's shell succeeds and writes the sibling folder.

## Risks

- **A harness sandbox may block the sibling folder.** The old location sat inside the worktree so that anything allowed
  to edit code could write temp files. A sandbox that allows only the worktree would fail `good-vibes verify` from the
  agent's shell with a permission error on temp. The gate itself runs from the binary, outside any agent sandbox, so it
  is not at risk. We would notice at the first verify call of a run. The escape is a pinned `TMPDIR` in `env`; the docs
  say so.
- **A cached pass can hide a test that depends on outside state.** This is Go's normal behavior, and the final gate with
  `-count=1` bounds it. A project that forgets the pin gets cached final results. The docs call it out where `env` is
  explained.
- **A hand-deleted worktree leaves its `.tmp` folder.** `good-vibes done` and every other removal path clean it, so only
  a manual `rm -rf` leaves one. It is small, ignored by git, and reused if the same slug runs again.
- **The gain is partial.** A change in a low package invalidates everything above it. `orchestrate` sets gate wall time
  and depends on most packages. We would see it as a hit rate that rises for small changes and stays near zero for broad
  ones. That is the cache working, not a defect.
- **Agents still run raw `go test` outside the profile.** Those runs do not share entries with the gate. That is the
  non-goal; the prompt already steers agents to `good-vibes verify`.

## TODO

Effort: easy (one path rule in one package, its two callers, and docs; the Go cache rule is stated and pinned by an
end-to-end test)

### Phase 1: Move the run temp folder out of the module root

- [x] Add `gitx.WorktreeTemp`, build the profile's temp variables and git ceiling from it, create it in
      `EnsureEnvProfile`, and drop `orchestrate.RunTempDir`. Update the tests and the `verify` fixtures that name the
      old path, add the end-to-end test that two gate runs over a temp-file test report `(cached)`, and update the run
      environment paragraphs in `docs/reference/config.md` and `docs/concepts/orchestrated-runs.md`.
- [x] Remove the sibling temp folder in `Repo.RemoveWorktree`, with tests for a missing folder, a lane worktree, and a
  neighbouring folder left alone.

### Phase 2: Keep the final gate fresh

- [ ] Set `GOFLAGS = "-count=1"` under `[implement.final.verify] env` in `good-vibes.toml`, and document in the config
  reference and `docs/concepts/orchestrated-runs.md` that Go's cache can answer a task gate, why the final gate pins
  `-count=1`, that the pin replaces an inherited `GOFLAGS`, and how to pin `TMPDIR` for a sandbox that blocks the
  sibling folder.
