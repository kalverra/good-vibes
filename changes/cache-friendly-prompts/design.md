# Design: Make agent prompts cache-friendly across sessions

## Context

Two packages shape the first user message every hosted or headless agent receives:

1. **`internal/runner` (`core.go`)** drives `herdr-core` via the `hc` CLI (`execHC`).
   - `coreHost.startWith` runs `hc run --bg --json --name <name> ...` with the inherited environment, including
     `$HC_TERMINAL_ID` (the run terminal). That makes each agent a child of the run terminal.
   - `coreHost.send` and `coreHost.waitOnce` also inherit `$HC_TERMINAL_ID`. Because `good-vibes` emits OSC 7501 status
     reports on its own run terminal (`internal/herdr`), `herdr-core` marks the run terminal `reported = true`.
   - Inside `herdr-core` (`notes.rs`, `Core::tagged`), `terminal.send` wraps the pasted text in
     `<hc from="<addr>">...</hc>` whenever `notes` is enabled and both sender (`caller`) and target have
     `reported == true`.
   - Inside `herdr-core` (`cli.rs`, `caller()`), when `HC_TERMINAL_ID` is unset, `hc` falls back to
     `"ppid:<parent-pid>"`. `parse_id("ppid:...")` returns `None`, so `Core::tagged` returns the prompt unmodified,
     while `api.rs` still keys `last_send` on `(caller, target)` across `hc send` and `hc wait` from the same
     `good-vibes` process.
   - Without `--no-notify` on `hc run`, `herdr-core` may also queue parent notes into the run terminal when a child
     blocks or exits.

2. **`internal/orchestrate` (`prompt.go`, `prompts/*.md`, `review.go`)** renders worker and reviewer prompts and parses
   verdict files.
   - `renderWorker` and `renderPhaseFix` (`prompt.go`) already put rules, checks, and `## Design` before
     `## Current task` / `## Current fix`, but place the change slug on line 1 and `DesignPath` inside `## Rules` /
     `## Task notes`.
   - `final-worker.md` puts the per-round `## Problem` (verify failures and reviewer issues) *before* `## Rules`,
     `## Checks`, `## Proposal`, and `## Design`.
   - `reviewer.md`, `final-reviewer.md`, `handoff-reviewer.md`, `final-docs.md`, and `final-reviewer-docs.md` put
     per-reviewer metadata (`{{.Number}}`, `{{.Reviewer}}`, `{{.Diff.PromptPath}}`, `{{.VerdictPath}}`) at the top,
     before `## Review standards`, `## Proposal`, `## Design`, and `## Diff`.
   - `ParseVerdict(path, fallbackReviewer)` (`review.go`) already falls back to `fallbackReviewer` whenever YAML front
     matter omits `reviewer:`.
   - Users can override prompt templates via config; the Go template structs (`reviewerPrompt`, `finalReviewerPrompt`,
     `handoffReviewPrompt`, `finalDocsPrompt`, `finalReviewerDocsPrompt`) are part of that contract.

## Approach

### 1. Tag-free `hc send` and `--no-notify` child launches (`internal/runner/core.go`)

```mermaid
sequenceDiagram
  participant GV as good-vibes (PID P, terminal t4j6)
  participant HC as hc CLI
  participant CORE as herdr-core

  GV->>HC: hc run --bg --no-notify (env keeps HC_TERMINAL_ID=t4j6)
  HC->>CORE: terminal.run (parent=t4j6, notify=false)
  GV->>HC: hc send --wait (env strips HC_TERMINAL_ID)
  HC->>CORE: terminal.send (caller="ppid:P", no hc tag)
  GV->>HC: hc wait (env strips HC_TERMINAL_ID)
  HC->>CORE: terminal.wait (caller="ppid:P", matches last_send)
```

- In `coreHost.startWith`, add `"--no-notify"` to the `hc run` argument list. Child terminals still inherit
  `HC_TERMINAL_ID` so they stay attached to the run terminal and die with it, while `notify = false` stops `herdr-core`
  from typing automatic parent notes into `good-vibes`.
- In `execHC`, when `len(args) > 0 && (args[0] == "send" || args[0] == "wait")`, set
  `cmd.Env = envWithout(os.Environ(), "HC_TERMINAL_ID")`. Every other `hc` command (`run`, `get`, `read`, `kill`, `rm`,
  `ls`, `label`) keeps the full inherited environment.
- Extract a small helper `envWithout(environ []string, key string) []string` so stripping `HC_TERMINAL_ID` is directly
  unit-testable without spawning `hc`.

**Rejected alternative:** Asking users to set `notes = false` in `~/.config/herdr-core/config.toml`. That disables
`herdr-core` notes globally for every unrelated agent session on the machine, and still fails out-of-the-box for every
new user.

### 2. Stable-first reviewer prompts without redundant metadata (`internal/orchestrate/prompts/`)

```mermaid
flowchart TD
  R1["Role and verdict rules (static across all runs)"] --> R2["Review standards (static per repo)"]
  R2 --> R3["Change context: Proposal, Design, Phase handoffs, Diff index"]
  R3 --> R4["Per-session tail: Before you stop, VerdictPath, done file"]
```

- Keep all fields (`Number`, `Reviewer`, `Diff.PromptPath`, `VerdictPath`) populated on the Go template structs in
  `internal/orchestrate` so custom user templates continue to render unchanged.
- Update the five embedded reviewer templates:
  - `reviewer.md`, `final-reviewer.md`, `handoff-reviewer.md`:
    1. Lead with static role instructions and verdict rules (no `{{.Number}}`, no `{{.Reviewer}}`, no
       `{{.Diff.PromptPath}}`, and no `reviewer:` line in the YAML front-matter example).
    2. Follow with `## Review standards` (`{{.Context}}`), `## Proposal`, `## Design`, `## Phase handoffs` (when
       present), `## Verify` / `## Final verify`, and `## Diff`.
    3. Place per-session output instructions last under `## Before you stop`: `Write {{.VerdictPath}}` with
       `verdict: approve` or `verdict: changes`, plus the done-file rule.
  - `final-docs.md`: apply the same ordering—static docs-pass rules and verdict format (no `reviewer:` line, no
    `{{.Diff.PromptPath}}`) first, then `## Docs`, `## Docs to check`, and `## Diff`, with `{{.VerdictPath}}` last under
    `## Before you stop`.
  - `final-reviewer-docs.md`: drop `{{.Number}}` and `{{.Reviewer}}` from line 3, place static format rules first, and
    put `{{.MissingDocList}}`, diff paths, and `{{.OutputPath}}` last.
- Keep saving the prompt archive on disk (`reviewerPromptPaths` / `finalDocsPromptPaths`) for post-run debugging; only
  the in-prompt reference to `{{.Diff.PromptPath}}` is removed.
- `ParseVerdict` already accepts front matter with no `reviewer:` key and fills `Verdict.Reviewer` from
  `fallbackReviewer`; add explicit unit coverage locking in that contract.

**Rejected alternative:** Removing `Number`, `Reviewer`, and `PromptPath` from the Go structs. That would break custom
templates configured via `implement.prompts.*` for zero caching benefit.

### 3. Stable-first worker prompts (`internal/orchestrate/prompt.go`, `prompts/final-worker.md`)

```mermaid
flowchart TD
  W1["Static rules, note guidance, project checks"] --> W2["Change header: slug, DesignPath, Proposal, Design, Handoff"]
  W2 --> W3["Per-turn tail: TODO, working set, feedback, Current task / Problem"]
```

- In `renderWorker` and `renderPhaseFix` (`prompt.go`):
  - Move the static `## Rules`, `## Task notes` / `## Phase fix note`, and `## Checks` blocks ahead of the change slug
    and `DesignPath` line so even different changes in the same repo share the rules-and-checks prefix.
  - Keep `## Proposal`, `## Design`, and `## Latest handoff` next (shared across tasks in the same run), followed by
    per-task `## TODO`, earlier task notes, working set, feedback, and `## Current task` / `## Current fix`.
- In `final-worker.md`:
  - Move `## Rules`, `{{.Checks}}`, `## Commit note` guidance (without the path), `## Proposal`, `## Design`, and
    `## Phase handoffs` ahead of `## Problem` (verify failures and reviewer issues) and the `{{.NotePath}}` instruction.
  - Keep the final fix round's short continuation prompt behavior unchanged (when a session continues, `Proposal` and
    `Design` are already omitted).

## Verification

- Standard checks: `good-vibes verify lint`, `good-vibes verify test`, `good-vibes verify test-runs`, and
  `good-vibes verify docs`.
- Runner unit tests (`internal/runner`):
  - `coreHost.startWith` passes `--no-notify` to `hc run`.
  - `execHC` environment helper strips `HC_TERMINAL_ID` for `send` and `wait` and preserves it for `run`, `get`, `read`,
    `kill`, `rm`, `ls`, and `label`.
- Prompt prefix and verdict unit tests (`internal/orchestrate`):
  - Two parallel reviewers rendered from `reviewer.md`, `final-reviewer.md`, and `handoff-reviewer.md` share an
    identical byte prefix through `## Design` / `## Diff`, differing only in the trailing `## Before you stop` section.
  - None of the five embedded reviewer templates render `{{.Reviewer}}`, `{{.Number}}`, or `{{.Diff.PromptPath}}`.
  - `ParseVerdict` parses a verdict file with only `verdict: approve` / `verdict: changes` and populates
    `Verdict.Reviewer` from `fallbackReviewer`.
  - Consecutive tasks in `renderWorker` share an identical prefix through `## Design`, and two runs with different slugs
    share the leading rules-and-checks prefix.
  - `final-worker.md` renders `## Rules`, `## Proposal`, and `## Design` before `## Problem`.
- Manual post-change check (during a real run): inspect two consecutive tasks or two parallel reviewers on the same
  model in `.good-vibes/runs/<id>/state.json` and logs to confirm no `<hc from="...">` wrapper appears and that turn 1
  of session 2 reports `cache_read_tokens > 0` (or note any harness-level prefix that prevents it).

## Risks

- **`herdr-core` changes how `caller()` handles an unset `HC_TERMINAL_ID`.** If a future `herdr-core` version stopped
  falling back to `ppid:<pid>` or rejected `wait` without `HC_TERMINAL_ID`, `waitOnce` could lose `last_send` tracking.
  *How we would notice:* `coreHost.send` already passes `--wait` (which uses `sent.turn` directly in `herdr-core`), and
  `coreHost.promptLost` checks `hc get` turn counters; any `hc wait` error surfaces immediately in run logs.
- **Custom tests or golden files in `internal/orchestrate` assert exact heading order or `reviewer:` in prompts.**
  *How we would notice:* `go test ./internal/orchestrate/` fails loudly during the phase that edits the templates, and
  tests are updated alongside the templates.
- **Harness-injected dynamic prefixes (e.g., per-session timestamps in system prompt) still cap cross-session cache hits
  on some harnesses.** *How we would notice:* The manual two-session check after landing shows whether
  `cache_read_tokens` rises on turn 1; even if a specific harness adds a dynamic header, dropping `<hc from="...">` and
  redundant reviewer fields still removes prompt noise and formatting drift.

## TODO

### Phase 1: Suppress Herdr sender tags on orchestrator sends

Complexity: medium (requires coordinating caller identity across hc run, hc send, and hc wait without breaking child
lifecycle or turn tracking)

Risk: low (isolated to internal/runner/core.go with unit tests and trivial revert)

- [x] Pass `--no-notify` on `hc run` in `coreHost.startWith` (`internal/runner/core.go`), add an `envWithout` helper,
      and strip `HC_TERMINAL_ID` from `cmd.Env` in `execHC` for `send` and `wait` calls while keeping it for `run` and
      all other commands. Add unit tests covering `--no-notify` on `startWith` and `HC_TERMINAL_ID` stripping vs.
      preservation.

### Phase 2: Reorder reviewer prompts stable-first and drop redundant metadata

Complexity: low (template reordering and field removal across embedded reviewer prompts with existing ParseVerdict
fallback)

Risk: low (prompt layout and verdict parsing are verified directly by internal/orchestrate unit tests, and template
structs keep all fields for custom templates)

- [x] Reorder `internal/orchestrate/prompts/reviewer.md`, `final-reviewer.md`, `handoff-reviewer.md`, `final-docs.md`,
      and `final-reviewer-docs.md` so static rules, review standards, `## Proposal`, `## Design`, handoffs, and diff
      index precede the per-session output section (`## Before you stop` with `{{.VerdictPath}}` / `{{.OutputPath}}`).
      Drop `{{.Number}}`, `{{.Reviewer}}`, `reviewer:` in YAML examples, and `{{.Diff.PromptPath}}` from the embedded
      templates while keeping those fields populated on the Go structs. Update existing tests and add prefix-sharing
      tests (two parallel reviewers sharing a byte-identical prefix through `## Design` / `## Diff`) plus a
      `ParseVerdict` test with no `reviewer:` front-matter line.

### Phase 3: Put static rules and checks first in worker prompts

Complexity: low (local section reordering inside internal/orchestrate/prompt.go and final-worker.md)

Risk: low (small blast radius inside prompt rendering with existing prompt and run tests covering every section)

- [x] Reorder `renderWorker` and `renderPhaseFix` (`internal/orchestrate/prompt.go`) and
      `internal/orchestrate/prompts/final-worker.md` so static rules, note instructions, and project checks precede the
      change slug and `DesignPath`, followed by `## Proposal`, `## Design`, and handoffs, with per-turn `## TODO`,
      working set, feedback / `## Problem`, and `## Current task` / `## Current fix` last. Update existing prompt tests
      and add prefix-stability tests covering consecutive tasks in a run and two runs with different slugs sharing the
      leading rules-and-checks prefix.

## Reviews

- [x] Phase 1 review: claude@claude-sonnet-5-5
- [x] Final review: claude@claude-sonnet-5-5
