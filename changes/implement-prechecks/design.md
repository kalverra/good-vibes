# Design: Check run readiness before starting agents

## Context

Configuration is flattened into dotted leaves before decoding. A later layer replaces a scalar or list leaf, while maps
of structs combine naturally by key. Pre-checks therefore need named tables, not a command list: a list in project
config would replace the user's whole list.

`internal/implement` is already imported by both `cli` and `orchestrate`, and depends only on `change` and `config`. It
is the shared seam for a readiness judgment. The two execution paths differ:

```mermaid
flowchart TD
  CMD[implement command] --> DEP[dependency gate]
  DEP --> PICK[start or resume selection]
  PICK --> SINGLE[runSingle]
  PICK --> ORCH[runOrchestrated]
  SINGLE --> PREPARE[Prepare]
  PREPARE --> MARK[MarkStarted]
  MARK --> HARNESS[harness.Run]
  ORCH --> START[orchestrate.Start]
  START --> DEP2[repo + dependency gates]
  DEP2 --> LOCK[run claim]
  LOCK --> RECORD[new or resumed run record]
  RECORD --> SETUP[worktree setup]
  SETUP --> LOOP[agent loop]
```

A single session changes the proposal to `implementing` in `MarkStarted`. An orchestrated new run first writes its
record in `claimRun`, then creates its worktree in `setup`. Readiness must precede those mutations and every harness
call. A resumed run already has a record and worktree; a failed pre-check leaves both untouched.

`gate.Run` is not the right runner. It owns fixing checks, changed-file filtering and snapshots, pass reuse, verify
logs, and parallel reading checks. Pre-checks need none of those; they need per-check timeouts and remediation text.

Constraints:

- No pre-check failure creates an agent turn, a new run record or worktree, or an `implementing` status transition.
- Start and resume read the current merged user and repo checks. These are environment checks, not saved run settings.
- `--print` remains a read-only plan and does not execute pre-checks.
- Configured commands are trusted, like verify commands. "Read-only" is a configuration contract, not a sandbox.
- A future dependency wait must finish before pre-checks run, so a long wait cannot make their result stale.

## Approach

### Named config that merges by layer

Add a named map under `implement`:

```go
type ImplementConfig struct {
    // existing fields...
    PreChecks map[string]PreCheckConfig `toml:"pre_checks"`
}

type PreCheckConfig struct {
    Run      string `toml:"run"`
    Remedy   string `toml:"remedy"`
    Timeout  string `toml:"timeout"`
    Disabled bool   `toml:"disabled"`
}
```

```toml
[implement.pre_checks.focus]
run = "agents ticket status --check-focus"
remedy = "Clear the focus gate or allow this change, then rerun implement."
timeout = "10s"

# A project can suppress an inherited user check.
[implement.pre_checks.focus]
disabled = true
```

The example command is illustrative; the binary treats every command as configured text. Names use the existing
lowercase hyphenated config-name grammar. An enabled check requires non-empty `run` and `remedy`. `timeout` is optional,
defaults to 10 seconds, and must be a positive duration. A disabled check needs no command and never runs.

The existing leaf merge gives the desired behavior without a special merge hook: user and project names combine, a
same-named project entry overrides only the leaves it sets, and `disabled = true` suppresses an inherited check.
Execution sorts names so output and tests do not depend on map order. Add a commented example to the embedded defaults;
an absent map means no pre-checks.

### One small readiness runner

Add the runner to `internal/implement`, with one injectable execution seam:

```go
type PreCheckExec func(ctx context.Context, dir, command string) (string, error)

type PreCheckOptions struct {
    Dir    string
    Checks map[string]config.PreCheckConfig
    Exec   PreCheckExec // nil uses sh -c
}

func RunPreChecks(ctx context.Context, opts PreCheckOptions) error
```

The default executor runs `sh -c` from the main project root, inherits the process environment, and returns combined
output. The runner executes enabled checks sequentially in sorted-name order. Each gets its own timeout context. A
non-zero exit or timeout records a failure and the runner continues, so one call reports every unready condition. If the
caller cancels, the runner stops starting checks and returns the cancellation rather than misreporting it as an
environment failure.

The returned error is one formatted readiness report:

```text
pre-checks failed:
  focus: exit status 1
    focus gate denied this change
    next: Clear the focus gate or allow this change, then rerun implement.
  tools: timed out after 10s
    next: Install the repo tools and rerun implement.
```

Keep each check's combined output with its failure and indent it under the name. Passing checks print nothing. Empty or
whitespace-only command output is omitted. No results enter the run record or verify cache.

```mermaid
flowchart TD
  CFG[merged named pre-checks] --> SORT[enabled checks, sorted by name]
  SORT --> EMPTY{any checks?}
  EMPTY -->|no| OK[ready]
  EMPTY -->|yes| EACH[run with timeout in project root]
  EACH -->|pass| NEXT{another check?}
  NEXT -->|yes| EACH
  NEXT -->|no| OK
  EACH -->|fail| COLLECT[name + output + remedy]
  COLLECT --> NEXT
  EACH -->|caller canceled| CANCEL[return cancellation]
  NEXT -->|failures collected| ERR[one aggregated error]
```

### Call once on each execution path

For a single session, `runSingle` calls `RunPreChecks` after `Prepare` and before harness resolution or `MarkStarted`. A
failure therefore leaves the change `designed` and never invokes the harness.

For orchestration, add `PreCheckExec` to `orchestrate.Options` as the test seam. `Start` calls `RunPreChecks` after the
repo and dependency gates and before taking the run claim. The CLI leaves the exec nil; orchestration tests inject a
fake. This placement covers direct library callers as well as the CLI, covers new runs and resumes, and precedes
`claimRun`, worktree setup, dashboard-driven agent turns, and Herdr agent creation.

```mermaid
sequenceDiagram
  participant CLI as implement command
  participant ORCH as orchestrate.Start
  participant READY as implement.RunPreChecks
  participant STORE as run store
  participant AGENT as harness or Herdr agent

  CLI->>ORCH: confirmed start or resume
  ORCH->>ORCH: repo and dependency gates
  ORCH->>READY: current merged checks, main project root
  alt any check fails
    READY-->>ORCH: all failures with remedies
    ORCH-->>CLI: error; no claim or mutation
  else all pass
    READY-->>ORCH: ready
    ORCH->>STORE: claim and create or reload run
    ORCH->>AGENT: begin the existing loop
  end
```

Do not also call the runner in `runOrchestrated`; that would execute every check twice. Do not put the only call in the
CLI, because direct `orchestrate.Start` callers would bypass it.

### Rejected options

- **Reuse the verify gate.** It would either run readiness against changed-file and cache rules or require readiness
  options throughout the gate. Separate small runners keep both contracts clear.
- **Use a command list.** Existing list replacement would make repo config erase the user's global checks.
- **Run checks only for new orchestrated runs.** That misses the original command's single-session path and lets a
  resume trip a known environment failure again.
- **Add automatic fixes or a bypass flag.** Readiness stays explicit and safe; a person can edit or disable a check in
  config when it is wrong.

## Verification

- Config tests prove user and project names combine, sorted execution order is available, a same-named project entry
  overrides the intended leaves, and `disabled` suppresses an inherited check. Validate bad names, missing command or
  remedy, and zero, negative, or malformed timeouts. Check origins and `config show` for the new leaves.
- Runner tests cover no checks, all passing, several failures aggregated in name order, output and remedy formatting,
  working directory and inherited environment, per-check timeout, and caller cancellation.
- A single-session CLI test proves a failed check neither resolves a harness nor marks the change implementing; a pass
  reaches the existing session path.
- Orchestrated start tests prove a failure calls no harness and creates no run record or worktree. A dependency failure
  wins without executing pre-checks. A passing check reaches the existing run setup.
- An orchestrated resume test proves the current checks run again, a failure leaves the saved run unchanged and calls no
  harness, and a pass settles the existing turn path. Both `--print` paths execute no pre-check command.
- Run `go test ./...`, lint, and `good-vibes docs lint`.

## Risks

- **A bad global check blocks every project.** Layering, same-name overrides, and `disabled` provide an escape; config
  tests make those rules explicit and failure text names the check and remedy.
- **A partial same-name override surprises the author.** This follows the existing map-of-structs merge rule. Document
  it and test mixed user/project entries rather than introducing a second merge policy.
- **A command mutates the machine despite the read-only contract.** Commands are trusted configuration, as verify
  commands are. Docs state that no sandbox or changed-file guard applies.
- **A hung check stalls implement.** Every check has a bounded default timeout and respects caller cancellation; tests
  cover both.
- **A call-site mistake runs checks twice or skips direct callers.** Single and orchestrated paths each have exactly one
  owner, and tests count executions through the injected exec.
- **A failed resume damages the existing run.** Readiness runs before the claim and all saves; the resume test compares
  the record and confirms no harness call.

## TODO

### Phase 1: Gate single sessions with layered pre-checks

Complexity: medium (combines config layering, a new command runner, and the single-session mutation boundary) Risk:
medium (a bad check can block sessions, but config and CLI tests cover the failure without touching run state)

- [x] Add named `implement.pre_checks` config with user/project merging, same-name overrides, `disabled`, timeout
      validation, and the sequential readiness runner with aggregated failures. Wire it into single-session implement
      before harness resolution and `MarkStarted`, with tests for merging, validation, pass, failure, timeout,
      cancellation, and the unchanged proposal status. Add the `Pre-check` term to `GLOSSARY.md`; update
      `docs/reference/config.md` and `docs/concepts/implement-sessions.md`; amend `ARCHITECTURE.md`'s **Entry and flow**
      and **Config layering** sections for the new implement responsibility and config consumer.

### Phase 2: Gate orchestrated starts and resumes

Complexity: medium (places one shared check across CLI and library start/resume paths while preserving run claims and
existing records) Risk: medium (a wiring error can block or admit every orchestrated run, but tests directly prove
record, worktree, and harness behavior)

- [x] Run the same pre-checks in `orchestrate.Start` after repo and dependency gates and before the run claim, using an
      injected execution seam. Test new-start and resume pass/failure, no new record or worktree on failure, an
      unchanged saved run on failed resume, dependency-gate ordering, exactly one execution per attempt, and no
      execution under `--print`. Update `docs/concepts/orchestrated-runs.md` and `docs/reference/commands.md` with the
      start/resume and print behavior.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
