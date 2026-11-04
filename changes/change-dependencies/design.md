# Design: Let a change depend on other changes

## Context

- **Front matter.** `change.Meta` (`internal/change/proposal.go`) is parsed with `KnownFields(true)`, so an unknown key
  such as `depends_on` fails to load today. The key is snake case like `accepted_by`.
- **Closed changes.** `good-vibes done` (`internal/cli/done.go`) writes the ADR to
  `<DocsDir>/<docs.types.decision.dir>/<slug>.md` and deletes the change folder. After that, the ADR file is the only
  sign the change existed. The ADR path logic lives inline in `done.go`.
- **Implement entry points.** `good-vibes implement` (`internal/cli/implement.go`) reaches the work through three paths:
  `printRunPlan` (`--print`), the session path through `implement.Prepare`, and the orchestrated path through
  `chooseResume` and the start screen, then `orchestrate.Start`. `orchestrate.Start` (`internal/orchestrate/run.go`) is
  also a library entry point. Acceptance is checked in `implement.Validate`.
- **Main tree vs worktree.** `runner.prepare` calls `implement.Validate` with the run worktree's change store. A
  worktree branches from main when the run starts. If a dependency closes on main after that, the worktree still shows
  it as active. So dependencies must be read from the main tree, never from a run worktree.
- **Check.** `check.Change` validates one change. `check.All` and `check.Changes` validate all active changes.
  `good-vibes check <slug>` calls `check.Change` plus doc checks.
- **Status.** `printStatusTable` and `printStatus` (`internal/cli/change_cmds.go`) print the table and one change.

## Approach

### Front matter

Add one field to `change.Meta`:

```go
DependsOn []string `yaml:"depends_on,omitempty"`
```

`good-vibes propose <slug> --depends-on a,b` writes the list into the scaffolded front matter. People and agents can
also edit the list by hand at any point. The proposal template does not show the key, so changes without dependencies
stay unchanged.

### One module resolves dependencies

A new file, `internal/change/depends.go`, owns the rules. It reads the main tree's change store and the decisions
folder, and nothing else.

```go
// Dependencies resolves depends_on lists against the main tree.
type Dependencies struct {
	store        *Store // the main tree's changes
	decisionsDir string // where `done` writes ADRs; "" when no decision type is set
}

type Dependency struct {
	Slug   string
	Status Status // the active change's status; "" when closed or missing
	Closed bool   // its ADR exists in decisionsDir
}

func (d Dependency) Met() bool     // Closed, or Status == StatusDone
func (d Dependency) Missing() bool // not active and not closed

func NewDependencies(store *Store, decisionsDir string) Dependencies
func (d Dependencies) Resolve(meta Meta) ([]Dependency, error) // in list order
func (d Dependencies) Unmet(meta Meta) ([]Dependency, error)    // Resolve, filtered to !Met
func (d Dependencies) Problems(slug string, meta Meta) ([]string, error)
```

- **Met means done.** A dependency is met when its ADR exists, or when its proposal status is `done` (a change can sit
  at `done` before `good-vibes done` removes the folder). Every other status is unmet, `implementing` included.
- **The active folder wins over a stale ADR.** If both exist (a slug reused after closing), the active change's status
  decides.
- **`Problems`** returns plain messages for `check`:
  - a slug that fails `ValidateSlug`;
  - a duplicate entry;
  - the change depending on itself;
  - a missing slug;
  - a cycle through active changes, reported as `a -> b -> a`.

  Cycle search walks `depends_on` across active changes only, because a closed change cannot depend on anything open. A
  rejected dependency is a problem too: it will never be done, so the dependent can never run.

A small config helper replaces the inline path logic in `done.go`, so `done` and `Dependencies` agree on where ADRs
live:

```go
func (c Config) DecisionsDir(projectDir string) (string, bool) // false when no "decision" doc type exists
```

### The implement gate

One function in `internal/implement` turns unmet dependencies into an error:

```go
// CheckDependencies returns an error naming every unmet dependency of slug,
// read from the main tree at projectDir.
func CheckDependencies(projectDir string, cfg config.Config, slug string) error
```

The error lists each unmet dependency with its state and says what to do:

```text
change "run-view" depends on unfinished changes:
  usage-rollup (designed)
  ghost-change (not found)
finish them and close them with `good-vibes done <slug>`, or edit depends_on in changes/run-view/proposal.md
```

It is called in two places, both with the main project dir:

- **`good-vibes implement`**, right after loading the change and before the start screen, `chooseResume`, the session
  path, or a run starts. The person never picks agents only to be stopped after. `--print` does not stop. It prints a
  `waits on: usage-rollup (designed)` line and the plan, because `--print` changes nothing.
- **`orchestrate.Start`**, before the new-run and resume branches split, so library callers and resumes hit the same
  gate. `runner.prepare` keeps validating the worktree copy for content and does not check dependencies.

Rejected: putting the gate inside `implement.Validate`. Validate also runs on the worktree store, where a dependency
closed on main still looks open, so resumes would be blocked by mistake.

Rejected: a `--force` flag. The proposal rules it out. Editing `depends_on` is the override, and it leaves a record in
the diff.

### Check

- `check.Change` gains a `Dependencies` argument and appends a `depends` finding (severity error) for each message from
  `Problems`. The `good-vibes check <slug>` and `check.All` paths both build one `Dependencies` from
  `cfg.ChangesDir(dir)` and `cfg.DecisionsDir(dir)`.
- An unmet but valid dependency is not a finding. Waiting is a normal state.

### Status

- **Table.** The STATUS cell gains `(waiting)` when any dependency is unmet, next to the existing `(run)` suffix:
  `designed (waiting)`.
- **One change.** `good-vibes status <slug>` prints one line per dependency after the status line:
  `depends on: usage-rollup (designed)` or `depends on: usage-rollup (done)`.
- The status feed and Herdr panel do not change. `run-view` reshapes the feed and can add dependencies then.

## Verification

- **Table tests for `Dependencies`**:
  - no dependencies;
  - dependency closed by ADR;
  - dependency active at each status, where only `done` is met;
  - missing slug;
  - active folder and ADR both present, where the folder wins;
  - no decision doc type, where only active changes resolve;
  - rejected dependency;
  - each `Problems` case: bad slug, duplicate, self, missing, two-change cycle, three-change cycle, rejected.
- **CLI, new run.** In a temp project, `b` depends on `a` and `a` is `designed`.
  `good-vibes implement b --style orchestrated --no-pick` exits non-zero, names `a (designed)`, and starts no harness
  (the fake harness records no request). The same holds for the session style.
- **CLI, after close.** Close `a` with `good-vibes done a --force`. The same command for `b` starts.
- **Resume.** Start `b` with no dependencies, stop it, add `depends_on: [a]` with `a` designed, and resume. The resume
  stops at the gate. Close `a` on main only (the run worktree still holds `a`'s folder) and resume again. It proceeds,
  which proves the gate reads the main tree.
- **`--print`.** It prints `waits on: a (designed)` and the plan, exits zero, and writes nothing.
- **`orchestrate.Start`.** Called directly with an unmet dependency, it returns the gate error before creating a
  worktree. `git worktree list` is unchanged.
- **Check.** `good-vibes check` reports a missing slug and an `a -> b -> a` cycle with rule `depends`.
  `good-vibes check b` reports only `b`'s problems.
- **Status.** The table shows `designed (waiting)` for `b`. `good-vibes status b` lists `depends on: a (designed)`.
- **Propose.** `good-vibes propose c --depends-on a,b` writes `depends_on: [a, b]`, and `good-vibes check c` passes.
- `go test ./...`, `golangci-lint run ./...`, and `good-vibes docs lint` pass.

## Risks

- **Reading the wrong tree.** A caller that passes a worktree dir to `CheckDependencies` blocks resumes after a
  dependency closes. Both call sites pass the main project dir, and the resume test above catches a regression.
- **ADR moved or renamed.** A dependency is found closed by its ADR file name. If someone renames an ADR file, the
  dependency reads as missing, and `check` reports it. The fix is to restore the name or edit `depends_on`.
- **No decision doc type.** Projects without `[docs.types.decision]` cannot detect closed changes. Every closed
  dependency reads as missing, and `check` says so. This matches `done`, which refuses to run without that type.
- **Strict front matter.** Older binaries reject `depends_on`. This repo has no compatibility promise, and every
  contributor builds from source.

## TODO

### Phase 1: Resolve and check dependencies

- [ ] Add `Meta.DependsOn`, `Config.DecisionsDir` (and switch `done.go` to it), and `internal/change/depends.go` with
      `Dependencies`, `Resolve`, `Unmet`, and `Problems`, with table tests for every case in Verification. Wire
      `Problems` into `check.Change`, `check.All`, and `good-vibes check <slug>` as `depends` findings, with CLI tests
      for a missing slug and a cycle. Document `depends_on` in the proposal front matter list in
      `docs/concepts/change-lifecycle.md` and the `depends` rule in `docs/reference/commands.md`.
- [ ] Add `--depends-on` to `good-vibes propose`, writing the list into the scaffolded front matter, with a CLI test.
      Update the `propose` entry in `docs/reference/commands.md`.

### Phase 2: Stop implement on unmet dependencies

- [ ] Add `implement.CheckDependencies` and call it from `good-vibes implement` before the start screen, resume picker,
      session path, or run, and from `orchestrate.Start` before the new-run and resume branches. Make `--print` print a
      `waits on:` line instead of stopping. Add the new-run, session, after-close, resume, `--print`, and direct `Start`
      tests from Verification. Describe the gate in `docs/concepts/change-lifecycle.md` and the `implement` entry in
      `docs/reference/commands.md`.
- [ ] Show waiting changes in `good-vibes status`: the `(waiting)` suffix in the table and `depends on:` lines for one
      change, with CLI tests. Update the `status` entry in `docs/reference/commands.md`.
- [ ] Docs: add `depends_on` to the propose and design guidance in `AGENTS.md` and `.agents/skills/propose`, so agents
      record the order between changes in front matter instead of prose. Run `good-vibes docs lint`.
