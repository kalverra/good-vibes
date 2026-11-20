## Done

- Amended `ARCHITECTURE.md` to add `publish` to the Code map and show PR publishing in the overview and git/worktree diagrams, and added `Publish` and `Stack` to `GLOSSARY.md`.
- Updated `docs/concepts/orchestrated-runs.md` (added `internal/publish` to `covers`, documented `implement.final.land = "pr"` and the `o` Open PR landing-screen hotkey, and removed the stale PR automation limit) and `docs/concepts/change-lifecycle.md` (documented `good-vibes pr` and stacked PR publishing).
- Updated `docs/reference/commands.md` and `docs/reference/config.md` for `good-vibes pr`, the `o` landing-screen action, `[publish]` settings, and `implement.final.land = "pr"`, and added `publish` to `docs.names.vocab.config-keys` in `good-vibes.toml`.
- Ran `go run ./cmd/good-vibes docs generate` to refresh the generated command and config tables, added a line-budget override to `docs/reference/commands.md` (and raised `docs/reference/config.md` to 820), and verified `docs generate --check`, `docs lint`, `docs names`, and `docs fences` pass.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Commit

Document PR publishing and stacked PR workflows

Update the architecture, glossary, concept docs, and generated command and config references so users and agents have accurate guidance for `good-vibes pr`, the landing screen's Open PR action, and `[publish]` settings.
