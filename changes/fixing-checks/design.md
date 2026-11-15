# Design: Let a check fix what it reports

## Context

- **Config.** `config.VerifyConfig` currently holds `Fix []string` and `Checks []CheckConfig` (`internal/config/config.go`). A
  check has `Name`, `Run`, `Quick`, and `Paths`. Reflection over the TOML tags also defines the accepted setting names, so
  removing `VerifyConfig.Fix` automatically makes an old gate-level `fix` key unknown; `merge` is the seam for replacing that
  generic error with migration instructions. `Clone`, `Empty`, profiles, and the final gate all use the same types.
- **Gate.** `gate.Run` (`internal/gate/gate.go`) snapshots the dirty worktree, runs the anonymous fixes, snapshots again,
  seeds one result per configured check, and runs applicable checks serially or in parallel. `Result.Checks` and every
  progress callback retain config indexes even when execution is parallel. `Result.Passed`, failure fingerprints, logs,
  summaries, and feedback already consume those named results.
- **Rewrite detection.** `worktreeSnapshot` records status and content for changed, deleted, and untracked paths. Comparing
  two snapshots catches a command modifying a file that was already dirty. The current gate attributes anonymous-fix writes
  to `Result.Fixed`, but aggregates every check's writes into `Result.Moved`; `lane.verifyCommands` turns the latter into the
  `move them to fix` warning.
- **Reuse.** `inputDigest` (`internal/gate/inputs.go`) hashes path/content identities matched by a check's `paths`; empty
  paths cover the whole tree, while ignored files and task notes are excluded. `resultKey` covers name, full command, pinned
  environment, and that digest. `runCheck` looks up the pre-run digest and currently records only a pass whose post-run
  digest still matches. The anonymous fix step instead records its post-fix whole-tree digest, regardless of exit status.
- **Worker and reviewer surfaces.** `good-vibes verify` selects named checks and calls the same `gate.Run` with the run's
  store and environment. Multi-name selection currently follows argument order. Worker prompts and integration/final prompts
  receive separate fix and check lists. `orchestrate.writeFeedbackExtras` adds fix paths to worker feedback, and
  `Result.Summary` supplies the reviewer's one-line verification result.
- **Fresh final gate.** `finalVerifyStep` deliberately passes a nil store. That remains the backstop against stale inputs;
  this change does not add reuse there.

```mermaid
flowchart LR
  CFG[VerifyConfig] --> GATE[gate.Run]
  CLI[good-vibes verify] --> GATE
  LANE[task, integration, final gate] --> GATE
  GATE --> SNAP[dirty-tree snapshots]
  GATE --> KEYS[path input digests]
  GATE --> STORE[passing check records]
  GATE --> LOG[log and worker feedback]
  GATE --> SUM[reviewer summary]
```

## Approach

### One named check shape

Add a boolean to `CheckConfig`; the same field name works in TOML and saved JSON:

```go
type CheckConfig struct {
    Name  string
    Run   string
    Quick string
    Paths []string
    Fix   bool `json:"fix,omitempty" toml:"fix"`
}
```

`fix = true` means the command may rewrite files. It does not mean the gate ignores failure: the fixing check's exit status
has the same `Passed`/`Failed` behavior as every other check. Copy the field in `VerifyConfig.Clone`; derive `Empty` only from
`Checks` once the old list is removed.

`gate.Record`, `gate.CheckResult`, and `gate.Result` become:

```go
type Record struct {
    // Existing pass fields...
    Changed []string `json:"changed,omitempty"`
}

type CheckResult struct {
    // Existing result fields...
    Changed []string // sorted paths written by this fixing check's original run
}

type Result struct {
    Checks []CheckResult // config order
    Moved  []string      // writes by unmarked reading checks, for the warning
}
```

Remove `Result.Fixed`, `Result.FixLog`, `runFixStep`, `runFixes`, and `fixResultKey` with the gate-level config field. Old fix
records become unreachable, which is harmless. Old ordinary check records remain valid; an absent `changed` field decodes as
no recorded rewrites.

During migration, `merge` recognizes a disallowed key ending in `.verify.fix` before its generic unknown-setting error. The
error names the origin and says to move each command into the sibling `checks` list with a unique `name`, its `run`, and
`fix = true`. This covers `implement.verify`, `implement.final.verify`, and a profile's final verify. Update the older bare
`verify = [...]` migration message so it no longer directs the operator back to a gate-level `fix` list. There is no silent
migration or deprecated second shape.

### Execute writers before readers

Partition applicable checks by `CheckConfig.Fix`, but never reorder `Result.Checks` or its progress indexes. Fixing checks
execute one at a time in config order. Only after the last one finishes do reading checks execute, using the existing serial
or parallel policy. A failed fixing check does not cancel later fixers or readers; cancellation still marks every check that
cannot start as failed with `canceled`, preserving the gate's current complete-report behavior.

Applicability must catch up with rewrites. Start with a copy of `Options.Changed`. Before each fixing check, apply
`skipCheck` to that evolving list, then append the paths that check reports changing. After the last fixing check, decide
which reading checks apply using the same augmented list. Thus a generator that writes `foo.go` activates a subsequent test
whose paths include `**/*.go`, even when the original diff only named the generator's template. `Changed == nil` continues to
mean no filtering. A reused fixing check contributes its stored `Changed` paths, since those outputs must exist for its
post-run input digest to match.

```mermaid
sequenceDiagram
  participant G as gate.Run
  participant F as fixing checks
  participant R as reading checks
  participant C as evolving changed paths
  G->>C: copy Options.Changed
  loop each fixing check in config order
    G->>F: skip check or run/reuse one check
    F-->>G: named result plus original run's changed paths
    G->>C: append those paths
  end
  G->>R: decide applicability from C, then run serially or in parallel
  R-->>G: results in config-indexed slots
```

For a live fixing check, take a dirty-tree snapshot immediately before and after that one command. Their difference is its
`CheckResult.Changed`; snapshots are never shared between two fixers, which keeps attribution exact. After every fixing check
finishes, retain the existing batch-level before/after snapshots for reading checks. Their difference populates only
`Result.Moved`, so an unmarked writer still passes but warns with the new instruction to set `fix = true`. Reuse does no new
write: it restores `Changed` from the stored record as provenance, and the reused heading distinguishes that original run
from the current gate.

### Reuse the tree a fixing check leaves

Keep pre-run lookup for every check. On a miss, the recording rule differs by kind:

1. Run the command and calculate its post-run `inputDigest` when a store exists.
2. Never record a failure or a canceled command.
3. For a fixing check, compute the result key again from the **post-run** digest and record the pass there. Include the sorted
   `Changed` paths, output tail, duration, source, and finish time already used by ordinary records.
4. For an unmarked check, keep the current pre-run-key equality rule. Its own covered-input writes, or a concurrent covered
   edit, still prevent recording.

The key still includes name, full command, pinned `KeyEnv`, and covered path/content identities. An unrelated edit reuses the
pass. A later edit to a covered input misses. A worker's `good-vibes verify lint` therefore records against the rewritten
inputs, and the next task gate finds that record instead of running the same fixer again. A failed fixer leaves no record, so
an unchanged tree retries it; this also removes the old anonymous fix step's failed-command skip bug.

`paths` are now the correctness boundary for both reads and writes: they must cover every file a fixing check consumes and
every file it may add, modify, or delete. Empty paths continue to cover the whole tree. This is a config contract, not a
runtime attempt to infer tool dependencies. Observed outputs outside the patterns are still reported, but later changes to
those outputs cannot invalidate the pass, so the docs must make the cost of an incomplete pattern list explicit.

```mermaid
flowchart TD
  A[pre-run digest and lookup] -->|hit| U[passed, reused; restore Changed]
  A -->|miss or no store| E[run command]
  E -->|failure| F[failed; record nothing]
  E -->|pass| D[post-run digest]
  D -->|fixing| P[store pass under post-run key with Changed]
  D -->|unmarked and digest unchanged| Q[store pass under pre-run key]
  D -->|unmarked and digest moved| N[passed; record nothing]
  P --> G[next ordinary gate can reuse]
  Q --> G
```

### Report writes and rehearse them by name

A fixing check's log section keeps its ordinary status, command, output, duration, and reuse note, then lists `Changed` paths.
The reviewer summary uses the check name, for example `lint changed: a.go, b.go`; a reused result shows its stored paths next
to the existing reused note rather than dropping the record of its work. Replace `writeFeedbackExtras`' anonymous `Fix
changed` line with one named line per fixing check, including when a different check caused the gate failure. Keep all failed
check tails and repeat fingerprints unchanged.

`lane.verifyCommands` continues to warn only for `Result.Moved`; change its wording from `move them to fix` to `set fix = true
for a check that may write`. Named fixing writes do not appear in that warning. There is no new status-feed or dashboard
shape: fixing checks use the existing queued/running/passed/failed/skipped rows, including the existing direct transition
from queued to passed for reuse.

`good-vibes verify` needs no separate fixing mode. Its normal log output exposes changed paths, its nonzero exit status still
reports failure, and its store participates in ordinary-gate reuse. Change `selectChecks` to validate the requested names and
return the selected set in **config order**, not argument order. Consequently `good-vibes verify reader fixer` still runs the
selected fixer first, and multiple selected fixers retain config order. Selecting only an unmarked check never pulls in an
unrequested fixer.

Worker prompts derive from the one check list. Mark fixing checks in the list and say they run first, serially, and may
rewrite files. The usual `good-vibes verify <name>` retry advice applies to a failed fixing check. Final-worker advice stays
on `verify --exec`: it shares the environment without recording a pass, and the final gate always executes its selected
commands fresh with a nil store.

### Living docs and shipped config

Convert this repo's `lint` check to `run = "golangci-lint run ./... --fix"` plus `fix = true`, and delete the gate-level list.
Update the embedded defaults example to the same shape; the init template carries no verify block, so its golden is unchanged.
The configuration reference documents ordering, gating,
reuse, migration, named rewrite reporting, and the requirement that `paths` cover writes as well as reads. The orchestrated-run
concept replaces its two-step fix/check descriptions, and the `verify` command reference explains post-fix reuse.

In `GLOSSARY.md`, redefine **Gate** as one ordered set of named steps with fixing checks first, and add **Fixing check** for a
check configured with `fix = true`. `ARCHITECTURE.md` needs no edit: the gate still owns fixes, checks, and the changed-file
guard; its package boundary does not move.

## Verification

Run `go test ./...` plus `good-vibes docs lint` and `good-vibes check fixing-checks`. Behavior must cover:

- **Ordering:** with interleaved config entries, every fixing check runs serially in config order before any reader; results
  and callbacks remain in config order for both parallel settings. A fixing failure is gated and does not cancel other
  checks; context cancellation still does.
- **Applicability:** unrelated changes skip a fixing check with `paths`; files written by a live or reused fixing check
  activate later matching fixers/readers; nil `Changed` keeps the run-everything behavior.
- **Attribution:** two fixers changing the same already-dirty file each report their own paths; rewrites appear in the named
  log section, worker feedback, and reviewer summary. A reused fixer retains that provenance without claiming a new write.
- **Unmarked writes:** an unmarked check still passes, emits the revised warning with its changed paths, and cannot record a
  pass when its covered inputs moved. A marked check doing the same write emits no warning.
- **Reuse:** a successful rewriter records under its post-run inputs and is not executed by the next gate; a worker-run fixer
  is reused by the task gate with its agent source. An unrelated edit reuses it, while a later covered input edit or command,
  path-content, name, or pinned-environment change misses.
- **Failure:** a failed fixing check records no pass and retries on an unchanged tree. An unmarked moving check retains the
  old no-record behavior. A nil store makes every final-gate check run fresh.
- **CLI selection:** named fixing checks print their paths, return failure correctly, and run before selected readers in
  config order even when arguments are reversed. Unknown-name errors still list the configured names; selecting one reader
  does not run other commands.
- **Migration:** task, final, and profile-final gate-level `fix` keys fail with origin and actionable check migration text.
  The old bare verify-list message remains valid. New `fix = true` values decode, clone, layer, and appear through config
  views without reviving gate-level `fix`.
- **End to end:** an orchestrated run with a fixer and a reader exercises both a live fix and a worker-recorded reuse. The
  run log, worker feedback, reviewer summary, stored record, and final changed-file behavior agree. The final gate's fresh-run
  behavior remains covered by its existing run-level tests.

## Risks

- **Incomplete `paths` can preserve stale generated output.** This is sharper than the existing read-only reuse risk. Mitigate
  it with the reads-and-writes config contract, examples, an invalidation test, and the fresh final gate. A wrong pattern list
  remains operator-visible in the check summary.
- **Accidental read/write overlap would corrupt results.** Serializing all fixing checks before every reader prevents races
  inside one gate. Ordering tests must observe actual execution, not just result order.
- **Dynamically changing applicability can leave incorrect rows.** Delay skip callbacks until each fixing check's turn and
  until all fixing checks finish for readers. Run-level row tests should confirm queued rows settle to the actual status.
- **Post-run recording can bless a tree edited concurrently with the command.** This is the same external-writer assumption
  the gate already makes; only post-run keyed fixers now rely on it. Cancellation/failure tests prevent the most damaging
  false pass, and no agent and gate are driven against one lane concurrently by the orchestrator.
- **Reuse can look like a fresh rewrite.** Keep original `Changed` paths tied to the record's source and timestamp in the log,
  and test that live versus reused wording is distinguishable.
- **Migration spans several layers.** Task, final, and profile-final fixtures must all assert the migration error so one old
  config path cannot degrade to a generic unknown key or silently drop fixes.

## TODO

Effort: medium (Coordinates ordering, rewrite attribution, and post-run reuse across the gate, CLI, run feedback, and config
migration while preserving existing progress and final-gate behavior.)

### Phase 1: Run and reuse fixing checks

- [x] Add `fix = true` to named checks and make the gate run fixing checks serially in config order before readers, including
  evolving path applicability, cancellation, stable result/progress indexes, and tests for ordering and fixer-produced paths.
- [x] Attribute each live fixing check's snapshot diff to its result and stored record; render named paths in the verify log,
  worker feedback, and reviewer summary, retain the warning only for unmarked writers, and test live and reused reporting.
- [x] Record successful fixing checks under their post-run covered-input digest, preserve the reader pre/post equality rule,
  make CLI selection config-ordered, and cover worker-to-task-gate reuse, staleness, failed-fixer retry, and fresh final gates.

### Phase 2: Remove the anonymous fix configuration

Effort: easy (Applies the established check shape across callers and docs; the reasoning is mostly exhaustive migration and
message consistency rather than new execution rules.)

- [x] Remove gate-level `Fix` and its gate/log paths, update all orchestration and prompt callers to the one check list, add
  actionable old-key migration errors for task/final/profile configs, convert this repo's own lint check, and update config,
  prompt, and run tests.
- [ ] Docs: update the config and command references, orchestrated-run concepts, init config template and golden, redefine
  **Gate** and add **Fixing check** in `GLOSSARY.md`, document that `paths` cover rewrites, and run docs lint.
