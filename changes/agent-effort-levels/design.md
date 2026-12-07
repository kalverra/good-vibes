# Design: Enable effort level inputs for agents

## Key decisions

- **Approach:** Carry an optional `Effort` field directly on `orchestrate.Role` using an inline `#<effort>` suffix in
  role strings (`claude:top#high`, `opencode@anthropic/claude-sonnet-5-5#medium`, `top#medium`), and forward
  `harness.Request.Effort` in Claude (`--effort`), OpenCode (batch `--model provider/model#variant`, warning in
  interactive mode), and generic (`{effort}` placeholder). We ruled out separate parallel config keys (`worker_effort`,
  `reviewer_efforts`) because they drift out of sync with reviewer lists and duplicate plumbing across pairs, profiles,
  flags, and TUI pickers. Antigravity (`agy`) keeps effort encoded in its model slugs (`claude-sonnet-5-5-medium`,
  `gemini-4-neon-high`) and ignores a separate effort field rather than conflicting with the selected model.
- **Touches:** Shared effort validation in `internal/config`, role parsing/formatting/state/turn building/warming in
  `internal/orchestrate`, effort forwarding and capability reporting in `internal/harness`, `feed.Role` in
  `internal/feed`, single-session `--effort` and consult precedence in `internal/cli`, and effort cycling and display in
  `internal/tui`. Existing `implement.final.effort` and `plan.advisor_effort` stay valid as fallbacks when a role omits
  effort, and existing saved runs without an `effort` field continue to load and resume unchanged.
- **Done when:** A person can configure a pair, profile, CLI flag, or Launchpad selection with a worker at one effort
  (e.g. `medium`) and a reviewer at another (e.g. `high`), see those levels in the Launchpad, Phase Customizer,
  `--print`, and dashboard, and observe Claude receiving `--effort`, OpenCode batch receiving `#<effort>` on `--model`,
  and generic expanding `{effort}`, while Antigravity roles stay on their slug-encoded effort with no conflicting flag.

## Context

Today `harness.Request` already carries `Effort string`, and the hosted `runner` (`internal/runner/runner.go`,
`internal/runner/warm.go`) already tracks each live agent's `effort` and restarts the agent if a later turn requests a
different effort. However, the rest of the pipeline only populates `Effort` in two places:

```mermaid
flowchart LR
  subgraph Config_and_CLI
    ADV["plan.advisor_effort / consult --effort"]
    FIN["implement.final.effort (default: high)"]
    ROLE["orchestrate.Role (Harness, Tier, Model)"]
  end

  subgraph Orchestrate
    TURN["turnSpec.effort"]
    WARM["warmRole (no effort)"]
  end

  subgraph Harness
    CL["claude: --effort"]
    OC["opencode: ignored"]
    GEN["generic: ignored"]
    AGY["agy: slug-encoded"]
  end

  ADV --> CL
  FIN --> TURN
  ROLE -.->|no effort field| TURN
  TURN --> CL
  TURN -.-> OC
  TURN -.-> GEN
  TURN -.-> AGY
```

Key constraints in the current codebase:

- `orchestrate.Role` (`internal/orchestrate/roles.go`) is a comparable value struct (`Harness`, `Tier`, `Model`). Both
  `Roles.Equal`, reviewer deduplication (`seen[reviewer.String()]`), resume diffing, and `state.json` serialization
  operate directly on `Role`.
- `internal/config/config.go` validates `implement.final.effort` and `plan.advisor_effort` via an unexported
  `validateEffortLevel` accepting `""`, `"low"`, `"medium"`, `"high"`, `"xhigh"`, and `"max"`. `internal/cli/consult.go`
  duplicates that switch.
- `internal/harness/opencode.go` passes `--model` only in `Batch` mode (`opencode run --format json --model <id>`).
  OpenCode v2's interactive root command rejects `--model`, so `opencodeAdapter.args` warns using
  `OpencodeInteractiveModelWarning` and `OpencodeDefaultModel`. OpenCode's batch `--model` accepts
  `provider/model#variant`.
- `internal/harness/agy.go` discovers model slugs from `agy models` that already encode effort (`claude-sonnet-5-5-low`,
  `gemini-4-neon-high`, etc.).
- `internal/tui/form.go` edits every role slot (Launchpad worker/reviewer, Phase Customizer phase/final rows, boundary
  picker) through one `roleEditor` with two columns (`focus` 0 = harness, 1 = model) plus custom model text input.

## Approach

### 1. Shared effort vocabulary and `orchestrate.Role`

Export `config.EffortLevels` (the ordered slice `low`, `medium`, `high`, `xhigh`, `max`) and
`config.ValidateEffort(key, effort string) error` in `internal/config` so config validation, role parsing, CLI flags,
and the TUI share one source of truth.

Extend `orchestrate.Role`:

```go
type Role struct {
    Harness string `json:"harness"`
    Tier    string `json:"tier,omitempty"`
    Model   string `json:"model,omitempty"`
    Effort  string `json:"effort,omitempty"`
}
```

`ParseRole` splits an optional `#<effort>` suffix before parsing `@model` or `:tier`:

- Trim whitespace; if `#` is present, split with `strings.Cut(raw, "#")`.
- The right side must be a non-empty valid effort (`low`, `medium`, `high`, `xhigh`, `max`); `#` with an empty or
  unknown suffix returns an error.
- The left side parses through the existing `@` / `:` / bare-harness / bare-tier rules.
- `Role.String()` renders the existing `harness`, `harness:tier`, or `harness@model` form and appends `#<effort>` when
  `r.Effort != ""`.

Because `Role` remains a comparable struct and `Role.String()` includes `#<effort>`:

- Two reviewers on the same model at different effort levels (`claude:top#medium` and `claude:top#max`) are distinct in
  `Roles.Validate()`, while duplicates at the same effort are still rejected.
- Changing only a role's effort on resume makes `Roles.Equal` report a change, starting a fresh conversation and
  restarting any live hosted agent.
- Older `state.json` files without `"effort"` unmarshal cleanly with `Effort == ""`.
- `feed.Role` gains `Effort string` (`json:"effort,omitempty"`), copied from the resolved role.

### 2. Effort precedence across turns and commands

```mermaid
flowchart TD
  ROLE["Role.Effort"] -->|non-empty| USE_ROLE["Use Role.Effort"]
  ROLE -->|empty| KIND{Turn kind}
  KIND -->|worker / phase reviewer / closeout| EMPTY["Empty (harness default)"]
  KIND -->|final reviewer / docs pass| FINAL["policy.FinalEffort (default: high)"]
  KIND -->|consult advisor| ADV["--effort > Role.Effort > plan.advisor_effort"]
  KIND -->|consult critic| CRIT["--effort > Role.Effort > empty"]
  KIND -->|single-session implement| SESS["--effort > Role.Effort > empty"]
```

- In `internal/orchestrate/turn.go`, `turnRequest` resolves `Effort` from `spec.effort` if set, otherwise
  `spec.spec.Effort` (or callers populate `spec.effort` via one helper `roleEffort(spec, fallback)`). Using a single
  helper keeps every turn builder consistent:
  - Worker turns, task/phase reviewer turns, final worker, close-out: `roleEffort(role, "")`.
  - Final reviewers and final docs pass: `roleEffort(role, l.r.policy.FinalEffort)`.
  - `warmRole` (`internal/orchestrate/warm.go`): passes `Effort: role.Effort` so pre-warmed spares match the first
    turn's effort and are not immediately restarted.
- In `internal/cli/implement.go`, add `--effort` (`low`, `medium`, `high`, `xhigh`, `max`). In single-session mode,
  `--effort` overrides `role.Effort` and passes `Request.Effort` to `adapter.Run`. In orchestrated mode, `--effort` is
  rejected with a clear message pointing to `#<effort>` on `--worker` / `--reviewer` (so it is never silently ignored).
- In `internal/cli/consult.go`, `consultRole` applies precedence `--effort` flag > `role.Effort` > `plan.advisor_effort`
  (for advisor only).

### 3. Harness adapter forwarding

Add `harness.SupportsEffort(name string) bool` in `internal/harness`: returns `true` for `"claude"`, `"opencode"`, and
`"generic"`, and `false` for `"agy"` and unknown names.

```mermaid
flowchart LR
  REQ["harness.Request{Model, Effort, Mode}"] --> ADAPTER{Adapter}
  ADAPTER -->|claude| CL["--effort <Effort> (batch & interactive)"]
  ADAPTER -->|opencode batch| OC_B{"Model set?"}
  OC_B -->|yes| OC_M["--model <Model>#<Effort>"]
  OC_B -->|no, default found| OC_D["--model <Default>#<Effort>"]
  OC_B -->|no default| OC_W["warn: needs model for effort"]
  ADAPTER -->|opencode interactive| OC_I["warn: interactive ignores model/effort"]
  ADAPTER -->|generic| GEN["{effort} placeholder in argv template"]
  ADAPTER -->|agy| AGY["ignore Request.Effort (slug encodes effort)"]
```

- **Claude (`internal/harness/claude.go`):** Unchanged; already passes `--effort <Effort>` in both `Run` and `Start`.
- **OpenCode (`internal/harness/opencode.go`):**
  - In `Batch` mode, when `req.Effort != ""`: if `req.Model != ""` and does not already contain `#`, pass
    `--model req.Model + "#" + req.Effort`. If `req.Model == ""`, look up `OpencodeDefaultModel(req.Dir, nil)`; when
    non-empty, pass `--model defaultModel + "#" + req.Effort`, otherwise emit a warning explaining that OpenCode needs a
    model to attach an effort variant.
  - In `Interactive` mode, when `req.Effort != ""`, include effort in the interactive warning (even when `req.Model`
    matches the default model, because interactive mode still cannot apply a different variant).
- **Generic (`internal/harness/generic.go`):** Add `"effort": req.Effort` to `expandTemplate`'s placeholder map.
- **Antigravity (`internal/harness/agy.go`):** Ignore `req.Effort` on purpose so it never conflicts with `agy`'s
  effort-encoded model slugs.

### 4. TUI effort selection and display

- **Model Picker (`roleEditor` in `internal/tui/form.go`):**
  - Track `effort string`, initialized from `role.Effort` (cleared if `!harness.SupportsEffort(harness)`).
  - Pressing `e` when `harness.SupportsEffort(currentHarness)` cycles `"" → low → medium → high → xhigh → max → ""`.
  - Switching harness via `selectHarness` clears `effort` if the new harness does not support effort.
  - Confirming a catalog model or custom model attaches `e.effort` to the returned `orchestrate.Role`.
  - Display the current effort (`default` or the active level) in the picker header/footer and show `e effort` in the
    picker hint bar only when the focused harness supports effort.
- **Launchpad, Phase Customizer, boundary picker, and dashboard:**
  - Format role labels with `· <effort>` when `role.Effort != ""` (e.g. `Claude Sonnet 5.5 · high`, or `claude · medium`
    for harness default with explicit effort).
  - Mixed-buffer detection (`runWorkerMixed`, `runReviewersMixed`) already compares `orchestrate.Role` by value, so
    differing efforts across phases are automatically marked `mixed`.
  - Dashboard component rows render `· <effort>` next to the role's model when `role.Effort != ""`.

## Verification

- Standard suite: `go test -race ./...`, `golangci-lint run ./...`, `rumdl check .`, and
  `go run ./cmd/good-vibes check agent-effort-levels`.
- **Role parsing & validation:** Verify `ParseRole` and `Role.String()` across `claude#medium`, `claude:top#high`,
  `claude@claude-sonnet-5-5#low`, `opencode@anthropic/claude-sonnet-5-5#xhigh`, `top#max`, invalid suffixes (`top#`,
  `top#extreme`), and reviewer deduplication (same model at different efforts allowed; identical model+effort rejected).
- **Adapter forwarding:** Fake-binary tests confirm:
  - Claude passes `--effort` in batch and `Start`.
  - OpenCode batch passes `--model provider/model#high`, resolves `OpencodeDefaultModel` when `Model` is empty, and
    warns when no model is available or in interactive mode.
  - Generic expands `{effort}` (including empty string when unset).
  - Antigravity omits `--effort` even if `Request.Effort` is non-empty.
- **Orchestrator & CLI end-to-end:** Whole-run fake-adapter test verifies worker at `medium` and phase reviewer at
  `high` both receive their requested efforts, final reviewers use their own effort over `implement.final.effort` and
  fall back to `implement.final.effort` when unset, `warmRole` carries `role.Effort`, resume preserves saved effort and
  restarts a hosted agent when effort changes, `implement --effort` works in single-session mode and rejects
  orchestrated mode with a helpful error, and `consult` honors `--effort > role.Effort > plan.advisor_effort`.
- **TUI:** Bubble Tea unit tests verify `e` cycles effort in `roleEditor` for Claude and OpenCode, is a no-op for
  Antigravity (and clears effort when switching from Claude to Antigravity), preserves effort on custom model entry, and
  renders effort on Launchpad, Phase Customizer, boundary picker, and dashboard rows.

## Risks

- **OpenCode variant name mismatch:** Not every OpenCode provider/model supports all five variant names (`low`,
  `medium`, `high`, `xhigh`, `max`). An unsupported variant fails on OpenCode's side during the turn rather than at
  config load; this is an explicit non-goal of probing per-model tables and surfaces immediately in the turn transcript.
- **OpenCode interactive warning noise:** Setting effort on an OpenCode role in interactive mode produces a warning
  because OpenCode v2 interactive has no model/variant flag. Keeping the warning consistent with the existing
  `OpencodeInteractiveModelWarning` avoids surprising users while staying honest about what actually runs.
- **Saved-run backward compatibility:** Older runs lack `effort` in `state.json`. Using `omitempty` and treating empty
  as "use fallback or harness default" keeps every existing run resumable without migration.
- **TUI column width:** Adding `· <effort>` to model labels slightly widens cells in the Phase Customizer and dashboard
  component table; existing width truncation handles narrow terminals, and tests should verify narrow widths stay
  readable.

## TODO

### Phase 1: Role effort parsing, resolution, and adapter forwarding

Complexity: medium (coordinates shared effort vocabulary, role parsing and identity, all turn builders, warmers, and
three harness adapters)

Risk: medium (touches harness CLI argument construction and saved role state; unit and fake-adapter tests cover flags
and round-trips while real OpenCode and Claude CLI behavior has partial coverage)

- [x] Export shared effort-level validation (`low`, `medium`, `high`, `xhigh`, `max`) in `internal/config`, add `Effort`
      to `orchestrate.Role` with `#<effort>` parsing and formatting in `ParseRole`/`Role.String`, and expose `effort` on
      `feed.Role`, with unit tests for parsing, invalid suffixes, reviewer deduplication, equality, and JSON
      round-trips.
- [x] Add `harness.SupportsEffort` and forward `Request.Effort` in `internal/harness`: map OpenCode batch effort onto
      `--model <model>#<effort>` (resolving `OpencodeDefaultModel` when `Model` is empty and warning when unavailable or
      interactive), add `{effort}` to `generic`, keep Claude's `--effort`, and keep `agy` ignoring separate effort, with
      adapter unit tests.
- [x] Wire `Role.Effort` through every orchestrated turn builder (worker, task/phase reviewers, final worker, final
      reviewers and docs pass with `implement.final.effort` fallback, close-out, and `warmRole`), add `--effort` for
      single-session `good-vibes implement`, honor `Role.Effort` precedence in `good-vibes consult`, add orchestrator
      and CLI tests, and update `internal/config/defaults.toml` comments and `docs/concepts/implement-sessions.md` for
      role effort syntax and adapter behavior.

### Phase 2: Launchpad, Model Picker, Phase Customizer, and dashboard effort UI

Complexity: medium (integrates effort cycling and display across `roleEditor`, Launchpad, Phase Customizer, boundary
picker, and dashboard component rows)

Risk: medium (interactive TUI state transitions and width-sensitive rendering have partial automated coverage and a
layout bug could obscure labels without data loss)

- [x] Add `e` effort cycling (`default → low → medium → high → xhigh → max`) to `roleEditor` in `internal/tui/form.go`
      when `harness.SupportsEffort` is true, clear effort when switching to a harness without effort support (such as
      `agy`), preserve effort through catalog and custom model selection, and render the active effort and hint in the
      picker with Bubble Tea tests.
- [x] Render non-empty role effort on Launchpad rows, Phase Customizer cells, boundary picker rows, and dashboard
      component rows, with TUI tests covering new runs, resumed runs, mixed-effort run buffers, and narrow widths.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
