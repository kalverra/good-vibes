# Final fix

## Done

- Corrected the final-gate effort prose in `internal/config/defaults.toml` and the `FinalConfig`/`Policy` comments: a
  role's own `#<effort>` wins, and `implement.final.effort` is only the final reviewer fallback. Claude uses `--effort`,
  an OpenCode batch turn appends a variant, generic expands `{effort}`, and Antigravity stays on its model slug.
- Restored `docs/decisions/changes/human-led-planning.md` to its base content so the closed ADR is not rewrapped for an
  unrelated change.
- Restored the removed Launchpad, Model Picker, tier-alias, and scroll notes in `docs/concepts/implement-sessions.md`
  and kept only the effort additions. Added a `budget` override with a reason because the restored picker detail sits one
  line over the concept cap.
- Removed the duplicate `roleEffort(role, "")` calls from workers, reviewers, and close-out; those turns now rely on
  `turnRequest` reading `spec.spec.Effort`, while final gate turns keep the fallback helper. Documented the rule on
  `turnSpec.effort`.
- Collapsed `joinEffort` and `effortSuffix` into `roleEffortLabel`/`roleIdentityLabel`, so plain and styled labels share
  one suffix helper and the harness-default-with-effort case is named once.
- Added `implement` prose and `--worker`/`--reviewer` help for `#<effort>` and single-session `--effort`, then regenerated
  the command reference.
- Documented OpenCode interactive effort behavior in `docs/guides/herdr.md` and the optional `effort` field on status
  feed role entries in `internal/orchestrate/doc.go`.

This round confirmed the round-2 issues are fixed, so no further code or doc changes were needed.

## Checks

- `go run ./cmd/good-vibes fix --no-checks` — no changes.
- `go run ./cmd/good-vibes docs generate --check`, `docs names`, `docs fences`, and `docs lint` — pass, with the
  pre-existing warnings.
- `go test -race ./...` and `golangci-lint run ./...` — pass.

## Commit

fix: align effort docs and role labels

Final reviewers found stale effort prose, two ways to resolve a turn's effort, and repeated label helpers after the
feature landed. Correct the docs to describe the final fallback and per-harness forwarding, restore unrelated text, and
keep one effort path through a turn and one label helper.
