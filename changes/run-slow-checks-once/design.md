# Design: Run each slow check once per real change

## Context

**Why `race` was never reused.** The final gate cannot reuse anything. `finalGate` calls `verifyCommands` with a nil
store, and the doc comment on `verifyCommands` says so: "The final gate passes its own gate config and no store, so it
always runs fresh." The config reference repeats it ("The final gate passes no store and always runs fresh"). So whether
a fix touched Go files did not matter. Even an attempt whose inputs matched the previous one byte for byte reran all of
`go test -race ./...`. The `GOFLAGS = "-count=1"` pin in `[implement.final.verify.env]` then makes Go rerun every
package too. In `hold-blocked-turns` that came to 9 runs of 1m32s to 1m51s, 15m in total, with `reused: 0` in
`gate_checks`.

**Why the worker's slow commands went unnoticed.**

- `verifyHints` (`internal/orchestrate/prompt.go`) already tells a task worker to run full checks through
  `good-vibes verify <name>`, and the final worker to use `good-vibes verify --exec -- <command>`. The worker ignored
  it.
- The command record (`internal/orchestrate/commands.go`) tags a raw command with a check only when its normalized text
  equals the check's `run` exactly. The run's three slowest commands carried no tag:
  - `go test -race ./internal/orchestrate/ -count=1`, 2 runs, 17m;
  - `go test ./internal/orchestrate/ ./internal/cli/ -count=1`, 1 run, 12m;
  - `go test ./internal/orchestrate/ -count=1`, 3 runs, 2m.
- Each one narrows a configured check (`race`, `test-runs`) and adds `-count=1`, which turns off Go's test cache.
- They ran in the worker's own shell, not in the run environment. So they did not warm the gate's cache either: the
  `temp-outside-tree` ADR explains that a different `TMPDIR` changes Go's cache keys.
- Nothing tells the worker what such a command cost.

**Constraints.**

- The gate stays language-agnostic. The `temp-outside-tree` ADR rejected injecting `-count=1` into `go test` commands,
  so the binary never rewrites a configured command.
- The final gate's freshness exists because Go's cache does not track outside state: `PATH` tools, `HOME`, the clock. A
  fresh run must still happen at least once per orchestrator process before the gate trusts any cache.
- `good-vibes verify` runs only `[implement.verify]` checks and records into the run's store. Final-only checks such as
  `race` are reachable only through `--exec`, which records nothing.

```mermaid
flowchart LR
  W[worker turn] -->|raw command| CR[command record: exact match only]
  CR -->|summary only| S[run summary: Duplicate work]
  FG[final gate attempt N] -->|store = nil| G[gate.Run]
  G --> RUN[every check runs, GOFLAGS=-count=1]
```

## Approach

Two independent parts: a nudge to the next worker prompt, and a fresh-once rule for the final gate.

### Part 1: hand runs and the nudge

A **hand run** is a raw shell command from a worker turn that does a configured check's job.

- `commandCheck` stays exact for the summary.
- A new `matchHandRun` also accepts a **family** match. A check's family is its `run` split into fields, up to (not
  including) the first field that is a path: it starts with `.`, `/`, or `~`, or contains `...`.
  - `go test -race ./...` → `go test -race`
  - `go test ./internal/orchestrate/ ./internal/cli/` → `go test`
  - `golangci-lint run ./... --fix` → `golangci-lint run`
- A raw command matches a family when its leading fields equal the family. The longest family wins, and ties go to
  config order.
- Both `[implement.verify]` and `[implement.final.verify]` checks take part, as `configuredChecks` already gathers them.
- A family match counts only when the run took at least `handRunFloor` (60s, a constant). A short narrow run is the
  quick feedback the prompt asks for.
- An exact match counts at any duration.

```mermaid
flowchart TD
  T[worker turn ends] --> C[turn's CommandRuns]
  C --> M{matchHandRun}
  M -->|exact full run| H[hand run]
  M -->|family match and >= 60s| H
  M -->|no match or short| X[ignored]
  H --> SAVE[cursor.HandRuns, saved with the turn]
  SAVE --> NEXT[next worker prompt for this lane]
  NEXT --> RENDER["## Checks you ran by hand"]
  RENDER --> CLEAR[cursor.HandRuns cleared once the prompt is sent]
```

The lane saves hand runs on the cursor (`HandRuns []HandRun`, with JSON `hand_runs`). That way a resume between turns
still nudges, and a lane in a parallel group nudges only its own worker. `HandRun` holds:

- `Command`: normalized text;
- `Check`: the matched check name;
- `Final`: true when the check is only in final verify;
- `Count` and `DurationMS`: summed per command within the turn;
- `Extra`: flag fields (starting with `-`) in the raw command that the check's `run` does not have, such as `-count=1`.

Every worker prompt builder calls one writer, `writeHandRuns`: the task prompt, the gate-fix prompt, the phase fix
prompt, the integration prompt, and the final worker template data. It renders:

```markdown
## Checks you ran by hand

- `go test -race ./internal/orchestrate/ -count=1` ran 2 times, 17m0s. It does the job of `race`, which the final gate
  runs on the whole change. Run a narrow form with `good-vibes verify --exec -- go test -race ./internal/orchestrate/`
  so it shares the gate's environment and cache. Leave out `-count=1`: the run environment keeps the cache honest.
```

- For a check in `[implement.verify]`, the line says `good-vibes verify <name>` records a pass the gate reuses.
- The `Extra` sentence appears only when `Extra` is not empty.
- The cursor is cleared when the prompt is written, and the clear is saved with the step, as other per-turn feedback is.

### Part 2: the final gate trusts the cache it filled

`CheckConfig` gains two keys. Both are valid only under `[implement.final.verify]`:

- `fresh`: the command that runs the check with every tool cache ignored. When set, the check opts in. Setting `fresh`
  equal to `run` opts a check into exact-input reuse only.
- `fresh_paths`: doublestar patterns for inputs the tool's cache can't see. When a matching file changes after the last
  fresh pass, the next attempt runs `fresh` again. Empty means only the first attempt in a process runs fresh.

`config` validation rejects `fresh` or `fresh_paths` on an `[implement.verify]` check, and `fresh_paths` without
`fresh`. A check without `fresh` behaves exactly as today.

```mermaid
stateDiagram-v2
  [*] --> NeedFresh: first final attempt in this process
  NeedFresh --> Trusted: fresh command passed (mark = digest of fresh_paths)
  NeedFresh --> NeedFresh: fresh command failed
  Trusted --> Reused: inputs digest equals a pass in the memory store
  Trusted --> Cached: inputs moved, fresh_paths digest unchanged → run command
  Trusted --> NeedFresh: fresh_paths digest moved
  Cached --> Trusted: passed
  Cached --> NeedFresh: failed (next attempt proves it fresh)
  Reused --> Trusted
```

How the parts fit:

- **gate package.**
  - `gate.Options` gains `FreshRun map[string]bool`, naming the opted-in checks that run their `fresh` command this
    attempt.
  - `runCheck` picks the command from `FreshRun`, but always keys the store by the check's `run`, because a fresh pass
    is at least as strong as a cached one.
  - `CheckResult` gains `Mode` (`fresh`, `cached`, or empty), and the verify log writes it:
    `race (passed, fresh, 1m40s)`.
  - `gate.InputDigest` is exported so the caller can digest `fresh_paths`.
  - A small `MemoryStore` implements `gate.Store`.
- **orchestrate final gate.**
  - The `runner` holds a `finalChecks` value for the process: a `gate.MemoryStore` and `marks map[string]string` (check
    name to the `fresh_paths` digest at its last fresh pass).
  - Before each attempt, `verifyFn` builds `FreshRun`: an opted-in check runs fresh when it has no mark, or when its
    current `fresh_paths` digest differs from the mark.
  - The final gate passes the memory store only when some check opts in. Checks without `fresh` skip lookup and record,
    so they keep today's always-fresh behavior even with a store present.
  - After the gate runs, each opted-in check that passed in `fresh` mode updates its mark. A failed opted-in check drops
    its mark, so the attempt after a failure proves the fix fresh.
- **Why memory, not the run's file store.**
  - A resume starts a new process, which runs fresh once again. That keeps the ADR's rule that tools on `PATH` or `HOME`
    may have changed while the run was stopped.
  - Task-gate passes, which run with a different environment, can never answer a final check.
  - No saved state changes.

```mermaid
sequenceDiagram
  participant F as finalGate verifyFn
  participant FC as finalChecks (process memory)
  participant G as gate.Run
  F->>FC: marks + fresh_paths digests
  FC-->>F: FreshRun{race: true} on attempt 1
  F->>G: Run(checks, Store=memory, FreshRun)
  G-->>F: race passed, Mode=fresh
  F->>FC: mark race = digest(fresh_paths)
  Note over F: attempt 2, fix touched internal/runview only
  F->>FC: digest unchanged
  FC-->>F: FreshRun{} (race trusted)
  F->>G: Run(..., FreshRun{})
  G-->>F: race passed, Mode=cached (Go reran runview and its importers)
```

**For a Go project, and this repo.**

- `-count=1` disables Go's test cache entirely, so a `fresh` built from it records nothing for the next attempt to
  reuse.
- The fresh form clears test results instead and lets Go record new ones:
  `fresh = "go clean -testcache && go test -race ./..."` with `run = "go test -race ./..."`. This repo then drops the
  gate-wide `GOFLAGS = "-count=1"` pin, because the pin would also disable caching for the `run` form.
- The `defaults.toml` prose that recommends the pin now recommends `fresh` for Go projects and explains the trade.
- The final gate's checks get their own Go cache, so `go clean -testcache` never touches the user's shared cache. Final
  verify env values may use a `{run_cache}` placeholder, which the binary expands to a folder under the run's state
  directory. The folder lives as long as the run, across attempts and resumes, and goes when the run's state is cleaned
  up. This repo sets `GOCACHE = "{run_cache}/go"` under `[implement.final.verify.env]`. The binary knows nothing about
  Go: the placeholder is a plain path, the same way `{key}` is for ticket fetches.
- The first final attempt of a run pays one cold build of the race-instrumented packages into that cache. Later
  attempts, and attempts after a resume, build warm.
- The cheap `go run` docs checks opt in with `fresh` equal to `run`, so an attempt whose docs and Go inputs did not move
  reuses them.

**The final worker hint.** In `verifyHints(final)`, the sentence "The final gate always runs fresh, so this shares the
environment without recording a pass" becomes a statement of the new rule: the gate runs each check fresh once, then
trusts the cache this environment holds. A narrow `--exec` run warms that same cache.

**Rejected options.**

- **Pass the run's file store to the final gate.** Task-gate passes don't depend on final pins, and a pass saved before
  a resume would skip the post-resume fresh run.
- **Let `good-vibes verify race` record final passes from the worker.** The worker's run is not fresh by the gate's
  rule, and trusting it reopens the gap the pin closed. `--exec` already warms the cache safely.
- **`go clean -testcache` on the shared `GOCACHE`.** No cold build, but every first final attempt wipes the test results
  of every other worktree and project on the machine.
- **A private `GOCACHE` per final gate.** It pays the cold build on every gate entry, including each resume, instead of
  once per run.
- **Infer the family by tool, such as treating every `go test` as `test`.** That is language-specific. The path-boundary
  rule works from the configured command alone.

## Verification

- Hand runs:
  - a turn running `go test -race ./internal/orchestrate/ -count=1` for 61s against the configured `race` check yields
    one hand run with check `race`, `Final` true, and `Extra` `[-count=1]`;
  - the same command at 30s yields none;
  - an exact `go test -short ./...` at 5s yields one for `test`, with the `good-vibes verify test` wording;
  - a configured `quick` form yields none;
  - with a check family of `go test` and another of `go test -race`, the longer family wins.
- Prompt goldens:
  - the next task prompt, gate-fix prompt, phase fix prompt, and final worker prompt each carry
    `## Checks you ran by hand` once;
  - the turn after that carries none;
  - a resume between the two turns still renders it, from the saved cursor.
- Parallel lanes: a hand run in lane 2 renders only in lane 2's next worker prompt.
- Final gate, with a fake check counting invocations and recording which command ran:
  - attempt 1 runs `fresh`;
  - attempt 2 with no input change reuses the pass (`reused`, no invocation);
  - attempt 2 with a `paths` change but no `fresh_paths` change runs `run` and logs `cached`;
  - a `fresh_paths` change runs `fresh` again;
  - a failed cached run makes the next attempt fresh;
  - a check without `fresh` runs its `run` every attempt and is never looked up in the store.
- Resume: stopping after attempt 2 and resuming runs `fresh` on the next attempt.
- Config:
  - `fresh` under `[implement.verify]` fails validation, naming the key and the table;
  - `fresh_paths` without `fresh` fails;
  - `config show --origin` lists both keys;
  - the generated config reference shows them.
- This repo end to end: the final gate on a change that edits one package logs `race (passed, cached, …)` on attempt 2
  in well under the fresh time.
- `go test ./...`, `golangci-lint run ./...`, `good-vibes docs generate --check`, and `good-vibes docs lint` pass.

## Risks

- **A stale cached pass reaches the final gate.** Go's cache misses outside state such as a tool on `PATH`, `HOME`, or
  the clock. The window is one process, after a fresh pass in the same environment, so only a change to outside state
  within that window can slip through.
  - `fresh_paths` covers in-repo inputs Go doesn't track.
  - A resume always re-proves the gate fresh.
  - The verify log's `cached` mark shows which result a person is trusting.
- **The run cache grows.** A race build cache for this repo is a few hundred MB per run. It lives under the run's state
  folder and goes with it, so a person sees it in disk use of `.good-vibes/runs` until cleanup.
- **The first final attempt is slower.** It adds one cold race build, about the cost of one task gate's race build.
- **Family matching flags a legitimate long narrow run.** The nudge is advice in the next prompt and blocks nothing. The
  60s floor keeps routine narrow runs out.
- **The worker ignores the nudge, as it ignored the hint.** The nudge names the time spent, which the hint did not. If
  the end-of-run summary still shows the same duplicate work after this lands, the next step is a hard guard, outside
  this change.
- **The store key ignores the command form.** A fresh pass and a cached pass share one key on purpose. A bug that
  recorded a failed run as a pass would then hide a failure for one attempt. Gate tests cover the record path for both
  modes.

## TODO

### Phase 1: Nudge the next worker about hand runs

Complexity: medium (family matching on configured commands, a saved per-lane cursor field, and one writer threaded
through every worker prompt builder, including the final worker template)

Risk: low (it changes only prompt text and a saved advisory field; matching and every prompt path are covered by unit
and golden tests, and a wrong match only adds a paragraph)

- [x] Nudge a worker that ran a configured check by hand: add `matchHandRun` with exact and family matching, the 60s
      floor, and extra-flag detection; save the turn's hand runs on the lane cursor as `hand_runs`; render
      `## Checks you ran by hand` from one writer in the task, gate-fix, phase fix, integration, and final worker
      prompts, then clear the field once sent. Document `hand_runs` in its struct comments (the run-state reference is
      generated), and add the nudge to "Worker sessions and prompt context" in `docs/concepts/orchestrated-runs.md`.

### Phase 2: Let the final gate trust the cache it filled

Complexity: medium (a per-process fresh rule spanning the gate package's command choice and store key, final-gate
attempt marks, and config validation, with the always-fresh default to preserve)

Risk: medium (a wrong rule lets a stale pass through the last automated check before landing; fakes cover every
transition, but real tool-cache behavior is only exercised by this repo's own runs)

- [x] Add `fresh` and `fresh_paths` to final verify checks: validate them (final only, `fresh_paths` needs `fresh`); add
      `gate.Options.FreshRun`, `CheckResult.Mode`, an exported `gate.InputDigest`, and `gate.MemoryStore`, keying a pass
      by `run` in either mode; give the final gate a per-process memory store and fresh marks that run `fresh` on the
      first attempt, after a `fresh_paths` change, and after a failure. Log `fresh` and `cached` beside each check.
      Expand a `{run_cache}` placeholder in final verify env values to a folder under the run's state directory. Reword
      the final worker's verify hint, update the `fresh`/`-count=1` prose in `internal/config/defaults.toml` that feeds
      the config reference, and update the "Final gate" section of `docs/concepts/orchestrated-runs.md`.
- [x] Opt this repo in: in `good-vibes.toml`, give the final `race` check
      `fresh = "go clean -testcache && go test -race ./..."`, give `docs-generated`, `docs-names`, and `docs-fences`
      `fresh` equal to their `run`, set `GOCACHE = "{run_cache}/go"` under `[implement.final.verify.env]`, and remove
      the `GOFLAGS = "-count=1"` pin and its comment, replacing it with one that explains the fresh-once rule and the
      run-scoped cache.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
