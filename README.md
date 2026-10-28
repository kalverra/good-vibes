# good-vibes

A light change flow for repos where agents write code: **Propose → Design → Implement + Document**.

good-vibes is one Go binary. It does the deterministic parts — templates, status, checks, archive — and agents do the thinking. Docs live in `docs/` and describe the system as it is now, updated with every change.

## Install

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

The skills are plain Markdown. Symlinks are used where the harness supports them; good-vibes copies files as a fallback.

## The flow

This release ships steps 1–4. `implement` and `done` land in the next milestones; until then, agents implement from the design and the binary archives by hand.

| Step | Command | What happens |
|---|---|---|
| Propose | `good-vibes propose rate-limit-api` | Scaffolds `changes/rate-limit-api/proposal.md`; you and an agent fill in Why, Problem, Decision |
| Accept | `good-vibes accept rate-limit-api --by adam,sam --in <pr-or-doc-url>` | Records status and audit fields |
| Design | `good-vibes design rate-limit-api` | Scaffolds `design.md`; run it again on a valid design to mark it designed |
| Implement | `good-vibes implement rate-limit-api` | Launches your harness with the design and the next phase *(next milestone)* |
| Done | `good-vibes done rate-limit-api` | Writes an ADR into `docs/decisions/` and archives the change *(next milestone)* |

`good-vibes status` lists every active change. `good-vibes check` validates proposals, designs, and the Docs rule; it exits non-zero on errors.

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

Project config can pin a minimum binary version. Older binaries fail with a clear message instead of misreading the file:

```toml
min_version = "0.2.0"
```

## Docs

`docs/` uses the [Diátaxis](https://diataxis.fr) split by default: `concepts/`, `guides/`, `runbooks/`, `reference/`, `decisions/`. Doc types, folders, and required sections are configurable in `good-vibes.toml`.

## Commands

```
good-vibes init        Set up good-vibes in a repo
good-vibes propose     Scaffold a proposal
good-vibes accept      Record acceptance of a proposal
good-vibes design      Scaffold or confirm a design
good-vibes status      Show change status
good-vibes check       Validate changes, designs, and the Docs rule
good-vibes config      Show merged config and value origins
```

Run `good-vibes <command> --help` for flags.

## License

MIT. See [LICENSE](LICENSE).
