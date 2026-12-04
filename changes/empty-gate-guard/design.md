# Design: Refuse an orchestrated run that has no checks to run

## Context

`orchestrate.Start` (`internal/orchestrate/run.go`) gates a run in this order: git repo and a commit, dependencies, then
`implement.RunPreChecks` before the run claim and worktree. `RunPreChecks` runs the configured
`[implement.pre_checks.<name>]` commands, then the `Builtin []implement.BuiltinCheck` list. Today that list comes only
from `recipeChecks` (`internal/orchestrate/recipecheck.go`), which adds signing, publish, and base-branch checks the
ship recipe needs. A failed check returns one formatted error with each remedy, and nothing is created.

Built-in checks have no config entry, so `disabled = true` cannot reach them; `recipeChecks` turns them on or off from
the recipe instead.

The gates' checks live in `config.Implement.Verify.Checks` and `config.Implement.Final.Verify.Checks`
(`config.VerifyConfig`, with `Empty()`). The built-in `gv-fix` step is prepended at run time when `auto_fix` is on and
is not in `Checks`. `runOrchestrated` (`internal/cli/implement.go`) applies the start screen's final-gate choice to
`cfg.Implement.Final` before it calls `Start`, so `Start` sees the config the run will use.

Two surfaces show a plan without starting:

- `printRunPlan` prints `final verify none` from `writeFinalPlan` and, as the orchestrated-runs concept doc says, never
  runs a check.
- The start screen (`internal/tui/form.go`) renders the meta lines and `pairWarnings()` under the review line, from
  `orchestrate.PreparedStart`, which `PrepareStart` builds for both surfaces.

```mermaid
flowchart TD
  CLI[cli runOrchestrated] --> START[orchestrate.Start]
  START --> DEPS[CheckDependencies]
  START --> PRE[implement.RunPreChecks]
  PRE --> CONF[configured pre_checks]
  PRE --> BUILTIN[recipeChecks: sign, pr, base, upstream]
  PRINT[cli printRunPlan] --> PREP[orchestrate.PrepareStart]
  TUI[tui start screen] --> PREP
  PREP --> WARN[PairWarnings]
```

## Approach

### One predicate, three surfaces

Add to `orchestrate`:

```go
// gateChecksName labels the built-in check in failures and plans.
const gateChecksName = "project checks"

// GateChecksProblem reports why a new run would be refused for having no
// project checks, or nil. It is nil when either gate has a check or
// implement.require_checks is false.
func GateChecksProblem(cfg config.Config) *Warning
```

The `Warning` text is the remedy:
`no project checks in implement.verify or implement.final.verify; run the gv-configure skill (good-vibes guide configure), or set implement.require_checks = false`.

- **Start.** `Start` builds `Builtin` as `gateCheck(opts)` followed by `recipeChecks(...)`. `gateCheck` returns no check
  for a resume (`opts.Plan != nil`): the person already started that run, and the run keeps the settings it saved. For a
  new run it returns one `BuiltinCheck{Name: gateChecksName, Remedy: ..., Run: ...}` whose `Run` returns an error when
  `GateChecksProblem(opts.Config)` is non-nil. It reports through the existing failure list, so it combines with any
  other failed check and creates no run record or worktree.
- **`--print`.** `PreparedStart` gains `Gate *Warning`, set from `GateChecksProblem(in.Config)`. `printRunPlan` writes
  `blocked: <text>` after the final plan lines when it is set. `--print` still runs no check; it evaluates config.
- **Start screen.** The form renders `PreparedStart.Gate` with `warnStyle` under the review line, before the pair
  warnings, prefixed `⛔` instead of `⚠`, in both orchestrated and profile choices; the single-session choice hides it.

```mermaid
flowchart TD
  CFG[merged config] --> PRED[GateChecksProblem]:::new
  PRED --> BI[gate builtin check, new runs only]:::new
  PRED --> PREP[PreparedStart.Gate]:::new
  BI --> PRE[RunPreChecks failure list]
  PREP --> PRINT[--print: blocked line]:::new
  PREP --> FORM[start screen: blocked line]:::new
  classDef new stroke-width:3px
```

### The switch

Add `implement.require_checks` (bool, default `true`) to `config.ImplementConfig` and `defaults.toml`. It follows the
usual layering, so a person can set it in user config, project config, a profile, `--set`, or the
`GOOD_VIBES_IMPLEMENT__REQUIRE_CHECKS` variable. A dedicated key is used because built-in checks have no
`[implement.pre_checks.<name>]` entry for `disabled` to act on; inventing a fake entry would need a `run` command and
confuse the merge rules.

### Sessions

`runSingle` is untouched. An interactive session runs no gate, and its prompt already says the project configures no
checks.

```mermaid
stateDiagram-v2
  [*] --> Plan: implement --style orchestrated
  Plan --> Refused: new run, no checks, require_checks
  Plan --> Running: checks present, or require_checks = false, or resume
  Refused --> [*]: run gv-configure or set the key
```

### Rejected

- **A warning only.** It is one line among a dozen in a plan most people never print.
- **A hard error in `PrepareStart`.** It would stop `--print` from showing the rest of the plan, and block the start
  screen from opening at all, hiding the profile and final-gate choices that might add checks.
- **Counting `gv-fix`.** It formats and regenerates; it tests nothing.

## Verification

- `orchestrate` tests for `GateChecksProblem`: both gates empty gives a warning; a verify check or only a final-verify
  check gives nil; `require_checks = false` gives nil.
- `Start` tests on a temp repo: a new run with no checks fails with the `project checks` name and remedy, and leaves no
  run record, claim, or worktree; it is listed together with a failing configured pre-check; a resume of a run with no
  checks proceeds; `require_checks = false` proceeds.
- Start plan characterization tests: the no-checks fixtures gain the `blocked:` line; fixtures with checks do not.
- TUI form tests: the blocked line renders for orchestrated choices and not for the single-session choice.
- Config tests: the default is `true`, and the env variable and `--set` override it.
- End to end: in the scratch repo from the proposal, `implement --style orchestrated --print` shows `blocked:`, a real
  start refuses before any harness launches, and after adding one `[[implement.verify.checks]]` both go through.
- `go test ./...`, `golangci-lint run ./...`, `good-vibes docs lint`.

## Risks

- **Test fixtures without checks.** Orchestrate and CLI tests that start runs with a bare config will now be refused.
  Fix them by setting `require_checks = false` in the shared test config helper, not per test, and keep one test per
  surface with the default on.
- **Screen and run disagree.** The start screen evaluates the default profile; a person who switches to a profile with
  checks sees a stale line. `Start` evaluates the final config, so the run itself is never wrong. The phase may
  recompute the line on profile change if the form already re-derives warnings per render, as `pairWarnings` does.
- **Existing users without checks.** Their next new orchestrated run stops with a remedy naming the key. That is the
  intended break, and the PoC status allows it.

## TODO

### Phase 1: Refuse a new orchestrated run with no project checks

Complexity: low (one predicate added to an existing built-in check list and two plan renderers that already show
warnings)

Risk: low (start, plan, form, and config tests cover each surface, a failed check already creates nothing, and resume is
excluded so no saved run is stranded)

- [x] Add `implement.require_checks` (default `true`) to config and `defaults.toml`, add `orchestrate.GateChecksProblem`
      and a `project checks` built-in check that `Start` runs before the recipe checks for new runs only, with tests.
      Set `require_checks = false` in the shared test config helper where fixtures start runs without checks. Add the
      row to the built-in check table in `docs/concepts/orchestrated-runs.md` and the key to `docs/reference/config.md`.
- [x] Add `PreparedStart.Gate`, print it as a `blocked:` line in `printRunPlan`, and render it on the start screen for
      orchestrated and profile choices, with characterization and form tests. Mention the refusal and `gv-configure` in
      step 5 of `docs/guides/getting-started.md`.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
