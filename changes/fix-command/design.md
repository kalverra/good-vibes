# Design: Add a fix command for mechanical drift

## Context

Four seams matter, and none of them writes mechanical fixes for a worker today.

- **`check` and `docs`.** `check.Docs` reads the tree and reports. The writers live in `docs` and `docs/generated`:
  `Scan.FixSummaries`, `Scan.PlanDates` with `SetClosedDates`, `Tree.WriteIndex` (writes `llms.txt`, type maps, area
  maps, and the nav file), and `generated.Render` with `generated.Write`. Each is reachable only through its own `docs`
  subcommand. `Tree.WriteIndex` overwrites a whole file from the docs scan, so it does not care what the file held
  before, including conflict markers.
- **The gate.** `gate.Run` runs every `fix = true` check first, one at a time, then the reading checks. The checks are
  shell commands from config, and a fixing check's writes join the changed-path list the later checks filter on.
  `lane.verifyCommands` is the one place a gate runs inside a run; `cli.verifyChecks` runs the same checks for a worker
  that calls `good-vibes verify`. A gate only runs when its config has checks, because callers test `VerifyConfig.Empty`
  first.
- **Merges.** `gitx.MergeTrees` three-way merges two trees as git objects and returns the merged tree plus the paths
  that conflicted, with markers written into those files. Lane landing (`landLane` in `group.go`) and base sync
  (`syncBase` in `sync.go`) both call it, and on any conflict both hand the run to an integration round. The forecast
  (`forecast.go`) calls it too, to warn early. An intermediate checkpoint that conflicts in `RebaseCheckpoints` already
  folds into a sync checkpoint with no worker turn.
- **Hooks.** The snippets in `internal/templates/files/hooks` run `rumdl check --fix` on staged Markdown and
  `good-vibes check --fast`. Nothing in them writes a derived docs file.

```mermaid
flowchart LR
  GATE[gate.Run] -->|shell| CFG[configured fix = true checks]
  CLI[docs index / generate / dates / lint --fix] --> DOCS[docs, docs/generated writers]
  HOOK[hook snippet] -->|rumdl + check --fast| CHECK[check: read-only]
  LAND[landLane / syncBase] --> MT[gitx.MergeTrees]
  MT -->|any conflict| ROUND[integration round]
```

## Approach

### The `fix` package

A new package, `internal/fix`, sits beside `check` in the flow layer. It imports `docs`, `docs/generated`, `gate`,
`gitx`, and `config`; nothing below it imports it, and `orchestrate` and `cli` call it. `check` stays read-only.

```go
type Options struct {
	ProjectDir string
	Config     config.Config
	Fast       bool     // skip generated regions, like check --fast
	NoChecks   bool     // skip the project's fix = true checks
	Changed    []string // repo-relative paths that scope the Markdown and check steps; nil means no filter
}

type Step struct {
	Name  string   // "adr-folders", "adr-summary", "adr-dates", "markdown", "checks", "generated", "index"
	Wrote []string // repo-relative paths this step changed
	Note  string   // why a step did nothing worth a write, such as "rumdl not installed"
}

func Run(ctx context.Context, opts Options) ([]Step, error)

// Derived rewrites only the whole-file derived outputs of the docs index.
func Derived(ctx context.Context, dir string, cfg config.Config) ([]string, error)

// IsDerived reports whether a repo-relative path is a derived file.
func IsDerived(cfg config.DocsConfig, rel string) bool
```

`Run` executes the steps in a fixed order. The order matters because later steps read what earlier ones wrote.

```mermaid
flowchart TD
  S0[1 adr-folders: PlanMoves + Relocate] --> S1[2 adr-summary: FixSummaries]
  S1 --> S2[3 adr-dates: PlanDates + SetClosedDates]
  S2 --> S3[4 markdown: rumdl check --fix on changed *.md]
  S3 --> S4[5 checks: gate.Run with only fix = true checks]
  S4 --> S5[6 generated: generated.Render + Write, skipped when Fast]
  S5 --> S6[7 index: Tree.WriteIndex, only when the project keeps one]
```

- **ADR folders** call the planner and the relocator that `docs area sync` calls, so the move rules and the link
  rewrites do not fork. The step runs first so every later step sees final paths, and it is a no-op when `docs.areas` is
  not declared or no decision type exists. Dates follow renames through git, so a move does not lose a `closed` date. A
  moved ADR and every file whose links were rewritten are reported as written paths.
- **Summaries and dates** call the same functions `docs lint --fix` and `docs dates` call, so their rules do not fork. A
  doc with no git history stays skipped and is reported in `Note`.
- **Markdown** runs `rumdl check --fix` over the changed `*.md` files when `rumdl` is on `PATH` and the project has a
  `rumdl.toml`, the same gate `check.Markdown` uses. A project with neither gets a `Note`, not an error. Change
  documents are always in the set, so a proposal or design an agent just wrote gets its reflow.
- **Checks** builds a `config.VerifyConfig` from the `fix = true` checks of `implement.verify.checks` and runs it
  through `gate.Run` with no store and the run's `Changed` filter. A failing fixer fails the step and `Run` continues,
  then returns the first failure after the last step, so one broken formatter does not hide the derived-file fixes.
- **Generated regions** run after the formatters, so the generator owns the final bytes of its region. Rendering
  commands can be slow (`go run`), which is why `Fast` skips the step.
- **Index** runs last because it reads front matter and dates the earlier steps may have written. It writes only when a
  file's bytes differ, so a second `Run` writes nothing. It also follows the rule `closing` uses to refresh indexes: it
  writes only when `docs/llms.txt` already exists or `docs.nav` is set, so a project that never kept an index does not
  gain one. That rule moves into one `docs` predicate that `closing`, `StaleIndexes`, and this step share.

`Run` is idempotent by construction: every step either compares bytes before writing or delegates to a tool that does.
The CLI prints one `wrote <path>` line per changed path and `ok` when nothing changed.

### The command

```text
good-vibes fix [--fast] [--no-checks] [--stage]
```

`--fast` skips the generated regions. `--no-checks` skips the configured fixers, for callers that run them already.
`--stage` is for hooks: after the run, `git add` each path the run wrote, but only when the path was already staged or
had no unstaged edit before the run, or when it is a derived file. A moved ADR stages its new path and the removal of
the old one under the same rule, applied to the old path. Any other written path is listed as `left unstaged: <path>` so
a partial `git add -p` never gets swept into the commit. With `--stage`, the changed set that scopes the Markdown and
check steps is the staged set; otherwise it is `gitx.Repo.ChangedFiles`. The command belongs to the `flow` group beside
`check`, so `docs/reference/commands.md` picks it up through the generated table.

### The gate step

The binary adds one fixing check to every gate it runs, ahead of the project's own. It is an ordinary
`config.CheckConfig` named `gv-fix`, so progress rows, logs, the changed-path hand-off, and `good-vibes verify gv-fix`
need no new code. The `gv-` prefix keeps the name off a project's own check called `fix`, such as an `eslint --fix`.

```go
// WithFix prepends the built-in gv-fix check to a gate config.
func WithFix(cfg config.VerifyConfig, docs config.DocsConfig, change string, final bool) config.VerifyConfig
```

- `final=false` runs `good-vibes fix --fast --no-checks`; `final=true` runs `good-vibes fix --no-checks`. A turn stays
  quick, and the final gate regenerates regions before its `docs-generated` check reads them.
- `Paths` cover the docs root, the change folder, `**/*.md`, `rumdl.toml`, and `good-vibes.toml`, so a turn that touches
  none of them skips it.
- The per-turn gate gets the check even when the project configured none, because only the final gate's `Empty` test
  decides whether a gate runs at all. A fresh `init` repo, which ships with no checks, therefore gets the fix on every
  turn. The final gate gets it only when it already has checks, so the wrapper never turns an off final gate on.
- A project that defines a check named `gv-fix` keeps its own and gets no built-in. This repo does that, with
  `go run ./cmd/good-vibes fix ...`, for the same reason its `docs` check does: the installed binary may predate the
  command.
- `implement.verify.auto_fix` (default `true`) turns the step off for both gates.

The wrapper is called at the places that choose a gate config: the per-turn call in `lane.go`, the final gate
(`final.go`), and the resync gate (`resync.go`), plus `cli.verifyChecks` so a worker's `good-vibes verify` runs what the
gate runs.

### Reaching new and upgraded repos

The rule is to put as little of this as possible in files the project owns. `update` never edits `good-vibes.toml`,
`rumdl.toml`, or a hook manager's file, so anything that lived there would reach only a repo that ran `init` after the
release.

| Surface | New `init` repo | Repo that runs `update` |
|---|---|---|
| `good-vibes fix` and `check` | Ships in the binary | Arrives with the binary |
| Gate step `gv-fix` and `auto_fix` | Code and the embedded default, so on from the first run | Same: no config edit, on at the next run |
| Skills and the `AGENTS.md` block | `init` writes the new text | `update` replaces it, so agents learn to run `fix` |
| `good-vibes.toml` | One comment names the step and `auto_fix` | Untouched, and it needs no edit |
| Hook manager file | `init` ends with a pointer to `hooks print` | `update` reads the file and prints a notice |

The gate step needs no migration because it is added in code to the gate the project already has. The embedded defaults
carry `auto_fix = true`, and a project file only matters when it sets `false`.

The hook is the one surface that cannot be added in silently, because it belongs to a third-party tool and to the
person. `update` reads the three manager files (`lefthook.yml` and `.lefthook.yml`, `.pre-commit-config.yaml`,
`.husky/pre-commit`) and, for one that runs `good-vibes check` but not `good-vibes fix`, prints one line:
`lefthook.yml runs good-vibes check but not good-vibes fix; run good-vibes hooks print lefthook and merge the new snippet`.
It writes nothing. A repo with no manager file, or none that mentions good-vibes, gets no line, and `init`'s last lines
add `Optional: good-vibes hooks print` so a new repo sees where hooks come from. `hooks print` keeps printing only.

Skills also change: `gv-configure` says the gate already runs the built-in fix, so it does not add a second docs-index
or Markdown fixer, and the implement, docs, propose, and design skills tell an agent to run `good-vibes fix` before
`good-vibes check <slug>` and to leave `llms.txt` to it.

### Derived-file conflicts

A derived file is a whole file the docs index writes: `<docs root>/llms.txt`, any `llms.txt` under it, any `areas/*.txt`
under it, and the path in `docs.nav`. `fix.IsDerived` decides this from config alone, with no scan, so it works on a
conflicted tree.

```mermaid
flowchart TD
  M[MergeTrees: ours, theirs] --> C{conflicts?}
  C -->|none| CLEAN[existing clean path]
  C -->|some| P[split: derived vs rest]
  P -->|rest empty| W[ResetToTree merged tree]
  W --> D[fix.Derived overwrites derived files]
  D --> CLEAN
  P -->|rest not empty| R[integration round, conflict list = rest]
  R --> V[gate runs the fix step, derived files regenerate]
```

- **All conflicts derived.** `landLane` and `syncBase` write the merged tree into the run worktree, call `fix.Derived`
  to overwrite the marked files, and continue down the clean path. No round is spent and no problem is saved, so there
  is no new state to resume.
- **Mixed conflicts.** The saved problem lists only the non-derived paths, and the integration prompt gets one line
  saying the derived files are rewritten by the gate and should be left alone. Regenerating at merge time would read a
  docs tree that still holds a conflicting hand-written doc, so the gate's fix step does it after the worker resolves
  the rest.
- **Forecast.** `forecast.go` drops derived paths from `Conflicts`, so the watch views stop warning about a conflict the
  binary will resolve.
- **Checkpoint rebase** is left alone. A derived-only conflict in an intermediate checkpoint already folds into a sync
  checkpoint without a worker turn.
- **Landing on the base branch** (`MergeBranch` in the main checkout) is unchanged. It aborts on conflict and leaves the
  tree as it was.

A derived file that conflicts is regenerated from the merged docs, so it is correct by construction. If a bug leaves it
wrong, the final gate's `docs-generated` check and `check`'s index warning still catch it.

### Rejected inside the design

- **Run the configured fixers from the built-in check.** The gate already runs them one at a time with their own paths
  and records; a second run inside `fix` would double every formatter. The built-in check passes `--no-checks`, and the
  command still runs them for a hook or a person.
- **Resolve derived conflicts at checkpoint-rebase time.** It needs tree surgery on trees that are not checked out, to
  save a worker turn the fold path already avoids.
- **Edit the hook manager's file from `update`.** It would make upgrades complete, but the file is the project's and the
  person's, in three formats, and a bad merge breaks every commit. A printed notice costs one paste.
- **Write a `gv-fix` check into `good-vibes.toml` at `init`.** Every existing repo would still need a migration, and a
  later change to the command would need another. The built-in check follows the binary.

## Verification

- **Idempotence.** In a fixture project with a stale `llms.txt`, a drifted generated region, a misfiled ADR whose area
  folder is wrong, an ADR with a multi-line summary and no `closed` date, and an unreflowed proposal, one `fix` run
  writes each. A second run prints `ok`, and `check` passes.
- **ADR folders.** A misfiled ADR moves to its area folder, relative links to it follow, and its `closed` date survives
  the move. A project with no `docs.areas` sees no move. The step gives the same moves as `docs area sync --dry-run` on
  the same tree.
- **Index rule.** A project with no `docs/llms.txt` and no `docs.nav` gains no index file from `fix`.
- **Order.** A configured `fix = true` check that rewrites an ADR summary leaves an `llms.txt` that matches it after the
  same run.
- **No tool, no failure.** Without `rumdl` or `rumdl.toml`, the markdown step reports a note and the run exits 0. A
  failing configured fixer exits non-zero but still writes the derived files.
- **Flags.** `--fast` leaves a drifted region alone. `--no-checks` runs no configured check. `--stage` restages a
  derived file and a cleanly staged doc, and leaves a file with an unstaged edit listed as left unstaged.
- **Gate.** A gate with one reading check runs `gv-fix` first and passes the changed paths on. An empty per-turn config
  still gets the built-in, and an empty final gate stays empty. A configured check named `gv-fix` suppresses the
  built-in, and one named `fix` does not. `auto_fix = false` drops it. A final gate runs the non-fast form.
- **Fresh `init` repo.** In a repo with only the `init` files and no configured checks, a run's per-turn gate shows a
  `gv-fix` row, and a Markdown file written unreflowed is fixed before the next check reads it.
- **Upgraded repo.** A repo whose `good-vibes.toml` predates the change runs the same `gv-fix` row with no edit.
  `update` leaves `good-vibes.toml`, `rumdl.toml`, and the hook file byte for byte, and prints the notice for a
  `lefthook.yml` that runs `good-vibes check` without `good-vibes fix`. It prints nothing for a file that already runs
  `fix`, for a file that never mentions good-vibes, or for a repo with no manager file. `init` ends with the
  `hooks print` pointer.
- **Hook snippets.** Each snippet runs `fix` before `check --fast`, and the template tests keep the three managers in
  step.
- **Merge, all derived.** Two lanes each add a doc, so both change `llms.txt`. Lane landing finishes with no integration
  round, and the landed `llms.txt` lists both docs and holds no marker. The same holds for a base sync after `main` adds
  a doc.
- **Merge, mixed.** A conflict in a Go file and in `llms.txt` saves a problem that names only the Go file. After the
  worker resolves it, the gate's fix step rewrites `llms.txt` and the combined verify passes.
- **Forecast.** A derived-only forecast conflict draws no warning.
- Standard: `go test -race ./...`, `golangci-lint run`, `good-vibes docs generate --check`, and `good-vibes check`.

## Risks

- **A write in the wrong file.** `fix` is the first command that rewrites unattended inside a hook. The `--stage` rule
  keeps a partial stage out of the commit, and every write is a byte-compared rewrite of a file a tool owns, so
  `git diff` shows exactly what moved. We would notice in review of the first dogfood runs.
- **An ADR moves under a worker.** `fix` now moves files. ADRs are written at close, so a run almost never has one
  misfiled mid-turn, and a move shows in the gate log and `git diff`. A worker that held the old path reads a missing
  file and reruns `docs get`. We would notice a `wrote` line for `docs/decisions` in a turn log.
- **A silent upgrade gap.** A repo that ignores the `update` notice keeps a hook with no `fix`. The gate step still
  works, so the cost is the old reflow round trip at commit time, not a broken run.
- **A slow gate turn.** The built-in step runs every turn. `--fast` skips the one slow step, and `Paths` skip the step
  when no doc or Markdown file changed. A run log with a `gv-fix` row over a few seconds is the signal.
- **The wrong binary.** The built-in check calls `good-vibes` from `PATH`. A run started by a newer binary than the one
  on `PATH` fails the `gv-fix` row with an unknown-command error. The failure is loud, it names the command, and a
  project can override the check by name, as this repo does.
- **A derived-path match that is too wide.** A hand-written `.txt` under a docs `areas/` folder would be treated as
  derived and overwritten on conflict. The pattern needs the file to sit under the docs root, and the index writes those
  folders, so a hand-written file there is already outside the convention. A test pins the exact patterns.
- **Resume.** The all-derived path saves no state, and the mixed path saves the same `IntegrationProblem` with a shorter
  list. A resume after a stop mid-round reads the saved list and re-runs the round as today.

## TODO

### Phase 1: Add the fix command

Complexity: medium (the command orders seven existing writers and a gate run, and each step must stay idempotent and
read the output of the one before it)

Risk: medium (the ADR folder step moves files and rewrites links across the docs tree, so a wrong move reaches more than
one file, while fixture tests cover idempotence, order, and the same moves `docs area sync --dry-run` plans)

- [x] Add `internal/fix` and `good-vibes fix` with the ADR folder, ADR summary, ADR date, generated region, and docs
      index steps in the fixed order, `--fast` to skip regions, and a `wrote <path>` report. Share the "project keeps an
      index" rule with `closing` and `StaleIndexes` in one `docs` predicate. A fixture test shows a second run writes
      nothing and that a misfiled ADR moves as `docs area sync --dry-run` plans. Docs: add the `flow`-group row through
      `good-vibes docs generate`, add `internal/fix` to the `covers` of `docs/reference/commands.md`, a short `fix`
      paragraph in its Changes section, the `fix` node and the line that `check` reports and stays read-only while `fix`
      is the one command that rewrites derived and mechanical files to `ARCHITECTURE.md` (the Code map diagram and the
      paragraph under it), and the glossary terms `Derived file` and `Fix`.
- [x] Add the markdown step and the configured-fixer step with `--no-checks`, scoped by the changed set, with tests for
      a missing `rumdl`, a failing fixer that still lets the derived files write, and a configured fixer whose output
      the index step then reads. Docs: extend the `fix` paragraph and `docs/guides/markdown.md` with the new steps.

### Phase 2: Run it in the gate and the hooks, and reach every repo

Complexity: medium (it threads one wrapper through the gate call sites and the verify command, keeps the final gate's
`Empty` rule and the by-name override intact, and adds a read-only scan of three hook formats)

Risk: medium (every run's gate changes, and tests model the `PATH` binary and the hook managers only through fakes)

- [x] Add `fix.WithFix` with the `gv-fix` check, the `implement.verify.auto_fix` key, and the calls in the per-turn,
      final, and resync gates and in `good-vibes verify`. Tests cover an empty per-turn config that still gets the
      check, an empty final gate that stays empty, the by-name override, the final-gate form, and `auto_fix = false`.
      Add a `gv-fix` check to this repo's `good-vibes.toml` that runs from source, and one comment in the `init` config
      template that names the step and the key. Docs: the gate paragraph of `docs/concepts/orchestrated-runs.md`, the
      key through `defaults.toml` comments and `good-vibes docs generate`, and a line in the `Gate` glossary entry that
      the binary may prepend a built-in fixing check.
- [x] Add `--stage` and change the three hook snippets to run `good-vibes fix --fast --stage` before
      `good-vibes check --fast`, with tests for the restage rule, including a moved ADR, and the snippet templates.
      Docs: `What runs when` and the Markdown paragraph in `docs/guides/git-hooks.md`.
- [x] Make `update` print the hook notice for a manager file that runs `good-vibes check` without `good-vibes fix`, and
      end `init` with the `hooks print` pointer, with tests for each file format, a file that already runs `fix`, a repo
      with no manager file, and `update` leaving every project-owned file byte for byte. Update the implement, docs,
      propose, design, and configure skills in `internal/templates/files/skills/`: run `good-vibes fix` before
      `good-vibes check <slug>`, leave `llms.txt` to it, and do not add a second docs-index or Markdown fixer. Docs: the
      `init` and `update` paragraphs of `docs/reference/commands.md` and the `update` help text.

### Phase 3: Resolve derived-file conflicts in run merges

Complexity: medium (the split sits inside lane landing and base sync, and must leave resume state and the mixed-conflict
prompt unchanged)

Risk: medium (git tree handling is covered by real-repo tests, and a wrong tree is still caught by the combined verify
and the final gate)

- [x] Add `fix.IsDerived` and `fix.Derived`, then split the conflict list in `landLane`: an all-derived merge writes the
      tree, regenerates, and lands with no round, while a mixed merge saves only the non-derived paths and adds the
      derived-files line to the integration prompt. Tests use two lanes that each add a doc, and one that also conflicts
      in a Go file. Docs: the lane-landing paragraph of `docs/concepts/orchestrated-runs.md`.
- [x] Apply the same split in `syncBase` and drop derived paths from the forecast's `Conflicts`, with tests for a base
      that adds a doc and for a forecast that shows only a real conflict. Docs: the base-sync paragraph of
      `docs/concepts/orchestrated-runs.md` and the `Conflict forecast` glossary entry.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
