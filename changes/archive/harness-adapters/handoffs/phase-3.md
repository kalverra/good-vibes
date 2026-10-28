# Phase 3 handoff — harness adapters

## Done

- `harness.Request` carries mode, model, session, and permissions; `Result` carries the session id.
- `harness.Options` maps tiers to models and holds the generic argv template and OpenCode's read-only agent.
- Four adapters: Claude, OpenCode, Antigravity, generic. Batch and interactive modes, session resume, and
  permission flags are covered by fake-binary tests.
- Config learns `[harness.<name>]` with `tiers`, `readonly_agent`, and `command` leaves.
- `implement` passes per-harness options and keeps its interactive behavior.
- Docs: `docs/concepts/implement-sessions.md`, `docs/reference/config.md`, `docs/llms.txt`.

## Deviations

- The design named four generic placeholders. Implementation added `{permissions}` and `{mode}` so a custom
  command can enforce reviewer permissions itself. The design was updated before the code landed.
- Config gained `harness.<name>.readonly_agent`. OpenCode has no read-only flag, so a reviewer there needs an
  agent without write tools; without one the adapter stops with a clear error instead of letting the reviewer
  edit.
- Antigravity's interactive prompt uses the long `--prompt-interactive` flag; `-i` is its short alias.
- Claude's interactive edit session uses the CLI default. Print mode always sets an explicit permission mode
  (`acceptEdits` or `plan`), because a non-interactive session cannot answer a prompt.
- Session parsing accepts a single JSON object or a stream of them. OpenCode emits a stream.

## Open issues

- OpenCode batch runs may still ask for permission depending on the user's config. `--auto` is only added for
  `Yolo`; a reviewer needs `readonly_agent`, and a worker may need the project to allow edits.
- `harness.Options.Tiers` is not validated. An unmapped tier silently falls back to the harness default model.
  The orchestrator should warn when a mode needs a tier that has no mapping.
- `agy` JSON output shape is not pinned by a real call, only by the fake. The key list is permissive
  (`conversation_id`, `conversationId`, `id`, plus session spellings), which should absorb a rename.

## Files touched

- `internal/harness/harness.go`, `exec.go`, `claude.go`, `opencode.go`, `agy.go`, `generic.go`
- `internal/harness/harness_test.go`
- `internal/config/config.go`, `defaults.toml`, `config_test.go`
- `internal/cli/cli.go`, `implement.go`, `implement_test.go`, `cli_test.go`, `init.go`
- `docs/concepts/implement-sessions.md`, `docs/reference/config.md`, `docs/llms.txt`

## Next-phase notes

The orchestrator can now ask for `harness.Batch` with a tier-resolved `Model`, a `Session` to resume, and
`ReadOnly` for reviewers. Reviewers should reuse the session id returned in `Result.Session`. A mode that
picks a tier with no mapping should warn once, not per call.
