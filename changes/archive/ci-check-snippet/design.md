# Design: Show the CI check in the hooks guide

## Context

`docs/guides/git-hooks.md` ends with a "Bypass and CI" section that says to keep the full check in CI. It
names no workflow, runner, or install step. Readers on a repo with hooks installed can go a long time without
noticing that CI never runs the check.

The repo already documents installing a pinned binary with Go's `tool` directive and mise, so the workflow can
use one of those without adding a new install path.

## Approach

Add one section to `docs/guides/git-hooks.md` with a complete GitHub Actions job:

- check out the repo with full history, so the stale scan can read it;
- set up Go from `go.mod`;
- install good-vibes with `go install ...@latest`, or a pinned version when the repo pins one;
- run `go test ./...` and `good-vibes check`.

The example runs the full check, not `--fast`, so stale sources and the generated index are covered the same
way as the pre-push hook. It uses Go rather than Homebrew because CI starts clean and the install is already
documented.

No code changes. The guide is the only hand-written file; `docs/llms.txt` is regenerated from its summary.

## Risks

- A copyable workflow can drift from a project's actual CI. The example stays short and names the two commands
  that matter.
- `@latest` can change under a repo that does not pin. The text says to pin the version the repo already uses.

## TODO

### Phase 1: CI example

- [x] Add the GitHub Actions example to docs/guides/git-hooks.md
- [x] Docs: update docs/guides/git-hooks.md and regenerate docs/llms.txt
