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

You need a git repo, a terminal, and an agent harness if you want agents to do the writing. good-vibes is optional in
the sense that it never changes how the repo builds.

## Without init

`init` is optional. The flow works in a repo with no `good-vibes.toml`, `changes/`, or `docs/`: it reads embedded
defaults and creates the folders it needs. Nothing else appears, so the repo gains no `AGENTS.md`, no `.agents/`, and no
config file.

```sh
good-vibes guide
```

`guide` prints the flow overview. `good-vibes guide propose` prints the rules for one step, and so on for `design`,
`implement`, `docs`, and `close`. `good-vibes guide configure` prints the setup skill's rules for choosing project
checks. The harness-facing names work too: `good-vibes guide gv-propose` prints the same text. When the repo has its own
`.agents/skills/gv-<skill>/SKILL.md`, the guide names it and prints the embedded rules below, so the repo's rules win.
The steps below work the same either way; skip step 1 if you do not want the repo files.

To let an agent find the flow without being told about good-vibes first, install the user-level stubs once:

```sh
good-vibes skills install
```

They live in your harness folders, work in every repo, and contain no flow text, so a binary upgrade never makes them
stale. See [agent access](agent-access.md) for the harness folders, the repo-skill override, and removal.

## Steps

1. Optional: set up the repo:

   ```sh
   good-vibes init --harness claude
   ```

   That writes `good-vibes.toml`, `rumdl.toml`, a starter `REVIEW.md`, `ARCHITECTURE.md`, `GLOSSARY.md`, `AGENTS.md`,
   `.gitignore` entries, the skills under `.agents/skills/gv-*/` (read directly by Codex, OpenCode, and Antigravity),
   symlinks into `.claude/skills/` (when `--harness claude` is passed), and the `changes/` and `docs/` folders. The
   config points at the `gv-configure` skill, which inspects the repository before choosing checks, and at the
   [configuration reference](../reference/config.md). On a release build, `init` also writes `min_version` set to the
   current minor version, so an older binary fails fast; a development build leaves it commented out. Ask your agent to
   use `gv-configure`, or run `good-vibes guide configure`. Existing files are skipped unless you pass `--force`.
   `AGENTS.md` is never overwritten: init keeps the rest of the file and refreshes only the block between
   `<!-- good-vibes:begin -->` and `<!-- good-vibes:end -->`. With that flag, it also writes a managed block in
   `CLAUDE.md` holding only `@AGENTS.md`, Claude Code's import line, so Claude reads the same instructions; text outside
   that block is kept too. Add `--site hugo` or `--site mkdocs` to write a GitHub Pages site; see
   [publish the docs site](docs-site.md). To check changes on every commit and push, print a hook snippet; see
   [git hooks](git-hooks.md).

2. Write a proposal:

   ```sh
   good-vibes propose rate-limit-api
   ```

   On a terminal, the command asks the proposal's questions and writes each answer into
   `changes/rate-limit-api/proposal.md`. [Write a proposal](write-a-proposal.md) explains the keys, the pickers, and how
   to resume. Off a terminal, or with `--no-prompt`, it only scaffolds the file, and you fill in Context, Goals and
   non-goals, and Decision yourself. Optionally set `complexity` and `risk` (`low`, `medium`, or `high`) if you want run
   settings to follow them.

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
   answer into `changes/rate-limit-api/design.md` before the next one. Then fill in Context, Approach, Verification,
   Risks, and the TODO phases. Off a terminal, or with `--no-prompt`, it only scaffolds the file; fill in Context, Key
   decisions, Approach, Verification, Risks, and the TODO phases yourself. Rate each phase under its heading with
   `Complexity:` and `Risk:` lines. Run the command again to move the status to `designed`; it refuses until every
   section, including Key decisions, holds prose and the starter TODO is replaced. See
   [Write a proposal](write-a-proposal.md) for the form's keys and how resume works, and the
   [design command](../reference/commands.md#good-vibes-design) for the `--no-prompt` flag.

5. Implement the phases:

   ```sh
   good-vibes implement rate-limit-api
   # or run the worker, verify gate, and reviewers in a worktree:
   good-vibes implement rate-limit-api --style orchestrated
   ```

   An interactive session gets the design, the latest handoff, and the next phase; without a repo skill file, the prompt
   points at `good-vibes guide implement`. Pass `--print` to read the prompt or run plan without starting a harness.
   Update docs as the phase's tasks say. An orchestrated run works through every phase in an isolated worktree, runs the
   final gate, writes the ADR, refreshes existing docs indexes, removes `changes/rate-limit-api/`
   (`implement.closeout.auto_close = true` by default), and opens the landing screen (or land it later with
   `good-vibes commit rate-limit-api --merge`). See [orchestrated runs](../concepts/orchestrated-runs.md).

   An orchestrated run is refused when neither `implement.verify` nor `implement.final.verify` has a check, so a run
   never reports a pass it did not earn. `--print` shows the refusal as a `blocked:` line and the start screen shows it
   under `Review:` with `⛔`. Add a check to `good-vibes.local.toml` with `good-vibes guide configure` (or to the
   project file when the repo has one), or set `implement.require_checks = false`.

6. Check the change:

   ```sh
   good-vibes check
   ```

7. Close it (skip if an orchestrated run already auto-closed). For an interactive session, or when auto-close is
   disabled or failed, ask your agent to use the `gv-close` skill (or run `good-vibes guide close`)—or run `done` right
   away if `changes/rate-limit-api/closeout.md` is already written. The skill writes
   `changes/rate-limit-api/closeout.md` with the consequences, alternatives, implementation notes, and follow-ups and
   runs `good-vibes done rate-limit-api` (or run it yourself):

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

It replaces the managed block in `AGENTS.md` and every `.agents/skills/gv-*/SKILL.md` with the embedded text, creates
missing skills, and migrates an older bare skill folder before replacing it. Each file reports created, updated, or
unchanged. Hand edits to the block or a repo skill are lost, so move anything you want to keep outside them. Project
files stay as they are: `good-vibes.toml`, `rumdl.toml`, `REVIEW.md`, the high-level docs, site files, and the
`changes/` and `docs/` folders. Add `--harness claude` to relink `.claude/skills/` to the refreshed folders and add or
refresh the `CLAUDE.md` block that imports `AGENTS.md`.

If the repo's copies carry a stamp from a newer good-vibes release, `update` refuses before writing anything, so an
older binary cannot silently downgrade a teammate's work. Upgrade good-vibes and run it again, or pass
`--allow-downgrade` to replace the copies anyway.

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
commit a filled copy, so the high-level guard lets the edit through. Commit the whole fill in one commit; from the next
commit, edit `ARCHITECTURE.md` only inside a change that lists `architecture` in `amends`, and change or remove a
`GLOSSARY.md` term only inside one that lists `glossary`. Adding a glossary term stays free.

The dry run lists each doc that lacks front matter, the type it guessed, and whether the guess came from its folder, a
keyword, or the default. The real run prepends a header and never moves a doc or touches one that already has front
matter. Review every guessed type and summary in `git diff` before you continue. Commit the reviewed headers before you
run lint or check: until they are committed, every adopted doc counts as a changed doc, and its type and section
findings are errors.

Fix what lint and check report before opening your first real change. The docs root and high-level docs come from
`good-vibes.toml`; a repo with no existing docs can skip the adopt steps.

## Remove good-vibes

To back good-vibes out of a repo, inspect the plan first:

```sh
good-vibes uninstall --dry-run
good-vibes uninstall
```

Uninstall removes only files whose bytes still match what `init` or `update` writes: the config files, the starter
`REVIEW.md`, starter high-level docs, repo and copied skills, site files, and `.gitkeep` markers. It strips the managed
block from the agent files, keeping the text around it and removing a file left with only its heading. It drops a
good-vibes `.gitignore` entry only when the path it covers is gone, so the entry for `.good-vibes/` stays while that
folder exists. Folders it wrote are pruned only when empty.

Your work is kept and named: a filled-in high-level doc, an ADR, an active change folder, `.good-vibes/` with its run
history and worktrees, and `good-vibes.local.toml`. An edited config or skill is listed as a question, and `--yes` keeps
it. Uninstall refuses while an orchestrated run is running; stop it and run again. Without a terminal it needs `--yes`.
Review the result with `git status`; a rerun finishes an interrupted plan.

To remove the rest, run `good-vibes uninstall --all`. It unregisters the stopped worktrees before deleting
`.good-vibes/`, removes the managed skill stubs from your harness folders, and removes your user config and cache
folders. A stub you wrote yourself stays and is named. It also works outside a repo, where it cleans only that user
state. Uninstall never deletes the binary; it prints the Homebrew, Go, and `mise` commands to remove it.

Stubs written by `good-vibes skills install` live outside the repo. `good-vibes skills remove` removes them without
touching a repo, and `uninstall --all` removes them too; see [agent access](agent-access.md#remove).
