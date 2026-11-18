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

<!-- good-vibes:unchecked a mise.toml, not good-vibes config -->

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
- `AGENTS.md` — flow instructions for agents, kept in a managed block that is appended to any existing file
- `.agents/skills/gv-*/` — `gv-propose`, `gv-design`, `gv-implement`, `gv-docs`, and `gv-close` skills, plus
  `gv-configure` for choosing project checks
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
| Implement | `good-vibes implement rate-limit-api --style orchestrated` | Runs a worker and reviewers in a worktree, task by task |
| Close | the `gv-close` skill | Writes `closeout.md`: consequences, alternatives, implementation notes, follow-ups |
| Done | `good-vibes done rate-limit-api` | Folds the proposal and close-out into an ADR in `docs/decisions/` and deletes the change folder |

`good-vibes status` lists every active change. `good-vibes check` validates proposals, designs, the Docs rule, and
changed docs; it exits non-zero on errors. `good-vibes hooks print lefthook` (or `pre-commit`, `husky`) prints a snippet
that runs the fast check on commit and the full check on push.

### Orchestrated runs

Pass `--style orchestrated` (or set `implement.style = "orchestrated"`) to run a change without watching every step. The
binary creates a worktree on `<slug>` (or `<change.branch_prefix><slug>` when you set a prefix), runs a worker, runs
your verify commands, and has one or more reviewers check each task. Only the binary ticks boxes, writes checkpoints,
and commits; an agent that tries gets reset.

On a terminal, the run opens a start screen first. It lists one interactive session, an orchestrated run with the
current config, and one entry per profile. A profile is a named set of run settings; it changes values, not the order of
steps. Choosing a run lists the worker and reviewers each phase will use, so you can set the whole run before it starts
and leave it unattended. For a multi-phase run the screen opens on All phases, where one worker and reviewer list
applies to every phase; `tab` moves to the phase list, where you can edit one phase, change its cadence with `c`, or
copy its lineup with `A`. Agents can be a harness, a configured tier, or an exact model id. Confirming saves the roster;
phase boundaries follow it without a prompt. `--pick-phases` keeps the interactive boundary picker, and
`--worker`/`--reviewer`/`--no-reviewers` prefill or simplify the lineup. Use `--ui plain` for streaming output. The
picker finds harnesses on `PATH` and fills in each harness's models, falling back to the configured tiers when discovery
is unavailable. `good-vibes models` prints the same list.

```sh
good-vibes implement rate-limit-api --style orchestrated
good-vibes implement rate-limit-api --profile careful
good-vibes implement rate-limit-api --profile careful --worker claude@claude-opus-5-5
good-vibes implement rate-limit-api --resume     # after a stop
good-vibes commit rate-limit-api --per task      # write the branch afterward
good-vibes watch rate-limit-api                  # a separate read-only view
```

No profiles are built in. The plain defaults are a `mid` worker, one `top` reviewer, and three rounds. Map abstract
tiers to models per harness; tiers are pinned favorites in the picker and discovered models fill the rest:

```toml
[harness.claude.tiers]
mid = "sonnet"
top = "opus"

[implement]
style = "orchestrated"

[[implement.verify.checks]]
name = "test"
run = "go test ./..."

[implement.profiles.careful]
worker = "claude:top"
reviewers = ["claude:top", "claude:mid"]
max_rounds = 5
```

`--profile`, `--worker`, `--reviewer`, `--no-reviewers`, and `--max-rounds` imply an orchestrated run. Combining them
with `--style session` is an error.

Inside the Herdr desktop app, a run reports its progress and stop state automatically. In the older multiplexer, set
`runner = "herdr"` to run the worker and each reviewer as an interactive agent in its own pane:

```toml
[implement]
runner = "herdr"
```

A blocked agent stops the run and names its pane. Answer it there, then `--resume`; the turn is not sent twice. See
[orchestrated runs](docs/concepts/orchestrated-runs.md) for the loop, checkpoints, and limits, and
[run inside Herdr](docs/guides/herdr.md) for status, panes, and blocked turns.

### Design TODOs

Each phase in a design is a short list of vertical tasks. A task ships working behavior with its tests. The binary reads
this grammar, so the text is the contract:

```markdown
## TODO
### Phase 1: Storage layer
- [ ] Add the rate_limits migration with its migration test
- [ ] Add the rate limit store and test window trimming
- [ ] Docs: update docs/reference/schema.md

### Phase 2: API
- [ ] Add the limit middleware and test over-limit rejection
```

Phases run in order. A `Docs:` task is optional; add one when doc work spans the phase. A phase with no tasks fails
`good-vibes check`.

## Configuration

Layers, lowest to highest:

1. Embedded defaults
2. `~/.config/good-vibes/config.toml`
3. `good-vibes.toml` (project, committed)
4. `good-vibes.local.toml` (personal, gitignored)
5. `GOOD_VIBES_*` environment variables
6. Flags

To choose project checks, ask your agent to use the `gv-configure` skill. The full key reference is
[configuration](docs/reference/config.md).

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

Every doc carries YAML front matter: `id`, `title`, `type`, `summary` (one sentence), `tags`, and `related`. The binary
reads it:

```sh
good-vibes docs list --type runbook    # id, path, and summary
good-vibes docs get change-lifecycle   # one doc
good-vibes docs get config#keys        # one section
good-vibes docs lint                   # changed docs error, existing docs warn
good-vibes docs lint --fix             # rewrite an ADR summary that is not one plain sentence
good-vibes docs index                  # writes docs/llms.txt
```

`docs/llms.txt` is the generated map agents read first. `good-vibes check` warns when it is out of date.

### Publish the docs site

`good-vibes init --site mkdocs` or `--site starlight` writes a starter that reads `docs/` directly and a GitHub Pages
workflow. The docs stay plain CommonMark; good-vibes has no runtime dependency on the generator. After the first push,
set Settings → Pages → Source to **GitHub Actions**. See
[publish the docs site](docs/guides/docs-site.md).

## Commands

```text
good-vibes init        Set up good-vibes in a repository
good-vibes propose     Scaffold a proposal
good-vibes accept      Record proposal acceptance and the review
good-vibes design      Scaffold or validate a design
good-vibes implement   Start a session or an orchestrated run
good-vibes commit      Turn run checkpoints into commits
good-vibes sign        Sign a run's commits again
good-vibes status      Show active changes or one change
good-vibes watch       Watch a run in a live dashboard
good-vibes check       Check proposals, designs, and living docs
good-vibes hooks       Print git hook snippets
good-vibes done        Close a change and write its ADR
good-vibes docs        Work with living docs
good-vibes config      Inspect merged configuration
good-vibes models      List installed harnesses and their models
```

Run `good-vibes <command> --help` for flags and examples. Print a completion script with `good-vibes completion <shell>`.

## License

MIT. See [LICENSE](LICENSE).
