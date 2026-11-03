# Design: Replace implement modes with profiles

## Context

- `internal/orchestrate/mode.go` holds `Role`, `Roles`, `Mode`, the four `Presets()`, `ModeNames`, `AllModeNames`, and
  `ResolveMode`. `ResolveMode` picks a preset or a custom `implement.modes.<name>` that `extends` a preset, then applies
  `implement.worker_harness` and the custom fields.
- `internal/config/config.go` merges layers as flat dotted keys (`merge`), tracks an `Origin` per key, and decodes into
  `Config`. The allowed keys come from struct tags (`structKeys`), and a map of structs becomes `path.*.field`. Layers
  are embedded defaults, user, project, local, env, then flags (`Options.Flags`).
- `ImplementConfig` mixes run settings (`ReviewerSession`, `ReviewContext`, `Prompts`) with mode selection (`Mode`,
  `Modes`, `WorkerHarness`) and plumbing (`Runner`, `UI`, `Verify`, and so on).
- `internal/cli/implement.go` treats the mode name as the run style: empty means one interactive session
  (`tui.StyleSingle`), any other name means orchestrated. `startChoices` builds one `tui.StyleChoice` per mode;
  `resolveRoles` applies `--worker`, `--reviewer`, and `--no-reviewers`; `chooseResume` re-resolves `run.Mode` to fill a
  missing `MaxRounds`.
- `internal/orchestrate/state.go` saves `Run.Mode`. The worker prompt (`prompt.go`) and both reviewer templates
  (`prompts/reviewer.md`, `prompts/handoff-reviewer.md`) print the mode. The dashboard HUD shows it.
- The loop itself (`run.go`, `session.go`) never branches on the mode name. It reads `Roles` and `Config.Implement`.
  This change keeps it that way and makes it a rule.

Invariant to keep: the loop reads settings, never a profile name. A resume uses the settings saved with the run.

## Approach

### Run settings as plain `[implement]` keys

The settings a profile may change live directly in `[implement]` with embedded defaults:

| Key | Default | Notes |
|---|---|---|
| `implement.worker` | `"mid"` | A role: `harness`, `harness:tier`, `harness@model`, or a bare tier on `default_harness`. Replaces `worker_harness`. |
| `implement.reviewers` | `["top"]` | Roles. A bare tier uses the worker's harness. `[]` means verify only. |
| `implement.max_rounds` | `3` | Rounds per task before the run stops. |
| `implement.reviewer_session` | `"task"` | Unchanged. |
| `implement.review_context` | `[]` | Unchanged. |
| `implement.prompts.reviewer`, `implement.prompts.handoff_reviewer` | `""` | Unchanged. |

Remove `implement.mode`, `implement.modes`, and `implement.worker_harness`.

### Profiles as a config layer

```go
// ProfileConfig is one named set of run settings. Its keys mirror [implement].
type ProfileConfig struct {
    Worker          string       `toml:"worker"`
    Reviewers       []string     `toml:"reviewers"`
    MaxRounds       int          `toml:"max_rounds"`
    ReviewerSession string       `toml:"reviewer_session"`
    ReviewContext   []string     `toml:"review_context"`
    Prompts         PromptConfig `toml:"prompts"`
}

// in ImplementConfig
Profile  string                   `toml:"profile"`
Profiles map[string]ProfileConfig `toml:"profiles"`
```

`config.Options` gains `Profile string`. `Load` merges files and env as today. Then, if a profile is named (the option,
or else the merged `implement.profile`), it builds one more source: every flat key `implement.profiles.<name>.<rest>`
becomes `implement.<rest>`, with origin `LayerProfile` and the profile name. That source goes after env and before
flags. A named profile that has no keys is an error that lists the known profiles.

This uses the flat-key merge, so:

- Profiles merge by key across layers. A user-config profile can be tuned by one key in a project file.
- `config show --origin --profile <name>` shows which keys the profile set.
- An explicit profile beats env, which matches what a person asking for it expects. Flags still win.

A test asserts that every `ProfileConfig` key is also an `implement.*` key, so the two cannot drift. Validation checks
profile values with the same rules as the base keys (`reviewer_session`, non-negative `max_rounds`).

Rejected: a typed overlay in `orchestrate`, as `ResolveMode` does today. It works, but it loses origins and duplicates
the layering rules in a second place.

Rejected: keeping `extends`. Profiles overlay the defaults, and layering already gives inheritance. One level of
`extends` adds a second rule for the same thing.

### Roles from config

Rename `mode.go` to `roles.go`. Delete `Mode`, `Presets`, `ModeNames`, `AllModeNames`, and `ResolveMode`. Add:

```go
// ResolveRoles reads the worker, reviewers, and round limit from the merged
// config. Reviewers inherit the worker's harness unless they name one.
func ResolveRoles(cfg config.Config) (Roles, error)
```

`Roles.Validate()` drops its `mode` argument and its messages name the config key instead. `--worker`, `--reviewer`,
`--no-reviewers`, and a new `--max-rounds` become flag-layer values for `implement.worker`, `implement.reviewers`, and
`implement.max_rounds`, so `resolveRoles` in the CLI goes away. `--harness` becomes a flag-layer value for
`default_harness`, used by both the single session and bare worker tiers.

### Run style

Add `implement.style`, `"session"` (default) or `"orchestrated"`, and a `--style` flag. `--profile`, `--worker`,
`--reviewer`, `--no-reviewers`, and `--max-rounds` imply `orchestrated`; combining them with `--style session` is an
error. `tui.StyleSingle` stays for the session; add `tui.StyleOrchestrated`.

The start screen lists: single session, orchestrated (current config), then one entry per profile, labeled with the
profile name. Choosing a profile entry reloads config with that profile to fill its lineup. `StyleChoice` gains a
`Profile` field; `Selection` carries it back so the run records it.

### Run state

`Run.Mode` becomes `Run.Profile`, a label that may be empty. Add `Run.Settings`, saved at start:

```go
type RunSettings struct {
    ReviewerSession string       `json:"reviewer_session"`
    ReviewContext   []string     `json:"review_context,omitempty"`
    Prompts         PromptConfig `json:"prompts"`
}
```

`Roles` already saves agents and `MaxRounds`. On resume the runner copies `Run.Settings` over the loaded config before
building the loop, and `chooseResume` stops re-resolving a mode. A run saved before this change has no settings and uses
the current config. That is acceptable for a PoC.

### Prompts and display

Drop `Mode` from the prompt structs, the worker prompt line, and both reviewer templates. Custom templates that use
`{{.Mode}}` stop rendering; the docs say so. The dashboard HUD, `status`, `--print`, and the stop message show the
profile name when set, and nothing otherwise.

## Verification

`go test ./... && golangci-lint run ./... && good-vibes docs lint`, plus:

- Config: a profile in the user file plus one key overriding it in the project file resolves to the merged values, and
  `config show --origin --profile p` reports each origin. An unknown profile errors and lists known names. An env value
  for `implement.max_rounds` loses to a profile and a `--max-rounds` flag beats both.
- No profile: `good-vibes implement <slug> --style orchestrated --print` shows a worker on `mid`, one `top` reviewer,
  and `max_rounds` 3.
- `--profile p --print` shows the profile's lineup and settings. `--reviewer x --style session` errors.
- Resume: start a run with profile `p`, edit `p` in config, resume. The saved settings and lineup are used.
- The loop: grep shows no `Profile` reads in `run.go` or `session.go`.
- The start screen lists session, orchestrated, and each profile, and a profile entry shows its lineup in every phase.

## Risks

- **Silent loss of old config.** A file with `implement.mode` or `implement.modes` fails to load as an unknown key. This
  is loud, which is the goal. The error names the key; the docs show the profile equivalent.
- **Profile beats env.** Someone who sets `GOOD_VIBES_IMPLEMENT__MAX_ROUNDS` and also a profile may be surprised. The
  `--origin` output shows it, and the reference doc states the order.
- **Two style signals.** `implement.style` and implied flags could disagree. Conflicts error instead of guessing.
- **Custom reviewer templates.** Any template that prints `.Mode` breaks. The render error names the field.

## TODO

### Phase 1: Run settings and profiles in config

- [x] Add `implement.worker`, `implement.reviewers`, `implement.max_rounds`, `implement.style`, `implement.profile`, and
  `implement.profiles` to `ImplementConfig` and `internal/config/defaults.toml`; remove `mode`, `modes`, and
  `worker_harness`; validate profile values with the base rules
- [x] Add the profile layer to `config.Load` (`Options.Profile`, `LayerProfile`) and `--profile` to `config show`
- [x] Add config tests for profile merging across layers, layer order against env and flags, unknown profiles, and
  `ProfileConfig` keys mirroring `implement.*`
- [x] Docs: update `docs/reference/config.md` for the new keys, the profile layer, and the removed keys

### Phase 2: Roles, style, and run state without modes

- [x] Replace `mode.go` with `roles.go` and `ResolveRoles`; drop the mode argument from `Roles.Validate`
- [x] Rework `internal/cli/implement.go`: `--style`, `--profile`, `--max-rounds`; agent flags and `--harness` as
  flag-layer values; start choices from the session, the current config, and each profile; resume without
  `ResolveMode`
- [x] Add `StyleOrchestrated` and `Profile` to `internal/tui` start-screen types and show the profile in the dashboard
  HUD
- [x] Rename `Run.Mode` to `Run.Profile`, save `Run.Settings`, and apply them on resume in `internal/orchestrate`
- [x] Drop `Mode` from the worker prompt, the prompt structs, and `prompts/reviewer.md` and
  `prompts/handoff-reviewer.md`
- [x] Update CLI, TUI, orchestrate, and watch tests that name modes
- [x] Docs: update `docs/concepts/orchestrated-runs.md`, `docs/concepts/implement-sessions.md`, and `README.md` to
  describe styles and profiles instead of modes
