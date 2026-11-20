# Close-out

## Consequences

- Publishing finished changes is now a single keypress (`o`) on the landing screen, a standalone `good-vibes pr` run (for one change or a dependency-ordered stack), or an opt-in unattended step (`implement.final.land = "pr"`).
- Recording `BaseBranch` on each run decouples stacked PR publishing from automated dependent-run scheduling while giving `stacked-runs` the exact field it will populate later.
- Keeping `internal/publish` free of internal package imports via `GitRepo`, `Provider`, and callbacks makes push safety, ancestor walking, and stack planning deterministic to test without live remotes.
- Post-run state now persists `PublishedHead` and `PR` in `run.json`, and publishing is an outward side effect that cannot be rolled back automatically if a later change in a batch fails; partial runs rely on per-change state persistence and idempotent re-runs.
- PR body rendering now splits into a disk/`HEAD` path (`pr-body`) and a pushed-revision path (`ShowAt` and `LastCommitWithPath`) so landing-screen publishes resolve ADR bodies and GitHub permalinks from `run.Branch` while the main checkout stays on `main`.
- `docs/reference/commands.md` and `docs/reference/config.md` required line-budget overrides (`820` lines for config) to hold the new command and `[publish]` reference entries; splitting reference docs by topic may be needed as more commands are added.

## Alternatives considered

- **Configured shell hook:** Would force every project to script stack base detection, PR body rendering, draft flags, and idempotent updates. Rejected in favor of a built-in provider seam.
- **Using `gh stack submit --auto` with local stack tracking:** Requires local `gh stack` tracking state, writes generic titles and bodies that would need a second `gh pr edit` pass, and pushes branches itself—bypassing the `PublishedHead` force-push guard. Rejected in favor of `gh pr create`/`edit` plus `gh stack link <base> <pr-url>...`.
- **Direct GitHub REST/GraphQL client:** Would force `good-vibes` to store tokens, handle enterprise host auth, and track stack API changes. Rejected in favor of driving `gh` so auth stays outside `good-vibes`.
- **Waiting on `stacked-runs` before supporting stacked PRs:** Rejected; recording `BaseBranch` at run start lets manually stacked branches publish as a stack now and plugs into `stacked-runs` later.
- **Falling back to `gh` inside `gitx.DefaultBranch`:** The design suggested falling back to `gh` when `refs/remotes/<remote>/HEAD` is unset. Instead, `gitx.DefaultBranch` queries `git ls-remote --symref <remote> HEAD` before falling back to `"main"`, keeping `internal/gitx` purely git-based.

## Implementation notes

- **Plan deviations:**
  - `gitx.DefaultBranch` uses `git ls-remote --symref` instead of shelling out to `gh`.
  - `publish.ResolveBaseLocal` shares `resolveBasePrefix` with `publish.Plan` (backed by `gitx.Repo.LocalDefaultBranch`) so landing-screen labels match publish planning without making network calls before the screen opens.
- **Limits:**
  - Stack linking requires `gh stack` to be installed and GitHub Stacks enabled on the repository; when unavailable (missing or exit code `9`), `good-vibes` warns and leaves the PRs open with chained `--base` branches.
  - Publishing a child branch whose parent is unpushed and omitted from the batch is refused rather than opening a PR against trunk with duplicate commits.
  - Re-publishing after foreign commits land on the remote branch is refused whenever the remote tip no longer matches `PublishedHead`.
  - `UpdatePR` preserves an existing PR's draft or ready state rather than flipping it on re-publish, so `--ready` does not promote an already-open draft PR.
  - `good-vibes` does not restack child branches after review fixes land on a lower PR.
  - Only GitHub is implemented behind `publish.Provider`.

## Follow-ups

- **Non-GitHub `publish.Provider` adapters:** Implement GitLab (`glab`) or Forgejo/Gitea adapters behind `publish.Provider`.
- **Automated dependent runs (`stacked-runs`):** Start dependent runs on top of an unlanded dependency's branch and set `run.BaseBranch` automatically.
- **Draft-to-ready promotion on re-publish:** Support promoting existing draft PRs (or an entire stack) to ready via `gh pr ready` when `--ready` is passed on re-publish.
- **Restacking after lower-PR review fixes:** Decide whether `good-vibes` should detect updated parent PRs and offer a restack-and-republish flow or leave rebasing to `gh stack`.
