# Design: Run agents in Herdr panes

## Context

`orchestrate` owns the loop: it renders a prompt, calls a `harness.Adapter`, runs verify, collects verdicts, and
checkpoints. Each adapter builds an argv and spawns a child process. `herdr` already exposes `pane split`,
`agent start`, `agent prompt`, `agent wait`, and `agent get`, and reports whether an agent is `idle`, `working`,
`blocked`, or `done`.

The loop should not learn about panes. The seam is one harness turn: what to run, where, with which model and
permissions. Headless turns execute the adapter's process; Herdr turns start an interactive agent in a pane and
prompt it. Verdicts and handoffs stay files, so review and approval do not change.

## Approach

### Config

Add two `[implement]` settings:

- `runner = "headless" | "herdr"`, default `headless`.
- `herdr_split = "right" | "down"`, default `right`, used when creating agent panes.

`Config.Validate` rejects other values. `runner = "herdr"` also requires `HERDR_ENV=1` at run setup, because the
runner has no meaning outside a Herdr session.

### The turn seam

`harness` gains a command builder separate from execution:

```go
type Command struct { Bin string; Args []string }

// Starter builds an interactive session's command without a prompt.
type Starter interface { Start(Request) (Command, error) }
```

Claude, OpenCode, and Antigravity implement it by sharing their existing argv helpers with `Run`. `generic` does
not, because Herdr has no matching agent kind. The Herdr runner rejects a harness without `Starter`.

`harness.Request` gains `Role` (for example `worker` or `reviewer-1`) and `ResumePending`. `harness.Result` gains
`Blocked`, `Prompted`, and `Agent`. A headless adapter never sets them; orchestrate ignores them from headless.

### The runner package

`internal/runner` owns Herdr calls and one small interface of its own:

- `New(Options) (*Runner, error)` checks `HERDR_ENV=1`, then runs `herdr agent list` once so a missing or broken CLI
  fails at setup, not mid-turn.
- `Runner.Wrap(inner harness.Adapter, role string) (harness.Adapter, error)` returns an adapter whose `Run` sends
  the turn to a pane.

`Options` carries the worktree, slug, run id, run pane id, split direction, environment, and an injectable
`Command func(args ...string) ([]byte, error)`. Tests use the injected command; the default execs `herdr` with a
short timeout so a stuck server cannot hang a turn.

Agent names are stable and derived from the run id, so a resumed process finds its panes:
`gv-w-<hash6>` for the worker and `gv-r1-<hash6>`, `gv-r2-<hash6>` for reviewers. `herdr agent get` decides whether
an agent already exists. A missing pane causes one `pane split --cwd <worktree> --no-focus`, then
`agent start <name> --kind <kind> --pane <pane> -- <start args>`.

Each `Run` sends the prompt with `agent prompt <name> <prompt> --wait --timeout <ms>`. The timeout comes from the
turn context's deadline. After the call, `agent get` is authoritative: `blocked` returns `Result{Blocked: true}`,
`idle` or `done` returns success, `unknown` is an error. The pane's recent output is copied into the turn's
transcript, so `.good-vibes/runs/<id>/` still holds what the agent did.

When `ResumePending` is set, the runner does not send the prompt again. It reads the agent's state: still
`blocked` returns `Blocked` again; `working` waits for `idle` or `done`; a missing agent starts fresh and sends
the prompt. A turn that timed out but completed later is therefore not repeated.

A startup dialog, such as a folder-trust prompt, blocks before any prompt is sent. Herdr reports that as
`agent_not_ready` and keeps the agent. The runner returns `Blocked` with `Prompted` false and keeps the pane.
Orchestrate stops but records no pending turn, so the resume sends the prompt after a person answers.

### Blocked turns

When a wrapped turn reports `Blocked`, orchestrate records `Run.Pending = <role>` and stops with a reason naming
the agent and pane. The existing Herdr display marks the run pane blocked and raises a toast. Answering the
prompt leaves the agent idle or working; `--resume` waits for it and continues from verify. `Pending` is cleared
after a successful turn and when a new phase starts. A block with `Prompted` false records no pending turn and
clears any stale one.

### Layout and lifetime

Agent panes split from the run pane and never take focus. They stay open when the run ends so a person can read
them. A new run id yields new agent names, so panes never join an old conversation.

## Risks

- Herdr's CLI or JSON changes. Every call is in one package with injected commands; tests pin the shapes.
- Interactive agents prompt more than batch ones. That is the point, but an unattended run stops more often;
  `permissions = "yolo"` removes the prompts for people who accept that.
- Four partitions (extreme mode) make small panes. `herdr_split` chooses the direction; the user can rearrange.
- A pane can outlive its run. Its agent name carries the run hash, so it cannot be reused by accident.
- Output read back from a pane is a tail, not a byte-for-byte transcript. The pane keeps the full view; the run
  folder keeps the tail for each turn.

## TODO

### Phase 1: Config and the command seam

- [x] Add `implement.runner` and `implement.herdr_split` with validation
- [x] Add `harness.Command`, `harness.Starter`, and `Start` on the claude, opencode, and agy adapters
- [x] Test config validation and each adapter's start command
- [x] Docs: none (the settings are described in phase 4)

### Phase 2: Herdr runner

- [x] Add `internal/runner` with the Herdr client, pane creation, agent start, prompt, wait, state, and transcript read
- [x] Test start, reuse, prompt, blocked, resume-pending, missing-agent, and command failures with a fake client
- [x] Docs: none (the guide is phase 4)

### Phase 3: Orchestrate wiring

- [x] Add `Run.Pending` and pass the role and resume-pending flag into harness requests
- [x] Wrap worker and reviewer adapters when `implement.runner = "herdr"`
- [x] Stop with the pane named when a turn blocks; clear pending after a successful turn
- [x] Test blocked, resume-pending, and clearing pending with a fake adapter
- [x] Docs: update docs/concepts/orchestrated-runs.md

### Phase 4: Guide and reference

- [x] Rewrite docs/guides/herdr.md to cover both display and runner, including blocked turns and layout
- [x] Update docs/reference/config.md, docs/reference/commands.md, and README.md
- [x] Regenerate docs/llms.txt
- [x] Docs: the updated guide, reference pages, and README

### Phase 5: Blocked startup

- [x] Add `Result.Prompted` and stop without a pending turn when the prompt never reached the agent
- [x] Treat Herdr's `agent_not_ready` as a blocked startup and keep its pane
- [x] Read herdr error envelopes from stderr, where a missing agent arrives with a non-zero exit
- [x] Test startup block, resume without pending, and stderr errors
- [x] Docs: update docs/guides/herdr.md and docs/concepts/orchestrated-runs.md
