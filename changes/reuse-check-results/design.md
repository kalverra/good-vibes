# Design: Reuse check results the tree already earned

## Context

The `gate` package runs one verify gate. `gate.Run(ctx, Options)` takes the worktree, a `config.VerifyConfig` (`fix`
commands, `checks`, `parallel`), and the changed paths. It runs every fix command, then every check whose `paths`
match a changed file, then compares `worktreeSnapshot` before and after to report files a fix or check moved. Every
command goes through `runShell`, which runs `sh -c` with the binary's own environment.

The only caller is `lane.verifyCommands` in `orchestrate`. It seeds `CheckState` rows, passes a progress callback that
saves the rows, writes `verify-*.log` into the project's run folder, and keeps the result for reviewers through
`Result.Summary`. The final gate calls the same method with `final.verify`.

Agents never go through the gate. `checksSection` in the worker prompt lists each check's `run` and `quick` command and
tells the worker to run the quick form itself. Those raw commands run in the agent's shell, whose environment the
harness controls.

```mermaid
flowchart LR
  W[worker shell<br/>harness env] -->|raw go test| T[(tool caches)]
  L[lane.verifyCommands] --> G[gate.Run] --> S[runShell<br/>binary env] --> T
  G --> R[Result] --> Log[verify log] & Rows[CheckState rows] & Rev[reviewer summary]
```

Constraints that shape the design:

- **Tool caches key on environment.** `go test` folds every environment variable a test reads into its cache key. This
  repo's tests read `PATH` and `TMPDIR`; changing `TMPDIR` alone misses every package. Sandboxed harnesses rewrite
  `TMPDIR`, so the worker and the gate never share a cache entry today.
- **Agents run inside the harness sandbox.** A command an agent runs can write only where its sandbox allows. The run
  worktree is always writable; anything outside it may not be.
- **One run, several worktrees.** A sequential run has one worktree. A parallel group adds lane worktrees, and the
  final gate runs on the run worktree after landing.
- **The binary owns verify.** Agents may not tick boxes or commit; the gate result decides approval. Reuse must never
  let an agent claim a pass the binary did not see.
- `shared-check-slots` will make every check execution take a machine-wide slot. This design must leave one execution
  seam for it to wrap.

## Approach

### Overview

```mermaid
flowchart LR
  subgraph agent[Agent shell]
    V[good-vibes verify]
  end
  V --> F[find run from worktree]
  F --> E[run environment]
  L[lane.verifyCommands] --> E
  E --> G[gate.Run with Env, Store, Exec]
  G --> K{store hit?}
  K -- pass on same key --> U[reused result]
  K -- miss --> X[Exec: sh -c in run env]
  X --> P{tree unchanged during run?}
  P -- yes --> Rec[(run check store)]
  P -- no --> N[result not recorded]
```

Three pieces, each a seam in `gate.Options`:

```go
type Options struct {
    Dir      string
    Config   config.VerifyConfig
    Changed  []string
    Progress func(int, CheckResult)
    Env      []string // full environment for every command; nil inherits
    KeyEnv   []string // pinned part of Env that moves a result key
    Store    Store    // nil turns reuse off (final gate)
    Exec     ExecFunc // nil uses runShell; shared-check-slots wraps this
}

type ExecFunc func(ctx context.Context, dir string, env []string, command string) (string, error)

type Store interface {
    Lookup(key string) (Record, bool)
    Record(key string, rec Record) error
}
```

`CheckResult` gains `Reused *Record`, set when a pass came from the store. The status stays `Passed`, so every existing
reader treats a reused pass as a pass.

### Run environment

```mermaid
flowchart TB
  Start[run start] --> Cap[capture binary env]
  Cap --> Ovr[override TMPDIR, TMP, TEMP, GOTMPDIR<br/>= worktree/.good-vibes/tmp, add it to<br/>GIT_CEILING_DIRECTORIES]
  Ovr --> Save[save env profile in run state]
  Save --> Gate[gate commands]
  Save --> Cmd[good-vibes verify in agent shell]
```

At run start the orchestrator builds an env profile: the binary's `PATH`, the temp variables pointed at
`<worktree>/.good-vibes/tmp/`, and `GIT_CEILING_DIRECTORIES` extended with that folder. That folder is gitignored,
inside the worktree, and so writable under any harness sandbox that lets the agent edit code. The ceiling matters
because the folder sits in the repository: without it, a tool that treats its temp dir as a clean workspace finds the
worktree's repository above it, and this repo's own tests fail. An inherited ceiling is kept. Each lane gets its own
profile for its own worktree. The profile is saved in the run state, so an agent-run command and a resumed run use the
same values. Every other variable is inherited from the calling process, so tool settings like `GOCACHE` and `GOFLAGS`
keep working.

`[implement.verify] env` lets a project pin more variables (for example `GOFLAGS = "-mod=mod"`). Those pins become part
of the profile when it is built, so they are saved with it; a per-gate table such as `[implement.final.verify] env` is
applied over the saved profile when that gate runs. The final gate uses the same profile.

Rejected: pinning the whole environment. It would break tools that read `HOME`, credentials, or sockets that differ
inside a sandbox, and would fail more often than it helped. Only the variables known to move cache keys are pinned.

### Result key

```mermaid
flowchart LR
  Name[check name] --> H[sha256]
  Cmd[command text] --> H
  Env[pinned env values] --> H
  Files[path, digest for every file<br/>the check's paths match] --> H
  H --> Key
```

The input digest covers every tracked and untracked, non-ignored file whose path matches the check's `paths`. A check
with no `paths` matches every file. Tracked files that `git status` reports clean use their index blob id from
`git ls-files -s`; changed and untracked files use the content digest `worktreeSnapshot` already computes. That keeps
the digest cheap on a large repo: one `ls-files`, one `status`, and hashing only dirty files.

The key is computed before the check runs and again after it ends. The result is recorded only when both match, so a
check that raced an edit, or that wrote files itself, is never stored.

### Store

Records live in the project's run folder, `.good-vibes/runs/<id>/checks/<key>.json`, one file per key, written with
`fsx.WriteFileAtomic` so parallel checks and an agent command never corrupt each other. A record holds the check name,
command, duration, source (`gate` for a gate run, or `agent` plus the step label such as `p2 t3`), finish time, and the
output tail.
Only passes are recorded. A failure is never stored, so a flaky failure always runs again and a flaky pass is no more
trusted than one live run would be.

The store is per run. A new run starts empty; tool caches still carry across runs.

### Gate flow with reuse

```mermaid
sequenceDiagram
  participant L as lane
  participant G as gate.Run
  participant S as Store
  participant X as Exec
  L->>G: Options{Env, Store, Exec}
  G->>G: fix step (skipped if tree digest matches last fix)
  loop each check that applies
    G->>G: key = hash(name, cmd, pinned env, inputs)
    G->>S: Lookup(key)
    alt hit
      S-->>G: Record
      G-->>L: progress: passed, reused
    else miss
      G->>X: run command
      X-->>G: output, err
      G->>G: recompute key
      opt passed and key unchanged
        G->>S: Record(key)
      end
    end
  end
```

The fix step gets the same rule over the whole tree: the gate records the tree digest after its fix commands ran. When
the next gate starts on the same digest, it skips the fix step and logs `fix skipped: no files changed since the last
fix`.

The final gate passes `Store: nil`, so it always runs its checks fresh.

### Agent command

```mermaid
stateDiagram-v2
  [*] --> FindRun
  FindRun --> InRun: an unfinished run owns this worktree
  FindRun --> NoRun: none
  InRun --> RunChecks: verify [check...]
  InRun --> Exec: verify --exec -- cmd
  NoRun --> RunPlain: config checks, current env, no store
  RunChecks --> [*]: exit 0 if all pass
  Exec --> [*]: command's exit code
  RunPlain --> [*]
```

`good-vibes verify [check...]` runs the named configured checks, or every check when none is named, through
`gate.Run` with the run's env profile and store. It finds the run by taking `git rev-parse --show-toplevel` from the
working directory, finding the project through the worktree's common git dir, and matching that path against the
`worktree` of the run, or of any lane, in unfinished runs. It prints the same check sections the verify log uses, marks
reused checks, and exits non-zero on any failure.

`good-vibes verify --exec -- <command>` runs one ad-hoc command, such as a check's quick form, in the run's env
profile. Its result is not recorded, because its command differs from the gate's, but tool caches now line up with the
gate's runs.

Outside a run the command still works: it runs the project's configured checks in the current environment with no
store.

The worker prompt's checks section changes to point at the command:

- `Run a check through the binary: good-vibes verify test. A pass is recorded, and the gate reuses it if nothing
  changes.`
- `Run a narrower command the same way: good-vibes verify --exec -- go test ./internal/feed/.`
- The re-run rule after a gate failure says to re-run the failing check with `good-vibes verify <name>`.

### Reporting reuse

| Surface | Reused check shows |
|---|---|
| `CheckState` row | `state: passed`, `reused: true`, `reused_from: "agent p2 t3"`, original `duration_ms` |
| check line (`CheckLine`) | `test ✓ reused` |
| verify log | `### test (passed, reused from agent p2 t3 at 19:18:03, ran 1m50s)` plus the stored tail |
| reviewer summary | `test reused` in the list of checks |
| feed / `status --json` | `reused` and `reused_from` on each check |
| panel and TUI | `↺` beside the check glyph in the panel; `↺` on the verify chip in the TUI |

### Rejected options

- **Trust the worker's raw runs.** The binary cannot see the command, the environment, or the tree the worker ran on.
- **Skip the gate when the worker ran the checks.** Same problem, and a worker that lies or misreads output would pass.
- **Use only the tool's own cache.** Fixing the environment does most of the work for Go, but tools without a cache
  (many linters, custom scripts) still repeat, and even a cached `go test ./...` pays seconds of startup and linking.

## Verification

- Unit: `go test ./internal/gate/... ./internal/orchestrate/... ./internal/cli/...`, `golangci-lint run ./...`, and
  `good-vibes docs lint`.
- Gate reuse: a pass recorded on tree T is reused on tree T; touching a file outside the check's `paths` keeps the hit;
  touching a file inside them misses; a failed run is never reused; changing the command or a pinned env value misses.
- Race guard: a check that edits a file while it runs, or a test helper that changes a matched file mid-run, is not
  recorded.
- No-paths check: reused only when no non-ignored file in the tree changed.
- Final gate: with a matching record present, the final gate still runs every check.
- Fix step: a second gate on an unchanged tree skips the fix commands and logs why; any changed file runs them.
- Env profile: a gate check and `good-vibes verify --exec -- env` print the same `TMPDIR`, `TMP`, `TEMP`, `GOTMPDIR`,
  `GIT_CEILING_DIRECTORIES`, and `PATH`; the temp folder sits inside the worktree and is ignored by `git status`, and
  git run from inside it does not discover the worktree's repository.
- Agent command: run from the run worktree, a lane worktree, and a subdirectory of each finds the right run; outside a
  run it runs plain checks; with two unfinished runs it picks the one owning the worktree.
- End to end on this repo: a worker runs `good-vibes verify test`, ends its turn without edits, and the gate shows
  `test ✓ reused` with the original duration; `go test ./...` via `--exec` right after the gate reports every
  unchanged package as `(cached)`.
- Views: the check line, verify log, reviewer summary, `status --json`, the TUI, and the panel all show reuse; an old
  `state.json` without `reused` loads unchanged.

## Risks

- **A stale pass hides a broken tree.** The key misses an input the check reads, such as a file outside its `paths`
  or a tool version. Mitigation: `paths` already define what a check depends on, a no-paths check keys on the whole
  tree, the final gate never reuses, and the log names every reuse. A project with loose `paths` should notice reused
  checks that should have failed in the final gate.
- **A skipped fix hides a transient fix failure.** A fix command that exits non-zero still leaves a tree digest, so a
  later gate on that unchanged tree skips the fix instead of retrying it. Fix status is logged rather than gated, so
  the cost is a missed retry; the checks still run. Deleting the run's `.good-vibes/runs/<id>/checks/` folder forces
  the next gate to run its fixes again.
- **Sandbox refuses the temp folder.** A harness whose sandbox blocks writes under `.good-vibes/` inside the worktree
  would fail every agent-run check. We would see the `verify` command fail with a permission error; the fallback is to
  let `[implement.verify] env` override the temp path.
- **The git ceiling hides a repository a check wants.** A check that runs git from inside the run temp folder no longer
  discovers the worktree's repository, which is the point: a tool that treats its temp dir as a clean workspace must
  not find one. A check that copies a repo under temp still finds that copy; one that needs the worktree's repo must
  run from the worktree.
- **Pinned `PATH` hides a tool.** The agent's shell may find a tool that the binary's `PATH` does not, or the other way
  round. The gate already runs with the binary's `PATH`, so the agent now sees the gate's view, which is the one that
  decides approval.
- **Agents ignore the command.** Workers may keep running raw commands. That costs what it costs today, no more. Watch
  transcripts for raw `go test` calls and tighten the prompt if they persist.
- **Digest cost on big repos.** `ls-files` and `status` run per check per gate. If they show up in gate timing, compute
  the digest once per gate and filter per check.
- **Config changes mid-run.** The agent command reads current config; the gate reads the run's loaded config. A
  changed command text yields a different key, so the worst case is a miss, never a false hit.

## TODO

Effort: medium (crosses the gate, run state, CLI, prompts, and every check view, with one subtle invariant: the key
must cover every input a reused pass depends on)

### Phase 1: Run every check in one run environment

- [x] Add `Env` and `Exec` to `gate.Options` and route every fix and check command through them. Build the env profile
      at run start (binary `PATH`, temp variables at `<worktree>/.good-vibes/tmp/`, then `[implement.verify] env`),
      give each lane its own, save it in run state, and pass it from `verifyCommands` for task, phase, integration, and
      final gates. Test that every command sees the profile and that an old state without one loads. Docs: the env
      profile and `[implement.verify] env` in `docs/concepts/orchestrated-runs.md` and `docs/reference/config.md`.

### Phase 2: Reuse passes in the gate

Effort: hard (the reuse key and race guard decide whether a stale pass can approve broken code)

- [x] Add the input digest, the key, and the run check store; have `gate.Run` look up and record passes, recompute the
      key after each check, never record failures, and skip the fix step on an unchanged tree. Pass the store from task,
      phase, and integration gates and none from the final gate. Test hits, misses on path, command, and env changes,
      the race guard, the no-paths rule, failures, the fix skip, and the final gate running fresh.
- [x] Show reuse everywhere a check appears: `reused` and `reused_from` on `CheckState` and the feed check, `✓ reused`
      in `CheckLine`, the reuse line in the verify log, `reused` in the reviewer summary, and the `↺` mark in the TUI and
      panel. Refresh goldens and validate the panel with `herdr-app check`. Docs: the check line and verify log in
      `docs/concepts/orchestrated-runs.md`, the `status --json` fields in `docs/reference/commands.md`, and the panel
      in `docs/guides/herdr.md`.

### Phase 3: Let agents run checks through the binary

- [x] Add `good-vibes verify [check...]` and `good-vibes verify --exec -- <command>`: find the run that owns the
      worktree, run named checks through `gate.Run` with the run's env and store (source `agent` plus the step label),
      run ad-hoc commands in the env without recording, and fall back to plain checks outside a run. Test run lookup
      from the run worktree, a lane worktree, a subdirectory, and no run, plus a recorded agent pass that the next gate
      reuses. Docs: the command in `docs/reference/commands.md`.
- [x] Rewrite `checksSection` and the gate-fix rule to point workers at `good-vibes verify` and `--exec`, and update the
      final worker prompt the same way. Test the rendered section for configured checks, quick forms, fix commands, and
      no checks. Docs: the worker checks paragraph in `docs/concepts/orchestrated-runs.md`.
