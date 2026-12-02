# Design: Give harnesses access to good-vibes folders

## Context

`internal/harness` turns one `Request` into a harness argv. Each built-in adapter has one argv builder, and both its
`Run` (headless, `exec` in `exec.go`) and `Start` (a `Command` a host runs) use it: `claudeArgs`, `agyArgs`, and
`opencodeAdapter.args`.

A run worktree lives inside the main tree, at `<main>/.good-vibes/worktrees/<slug>`, with lane worktrees beside it at
`<slug>-p<n>`. The run record is in `<main>/.good-vibes/runs/`, and the change folder is in `<main>/changes/`. So the
main tree is the one folder a session in a worktree needs to read, and the worktree itself sits inside it.

Every request that targets a worktree sets `Request.Dir` to that worktree:

```mermaid
flowchart LR
  TURN[orchestrate turn.go: runTurn] -->|Run| ADAPTER
  WARM[orchestrate warm.go: warmRole] --> RWARM[runner warm.go: specFor]
  RUNNER[runner runner.go: agent start] -->|Start, copies Dir| ADAPTER
  RWARM -->|Start, copies Dir| ADAPTER
  ATTACH[tui dashboard.go: attach] -->|OpenSession, Start| ADAPTER
  SINGLE[cli implement.go: runSingle] -->|Run, Dir is main tree| ADAPTER
  ADAPTER{adapter argv builder} --> HC[hc run --cwd worktree -- bin args]
  ADAPTER --> EXEC[exec.Cmd, inherits env]
```

The runner and warm paths rebuild a fresh `Request` and copy only `Dir`, `Model`, `Permissions`, and `Role`. A new
request field would have to be threaded through each of them; anything derived from `Dir` reaches them all for free.

Facts each harness gives us, checked against the installed CLIs:

- **Claude Code 2.1** takes `--settings <json>` and merges it with the user's settings for that session only.
  `permissions.allow` entries like `Read(//abs/path/**)` cover Read, Grep, and Glob. `--add-dir` exists too, but under
  `acceptEdits` it also lets the session edit there.
- **agy** takes `--settings <json>` for one session; the adapter already sends `trustedWorkspaces` for the worktree. Its
  permission rules include `read_file(<absolute_path>)`, a folder path with no wildcard. `--add-dir` adds a workspace,
  which allows edits.
- **OpenCode 2.4** has no folder flag. Its config is a `permissions` list of `{action, resource, effect}` entries, and
  `external_directory` gates any tool that touches a path outside the project. `OPENCODE_CONFIG_CONTENT` adds an inline
  config document, but config is resolved by the server: `opencode debug config --standalone` shows the injected
  document, while the shared background service the CLI uses by default never sees the client's environment.

## Approach

### Find the main tree

A new `internal/harness/access.go` holds one pure helper:

```go
// mainTree returns the main tree that owns dir when dir is a linked
// worktree, both as given and with symlinks resolved. It returns nil for a
// main tree, a bare repository, or anything it cannot read.
func mainTree(dir string) []string
```

It reads `<dir>/.git`. A linked worktree has a file there, `gitdir: <path>`; the helper resolves that path against
`dir`, reads its `commondir` file (resolved against the gitdir), and takes the common dir's parent when the common dir's
base name is `.git`. A `.git` directory, a missing file, or a common dir with another name returns nil. Like
`agySettings`, it returns the absolute path plus its `filepath.EvalSymlinks` form when they differ, because macOS puts
`/tmp` and `/var` behind `/private`.

It reads files instead of calling `git rev-parse` so argv builders stay pure, fast, and testable without a repository,
and so `harness` gains no import of `gitx`.

```mermaid
flowchart TD
  D[Request.Dir] --> G{dir/.git}
  G -->|directory or missing| NONE[nil: no grant]
  G -->|file: gitdir: X| C[read X/commondir]
  C -->|missing| NONE
  C --> B{base name of common dir is .git}
  B -->|no| NONE
  B -->|yes| M[parent of common dir, plus its real path]
```

### Grant per harness

Each argv builder calls `mainTree(req.Dir)` once and adds a read-only grant for every returned path. No grant when it
returns nil, so `runSingle` in the main tree builds the same argv as today.

```mermaid
flowchart LR
  M[main tree paths] --> CL["claude: --settings {permissions.allow: Read(//main/**)}"]
  M --> AG["agy: --settings {trustedWorkspaces: worktree, permissions.allow: read_file(main)}"]
  M --> OC["opencode: OPENCODE_CONFIG_CONTENT + --standalone"]
```

- **Claude.** `claudeArgs` appends `--settings` with `{"permissions":{"allow":["Read(/<abs>/**)"]}}`, where `<abs>`
  starts with `/`, giving Claude's `//` absolute form. It is not `--add-dir`, because that grants edits.

- **agy.** `agySettings` gains the main tree paths and adds `"permissions":{"allow":["read_file(<abs>)"]}` beside
  `trustedWorkspaces` in the one payload. If a run shows agy still prompts on a read, the fallback is to add the main
  tree to `trustedWorkspaces` too; the phase records which one held.

- **OpenCode.** The inline config is:

  ```json
  {"permissions": [
    {"action": "external_directory", "resource": "<main>/**", "effect": "allow"},
    {"action": "edit", "resource": "<main>/**", "effect": "deny"},
    {"action": "edit", "resource": "<worktree>/**", "effect": "allow"}
  ]}
  ```

  The worktree sits inside the main tree, so the deny must be followed by an allow for the worktree; OpenCode takes the
  last matching rule. The session adds `--standalone` so a private server reads the injected document.

### Carry OpenCode's environment

`Command` and `invocation` gain `Env []string`, extra `KEY=value` entries on top of the inherited environment.

```go
type Command struct {
    Bin     string
    Args    []string
    Env     []string // extra variables; nil inherits only
    Warning string
}
```

- `run` in `exec.go` sets `cmd.Env = append(os.Environ(), inv.env...)` when `inv.env` is non-empty.
- The runner's `hc run ... -- bin args` cannot set variables, so `runner/core.go` prefixes a non-empty `Env` as
  `env KEY=value bin args`.
- The dashboard's attach `exec.Cmd` sets `cmd.Env` the same way as `run`.
- `runner/warm.go`'s spare spec compares `Env` along with `bin` and `args`, so a spare built for one worktree is never
  adopted for another.

Rejected: always prefixing `env` inside the adapter. It hides the binary from `run`'s missing-binary error and from the
spare spec, and `exec` can set the environment directly.

```mermaid
sequenceDiagram
  participant L as lane
  participant R as runner
  participant A as opencode adapter
  participant H as hc
  L->>R: Request{Dir: worktree}
  R->>A: Start(Request{Dir})
  A->>A: mainTree(Dir)
  A-->>R: Command{Bin: opencode, Args: [--standalone, ...], Env: [OPENCODE_CONFIG_CONTENT=...]}
  R->>H: hc run --cwd worktree -- env OPENCODE_CONFIG_CONTENT=... opencode --standalone ...
```

### Rejected options

- **A new `Request` field set by callers.** The runner and warm paths rebuild requests and would drop it; deriving from
  `Dir` reaches every path.
- **`--add-dir` for Claude and agy.** It grants edits under the edit permission level, and a run's guards only watch the
  worktree.
- **A config file in the worktree for OpenCode.** It would show up as an untracked file the run stages.

## Verification

- `go test ./...` and `golangci-lint run`, plus `good-vibes docs lint` and `good-vibes check harness-folder-access`.
- `mainTree` table test with real `git worktree add` in a temp repo: a linked worktree returns the main tree; the main
  tree, a plain folder, a bare repository's worktree, a relative `gitdir`, and a symlinked temp path (both forms
  returned).
- Argv tests for each adapter, in both `Run` and `Start`, for a worktree `Dir` and a main-tree `Dir`: the grant appears
  only for the worktree, holds no write or edit allow, and the main-tree argv is unchanged from today.
- Runner test: a `Command` with `Env` reaches `hc run` as an `env` prefix; a spare with a different `Env` is not
  adopted.
- By hand, one per harness, in a real run worktree: start a batch turn that reads `<main>/.good-vibes/runs/<id>` and a
  file in `<main>/changes/`, and confirm no prompt or denial; ask the same session to edit a file in the main tree and
  confirm it prompts or is denied; confirm an edit inside the worktree still goes through. For OpenCode, also confirm
  `opencode_ledger` finds the standalone session's usage.

## Risks

- **A grant allows edits.** A rule written in the wrong form could let a turn change the main tree, outside the
  changed-file guard. The argv tests pin the exact rule, and the by-hand edit check proves each harness refuses.
- **A harness ignores the rule.** The session prompts as before; nothing breaks that works today. A hosted pane stalls
  and shows the prompt, which is how we would notice.
- **OpenCode standalone changes behavior.** A private server could cost startup time or keep sessions where the ledger
  does not look. The by-hand ledger check covers it; the fallback is dropping the OpenCode grant and documenting it.
- **A harness changes its settings schema.** The flags are versioned CLI surface, so an upgrade can silently drop the
  grant. Symptom is the old prompt, not damage.

## TODO

### Phase 1: Grant Claude Code and agy read access to the main tree

Complexity: medium (git worktree metadata parsing plus two harness rule formats that must stay read-only)

Risk: medium (argv tests pin the rules, but only a real harness run proves each one is honored and grants no edits)

- [x] Add `mainTree` in `internal/harness/access.go` and the Claude grant: `claudeArgs` appends `--settings` with a
      `Read(//<main>/**)` allow rule for each path when `Dir` is a linked worktree. Test `mainTree` against real
      worktrees and the Claude argv for worktree and main-tree dirs in `Run` and `Start`.
- [x] Add the agy grant: `agySettings` puts `read_file(<main>)` allow rules beside `trustedWorkspaces`. Test both launch
      paths. Run one agy batch turn by hand in a worktree, and note in the handoff whether the read rule alone held or
      the `trustedWorkspaces` fallback was needed.
- [x] Docs: in `docs/concepts/implement-sessions.md`, say that a session in a worktree gets read access to the main tree
      and show each harness's form; in `ARCHITECTURE.md`'s Harness adapters section, add folder access to what an
      adapter hides and that it is derived from the request's folder.

### Phase 2: Grant OpenCode read access through injected config

Complexity: medium (adds an environment seam that crosses harness, runner, and tui, and ordered OpenCode rules that must
keep the worktree editable)

Risk: medium (a private OpenCode server may change ledger lookup or startup, which unit tests cannot see)

- [x] Add `Env` to `harness.Command` and the headless invocation; `run` appends it to the inherited environment,
      `runner/core.go` prefixes it as `env KEY=value`, the dashboard attach sets `cmd.Env`, and the spare spec compares
      it. Test the headless env, the `hc run` argv, and that a spare with another `Env` is not adopted.
- [x] Add the OpenCode grant: for a worktree `Dir`, both launch paths add `--standalone` and set
      `OPENCODE_CONFIG_CONTENT` to the external-directory allow, the main-tree edit deny, and the worktree edit allow.
      Test the argv and the JSON for both paths and the unchanged main-tree argv. Run one OpenCode batch turn by hand in
      a worktree, confirm the read works, a main-tree edit is refused, and `opencode_ledger` reports the turn's usage.
- [x] Docs: add OpenCode's form and its `--standalone` cost to `docs/concepts/implement-sessions.md`.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
