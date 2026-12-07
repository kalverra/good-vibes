---
id: commands
title: Commands
type: reference
summary: Every good-vibes command, its flags, and what it writes.
tags: [cli]
covers:
  - cmd/good-vibes
  - internal/cli
  - internal/fix
  - internal/templates/templates.go
  - internal/tui/keys.go
generated: true
---

# Commands

<!-- good-vibes:generated commands -->
good-vibes keeps changes light: a proposal says why, a design says how, and docs describe the system as it is now.

Agents: run `good-vibes guide` first.

Every command accepts `--dir` to point at another project and `--set` `key=value` to override a config setting. Without
`--dir`, a command finds the project at the nearest `good-vibes.toml` from the working directory up to the git
top-level, then falls back to the top-level, then the working directory; `init` always uses the working directory, so it
creates the project where it runs. Help is styled by fang, grouped by task, and includes examples for the common paths.
Run `good-vibes <command> --help` for the full text. `good-vibes --version` prints the resolved build version: the
release tag from a release build, a pseudo-version with its commit from a checkout build, or `dev` when the binary
carries no version. `good-vibes completion <shell>` prints a completion script.

## Setup

### `good-vibes config`

`good-vibes config`

Inspect merged configuration

```sh
good-vibes config show
good-vibes config show --origin
```

### `good-vibes config show`

`good-vibes config show [--origin] [--profile <name>]`

Prints the merged TOML. With --origin, prints each key and the layer that set it. --profile overlays
implement.profiles.<name> before printing.

```sh
good-vibes config show
good-vibes config show --origin
good-vibes config show --origin --profile careful
good-vibes --set flow.require_accept=false config show
```

### `good-vibes herdr`

`good-vibes herdr`

Installs or removes the good-vibes mod for the Herdr desktop app and records the choice in herdr.app. Both commands work
outside the app too.

```sh
good-vibes herdr setup
good-vibes herdr setup --force
good-vibes herdr remove
```

### `good-vibes herdr remove`

`good-vibes herdr remove [--force]`

Deletes the mod folder and sets herdr.app = "off" in the user config. A mod edited by hand is kept unless --force is
set.

remove deletes the folder under the same edited-mod rule and deletes only the `good-vibes` entry. Both commands record
the choice in `herdr.app`, which lives in the user config. See [configuration](config.md#herdr-app).

### `good-vibes herdr setup`

`good-vibes herdr setup [--force]`

Writes the bundled mod to the Herdr app's mods folder, checks it with herdr-app when that binary is on PATH, and sets
herdr.app = "on" in the user config. An edited mod is kept unless --force is set.

setup writes the bundled mod to `$HERDR_APP_HOME/mods/good-vibes`, or `~/.config/herdr-app/mods/good-vibes` when that
variable is unset. It later compares the files with a recorded hash of each one, so a mod edited by hand is kept unless
`--force` is set. `main.js` is written last so the app never reloads a partial mod. When `herdr-app` is on `PATH`, the
command validates the result with `herdr-app check`; otherwise it prints a note and skips the check. Setup also adds the
`good-vibes` entry, with the mod's shaka icon and `tint`, to `programs.json` in the app home, keeping every other entry;
a file that is not valid JSON is left alone with a warning.

### `good-vibes init`

`good-vibes init [--force] [--harness <name>] [--site <name>]`

Writes good-vibes.toml, rumdl.toml, a starter REVIEW.md, AGENTS.md, the agent skills, the high-level docs, and the
changes and docs folders. Existing files are skipped unless --force is set. AGENTS.md is never overwritten: init only
refreshes its managed block. With --harness claude, init also writes a managed block in CLAUDE.md holding only
@AGENTS.md, so Claude Code imports the same instructions.

The skills it writes are `gv-configure` for project checks, `gv-adopt` for fitting an existing repo's docs and code,
`gv-docs-prune` for doc compaction, `gv-areas` for ADR area reorganization, and `gv-analyze` for review history. None is
a lifecycle step. init ends with `Optional: good-vibes hooks print`, because a hook file belongs to a third-party
manager and init never writes one.

On a repo set up by an older release, init moves `.agents/skills/<step>` to `.agents/skills/gv-<step>` when the folder's
front matter names that step, rewrites only the `name:` value so every hand edit survives, and prints `moved`. It also
drops a `.claude/skills/<step>` link to the moved folder, or a copy that matches it byte for byte, and writes the `gv-`
link in its place. A folder whose front matter names something else is reported and left, and so is anything it does not
recognize. When both names exist, init leaves both and warns. A second run finds nothing to move.

`--site hugo` or `--site mkdocs` writes generator config that reads the existing `docs/` folder, a GitHub Pages
workflow, and the ignore entries for the generated site. Existing files are skipped unless `--force` is set. It does not
write a landing page or change doc types. See [publish the docs site](../guides/docs-site.md).

init writes the agent instructions between `<!-- good-vibes:begin -->` and `<!-- good-vibes:end -->` and replaces only
that block on later runs. A file without the markers gets the block appended, so hand-written instructions survive. A
file created by an older init is wrapped in place instead of gaining a duplicate copy. The `CLAUDE.md` block uses the
same markers and the same rule: a missing file is created holding only the block, a hand-written `@AGENTS.md` line is
left alone, a symlink to `AGENTS.md` is skipped, and half a block is an error.

init also writes each configured high-level doc whose file is missing, using its `template`. The defaults are
`ARCHITECTURE.md` and `GLOSSARY.md`. An existing copy is skipped unless `--force` is set, like any other init file. Set
`docs.high_level.<name>.path = ""` to turn one off; a missing file is not a lint finding. See
[configuration](config.md#high-level-docs).

```sh
good-vibes init
good-vibes init --harness claude --site mkdocs
good-vibes init --force
```

### `good-vibes models`

`good-vibes models [--refresh]`

Probes PATH for known harnesses and asks each installed one for its models. Results are cached for 24 hours under the
user cache directory. The list merges discovered models with the configured tiers and applies the ignore lists. Each
model also shows its models.dev price per million input and output tokens.

A configured harness whose binary is missing is marked `not installed` instead of disappearing. The picker uses the same
catalog. A model without a published price prints no price rather than a guess. The price catalog is cached beside the
model cache.

With `quality.api_key` set, each model also shows the Artificial Analysis Intelligence Index and median output speed.
The command prints the source link once at the end. A model with no confident match shows no score, and a model-level
Artificial Analysis price appears as `AA list` only when models.dev has no provider price. The quality catalog is cached
beside the other two, and `--refresh` replaces all three.

```sh
# Show the merged catalog
good-vibes models

# Probe again instead of reading the cache
good-vibes models --refresh
```

### `good-vibes skills`

`good-vibes skills`

Installs thin skill stubs into a harness's user-level skills folder. A stub tells an agent to run
`good-vibes guide <skill>`, so agents can find the flow in a repo that has not run init. Install and remove touch only
files that carry the good-vibes managed marker.

### `good-vibes skills install`

`good-vibes skills install [--dir <name>] [--force] [--harness <name>]`

Writes gv-<skill>/SKILL.md for every embedded skill into each selected harness folder. With no --harness, it installs
for every harness whose user folder already exists. --dir writes into an explicit skills folder instead. A file without
the managed marker is left alone unless --force is set. A marked good-vibes-<step> stub from an older install is
removed.

The set covers the five lifecycle steps plus `gv-configure`, `gv-adopt`, `gv-docs-prune`, `gv-areas`, and `gv-analyze`.
With no `--harness`, it installs for every harness whose user folder already exists: `claude` (`~/.claude/skills`),
`codex` (`~/.agents/skills`), `opencode` (`~/.config/opencode/skills`), and `agy` (`~/.gemini/config/skills`). `--dir`
writes into an explicit skills folder instead and accepts `~` and relative paths.

Each stub carries the embedded skill's own description and a managed marker, and points the agent at
`good-vibes guide gv-<skill>`. A marked `good-vibes-<step>` stub from an older install is deleted, while an unmarked one
is left alone. Rerunning install refreshes the descriptions and reports unchanged files. Neither command writes under
the project unless `--dir` points there. See [agent access](../guides/agent-access.md).

```sh
good-vibes skills install
good-vibes skills install --harness claude,codex
good-vibes skills install --dir ~/.config/my-harness/skills
```

### `good-vibes skills remove`

`good-vibes skills remove [--dir <name>] [--harness <name>]`

Deletes gv-<skill>/SKILL.md from each selected harness folder and prunes the empty stub folders. A marked
good-vibes-<step> stub from an older install is removed too. Files without the managed marker are left alone and
reported.

remove deletes only managed stubs, old marked names included, prunes their empty folders, and leaves foreign files.

```sh
good-vibes skills remove
good-vibes skills remove --harness claude
good-vibes skills remove --dir ~/.config/my-harness/skills
```

### `good-vibes standards`

`good-vibes standards [path...] [--force] [--full] [--rev <name>] [--write <name>]`

Prints the standards stack a review of the named paths would apply, in order: the configured standards, the repo's root
REVIEW.md, then the nested REVIEW.md files whose folder holds a path. Each line names the source, where it came from,
and its line count. With no paths it shows the stable stack and lists every nested file. --rev reads REVIEW.md at
another revision, --full prints each body, and --write writes the built-in standards to a file for editing.

```sh
good-vibes standards
good-vibes standards internal/orchestrate/turn.go
good-vibes standards --rev main --full
good-vibes standards --write docs/standards.md
```

### `good-vibes uninstall`

`good-vibes uninstall [--all] [--dry-run] [--yes]`

Builds a plan of what good-vibes wrote in this repo and prints the paths it will remove, ask about, or keep. It removes
only files that match what init or update writes, and asks before removing a file you edited. Pass --dry-run to inspect
the plan without changing anything, or --yes to remove the matched files without a prompt. --all also removes
.good-vibes/ after unregistering its worktrees, the managed user skill stubs, and the user config and cache folders,
then prints the binary removal commands. Uninstall refuses while an orchestrated run is running.

A path counts as managed when its bytes still match what init or update would write today: `good-vibes.toml` (it matches
whatever its `min_version` line holds, set or commented), `rumdl.toml`, a `REVIEW.md` that still holds the starter text,
each high-level doc still holding its starter text, a repo skill that holds only its matching `SKILL.md`, a matching
copied harness skill, a starter site file, and a `.gitkeep` holding one newline. Managed `AGENTS.md` and `CLAUDE.md`
blocks are found by their markers, not by file name. An edited config or skill is listed as a question, and a high-level
doc or site file with person text is kept and named.

`--all` extends the plan past the repo. It unregisters each stopped worktree under `.good-vibes/worktrees/` before
deleting `.good-vibes/`, so git's worktree bookkeeping stays clean, and drops the now-empty ignore entry. It removes the
managed `gv-*` and legacy `good-vibes-*` stubs from every harness folder that exists, keeping a stub without the managed
marker and naming it, then removes the user config folder the binary reads and the user cache folder. Outside a git
repo, `--all` skips the repo plan and cleans only the user state. It never deletes the binary; after apply or in a dry
run it prints the Homebrew, Go, and `mise` removal commands.

`--dry-run` prints the remove, ask, and keep lists, including good-vibes ignore entries and runtime state, and writes
nothing. Otherwise uninstall asks once before applying the plan and once for each edited path; `--yes` removes the
matched paths without a prompt and keeps every edited one. Without a terminal it refuses unless `--yes` is passed.
Uninstall refuses while any orchestrated run is `running`, naming each slug and run id and pointing at
`good-vibes status <slug>`; a stopped run does not block.

```sh
good-vibes uninstall
good-vibes uninstall --dry-run
good-vibes uninstall --yes
good-vibes uninstall --all
```

### `good-vibes update`

`good-vibes update [--allow-downgrade] [--harness <name>]`

Refreshes the managed block in AGENTS.md and replaces the repo skills under .agents/skills with the embedded versions.
Missing skills are created and an older bare skill folder is migrated first. Hand edits to repo skills are overwritten;
text outside the AGENTS.md managed block is kept. With --harness claude, the CLAUDE.md block is refreshed the same way.
Copies stamped by a newer release refuse the downgrade until --allow-downgrade is passed. Project-owned files are never
touched: good-vibes.toml, rumdl.toml, REVIEW.md, the high-level docs, site files, and folders all stay as they are. A
hook file that runs good-vibes check without good-vibes fix gets one notice, never an edit.

update creates a missing skill, reports `updated` when it replaces stale bytes or stamps a matching copy that had no
stamp, and reports `unchanged` when a stamped file already matches the embedded text. A repo copy stamped by a release
newer than the running binary makes update write nothing and name the versions; pass `--allow-downgrade` to replace it
anyway. A non-semver stamp, such as a local build, and an equal stamp over edited text do not block, because the newer
side is unknown. Run it after upgrading the binary.

With `--harness claude`, update relinks `.claude/skills/gv-*` to the refreshed folders and adds or refreshes the
`CLAUDE.md` block that imports `AGENTS.md`; without the flag, harness folders and `CLAUDE.md` stay as they are. When a
hook manager file runs `good-vibes check` without `good-vibes fix`, update prints one line naming the file and
`good-vibes hooks print <manager>`, and never edits that file. It reads `lefthook.yml`, `.lefthook.yml`,
`.pre-commit-config.yaml`, and `.husky/pre-commit`.

```sh
good-vibes update
good-vibes update --harness claude
good-vibes update --allow-downgrade
```

## Changes

### `good-vibes accept`

`good-vibes accept <slug> --by <names> [--in <url>]`

Sets the proposal to accepted and records who accepted it, when, and the optional review URL.

`--by` names one or more people; repeat the flag or pass a comma-separated list. accept refuses while a proposal core or
proposal-stage lens section holds only its guidance comment, names each one to fill, and writes nothing.

```sh
good-vibes accept rate-limit-api --by adam,sam
good-vibes accept rate-limit-api --by adam \
  --in https://github.com/acme/api/pull/42
```

### `good-vibes analyze`

`good-vibes analyze [--change <name>] [--full] [--json] [--min-count <n>] [--min-runs <n>] [--runs <n>] [--since <name>]`

Reads the run folders under .good-vibes/runs and groups the findings that say the same thing. The text view reports
coverage, the top clusters, where verify and task time went, and which speed levers the history supports. --json emits
the digest an agent reads, including every cluster's evidence, the lever thresholds, and the repo's configured guards.
The command writes nothing to the repo.

`--since` takes a Go duration or a `d`/`w` suffix (`30d`, `2w`), `--change` keeps one slug, and `--runs` keeps the
newest N after those filters. `--min-count` and `--min-runs` move only the recurrence line, which defaults to three
findings across two runs. The command uses the merged config for its inventory, so `--set` and the user layer apply.

The text view is a coverage line, a cluster table, a verify-time table by check, one task-time line, and every lever
with its status. The task-time line splits worker time into model, commands, and other when every selected run recorded
the split; a mixed history keeps the whole worker figure instead of averaging two harnesses together. `--json` prints
the digest the `gv-analyze` skill reads, and `--full` adds every finding to each cluster. See the
[analyze guide](../guides/analyze-reviews.md) for the digest fields and how to read them.

```sh
good-vibes analyze
good-vibes analyze --since 30d
good-vibes analyze --change rate-limit-api --json
good-vibes analyze --runs 20 --json --full
good-vibes analyze --min-count 5 --min-runs 3
```

### `good-vibes check`

`good-vibes check [slug] [--fast] [--verbose]`

Checks one change, or every active change, plus living docs and the repo copies good-vibes writes. Exits non-zero on
errors; warnings are printed but pass. --fast skips the generated index and doc generator checks for a commit hook.
--verbose lists every finding instead of grouping matching warnings.

check reports a `depends` error when `depends_on` names an invalid slug, repeats an entry, names the change itself, or
points at a missing or rejected change. It also reports a cycle across active changes, such as `a -> b -> a`. An open
dependency that resolves is waiting, not a finding.

check reports an `area` error when the repo declares `[docs.areas.<name>]` tables and the proposal has no area or names
one that is not declared. It reports a `replaces` error when an entry is an invalid slug, repeats, names the change
itself, or has no ADR in the decisions folder. A repo with no declared areas runs no area check. See
[change files](change-files.md#area).

check reports a `high-level` error for an edit to a guarded high-level doc that no accepted change amends, and names the
changed or removed glossary terms. The rule runs under `--fast` too, so the pre-commit hook enforces it. See
[change files](change-files.md#amends) and [configuration](config.md#high-level-docs) for the guard levels.

check reports a `generated` error when a marked doc region is out of date or its generator fails, and a warning when a
configured generator has no region. The rule runs only without `--fast`, because a generator may compile code. See
[generated doc regions](../concepts/living-docs.md#generated-regions).

check reports a `names-<name>` finding for a code span that names something absent from that vocabulary. The rule runs
only without `--fast`, because a list command may compile code. `good-vibes docs names` runs the same rule on every doc.
See [doc name checks](config.md#doc-name-checks).

check reports a `fences-<lang>` finding for a fenced sample a `[docs.fences.<lang>]` check failed. The rule runs only
without `--fast`, because a check may compile code. `good-vibes docs fences` runs the same rule on every doc. See
[fence checks](config.md#fence-checks).

check and `good-vibes docs lint` report a `fence-marker` finding for a `good-vibes:unchecked` marker that gives no
reason or has no fence below it. The rule runs under `--fast` too, because it reads the doc and runs no commands. See
[code fences](../concepts/living-docs.md#code-fences).

check warns when a repo skill or the `AGENTS.md` block came from another release. It compares the text first and the
version stamp second, and prints one `managed-<state>` warning per state: `managed-missing`, `managed-older`,
`managed-newer`, `managed-differs`, or `managed-edited`. A repo with no repo skills and no managed block is absent, not
stale, because it uses the guide stubs. The warning names the first file, lists up to five more, and runs under `--fast`
too. Run `good-vibes update` to refresh older, missing, or edited copies, adding `--harness claude` for a stale copied
harness skill, and upgrade good-vibes when the repo copies are newer.

check also validates `## Reviews` syntax when the section is present, errors when `status: done` leaves any `## TODO` or
`## Reviews` checkbox unchecked, and warns when all tasks are checked while `## Reviews` boxes remain open.

Findings print repo-relative paths. Warnings that share a rule and message print as one count line
(`warn: <rule>: <n> files: <message>`) when there are five or more, naming the command that clears them; `--verbose`
lists every finding. Errors always print one per file, because each one blocks.

```sh
good-vibes check
good-vibes check rate-limit-api
good-vibes check --fast
good-vibes check --verbose
```

### `good-vibes commit`

`good-vibes commit <slug> [--checkout] [--merge] [--per <name>] [--sign]`

Rebuilds the run branch from its base and the checkpoints written during the run. Repeating with the same grouping
leaves the same history. Signing follows implement.commit, or --sign. --merge brings the branch into the current
checkout, and --checkout switches to the branch instead.

Commit and sign refuse while a run is `running`, and while a parallel group is in flight: lanes that have not landed, an
integration, or a combined verify that has not passed. The refusal prints the `good-vibes implement <slug> --run <id>`
command that resumes the run. A replay of a stopped run keeps its worktree and saves the new branch tip on the run, so
it survives a resume instead of the branch rewinding to the old head.

Committing removes the finished run's worktree first, so the branch is no longer locked to that folder. The command
refuses when the worktree holds edits the last checkpoint does not, so manual work is never discarded. `--merge` then
merges the branch into the current checkout, fast-forwarding when it can, and `--checkout` switches the checkout to the
branch instead. The two flags are mutually exclusive. On a terminal a clean tree lands directly; a local edit or merge
conflict opens the landing screen.

On a terminal, implement opens the landing screen after an approved run when `implement.final.ship = ["ask"]`.
`commit --merge|--checkout` and the recipe's `merge` or `checkout` step use it only when something blocks the landing.
The screen shows the branch, the current checkout, the commit count, grouping, and whether the branch is signed, then a
preflight line: fast-forward or merge, which matching change files it will back up to
`.good-vibes/runs/<id>/main-backup/`, which local edits overlap with the branch, and how many unrelated dirty files it
leaves alone. A switch also warns about files the current checkout changed after the branch point, because it replaces
the whole tree.

The menu lists the options in the usual order: sign (when offered), merge, switch, open PR, keep. `p` cycles `task` ->
`phase` -> `squash` and replays the branch; it is off for a run that already wrote real commits, because a replay would
rewrite them. Keeping the branch leaves the main checkout untouched. `s` opens a confirmation screen naming the commit
count and grouping, then pauses the screen while the branch is replayed with signed commits, so `gpg` pinentry and SSH
passphrase prompts have the terminal. Success returns reading `signed` and keeps it through a later `p`; a failure stays
on the confirmation screen, ready to retry or leave. `o` pauses the screen and hands the terminal to `git push` and `gh`
so credential and passphrase prompts can read the keyboard.

After `m` merges, the screen stays open on a second step: `o` pushes the branch the merge landed on and opens or updates
its pull request against the default branch, and `d` / `esc` finishes. This makes sign -> merge -> open PR one sitting.
It refuses to open a PR from the base branch itself. If the screen does not run (a recipe's `merge` step, or
`commit --merge`), or you pick `d`, the landing prints `pr: good-vibes pr <slug> --current` as the follow-up.

When the run auto-closed, a finished landing cleans up checkpoint refs and the merged branch and prints
`closed: <ADRPath>`. Otherwise it prints the next step from the main tree's close-out: `next: good-vibes done <slug>`,
or a hint to write the close-out with the close skill first.

Both merge and checkout back up the run's own start copy of the change folder first, so an untracked `changes/<slug>/`
copy does not block the landing. A stash pop that conflicts leaves the stash entry in `git stash list` and reports it;
the landing is not undone. Without a terminal, commit never opens the screen: a clean tree lands, and blocking files
stop the landing and are named.

```sh
good-vibes commit rate-limit-api --per task
good-vibes commit rate-limit-api --per phase
good-vibes commit rate-limit-api --per squash --sign
good-vibes commit rate-limit-api --merge
good-vibes commit rate-limit-api --checkout
```

#### Landing keys

| Key | What it does |
|---|---|
| `m` | Merges the branch into the current checkout and stays on it |
| `c` | Switches the main checkout to the branch |
| `s` | Signs every commit on the branch, when the branch is unsigned and has checkpoints to replay |
| `o` | Pushes the run branch and opens or updates a pull request (draft by default) |
| `b / esc` | Keeps the work on the branch and prints the `commit` command |
| `p` | Cycles `task` -> `phase` -> `squash` and replays the branch |
| `↑ / ↓, enter` | Moves and chooses |

#### Landing recovery keys

| Key | What it does |
|---|---|
| `o` | Backs up stale files in `changes/<slug>/` to `main-backup` and retries |
| `s` | Stashes the conflicting local files, lands the branch, and pops the stash |
| `c` | Switches to the branch instead, after a merge conflict |
| `r` | Re-checks the working tree after a manual fix |
| `b / esc` | Keeps the branch and leaves the tree alone |

### `good-vibes consult`

`good-vibes consult <slug> [question] [--critique] [--effort <name>] [--path <name>] [--print] [--role <name>]`

On a terminal, opens an interactive session with the change's advisor and writes the answer under
changes/<slug>/consults/. --critique asks the critic to list gaps as questions instead. --print writes the brief to
stdout and changes nothing. A missing question opens a one-line prompt on a terminal and is an error otherwise.

`consult` builds the brief in a stable order so a harness can reuse its cached prefix: the role rules, the high-level
docs, the ADRs in the change's area, the docs for each `--path`, the proposal, the design's Key decisions, the question,
and the notes path. It writes the notes file under `changes/<slug>/consults/`, numbered in order. The session runs with
edit permission because a read-only session cannot write the notes; after it ends, the command compares `git status` and
warns about any changed file other than the notes. A `--critique` session may also edit the proposal to add diagrams, so
that file is allowed too. `--role` or `--effort` overrides `plan.advisor`, `plan.critic`, or `plan.advisor_effort` for
one session.

```sh
good-vibes consult rate-limit-api "Should limits be per client or per key?"
good-vibes consult rate-limit-api "What is missing?" --critique
good-vibes consult rate-limit-api "Which storage?" --path internal/api --path internal/store
good-vibes consult rate-limit-api "Which storage?" --print
```

### `good-vibes design`

`good-vibes design <slug> [--no-prompt]`

With no design.md, writes the template, then on a terminal asks the Key decisions questions and writes each answer
before showing the next one. With a design.md, asks any Key decisions question still open, then checks the TODO grammar
and moves the status to designed. It refuses an unfilled proposal or design and names the sections to fill. --no-prompt
scaffolds or validates only, for scripts and agents.

design refuses to move the status to `designed` while a proposal or design section is empty, a lens section has no
prose, or `## TODO` holds the starter phase; the status stays put.

Once the TODO validates, design prints the suggested review cadence for each phase, so the planner can read the review
plan before settling the ratings and phase split.

```sh
# Write design.md and answer the Key decisions questions
good-vibes design rate-limit-api

# Validate the TODO and mark the change designed
good-vibes design rate-limit-api

# Scaffold without the questions
good-vibes design rate-limit-api --no-prompt
```

### `good-vibes done`

`good-vibes done <slug>... [--force]`

Writes docs/decisions/<slug>.md from each change's proposal and close-out, then deletes its folder. Refuses while tasks
or reviews are unchecked, the final gate is unapproved, or closeout.md is missing, unless --force is set. With several
slugs it checks every change before it writes anything, then closes them in dependency order. If any change is not
ready, it closes none and names every problem by slug.

done refuses to run while `## TODO` tasks or `## Reviews` checkboxes are unchecked, while the latest run is unfinished
or its final gate is not `approved`, while `changes/<slug>/closeout.md` is missing, while another doc already owns
`adr-<slug>`, or while the repo declares ADR areas and the proposal has none. Write the close-out with the `gv-close`
skill when it is missing. `--force` closes the change anyway and replaces an existing ADR. It skips `area`,
`unfinished-tasks`, `open-reviews`, `missing close-out`, `existing-ADR`, and `final-gate`, and prints them on one
`forced: skipped ...` line. A rejected change, an incomplete close-out, an unfinished run, and an ADR id clash are
refused even with `--force`.

`done a b c` takes several slugs. It checks every change before it writes anything, and a batch with any problem writes
nothing: one block per change names every reason, then a line counts the changes that are not ready. Changes that were
ready in a refused batch stay open too. A repeated slug is refused, and so is a `depends_on` cycle inside the batch. A
ready batch closes in dependency order, so each change follows the changes it depends on, while unrelated changes keep
the order you gave them. A dependency outside the batch never holds a close back.

The ADR lands at its area path -- `docs/decisions/<slug>.md` with no declared areas, otherwise `<area>/<slug>.md` --
with id `adr-<slug>`, `closed` set to the UTC close date, `touched` set to the modified code directories, and `related`
set to touched or checked living doc ids. `tickets` copies the proposal's ticket references, and `builds_on` names each
`depends_on` change whose ADR exists. The summary is the proposal's `summary` when set, else the first sentence of
`## Decision`. A proposal's `area` carries over unchanged, and each `replaces` slug becomes an `adr-<slug>`; done moves
each replaced ADR into its area's `replaced/` folder and prints a `moved <path>` line for each. Every other proposal
section follows the standard three into the ADR, so a lens survives done; one matching a close-out or summary heading
merges into it, proposal text first, and any other repeat fails the close.

Each close refreshes an existing docs index (`docs/llms.txt`, any `own_map` type map, and the configured nav) with the
project name, so check reports no stale index. After each close, done removes any leftover run worktree and any leftover
lane worktrees and branches (`<slug>-p<n>`), deletes the `refs/good-vibes/<slug>/*` checkpoint refs, and deletes the
local change branch when it is already merged into `HEAD`. A write failure halfway through a batch stops it and the
error names what closed and what did not; the dependency order keeps the closed changes a consistent prefix. A cleanup
failure does not undo a close: the rest of the batch still closes and the command exits non-zero with the list.

```sh
good-vibes done rate-limit-api
good-vibes done rate-limit-api audit-log --force
```

### `good-vibes fix`

`good-vibes fix [--fast] [--no-checks] [--stage]`

Rewrites the files good-vibes can derive or repair without judgment: files each ADR under its area folder and fixes
links, rewrites an ADR summary that is not one plain sentence, writes a missing closed date from git history, reflows
the changed Markdown with rumdl, runs the project's fix = true checks, regenerates marked doc regions, and refreshes the
docs index. It writes only when the bytes differ, so a second run prints ok. --fast skips generated regions, whose
commands may compile code. --no-checks leaves the configured fixers to a caller that runs them already. --stage adds
each write to the index when the path was already staged or clean, and scopes the Markdown and check steps to the staged
set; a path with an unstaged edit is left alone and listed.

The Markdown step sees the changed paths plus every change document, and the configured fixers see the changed paths.
`--stage` scopes the Markdown and fixer steps to the staged set, then adds each write to the index when the path was
already staged or had no unstaged edit, or when it is a derived file; a path with an unstaged edit is left alone and
printed as `left unstaged`. check stays read-only; fix is the one command that writes these files.

```sh
good-vibes fix
good-vibes fix --fast
good-vibes fix --no-checks
good-vibes fix --fast --stage
```

### `good-vibes guide`

`good-vibes guide [skill]`

Prints the change flow, or the embedded skill for one skill. No project setup is required. A skill may be bare or carry
the gv- prefix. When the repo has its own .agents/skills/gv-<skill>/SKILL.md, the guide names it and prints the embedded
rules below it.

`guide <skill>` prints the embedded skill (`propose`, `design`, `implement`, `docs`, `close`, `configure`, `adopt`,
`docs-prune`, `areas`, or `analyze`) without its front matter, and accepts `gv-<skill>` too. An unknown name fails and
lists the valid ones. When the repo has its own `.agents/skills/gv-<skill>/SKILL.md`, the guide names it and says it
takes precedence, then prints the embedded text below.

The overview is the same text init writes into `AGENTS.md`, pointed at `guide` instead of repo skills, so the two cannot
drift. It needs no project setup and works outside a repo, where it skips the repo notes. `propose` and `design` print a
one-line `Next:` hint that points at `guide`; a repo skill for that step silences it.

init is optional. The flow commands work in a repo without `good-vibes.toml`, reading the embedded config defaults, and
they create `changes/` and `docs/` on demand. Nothing else appears: no `AGENTS.md`, no `.agents/`, no config file.
`implement --print` points a session at `good-vibes guide implement` when the repo has no skill file.

```sh
good-vibes guide
good-vibes guide propose
good-vibes guide gv-propose
good-vibes guide configure
```

### `good-vibes implement`

`good-vibes implement <slug> [--accept-findings] [--effort <name>] [--harness <name>] [--max-rounds <n>] [--no-pick] [--no-reviewers] [--pair <name>] [--pick-phases] [--print] [--profile <name>] [--resume] [--reviewer <name>] [--run <name>] [--style <name>] [--teams <n>] [--ui <name>] [--worker <name>]`

On a terminal, opens the single-column Launchpad first: the run preset, the run-wide worker and reviewers, the cadence,
any team count, and the next phase and task. Choose one interactive session or an orchestrated run; each profile and
resolved pair adds its own entry. Press p for the Phase Customizer table to inspect every phase and override one row, or
w and r for the Model Picker. Confirming saves the roster; phase boundaries follow it. Use --pick-phases to ask at each
boundary instead. --print writes the prompt or run plan and changes nothing.

Set implement.style or pass --style to choose without the screen. --profile, --pair, --worker, --reviewer,
--no-reviewers, --max-rounds, and --teams imply an orchestrated run.

Pass --effort to set the reasoning level of a single interactive session; it wins over the role's own effort. An
orchestrated run rejects it, because every role carries its own level: add #low, #medium, #high, #xhigh, or #max to
--worker and --reviewer, as in claude:top#high. A role without a suffix uses the harness default, except final
reviewers, which fall back to implement.final.effort.

implement runs the next phase with an unfinished task and refuses an unfilled proposal or design section, or a starter
TODO, naming each. When all `## TODO` tasks are checked but `## Reviews` has unchecked boxes, it refuses to recommend
`good-vibes done` and points to completing or resuming the open review. It first reads `depends_on` from the main
checkout and refuses the change while any dependency is unfinished, naming each. The gate runs before the start screen,
resume picker, session, or run, before any agent starts. A dependency closed by `good-vibes done` is met. `--print` does
not stop; it adds a `waits on: <slug> (<status>)` line to the plan and changes nothing.

On a terminal implement opens the Launchpad first: one column with the run preset, the run-wide worker and reviewers,
the cadence, any team count, and the next phase and task. You can run an interactive session, use the current
orchestrated config, or choose a profile or resolved pair, then edit the worker, reviewers, harnesses, and models. `p`
opens the Phase Customizer to inspect every phase and override one row, and the Model Picker shows each choice's
provider, price, IQ, and speed. Confirming starts the session or run, which marks the change `implementing` once
pre-checks pass; canceling changes nothing. `--print` writes the prompt and leaves the status alone. `--no-pick` skips
the screen. No terminal also skips it. See [implement sessions](../concepts/implement-sessions.md).

A confirmed start and a resume run every enabled `[implement.pre_checks.<name>]` command in name order from the project
root. A failure stops before a harness turn, a run record, or a worktree exists, so the change stays `designed`, and a
failed resume leaves the saved run unchanged. Both paths read the current merged user and project checks, not the saved
run settings, and `--print` never runs a check. See [pre-checks](config.md#pre-checks) for the fields and validation.

Starting a session or run, including a resume, writes `/.good-vibes/` and `/good-vibes.local.toml` to the repository's
`info/exclude` when `.gitignore` does not already hide them and git does not track them, so private run state and local
checks stay out of `git status`. A project in a subdirectory gets paths prefixed with its folder. `--print` writes
nothing, and a failed exclude write only warns before the session or run starts.

With `--style orchestrated`, or with a profile, the Launchpad opens an orchestrated run: a worktree, a worker, verify,
and reviewers under the configured review cadence. The worker, reviewer, and cadence rows say who builds, who reviews,
and when. A new run whose gates both lack a check shows its remedy as a `⛔` line under the header, matching the
`--print` blocked line. The Phase Customizer (`p`) lists every phase in an aligned `#`, `PHASE`, `RISK`, `BUILD`,
`REVIEW` table and adds a `Final gate` row after a divider when the run has one. A cell that matches the run baseline
reads `default`; a per-phase override is accented and marked `*`. In the table `↑/↓` select a row, `w` and `r` edit its
worker and reviewer, `c` cycles its review cadence, `x` resets it, `s` starts, and `esc` returns to the Launchpad. A
one-phase run shows the same controls without the table. An edited or resumed roster reads `mixed across phases`; a
confirmed run-wide edit replaces the saved agents. [Final gate](../concepts/orchestrated-runs.md#final-gate) covers the
picker, resume, and dismissal behavior.

`--profile` selects a saved set of run settings, and `--max-rounds` overrides the round limit for one run (also on
`--resume` / `--run`). `--teams` sets how many phases of a parallel group run at once for one run. `--worker` and
`--reviewer` take `harness`, `harness:tier`, or `harness@model` and prefill every phase; either flag also removes the
single-session option, and `--no-reviewers` runs verify only and clears the final reviewers too. `--pair <name>` starts
from a named pair in `implement.pairs`, setting the worker and reviewers for every phase; it implies an orchestrated run
and cannot be combined with `--worker`, `--reviewer`, or `--no-reviewers`. A profile can name a pair instead, and the
change's rating maps to one through `implement.rating_pairs`. Agent flags, `--profile`, `--pair`, `--max-rounds`, and
`--teams` imply an orchestrated run, so combining them with `--style session` is an error.

`--print` resolves the run settings and prints the pair and its source when one applies, the roles, roster with each
phase's badge, cadence, and prefilling profile, the final gate and where its reviewers came from, UI, rounds, team count
when the design has a parallel group, and next task without creating one. After the final gate it prints
`checks from <layer>: <files>`, or `checks none` when neither gate has a check, so the source of the gate checks is
visible. When neither the run nor the final gate has a reviewer it prints `no review`. A new run whose gates both lack a
check prints a `blocked: <remedy>` line when `implement.require_checks` is true. An un-adopted repo points the remedy at
`good-vibes.local.toml`; an adopted one points at the `gv-configure` skill. See
[readiness checks](../concepts/orchestrated-runs.md#readiness-checks).

`--resume` continues the newest stopped run; `--run <id>` continues the run with that id. A resume opens the same start
screen with the run's plan, position, stop reason, and saved roster. A run stopped in the final gate or parallel-group
integration still opens the resume screen when every task in `design.md` is checked, showing the active stage
(`final gate` or `integration`) and round instead of a phase and task. The binary computes that plan once, so the screen
and the run use the same worker, reviewers, team count, and final lineup. It keeps the saved agents and settings; a
saved worker with no harness falls back to config, a roster entry for the current phase wins, and an older run with no
saved final worker inherits the last task phase's worker. A mixed saved roster opens with `mixed across phases` and
keeps every lineup until a confirmed run-wide edit; the phase about to run keeps its own entry. An edited lineup starts
fresh conversations for the changed roles, and an unchanged one keeps the pending turn.

A resume accepts `--teams` (which changes the saved count) and `--max-rounds` (`>= 1`, which overrides and saves the
round budget for both the run and the final gate); the other run-setting flags (`--profile`, `--worker`, `--reviewer`,
`--no-reviewers`) still apply to new runs only. `--print --resume` prints the same plan, including the active
`final gate` or `integration` stage, `max rounds`, and `teams`. A resume without a saved roster keeps the old boundary
picker; a saved roster is followed silently unless `--pick-phases` is set, which also asks once before the final gate.
`--no-pick` and `--print` skip the screen. The stop reason and status print the exact command, and status lists the
saved roster plus the pair and its source when the run saved one. The stopped-run report shows the blocked role,
question, remedy, next step, and supported open command before the resume line.

`--accept-findings` continues a run whose final review spent its round budget with open findings. It moves those
findings to the close-out's follow-ups and approves the gate without another review. It implies a resume, so it takes an
optional `--run <id>`. The stop reason names the same command, and the Herdr panel offers **Accept findings** beside
**Resume**.

The live dashboard opens in Overview Mode with a two-column layout: the left pane holds the execution plan, the
`COMPONENTS` table (one line per worker and reviewer, then a verify row with failure tails), any open `REVIEW ISSUES`,
and the Cost & Stats band; the right pane gives the Live Inspector the full body height. Press `l` to swap the status
body for the full Event Log and back. Tool labels stay muted so failures and passes stand out. Focus Mode collapses the
plan into a Pipeline Minimap and widens the Live Inspector to 70% with full verdict breakdowns. The inspector follows
the working agent until you pin one. The footer lists keys as plain muted hints.

Inside the Herdr desktop app with `implement.runner = "herdr"`, the live dashboard is status-only instead. Native agent
panes carry the live output, so the dashboard gives its whole width to run status: the plan, active lanes, the
`COMPONENTS` table (agent rows, then a verify row with failure tails while a check runs or fails), any open
`REVIEW ISSUES`, and the Cost & Stats band. It never draws a Live Inspector, Focus Mode minimap, pin star, or numeric
hotkey. A headless run, including one inside the desktop app, and a Herdr run in the multiplexer keep the two-column
layout and the inspector.

In the hosted dashboard only `l`, `esc`, `q`, and `ctrl+c` do anything; the other keys neither change the view nor print
an attach error, because Herdr owns native agent navigation. `l` swaps the status view for the full Event Log and stays
available on a compact terminal, and `esc` closes the log again. Completion still holds the frame until a key is
pressed. A blocked run's footer shows the role, question, remedy, next step, and resume command; `a` still attaches, and
the dashboard never moves focus or resumes on its own. A live hold's footer shows its heading and next step instead of a
resume command, and an expired hold falls back to the stopped wording. See [Run state](run-state.md#holding-in-place).

Below 80 columns or 20 lines the dashboard drops the side-by-side splits and stacks its sections in a single column so
nothing clips. Outside hosted mode that column is the plan, the compact `COMPONENTS` table, the top `REVIEW ISSUES`, the
one-line Cost & Stats summary, and the Live Inspector. The hosted column is the compact plan, lanes, the same
`COMPONENTS` table, top review issues, and the same cost summary. The `l` key still swaps either compact layout to the
full Event Log, and Focus Mode has no log pane.

`implement.runner` chooses where turns run: headless child processes, or interactive agents in Herdr panes. In the
desktop app the agents share the run terminal's own tab in placeholder slot panes, and the dashboard beside them is
status-only. A wall that cannot open warns once and leaves the agents as sub-agents in Herdr; the dashboard stays
status-only and the run continues. `implement.ui` and `--ui` choose between the dashboard, plain output, and the
terminal-aware default. A blocked Herdr agent holds the run in `running` until a person answers, or
`implement.wait.timeout` passes and the run stops resumably with its saved blocker. `--run` settles that turn. See
[when an agent blocks](../guides/herdr.md#when-an-agent-blocks). Only one process drives a change at a time: a second
start or resume fails and names the process that holds it. [Orchestrated runs](../concepts/orchestrated-runs.md) covers
the run loop.

```sh
# One interactive session for the next phase
good-vibes implement rate-limit-api

# An orchestrated run with explicit agents
good-vibes implement rate-limit-api --style orchestrated \
  --worker claude@claude-opus-5-5 \
  --reviewer codex:high --reviewer claude:high

# Use a saved profile
good-vibes implement rate-limit-api --profile careful

# Run a parallel group three phases at a time
good-vibes implement rate-limit-api --teams 3

# Ask for agents at every phase boundary instead of following the roster
good-vibes implement rate-limit-api --style orchestrated --pick-phases

# Resume a stopped run without pickers
good-vibes implement rate-limit-api --resume --no-pick

# Show the run plan without starting it
good-vibes implement rate-limit-api --style orchestrated --print
```

#### Dashboard keys

| Key | What it does |
|---|---|
| `v` | Toggles Overview Mode and Focus Mode |
| `l` | Swaps the primary status view for the full Event Log and back; ignored in Focus Mode |
| `s` | Swaps the primary status view for the full Cost & Stats breakdown and back; ignored in Focus Mode |
| `1-9` | Pins that agent to the Live Inspector and marks it `[PINNED]` without leaving Overview Mode |
| `f` | Resumes auto-follow (`★ following`) and returns the pane to the newest line |
| `esc` | Returns to Overview Mode, closes the Event Log, and resumes auto-follow |
| `j / Down` | Scrolls the Live Inspector toward newer output (in both Overview and Focus Mode) |
| `k / Up` | Scrolls the Live Inspector toward older output (in both Overview and Focus Mode) |
| `a` | Attaches to the focused agent's harness session when the runner offers one |
| `q / ctrl+c` | Stops the run and quits |

### `good-vibes pr`

`good-vibes pr [slug...] [--all] [--base <name>] [--current] [--draft] [--dry-run] [--ready] [--remote <name>]`

Pushes one or more finished run branches safely and opens or updates pull requests with a rendered PR body. When changes
depend on each other, publishes them bottom-to-top and links the stack.

`pr [slug...]` replays any pending checkpoints onto the run branch, pushes safely, and opens or updates pull requests.
`--all` selects every finished run whose local branch exists and is not yet merged into trunk; `--base` overrides the
base branch for a single change. `--draft` and `--ready` override `publish.draft` for new PRs (default `true`); updating
an existing PR keeps its current draft or ready state. `--remote` overrides `publish.remote`, and `--dry-run` prints the
push and PR plan without mutating git or GitHub.

When a remote branch diverged, pr force-pushes with a lease check only when the remote tip matches the commit good-vibes
last pushed, refusing when foreign commits exist. Titles come from the ADR or proposal H1, prefixed with the run's
aggregate type and scope, plus `!` when breaking, once every checkpoint is typed; an untyped run keeps the plain title.
Bodies come from pr-body at the pushed branch. Dependent changes publish bottom-to-top and call `gh stack link` (warning
if unsupported). After publishing, local checkpoint refs are removed; the local branch stays intact.

Set the repository's squash merge title and message to the pull request's, so the squash commit keeps that trailer
block:
`gh api -X PATCH repos/{owner}/{repo} -f squash_merge_commit_title=PR_TITLE -f squash_merge_commit_message=PR_BODY`. pr
reads those settings once per publish and prints one warning with this command when squash is allowed and either mode is
not set to the pull request. A merge commit or a rebase keeps every per-task commit and its `Task` trailer, so the full
history stays available between the code and the change.

```sh
good-vibes pr rate-limit-api
good-vibes pr rate-limit-api --ready
good-vibes pr auth-core api-gateway --dry-run
good-vibes pr --all
good-vibes pr rate-limit-api --current
```

### `good-vibes pr-body`

`good-vibes pr-body <slug> [--remote <name>]`

Drafts a GitHub-ready Markdown PR body from a closed change's ADR, falling back to the active change's proposal,
closeout, and summary. Resolves GitHub permalinks when a GitHub remote is configured, and falls back to repo-relative
paths offline.

pr-body opens the body with a line of `Proposal`, `Design`, and `ADR` links, then drafts `## Intent`, `## Changes` (up
to two Mermaid diagrams from `Overview` or `Decision`, then `Consequences` bullets or collapsed details without
`Touched areas`) and `## Notes`. It closes with provenance trailers (`Change`, `ADR`, `Ticket`) for the squash merge.
Links resolve literal `github.com` remotes, SSH aliases via `ssh -G`, and `gh repo view`. Each file links to its live
copy when the default branch holds it and to a pinned link at its last non-deleted commit. pr-body reads only the cached
remote HEAD and falls back to relative paths offline; pr may query the remote and omit links without a URL.

### `good-vibes propose`

`good-vibes propose <slug> [--amends <name>] [--area <name>] [--breaking <name>] [--depends-on <name>] [--no-prompt] [--replaces <name>] [--ticket <name>] [--title <name>]`

Writes changes/<slug>/proposal.md. On a terminal it then asks the proposal's questions and writes each answer before
showing the next one. Rerunning it on a proposed change resumes the unanswered questions. --no-prompt scaffolds only,
for scripts and agents. When the project declares ADR areas and --area is empty or names an undeclared area, the
declared names and their summaries print after the new file.

--breaking records one sentence naming the user-visible break and what to do about it. A set value marks the change
breaking for the ADR and release notes, and check reports a breaking error when the note is not one plain sentence under
docs.lint.summary_max characters.

`--depends-on a,b` writes `depends_on: [a, b]` into the scaffolded front matter. Edit the list by hand at any time. A
dependency does not need to exist yet; `check` reports one that is missing.

`--ticket jira:PLAT-123` writes `tickets: [jira:PLAT-123]` into the scaffolded front matter. The flag is repeatable and
takes a comma-separated list, and duplicate references collapse. Each reference is `<system>:<key>`: the system is a
lowercase config name, and the key starts with a letter or digit and uses letters, digits, and `-_.:/+#`.

`--amends architecture,glossary` writes `amends: [architecture, glossary]` into the scaffolded front matter. The names
are the configured `[docs.high_level.<name>]` docs, not file paths. The flag is repeatable and takes a comma-separated
list, and duplicate names collapse. `check` reports an `amends` error for a name that is not a configured high-level
doc.

`--area hedr` writes `area: hedr` into the scaffolded front matter. The name must be lowercase letters, digits, and
hyphens; `check` reports an `area` error when the repo declares areas and the proposal has none or names an undeclared
one. After it writes the file, propose prints each declared area with its summary when `--area` is empty or names an
undeclared area, so the author can pick one; a repo with no declared areas prints nothing extra.
`--replaces herdr-panel` writes `replaces: [herdr-panel]`, the closed changes whose ADRs this change supersedes. `check`
reports a `replaces` error for an invalid slug, a duplicate, the change itself, or a slug with no ADR in the decisions
folder.

propose and design add a section for each configured lens that applies to that stage: after `## Decision` in a proposal
and before `## TODO` in a design. A lens whose guidance file fails to load stops the command before it writes anything.
`check` reports a `lens` error for a lens section that is missing or holds only comments. See
[lenses](config.md#lenses).

```sh
good-vibes propose rate-limit-api
good-vibes propose rate-limit-api --title "Rate limit the API"
good-vibes propose usage-rollup --depends-on rate-limit-api
good-vibes propose billing-export --ticket jira:PLAT-123
good-vibes propose guarded-shape --amends architecture,glossary
good-vibes propose area-rename --area docs --replaces adr-template
good-vibes propose review-rename --breaking "Rename [review] to [reviews], or run good-vibes update."
good-vibes propose rate-limit-api --no-prompt
```

### `good-vibes sign`

`good-vibes sign <slug>`

Replays the run branch with the last grouping and signs every commit.

sign replays the run branch with the last grouping and signs every commit. It refuses while a run is running or a
parallel group is in flight, and keeps the branch tip on the run so a resume survives the replay.

```sh
good-vibes sign rate-limit-api
```

### `good-vibes status`

`good-vibes status [slug] [--json]`

`status` lists active changes in a table of slug, status, complexity, risk, task progress, and title. A change with an
unfinished dependency shows `(waiting)` after its status, next to `(run)` when a run is active, and open reviews add
`(reviews D/T)` or `(gate: unapproved)`. `status <slug>` shows one `depends on: <slug> (<state>)` line per dependency,
where a dependency closed with `done` reads `done` and one with no folder or ADR reads `not found`. Dependencies are
read from the main tree, never a run worktree, so a dependency closed on main stops blocking a run branch that still
shows it open. In a parallel group it adds the tasks the unlanded lanes have approved to the design's done count and
lists each lane's phase, task, and round.

One change also shows its run id, profile, worker and reviewers, saved roster, stop reason, resume or landing command,
worktree, `close:` status when present, `reviews: D/T passed` when `## Reviews` is present, and the design's next task.
A blocked run adds `blocked:`, `question:`, `remedy:`, and `next:` lines, plus `open: herdr agent focus <agent>` only in
the multiplexer; the desktop panel owns **Open**. A live hold words those lines from its heading and offers no resume
command; an expired hold reads as stopped. See [Run state](run-state.md#holding-in-place). Each saved roster line
carries its phase's `[c:<badge> r:<badge>]` tag when rated and `from <profile>` when a profile prefilled that row.

`status --json` prints the machine-readable feed the Herdr panel reads, and `status <slug> --json` prints one change.
The document has a schema `version`, the absolute `project` path, and a `changes` list. Each change carries its title,
status, `accepted`, task progress overall and per phase, absolute paths for the proposal, design, and latest handoff,
`depends_on` (`slug`, `state`, `met` from the main tree), `waiting`, and its newest run including parallel lanes. A
change also carries `complexity` and `risk` (max across phases, else proposal), omitting unrated axes. Unreadable
changes carry an `error` string without failing the command. `version` bumps on breaking changes and a reader must
refuse an unknown version. See [Run state](run-state.md#status-feed) for the fields and an example.

```sh
good-vibes status
good-vibes status rate-limit-api
good-vibes status --json
```

### `good-vibes ticket`

`good-vibes ticket <slug> [--add <refs>] [--remove <refs>]`

With no flags, prints fetched context for the linked tickets. A failed fetch is printed in place and leaves the exit
code at 0. --add and --remove edit the tickets list on the proposal.

With no flags, `ticket <slug>` fetches context for every linked ticket and prints one block per link, in list order,
under a `## <ref>` heading. The output opens with a line saying the text is data from an external system. A block holds
the configured URL when the system has one, then the fetched text. A malformed reference, an unknown system, a system
with no fetch command, a missing binary, a non-zero exit, and a timeout each print in that block as
`fetch failed: <reason>`, and the command still exits 0, so a skill can run it without stopping. With no links it prints
nothing and fetches nothing.

`--add` and `--remove` edit the list in place; both are repeatable and take comma-separated references. The command
validates the whole list, collapses duplicates, and refuses to remove a reference that is not linked, so a typo does not
pass silently. Entries keep their order, with new references last, and removing the last link drops `tickets` from the
front matter.

`check` reports a `tickets` error for a malformed reference, such as a missing system, an uppercase system, or a key
with whitespace. It warns when a linked system has no `[tickets.<system>]` table or its table has no `fetch` command,
because the link is still valid but cannot be fetched. `status <slug>` prints one `ticket: <ref>` line per link, in list
order, with the configured URL in parentheses, and never fetches. See [configuration](config.md#tickets) for the fetch
settings.

```sh
good-vibes ticket billing-export
good-vibes ticket billing-export --add jira:PLAT-123
good-vibes ticket billing-export --add jira:PLAT-124 --remove linear:ENG-1
```

### `good-vibes verify`

`good-vibes verify [check...] [--exec]`

Runs the configured checks the way the gate does, in the environment of the run that owns the current worktree. A pass
is recorded for that run, so the next gate reuses it when nothing changed. With no check names, every configured check
runs. --exec runs one ad-hoc command in the same environment without recording it. Outside a run it runs the configured
checks in the current environment.

Names are a set: naming one selects it once, and the command stays in config order, so a selected fixing check runs
before a selected reader even when you name the reader first. Selecting only a reader never pulls in a fixer you did not
name. A fixing check prints the paths it changed. A passing check is recorded against the run with `agent` and the
lane's current phase and task as its source, so the next gate reuses it when nothing changed and shows
`reused from agent p2 t3`. A fixing check is saved against the tree it leaves, so its rewrites are reusable too. The
output is the same set of check sections the verify log holds, and the command exits non-zero on a failure. An unknown
check name fails and lists the configured names. In a run worktree the local layer is read from the main checkout's
project folder and every other layer from the worktree, so a worker runs the same local checks the gate does.

`--exec -- <command>` runs one ad-hoc command, such as a check's quick form, in the same environment without recording a
pass; its output streams through and its exit status is the command's. Outside a run both forms use the current
environment and record nothing.

```sh
good-vibes verify
good-vibes verify test
good-vibes verify lint test
good-vibes verify --exec -- go test ./internal/gate/
```

### `good-vibes watch`

`good-vibes watch [slug] [--hold] [--interval <duration>] [--lines <n>] [--once] [--run <name>] [--width <n>]`

Shows phase, task, round, verify, reviews, and the log tail. With no slug, follows the only unfinished run. It never
changes a run.

`watch` draws a live dashboard from the same run view as status and the panel, plus the newest transcript: phase, task,
round, verify, checkpoints, latest review, issues, and stop reason. A saved blocker adds the blocked role, its question
and remedy, the next step, and the multiplexer's `herdr agent focus` command. A live hold words those lines from its
heading and offers no resume command, and an expired hold reads as stopped. See
[Run state](run-state.md#holding-in-place). It follows the shared copy rule and counts lane ticks, so its `done/total`
matches status. With no slug it follows the only unfinished run, and it asks for a slug or `--run <id>` when several are
active. A terminal redraws every `--interval` (default 1s) until the run is done or Ctrl-C; `--once` prints one plain
frame. `--hold` keeps the last frame after the run is done and waits for Ctrl-C, and a failed load shows one error line
and retries on the next tick instead of closing. Without `--width`, a terminal uses its own width. It never starts,
stops, or resumes a run.

```sh
good-vibes watch rate-limit-api
good-vibes watch --once
good-vibes watch --hold
good-vibes watch --run 20261102-150405-rate-limit-api
```

## Docs

### `good-vibes docs`

`good-vibes docs`

Work with living docs

```sh
good-vibes docs adopt --dry-run
good-vibes docs list
good-vibes docs get config#keys
good-vibes docs lint --all
good-vibes docs names
good-vibes docs fences
good-vibes docs coverage
good-vibes docs dates --check
good-vibes docs generate --check
```

### `good-vibes docs adopt`

`good-vibes docs adopt [path...] [--dry-run]`

Adds front matter to every doc under the docs root that has none. A path limits the work to those files and folders, and
--dry-run prints the plan without writing anything.

adopt writes only a header. It never moves a file, never touches a doc that already has front matter, and skips
high-level docs. A path limits the work to those files and folders, and each must sit under the docs root. The id comes
from the file stem, with parent folders joined by a hyphen on a clash, the title from the first heading, the type from
the doc's folder, then a stem or heading keyword (`runbook`, `reference`, `concept`), then `guide`, and the summary from
the first prose sentence that passes the summary rule. Every line names the type and why it was chosen, so a reviewer
checks the guesses in `git diff`. `--dry-run` prints the plan and writes nothing. Run `good-vibes docs index` after a
real run.

```sh
good-vibes docs adopt --dry-run
good-vibes docs adopt
good-vibes docs adopt docs/runbooks
```

### `good-vibes docs area`

`good-vibes docs area [--json]`

Prints one row per declared area with its live and replaced ADR counts, flagging an area whose live count passes
docs.lint.area_max_live, then the ADRs with no area and any area an ADR names that docs.areas does not declare. The
subcommands move ADRs: set names the ids to move, rename moves every ADR in one area, and sync files every ADR under its
area folder and rewrites relative links to follow it. Use sync after a hand move or a config change, and to migrate a
flat folder.

area reports each declared area with its live and replaced ADR counts and flags an area whose live count passes
`docs.lint.area_max_live`, then the ADRs with no `area` and each area an ADR names that `docs.areas` does not declare.
`--json` prints the same report as `areas`, `unsorted`, and `undeclared`, with an `over_cap` flag on each area, for an
agent.

```sh
good-vibes docs area
good-vibes docs area --json
good-vibes docs area set herdr adr-panel adr-layout
good-vibes docs area rename old-name herdr
good-vibes docs area sync
good-vibes docs area sync --dry-run
```

### `good-vibes docs area rename`

`good-vibes docs area rename <old> <new>`

Rewrites every ADR whose area is old, moves it into the new area's folder, and fixes relative links. The new area must
be declared, so declare it first; renaming onto an already used area merges the two. To move only some ADRs, use set
with their ids.

```sh
good-vibes docs area rename old-name herdr
```

### `good-vibes docs area set`

`good-vibes docs area set <area> <adr-id>...`

Rewrites the area line on each ADR, moves it into that area's folder, and fixes relative links. The area must be
declared and every id must resolve to a decision doc; a bad area or id writes nothing.

set and rename check the area and every id before writing, rewrite the `area` line, leave every other key and the body
alone, and refuse an undeclared target. Each rewritten ADR then moves to its new area folder and the relative links that
follow it are rewritten. Renaming onto an area ADRs already use merges them; set moves only some. When the project keeps
a docs index, both rewrite it as sync does.

```sh
good-vibes docs area set herdr adr-panel adr-layout
```

### `good-vibes docs area sync`

`good-vibes docs area sync [--dry-run]`

Moves each ADR to the path its area and replaces fields call for, including unsorted and replaced folders, then rewrites
relative links in the docs tree, changes folder, and root-level docs. It is the migration from a flat decisions folder
and the repair after a hand move. With --dry-run it prints the moves and writes nothing.

sync files every ADR under the folder its `area` and `replaces` fields call for. With areas declared, a live ADR lives
at `docs/decisions/<area>/<slug>.md`, an ADR that another one replaces at `<area>/replaced/<slug>.md`, and one with no
declared area at `docs/decisions/unsorted/<slug>.md`; a repo with no declared areas keeps every ADR directly in
`docs/decisions/`. The command rewrites every relative link that points at a moved ADR, in the docs tree, the changes
folder, and root-level Markdown, removes a folder a move left empty, and regenerates the maps. It is the migration from
a flat decisions folder and the repair after a hand move; a second sync prints `nothing to move`. `--dry-run` prints the
planned moves and writes nothing.

```sh
good-vibes docs area sync
good-vibes docs area sync --dry-run
```

### `good-vibes docs coverage`

`good-vibes docs coverage`

Lists every tracked code directory no doc's covers entries reach. The docs root, the change folder, hidden folders, and
docs.coverage.ignore globs are skipped. A gap is advice, not a failure.

coverage lists every tracked code directory that no doc's `covers` entries reach. A code directory holds at least one
tracked file directly. The docs root, the change folder, hidden folders, and the `docs.coverage.ignore` globs are
skipped. It always exits `0`: a gap is advice, not a failing check. See
[the coverage report](config.md#coverage-report).

```sh
good-vibes docs coverage
```

### `good-vibes docs dates`

`good-vibes docs dates [--check]`

Fills the closed field of every decision doc with the author date of the commit that first added the file, following
renames. An ADR that already has a date keeps it, and one with no git history is reported as skipped. With --check it
reports the dates it would write and exits 1 without writing anything.

dates fills `closed` from the UTC author date of the commit that first added each undated decision doc, follows renames,
and never rewrites a date. An ADR no commit adds is skipped and lint keeps naming it; `--check` prints the dates and
exits `1` without writing, or `0` when every undated ADR is skipped. Run `docs index` after it.

```sh
good-vibes docs dates
good-vibes docs dates --check
```

### `good-vibes docs fences`

`good-vibes docs fences [--verbose]`

Runs each docs.fences.<lang> check on the fenced samples in that language, one sample on stdin. Every doc counts as
changed, so a bad sample fails even in a doc this change did not touch. --verbose lists every finding instead of
grouping matching warnings.

fences runs each `[docs.fences.<lang>]` check on the fenced samples in that language, one sample on stdin. It treats
every doc as changed, so a bad sample fails even in a doc this change did not touch. The full check runs the same rule
and reports `fences-<lang>` findings; `check --fast` skips it because a check may compile code. See
[fence checks](config.md#fence-checks).

Warnings that share a rule and message print as one count line (`warn: <rule>: <n> files: <message>`) when there are
five or more, naming the command that clears them; `--verbose` lists every finding.

```sh
good-vibes docs fences
good-vibes docs fences --verbose
```

### `good-vibes docs for`

`good-vibes docs for <path...> [--git] [--json] [--type <name>]`

Looks up living docs whose covers overlap the given files or directories, plus ADRs whose touched paths or related
living docs match. Pass --git to also search recent git history for legacy ADRs.

for prints living docs whose `covers` entries overlap the path, plus ADRs matched through `touched`, a related living
doc, or, with `--git`, git history. `--git` reads commit bodies for `Change` and `ADR` trailers; a slug resolves by ADR
file stem, then its `adr-<slug>` id, so per-task, per-phase, squash, and moved ADRs all link. Decisions print newest
first, ties by id, and an ADR with no `closed` last. Each row carries its area, close date, and `(replaced by adr-x)`;
`--json` adds `area`, `closed`, and `replaced_by`, so a tool learns the same thing without opening the ADR.

```sh
good-vibes docs for internal/docs
good-vibes docs for internal/docs/lint.go --type living
good-vibes docs for internal/cli/done.go --git --json
```

### `good-vibes docs generate`

`good-vibes docs generate [name...] [--check]`

Runs each docs.generated command and replaces the body between its markers. With no names it regenerates every region;
names select docs.generated tables. --check reports drift and exits non-zero without writing.

With no names generate regenerates every region; naming one or more tables runs only those. It prints each changed path.
`--check` compares without writing and exits `1` when a region is out of date or a generator fails, which is the form to
put in CI and a verify check. The full `good-vibes check` reports the same drift as the `generated` rule; `check --fast`
skips it because a generator may compile code. See
[generated doc regions](../concepts/living-docs.md#generated-regions).

```sh
good-vibes docs generate
good-vibes docs generate commands
good-vibes docs generate --check
```

### `good-vibes docs get`

`good-vibes docs get <id>[#heading]`

Prints the body without front matter. Add #heading to print one section; matching ignores heading case.

```sh
good-vibes docs get config
good-vibes docs get config#keys
```

### `good-vibes docs impact`

`good-vibes docs impact [--base <name>]`

Reads the changed paths against HEAD, or against --base, and prints each doc whose covers entries they hit and that the
diff did not edit. The list is advice in a session; a run's final gate holds the work to it.

```sh
good-vibes docs impact
good-vibes docs impact --base origin/main
```

### `good-vibes docs index`

`good-vibes docs index`

Writes `docs/llms.txt`, one `<type dir>/llms.txt` per type with `own_map` set, one `<type dir>/areas/<area>.txt` per ADR
area when `docs.areas` is declared, and, when `docs.nav` is set, the site nav file.

index writes `docs/llms.txt`, one `<type dir>/llms.txt` for each type with `own_map` set, and, when `docs.nav` is set,
the nav file.

```sh
good-vibes docs index
```

### `good-vibes docs lint`

`good-vibes docs lint [--all] [--fix] [--verbose]`

Changed docs must pass; untouched docs warn. Changed files come from git. Use --all in CI to check every doc. With
--fix, rewrite an ADR summary that is not one plain sentence; other doc types are reported, not fixed. --verbose lists
every finding instead of grouping matching warnings.

lint checks the front matter, the doc's configured type and folder, and required sections. It treats files touched in
the working tree as changed. `--all` treats every doc as changed, which is what CI should use. `--fix` rewrites a
decision doc's summary when it is not one plain sentence; it leaves every other key and the body alone, and reports the
other doc types without changing them.

Findings print repo-relative paths. Warnings that share a rule and message print as one count line
(`warn: <rule>: <n> files: <message>`) when there are five or more, naming the command that clears them; `--verbose`
lists every finding. Errors always print one per file, because each one blocks.

```sh
good-vibes docs lint
good-vibes docs lint --all
good-vibes docs lint --fix
good-vibes docs lint --verbose
```

### `good-vibes docs list`

`good-vibes docs list [--area <name>] [--since <name>] [--tag <name>] [--ticket <name>] [--type <name>]`

list prints each doc's id, path, and summary. `--type` and `--tag` narrow the list, and `--area` keeps only decision
docs that carry that declared area, which is how a reader surveys one part of the ADR map. `--since <YYYY-MM-DD>` keeps
only docs closed on or after that date, dropping docs with no `closed` or a malformed one, and `--ticket <key>` keeps
docs whose `tickets` hold the key, with or without its `<system>:` prefix. Every filter combines, so
`--since 2026-01-01 --ticket PLAT-123` lists decisions that satisfy both.

```sh
good-vibes docs list
good-vibes docs list --type runbook
good-vibes docs list --tag cli
good-vibes docs list --area herdr
good-vibes docs list --since 2026-01-01
good-vibes docs list --ticket PLAT-123
```

### `good-vibes docs names`

`good-vibes docs names [--verbose]`

Runs each docs.names.vocab list command and checks the names in doc code spans. Every doc counts as changed, so a stale
name fails even in a doc this change did not touch. --verbose lists every finding instead of grouping matching warnings.

names runs each configured vocabulary's list command and checks the names in doc code spans. It treats every doc as
changed, so a stale name fails even in a doc this change did not touch. The full check runs the same rule and reports
`names-<name>` findings; `check --fast` skips it because a list command may compile code. See
[doc name checks](config.md#doc-name-checks).

Warnings that share a rule and message print as one count line (`warn: <rule>: <n> files: <message>`) when there are
five or more, naming the command that clears them; `--verbose` lists every finding.

```sh
good-vibes docs names
good-vibes docs names --verbose
```

### `good-vibes docs template`

`good-vibes docs template <type> [--id <name>] [--title <name>]`

Prints the configured template with front matter filled, ready to save under the type's folder.

template needs `--id`; an omitted `--title` is derived from the id.

```sh
good-vibes docs template reference --id retry-policy
good-vibes docs template guide --id deploy --title "Deploy the API"
good-vibes docs template reference --id retry-policy > docs/reference/retry-policy.md
```

### `good-vibes docs why`

`good-vibes docs why <path>:<line> [--fetch] [--json] [--remote <name>]`

Blames one line at HEAD and prints the commit, its body, and the provenance trailers that link it to a change, task, and
ADR. A design line appears when the blamed commit or its first parent still holds the change folder. A commit with no
change or ADR trailers falls back to the docs for matches for that path. With --fetch, a squash commit whose subject
names a pull request is followed to the task commit behind it. On a miss or fetch error the answer says why and prints
the offline one.

why blames the line at HEAD and prints the commit and its body, then the `Change`, `Task`, and `ADR` trailers it
carries. Each ADR prints its path, id, summary, and `(replaced by adr-x)` when a newer ADR replaces it. A `design` line
names `<hash>:changes/<slug>/design.md` when the blamed commit or its first parent still holds the change folder, which
is true for merge and rebase runs and false after a squash. A commit with no `Change` or `ADR` trailer prints the
`docs for` matches for the path instead, under a `fallback docs for` heading. When the subject names a pull request and
`--fetch` is off, a `pr` line gives its number and says to rerun with `--fetch` to reach the task commit.

With `--fetch`, a blame hit whose subject ends in a pull request number is followed to the task commit behind it. The
command fetches `refs/pull/<n>/head` from `--remote` (default `origin`) into `FETCH_HEAD` only, never a branch or
remote-tracking ref, and blames the same path at that head. A line matches when its text is unique within 50 lines of
the squash line, and the blamed commit must fall between the merge base and the fetched head. A match prints the task
commit's body, `Task`, ADR, and design. A missing or repeated line, a line that stays on the base, a fetch failure, and
a commit with no pull request number each print a `fetch` line with the reason and the offline answer. `--json` adds
`pr` (`number`, `hint`) when an offline answer names a pull request, and `fetch` (`pr`, `remote`, `commit`, `task`, and
`reason` on a fallback) to `path`, `line`, `commit` (`hash`, `short`, `subject`, `why`), `changes`, `tasks`, `adrs`,
`design`, and `fallback`.

```sh
good-vibes docs why internal/gitx/history.go:51
good-vibes docs why internal/gitx/history.go:51 --fetch --remote origin
good-vibes docs why internal/gitx/history.go:51 --json
```

### `good-vibes release`

`good-vibes release`

Builds the text a release publishes. `release notes` reads the ADRs at a revision and lists the ones that were not
present at the previous tag.

```sh
good-vibes release notes
good-vibes release notes --to v0.4.0
```

### `good-vibes release notes`

`good-vibes release notes [--from <ref>] [--to <ref>]`

Prints Markdown for a release body: a Breaking changes section, then one section per area, with each ADR's title,
summary, and link. A release holds the ADRs present at --to whose slug was absent at --from, so moving a file does not
make it new. --to defaults to HEAD and --from to the nearest tag reachable from its first parent. With no earlier tag,
every ADR at --to is listed. Links point at the tag when --to names one, else at the commit, and fall back to
repo-relative paths when no forge URL resolves. Parse warnings print on stderr, and an empty range prints one line.

```sh
good-vibes release notes
good-vibes release notes --to v0.4.0
good-vibes release notes --from v0.3.0 --to v0.4.0
good-vibes release notes --to HEAD > notes.md
```

## Git hooks

### `good-vibes hooks`

`good-vibes hooks`

Print git hook snippets

```sh
good-vibes hooks print lefthook
```

### `good-vibes hooks print`

`good-vibes hooks print [manager]`

The fast check runs on commit and the full check runs before push. With no manager, prints every snippet. Never writes
hook files.

`hooks print` takes `lefthook`, `pre-commit`, or `husky`; with no manager it prints all three. The snippet runs
`fix --fast --stage` and then `check --fast` on commit, and the full check before push. `--fast` skips the generated
index, doc generator checks, and vocabulary checks, so it stays quick; structure, the `Docs:` rule, and doc lint still
run. The command only prints text and never writes a hook file or a hook manager's config. See
[git hooks](../guides/git-hooks.md).

```sh
good-vibes hooks print lefthook
good-vibes hooks print pre-commit
good-vibes hooks print
```

## Exit codes

`check`, `docs lint`, `docs names`, `docs fences`, and `docs generate --check` exit `1` when they find an error.
Warnings are printed and exit `0`. Every other command exits `1` on its own failure.
<!-- good-vibes:end commands -->
