# Close-out

## Overview

A repo with no `good-vibes.toml` can now satisfy the checks gate with a private file. `implement` hides that file and the
run state in `info/exclude`, the gate and the worker's `verify` read the same checks, and every surface points at the
local file first.

```mermaid
flowchart LR
  subgraph Before
    B1[implement] --> B2{any check?}
    B2 -->|no| B3[refused]
    B3 --> B4[committed good-vibes.toml]
    B3 --> B5[require_checks = false]
    B4 -.-> B6[team sees tracked file]
    B5 -.-> B7[no evidence]
  end
  subgraph After
    A1[implement] --> A2{any check?}
    A2 -->|no| A3[refused, local file first]
    A3 --> A4[good-vibes.local.toml]
    A1 --> A5[EnsureExcluded]
    A5 --> A6[info/exclude: run state + local file]
    A4 --> A7[gate]
    A4 --> A8[worker verify in run worktree]
    A7 --> A9[same checks]
    A8 --> A9
    A1 --> A10[checks from line in --print and start screen]
  end
```

## Consequences

Easier:

- First contact works: a team can try an orchestrated run with real checks and leave `git status` empty.
- Workers in a run worktree can finally run the checks the prompt names, because `verify` reads the main checkout's local
  layer.
- The refusal, `--print`, and the start screen cannot disagree: one `adopted` fact flows from `HasProjectFile` through
  `StartRequest`, `StartInput`, and `StartChoice` into `GateChecksProblem`.
- An empty gate is visible before the run starts, because `--print` and the start screen name the layer the checks come
  from.
- The configure skill chooses the committed file only when the repo has one, so its report and its write target match.

Harder:

- `verify` is now the one command that reads another directory's local config in a run worktree. A maintainer must know
  that exception and why trial mode still stays off there.
- The unreleased `EnsureExcluded` helper means two changes (`personal-checks` and `trial-mode`) depend on the same git
  exclude convention; whichever lands second must reuse it rather than write its own.
- A person can still be fooled by a stale source line: the start screen's line describes the default choice even after
  they pick another profile.

Revisit:

- Whether the configure skill needs a code guard. The skill tells the agent not to create `good-vibes.toml` in an
  un-adopted repo, but nothing prevents it.
- Whether the `checks from` line belongs on the start screen at all while it can go stale on a profile change.

## Alternatives considered

- **Write the exclude from `config.Load`.** Rejected: loading config must not write files. `implement` is already the
  moment `.good-vibes/` appears.
- **Add a command that installs the exclude.** Rejected: the person runs `implement` anyway, and an extra step is a
  place to stop.
- **Save the checks in the run record.** Rejected: it freezes the gate's checks for the life of the run. The gate
  re-reads the main checkout on resume, and an earlier design would have made `verify` diverge from it.
- **Read local config from every worktree command.** Rejected: it breaks the `trial-mode` constraint that a run
  worktree must not see main's local file. Only `verify` sets `LocalDir`.
- **Have the binary guess checks from the repo's language.** Rejected: the answer is ambiguous, and a wrong command
  passes or fails for the wrong reason. The agent reads the repo; `verify` proves each command.
- **Send an un-adopted person to `gv-configure` on the committed file.** Rejected: it adds a tracked file the team
  sees in review, and the skill is not installed without `init`.
- **Turn off `require_checks`.** Rejected as a default: a run with no evidence reports a pass it did not earn. It stays
  as the last option in the remedy.

## Implementation notes

- The design said `LocalDir` is the project joined with the worktree-relative project path. Run worktrees are rooted at
  the project, so that path is always empty and `verifyRoots` already yields the main project folder. `verify` sets
  `LocalDir` to that value directly, and the design was corrected.
- `EnsureExcluded` runs `check-ignore` and `ls-files` from the repo root because pathspecs resolve against the current
  directory. The entries it writes keep their leading slash so they stay anchored to the root.
- `implement` skips the exclude call entirely when the project is not inside a git work tree, so a session outside git
  gets no warning. A failed write inside git warns and the run still starts.
- `EnsureExcluded` skips entries git already ignores or tracks, and repeat calls do not rewrite the file. `--print`
  writes nothing.
- A resumed `--print` does not print the `checks from` line. A resume runs the checks saved at start while the loaded
  config describes the current tree, so the line could contradict `final verify`.
- `Loaded.ChecksFrom` falls back to the origins in `implement.risk.*.final.verify.checks` when the effective final list
  has checks but no `implement.final.verify.checks` origin, so a risk overlay names its own file.
- A good-vibes project in a subdirectory still cannot be found from its run worktree: `verifyRoots` resolves the run
  store from the main repo root, not the project subdirectory. When the store lookup fails, no local override is set,
  so nothing changed for that case.
- The local origin label stays `good-vibes.local.toml`, shown relative to `LocalDir`, so a run worktree does not report
  an absolute path.

## Follow-ups

- Keep the start screen's `checks from` line in sync when a person switches profiles in the picker, or drop it from the
  screen and keep it in `--print`.
- Resolve run worktrees for a good-vibes project in a subdirectory so `verify` there can read the main checkout's local
  checks; today the store lookup fails and no override applies.
- Decide whether the binary should refuse to create `good-vibes.toml` through the configure skill in an un-adopted
  repo, or keep the skill's instruction as the only guard.
