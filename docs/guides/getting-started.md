---
id: getting-started
title: Getting started
type: guide
summary: Set up good-vibes in a repo and take a change from proposal to ADR.
tags: [flow, setup]
---

# Getting started

This guide takes a repo from no setup to a closed change. It assumes `good-vibes` is on `PATH`; see the
[install guide](install.md) for Homebrew, `go install`, pinned tools, and the `gv` alias.

## Before you start

You need a git repo, a terminal, and an agent harness if you want agents to do the writing.

## Without init

`init` is optional. The flow works in a repo with no `good-vibes.toml`, `changes/`, or `docs/`: it reads embedded
defaults and creates the folders it needs. The repo gains no `AGENTS.md`, no `.agents/`, and no config file.

`good-vibes guide` prints the flow overview, and `good-vibes guide propose` prints the rules for one step. To let an
agent find the flow without being told about good-vibes first, install the user-level stubs once with
`good-vibes skills install`. See [agent access](agent-access.md) for both. The steps below work the same either way;
skip step 1 if you do not want the repo files.

## Steps

1. Optional: set up the repo:

   ```sh
   good-vibes init --harness claude
   ```

   That writes `good-vibes.toml`, `rumdl.toml`, a starter `REVIEW.md`, `ARCHITECTURE.md`, `GLOSSARY.md`, `AGENTS.md`,
   `.gitignore` entries, the skills under `.agents/skills/gv-*/`, symlinks into `.claude/skills/` (with
   `--harness claude`), and the `changes/` and `docs/` folders. Existing files are skipped unless you pass `--force`.
   `AGENTS.md` is never overwritten: init refreshes only the block between `<!-- good-vibes:begin -->` and
   `<!-- good-vibes:end -->`. With `--harness claude`, `CLAUDE.md` gets a block holding only `@AGENTS.md`, Claude Code's
   import line.

   The config points at the `gv-configure` skill, which inspects the repo before choosing project checks. Ask your agent
   to use it, or run `good-vibes guide configure`. Add `--site hugo` or `--site mkdocs` to write a GitHub Pages site;
   see [publish the docs site](docs-site.md). To check changes on every commit and push, see [git hooks](git-hooks.md).

2. Write a proposal:

   ```sh
   good-vibes propose rate-limit-api
   ```

   On a terminal, the command asks the proposal's questions and writes each answer into
   `changes/rate-limit-api/proposal.md`. Off a terminal, or with `--no-prompt`, it only scaffolds the file, and you or
   your agent fill in Context, Goals and non-goals, and Decision. [Write a proposal](write-a-proposal.md) covers the
   keys, the pickers, and how to resume.

3. Record acceptance when your team requires it. Add `--in <url>` when there is a review to link:

   ```sh
   good-vibes accept rate-limit-api --by adam,sam
   ```

   `accept` refuses until the proposal's three sections hold prose instead of the template comments.

4. Write the design:

   ```sh
   good-vibes design rate-limit-api
   ```

   On a terminal, the command first asks the Key decisions questions (approach, touches, done when) and writes each
   answer into `changes/rate-limit-api/design.md`. Then fill in Context, Approach, Verification, Risks, and the TODO
   phases, rating each phase with `Complexity:` and `Risk:` lines. Off a terminal, or with `--no-prompt`, it only
   scaffolds the file. Run the command again to move the status to `designed`; it refuses until every section holds
   prose and the starter TODO is replaced. The [change files reference](../reference/change-files.md#design-todo) owns
   the TODO grammar.

5. Implement the phases:

   ```sh
   good-vibes implement rate-limit-api
   # or run the worker, verify gate, and reviewers in a worktree:
   good-vibes implement rate-limit-api --style orchestrated
   ```

   An interactive session gets the design, the latest handoff, and the next phase. Pass `--print` to read the prompt or
   run plan without starting a harness. An orchestrated run works through every phase in an isolated worktree, runs the
   final gate, writes the ADR, removes `changes/rate-limit-api/` (`implement.closeout.auto_close`, on by default), and
   opens the landing screen, or you land it later with `good-vibes commit rate-limit-api --merge`. See
   [orchestrated runs](../concepts/orchestrated-runs.md).

   A new orchestrated run is refused when neither verify gate has a check. Add one with `good-vibes guide configure`, or
   set `implement.require_checks = false`.

6. Check the change:

   ```sh
   good-vibes check
   ```

7. Close it. Skip this if an orchestrated run already auto-closed. Otherwise ask your agent to use the `gv-close` skill
   (or run `good-vibes guide close`). It writes `changes/rate-limit-api/closeout.md` and runs `done`; if the close-out
   already exists, run it yourself:

   ```sh
   good-vibes done rate-limit-api
   ```

   The ADR lands in `docs/decisions/rate-limit-api.md` and `changes/rate-limit-api/` is deleted.

8. Refresh the docs maps after a manual `done` so `docs/decisions/llms.txt` lists the new ADR (auto-closed runs already
   refresh existing indexes):

   ```sh
   good-vibes docs index
   ```

## Check your work

`good-vibes status` should list no active changes, `good-vibes check` should pass, and
`docs/decisions/rate-limit-api.md` should explain why the change happened.

## Update an existing repo

After upgrading the binary, run `good-vibes update` to bring a repo's managed files up to date:

```sh
good-vibes update
```

It replaces the managed block in `AGENTS.md` and every `.agents/skills/gv-*/SKILL.md` with the embedded text and creates
missing skills. Hand edits to the block or a repo skill are lost, so keep your own text outside them. Project files stay
as they are: `good-vibes.toml`, `rumdl.toml`, `REVIEW.md`, the high-level docs, site files, and the `changes/` and
`docs/` folders. Add `--harness claude` to relink `.claude/skills/` and refresh the `CLAUDE.md` block.

If the repo's copies carry a stamp from a newer release, `update` refuses before writing anything. Upgrade good-vibes
and run it again, or pass `--allow-downgrade`.

## Adopt an existing repo

A repo with code and docs needs more than `init`. Ask your agent to use `gv-adopt` (or run `good-vibes guide adopt`), or
walk through the order yourself:

```sh
good-vibes init --harness claude
good-vibes guide configure   # write the per-turn and final-gate checks
good-vibes docs adopt --dry-run
good-vibes docs adopt
good-vibes docs index
git add docs
git commit -m "docs: adopt front matter"
good-vibes docs lint
good-vibes check
```

Before you adopt the docs, fill `ARCHITECTURE.md` and `GLOSSARY.md` from the code. They are starter docs until you
commit a filled copy, so the high-level guard lets the edit through. Commit the whole fill in one commit; after that,
edit `ARCHITECTURE.md` only inside a change that lists `architecture` in `amends`, and change a `GLOSSARY.md` term only
inside one that lists `glossary`. Adding a glossary term stays free.

The dry run lists each doc that lacks front matter and the type it guessed. The real run prepends a header and never
moves a doc or touches one that already has front matter. Review every guessed type and summary in `git diff`, and
commit the headers before you run lint or check: until then, every adopted doc counts as changed and its findings are
errors. Fix what lint and check report before opening your first real change. A repo with no existing docs can skip the
adopt steps.

## Remove good-vibes

To back good-vibes out of a repo, inspect the plan first:

```sh
good-vibes uninstall --dry-run
good-vibes uninstall
```

Uninstall removes only files whose bytes still match what `init` or `update` writes, such as the config files, starter
docs, repo skills, and site files. It strips the managed block from the agent files and keeps the text around it.

Your work is kept and named: a filled-in high-level doc, an ADR, an active change folder, `.good-vibes/` with its run
history, and `good-vibes.local.toml`. An edited config or skill is listed as a question, and `--yes` keeps it. Uninstall
refuses while a run is active. Review the result with `git status`.

`good-vibes uninstall --all` also deletes `.good-vibes/`, the skill stubs in your harness folders, and your user config
and cache folders. It never deletes the binary; it prints the commands to remove it. To remove only the stubs, run
`good-vibes skills remove`; see [agent access](agent-access.md#remove).
