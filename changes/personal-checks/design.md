# Design: Satisfy the checks gate without adopting the repo

## Context

- **Config layers.** `config.Load` (`internal/config/config.go`) reads user, project (`good-vibes.toml`), and local
  (`good-vibes.local.toml`) files from `Options.Dir`, then env, profile, and flags. `Loaded.Origins` names the layer
  that supplied each key. `implement.verify.checks` and `implement.final.verify.checks` are lists, so the highest layer
  that sets one replaces it whole.
- **The gate predicate.** `orchestrate.GateChecksProblem(cfg)` (`internal/orchestrate/gatecheck.go`) returns a
  `*Warning` with the fixed `gateChecksRemedy` when both check lists are empty and `implement.require_checks` is true.
  It feeds three places: the built-in `project checks` pre-check, the `blocked:` line in `--print`
  (`internal/cli/implement.go`), and the `⛔` line on the start screen (`internal/tui/form.go`). Each start choice
  evaluates it against its own final-gate config (`StartChoice.gateProblem`).
- **Where checks are read.** The orchestrator loads config once in the main checkout and keeps it in `opts.Config`.
  Every gate in the run uses it, so the gate already sees local checks. But a worker runs `good-vibes verify <name>` in
  the run worktree, and `verify` loads from the worktree root (`c.loadFrom(root, …)` in `internal/cli/verify.go`). A
  worktree has no `good-vibes.local.toml`, so the names the prompt lists are missing there.
- **Ignore rules.** Only `init` writes `.gitignore` entries for `.good-vibes/` and `good-vibes.local.toml`
  (`gitignoreSections` in `internal/cli/init.go`). In a repo with no `init`, both show in `git status`. `gitx` has
  `CommonDir` and uses `check-ignore` in `worktree.go`, but has no helper that writes `info/exclude`.
- **Constraint from `trial-mode`.** Its design relies on commands in a run worktree *not* seeing the main checkout's
  local file, so trial mode stays off there. This change must not make every worktree command read local config. Only
  `verify` in a run worktree gets it. `trial-mode` also plans an `info/exclude` helper in `gitx`; this design defines
  it, and whichever change lands second reuses it.
- **Configure skill.** `internal/templates/files/skills/configure/SKILL.md` is the source. `good-vibes guide configure`
  prints it, and `init` installs it as `.agents/skills/gv-configure`. Step 1 says to edit only the project config.

```mermaid
flowchart LR
  MAIN[main checkout] -->|config.Load| OPTS[opts.Config<br/>project + local]
  OPTS --> GATE[run gates]
  WT[run worktree] -->|verify loads here| WCFG[project only]
  WCFG --> WORKER[worker's good-vibes verify name]
  WORKER -.->|unknown check| MISS[local check missing]
```

## Approach

### Keep the local file and run state out of git

Add one helper to `gitx`:

```go
// EnsureExcluded adds each path, relative to the repo root, to
// <git-common-dir>/info/exclude when git does not already ignore it and does
// not track it. It returns the entries it added. Repeat calls add nothing.
func (r *Repo) EnsureExcluded(paths ...string) ([]string, error)
```

`implement` calls it before it starts a session or a run, with `/.good-vibes/` and `/good-vibes.local.toml`, prefixed by
the project's path inside the repo. It does not call it for `--print`, which writes nothing. An adopted repo already
ignores both through `.gitignore`, so the call adds nothing there. A failure to write is a warning, not a refusal: a
visible file is worse than a hidden one but better than a blocked run. `info/exclude` lives in the common git dir, so
every worktree of the repo reads it.

```mermaid
flowchart TD
  START[implement, not --print] --> ENS[EnsureExcluded .good-vibes/, good-vibes.local.toml]
  ENS --> IGN{already ignored?}
  IGN -->|yes| SKIP[skip]
  IGN -->|no| TRK{tracked?}
  TRK -->|yes| SKIP
  TRK -->|no| ADD[append to info/exclude]
  ADD --> OK[run starts]
  ENS -.->|write error| WARN[warning, run starts]
  WARN --> OK
  SKIP --> OK
```

**Rejected: write the exclude from `config.Load`.** Loading config must not write files. **Rejected: a new command.**
The person runs `implement` anyway, and that is when `.good-vibes/` appears.

### Let `verify` in a run worktree see local checks

Add `LocalDir string` to `config.Options`. When it is set, `Load` reads the local layer from
`filepath.Join(LocalDir, LocalFile)` instead of `Dir`. Nothing else changes.

`verify` sets it only when `verifyTarget` finds a run that owns the worktree. `LocalDir` is the main checkout's project
dir, which `verifyRoots` already resolves from the common git dir. A run worktree is rooted at the project, so its path
inside the worktree and the main checkout match. Every other command keeps loading from its own dir, which keeps the
`trial-mode` constraint.

```mermaid
sequenceDiagram
  participant W as worker
  participant V as verify (in worktree)
  participant S as run store
  participant L as config.Load
  W->>V: good-vibes verify lint
  V->>S: FindWorktree(root)
  S-->>V: run found
  V->>L: Dir=worktree, LocalDir=main project dir
  L-->>V: project from branch + local from main
  V-->>W: runs lint
```

**Rejected: save checks in the run record.** It would freeze checks for the run, which is a bigger change than this one
needs. The gate re-reads main's config on resume, and so will `verify`.

### Point the refusal at the private path

`GateChecksProblem` gains the adoption fact:

```go
func GateChecksProblem(cfg config.Config, adopted bool) *Warning
```

`adopted` is true when `<project dir>/good-vibes.toml` exists (`config.HasProjectFile(dir)`). The remedy for an
un-adopted repo is:

```text
no checks in implement.verify or implement.final.verify; add the repo's own checks to good-vibes.local.toml (good-vibes guide configure), or set implement.require_checks = false
```

An adopted repo keeps today's remedy. All three surfaces read the same `Warning`, so they agree. `StartChoice` carries
`adopted` the way it carries `cfg`.

### Say where the checks came from

Add `func (l Loaded) ChecksFrom() []Origin`: the distinct origins of `implement.verify.checks` and
`implement.final.verify.checks` for each list that is not empty. `--print` writes one line after `final verify`:

```text
checks from local: good-vibes.local.toml
checks from project: good-vibes.toml, local: good-vibes.local.toml
checks none
```

The CLI passes the same text to the start screen, which shows it beside the `⛔` line. When a choice's final-gate config
comes from a profile or rating overlay, the final list's origin is that profile.

### Configure picks the target

The skill's first step becomes: if `good-vibes.toml` exists, edit it as today. If not, write checks to
`good-vibes.local.toml`, and do not create `good-vibes.toml`. The rule against copying other layers into the project
file stays. The skill already tells the agent to read the repo and run each check with `good-vibes verify`; that step
now also applies to the local file. The report names the file it wrote.

```mermaid
flowchart TD
  SKILL[gv-configure] --> HAS{good-vibes.toml exists?}
  HAS -->|yes| PROJ[edit good-vibes.toml]
  HAS -->|no| LOC[write good-vibes.local.toml]
  PROJ --> VER[good-vibes verify each check]
  LOC --> VER
  VER --> RUN[implement: exclude added, gate passes]
```

## Verification

- `good-vibes verify` (lint, tests, docs lint) passes.
- **Exclude, scratch repo, no `init`.** Write `good-vibes.local.toml`, start an orchestrated run, and assert
  `git status --porcelain` is empty and `info/exclude` holds both entries. A second start adds nothing. A repo whose
  `.gitignore` already lists both gets no new lines. A tracked `good-vibes.local.toml` gets no entry. A project in a
  subdirectory gets prefixed entries. `--print` writes no `info/exclude`.
- **Worktree verify.** Start a run whose only checks are in the main checkout's local file. In the run worktree,
  `good-vibes verify <name>` runs the check and `good-vibes verify` lists it. `config show` in the same worktree does
  not show local values.
- **Refusal text.** With no checks: no `good-vibes.toml` prints the local-file remedy; with an empty `good-vibes.toml`
  prints today's remedy. `--print`, the start screen, and the pre-check show the same text.
- **Source line.** `--print` shows `checks from local: good-vibes.local.toml` with only local checks, both origins with
  both, and `checks none` with neither. The start plan characterization test covers each.
- **Manual.** In `panoptikon`, follow `good-vibes guide configure` from a clean tree. The run starts, workers' `verify`
  calls pass, and `git status` stays empty.

## Risks

- **Exclude written for the wrong path.** A wrong prefix hides nothing, and the file shows in `git status`. The
  subdirectory test catches it.
- **`verify` and the gate disagree.** If `LocalDir` resolves wrong, a worker gets "unknown check" while the gate runs
  it. The worktree verify test catches it, and the worker's turn log shows it in a real run.
- **Local reach widens by accident.** If `LocalDir` leaks into `loadFrom` for every command, trial mode would turn on
  inside run worktrees. Only `verify` sets it, and a test asserts `config show` in a worktree has no local values.
- **The skill writes the committed file in an un-adopted repo.** The skill rule is the only guard. The manual run in
  `panoptikon` checks that `git status` stays empty.
- **`.git` is read-only in an agent sandbox.** The exclude write fails with a warning, and the run still starts. The
  person sees the files in `git status`, which is today's behavior.

## TODO

### Phase 1: Keep local checks private and visible to workers

Complexity: medium (spans gitx, config loading, and the verify worktree lookup, and must respect the trial-mode rule
that other worktree commands do not read local config)

Risk: medium (writes to the repo's info/exclude and changes which config a worker's verify sees; real git fixtures cover
both)

- [x] Add `gitx.Repo.EnsureExcluded` and call it from `implement` before a session or run starts, not on `--print`, with
      `/.good-vibes/` and `/good-vibes.local.toml` prefixed by the project's path in the repo. A write error is a
      warning. Test it in scratch repos: no `init`, already ignored, tracked local file, subdirectory project, repeat
      call. Change the local layer line in `docs/concepts/configuration.md` to say it is kept out of git by `.gitignore`
      after `init`, or by `info/exclude` when `implement` starts.
- [x] Add `config.Options.LocalDir` and set it in `verify` only when the worktree belongs to a run, to the main
      checkout's project dir. Test that `verify <name>` in a run worktree runs a check defined only in the main
      checkout's local file, and that `config show` there shows no local values.

### Phase 2: Lead people to the private path

Complexity: low (one predicate signature, one origin helper, and text, all following the existing gate wiring)

Risk: low (output text and a skill rule; characterization tests on the start plan cover each case)

- [x] Add the `adopted` argument to `GateChecksProblem` with the local-file remedy, add `Loaded.ChecksFrom`, print the
      `checks from` line in `--print`, and show it on the start screen. Update the `--print` text in
      `internal/cli/reference.go`, the `project checks` row in `docs/concepts/orchestrated-runs.md`, and the refusal
      paragraph in `docs/guides/getting-started.md` to lead with `good-vibes.local.toml` for an un-adopted repo.
- [x] Change step 1 of `internal/templates/files/skills/configure/SKILL.md` to pick `good-vibes.toml` when it exists and
      `good-vibes.local.toml` when it does not, and to name the written file in the report. Refresh the repo's managed
      `gv-configure` copy so `good-vibes check` reports no drift.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
