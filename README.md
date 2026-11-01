# good-vibes

A light change flow for repos where agents write code: **Propose → Design → Implement + Document**.

good-vibes is one Go binary. It does the deterministic parts — templates, status, checks, closing — and agents do the
thinking. Docs live in `docs/` and describe the system as it is now, updated with every change.

## Install

With Homebrew on macOS:

```sh
brew install kalverra/tap/good-vibes
```

Or with Go:

```sh
go install github.com/kalverra/good-vibes/cmd/good-vibes@latest
```

Pin it per project with Go's tool directive:

```sh
go get -tool github.com/kalverra/good-vibes/cmd/good-vibes@latest
go tool good-vibes --help
```

Or with [mise](https://mise.jdx.dev):

```toml
# mise.toml
[tools]
"go:github.com/kalverra/good-vibes/cmd/good-vibes" = "latest"
```

See [the install guide](docs/guides/install.md) for checksums and version checks.

### Alias it to `gv`

The binary is `good-vibes`. Every example below works with `gv` if you add an alias:

```sh
# bash / zsh
echo 'alias gv=good-vibes' >> ~/.zshrc

# fish
echo 'alias gv good-vibes' >> ~/.config/fish/config.fish

# or a shim on PATH
ln -s "$(command -v good-vibes)" ~/.local/bin/gv
```

## Start a project

```sh
cd your-repo
good-vibes init --harness claude
```

That writes:

- `good-vibes.toml` — project config
- `AGENTS.md` — flow instructions for agents
- `.agents/skills/` — `propose`, `design`, `implement`, `docs` skills
- `.claude/skills/` — symlinks to the skills above (with `--harness claude`)
- `changes/` and `docs/` with the default doc type folders
- with `--site mkdocs|starlight`: generator config and a GitHub Pages workflow that build from `docs/`

The skills are plain Markdown. Symlinks are used where the harness supports them; good-vibes copies files as a fallback.

## The flow

This release covers the whole flow: propose, accept, design, implement, check, docs, and done. An agent works from the
design and the binary closes the change.

| Step | Command | What happens |
|---|---|---|
| Propose | `good-vibes propose rate-limit-api` | Scaffolds `changes/rate-limit-api/proposal.md`; you and an agent fill in Why, Problem, Decision |
| Accept | `good-vibes accept rate-limit-api --by adam,sam [--in <pr-or-doc-url>]` | Records status and audit fields |
| Design | `good-vibes design rate-limit-api` | Scaffolds `design.md`; run it again on a valid design to mark it designed |
| Implement | `good-vibes implement rate-limit-api` | Starts your harness with the design, the latest handoff, and the next phase |
| Implement | `good-vibes implement rate-limit-api --mode balanced` | Runs a worker and reviewers in a worktree, task by task |
| Close | the `close` skill | Writes `closeout.md`: consequences, alternatives, implementation notes, follow-ups |
| Done | `good-vibes done rate-limit-api` | Folds the proposal and close-out into an ADR in `docs/decisions/` and deletes the change folder |

`good-vibes status` lists every active change. `good-vibes check` validates proposals, designs, the Docs rule, and
changed docs; it exits non-zero on errors. `good-vibes hooks print lefthook` (or `pre-commit`, `husky`) prints a snippet
that runs the fast check on commit and the full check on push.

### Orchestrated runs

Pass `--mode` (or set `implement.mode`) to run a change without watching every step. The binary creates a worktree on
`gv/<slug>`, runs a worker, runs your verify commands, and has one or more reviewers check each task. Only the binary
ticks boxes, writes checkpoints, and commits; an agent that tries gets reset.

```sh
good-vibes implement rate-limit-api --mode balanced
good-vibes implement rate-limit-api --resume     # after a stop
good-vibes commit rate-limit-api --per task      # write the branch afterward
good-vibes watch rate-limit-api                  # live phase, verify, review, and log tail
```

Built-in modes are `simple`, `balanced`, `intense`, and `extreme`. Map abstract tiers to models per harness:

```toml
[harness.claude.tiers]
mid = "sonnet"
top = "opus"

[implement]
verify = ["go test ./..."]
```

Inside Herdr, set `runner = "herdr"` to run the worker and each reviewer as an interactive agent in its own pane:

```toml
[implement]
runner = "herdr"
```

A blocked agent stops the run and names its pane. Answer it there, then `--resume`; the turn is not sent twice. See
[orchestrated runs](docs/concepts/orchestrated-runs.md) for the loop, checkpoints, and limits, and
[run inside Herdr](docs/guides/herdr.md) for the sidebar, panes, and blocked turns.

### Design TODOs

Every phase in a design names the doc work it needs. The binary reads this grammar, so the text is the contract:

```markdown
## TODO
### Phase 1: Storage layer
- [ ] Add rate_limits migration
- [ ] Docs: update docs/reference/schema.md

### Phase 2: API
- [ ] Add the limit middleware
- [ ] Docs: none (internal only)
```

Phases run in order. A phase without a `Docs:` task fails `good-vibes check`.

## Configuration

Layers, lowest to highest:

1. Embedded defaults
2. `~/.config/good-vibes/config.toml`
3. `good-vibes.toml` (project, committed)
4. `good-vibes.local.toml` (personal, gitignored)
5. `GOOD_VIBES_*` environment variables
6. Flags

See where each value came from:

```sh
good-vibes config show --origin
```

Environment variables use `__` between sections:

```sh
GOOD_VIBES_FLOW__REQUIRE_ACCEPT=true good-vibes check
```

Doc types are tables. They set the folder, the sections a doc of that type must have, and the starter template:

```toml
[docs.types.runbook]
dir = "runbooks"
required_sections = ["Purpose", "Preconditions", "Steps", "Rollback", "Verify"]
template = "runbook.md"

[docs.lint]
existing = "warn"   # off, warn, or error
changed = "error"
```

Project config can pin a minimum binary version. Older binaries fail with a clear message instead of misreading the
file:

```toml
min_version = "0.2.0"
```

## Docs

`docs/` uses the [Diátaxis](https://diataxis.fr) split by default: `concepts/`, `guides/`, `runbooks/`, `reference/`,
`decisions/`. Doc types, folders, required sections, and starter templates are configurable in `good-vibes.toml`.

Every doc carries YAML front matter: `id`, `title`, `type`, `summary` (one sentence), `tags`, `related`, `sources` (code
globs), and `last_verified`. The binary reads it:

```sh
good-vibes docs list --type runbook    # id, path, and summary
good-vibes docs get change-lifecycle   # one doc
good-vibes docs get config#keys        # one section
good-vibes docs lint                   # changed docs error, existing docs warn
good-vibes docs index                  # writes docs/llms.txt
good-vibes docs stale                  # warns when sources moved past last_verified
```

`docs/llms.txt` is the generated map agents read first. `good-vibes check` warns when it is out of date.

### Publish the docs site

`good-vibes init --site mkdocs` or `--site starlight` writes a starter that reads `docs/` directly and a GitHub Pages
workflow. The docs stay plain CommonMark; good-vibes has no runtime dependency on the generator. After the first push,
set Settings → Pages → Source to **GitHub Actions**. See
[publish the docs site](docs/guides/docs-site.md).

## Commands

```text
good-vibes init        Set up good-vibes in a repo
good-vibes propose     Scaffold a proposal
good-vibes accept      Record acceptance of a proposal
good-vibes design      Scaffold or confirm a design
good-vibes implement   Start a session for the next phase
good-vibes commit      Turn run checkpoints into real commits
good-vibes sign        Re-sign a run's commits
good-vibes status      Show change status
good-vibes check       Validate changes and docs
good-vibes hooks       Print git hook snippets
good-vibes done        Write the ADR and delete a change folder
good-vibes docs        List, get, lint, index, and check living docs
good-vibes config      Show merged config and value origins
```

Run `good-vibes <command> --help` for flags.

## License

MIT. See [LICENSE](LICENSE).
