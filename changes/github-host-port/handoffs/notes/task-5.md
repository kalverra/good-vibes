## Done

- `ARCHITECTURE.md` Code map "Entry and flow" now draws `publish` as push, PR, stack, and forge links (repo URL,
  permalinks), and its prose says `publish` answers forge link questions.
- Checked `docs/reference/commands.md` (`pr-body`) and `docs/concepts/change-lifecycle.md` ("Drafting a PR body"):
  both still describe the literal `github.com` remote, then `ssh -G` alias resolution, then `gh repo view` order, and
  that order matches `GitHubProvider.RepoURL`. No edits were needed.
- `go run ./cmd/good-vibes docs lint` passes.

## Deviations

None.

## Open issues

- Neither `docs/reference/commands.md` nor `docs/reference/config.md` says that `pr-body` link lookup stays on when
  `publish.provider = ""`. The behavior is intentional and unchanged, but the config text only says `""` disables
  publishing.

## Next-phase notes

- The commands reference and the lifecycle concept need no change for the provider move because they describe
  user-visible behavior, not package ownership.
- If a later phase documents `publish.provider = ""`, say that pushes and PRs stop while `pr-body` still resolves
  GitHub links through the GitHub provider.

## Commit

Document forge links in the architecture map

The publish package now owns forge link questions, so the code map should
name that job beside pushing and opening PRs. The two user-facing docs still
describe the lookup order the provider keeps.
