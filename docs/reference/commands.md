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
budget:
  max_lines: 793
  reason: Each section maps to one command group; splitting it would break the generated command tables and their
    anchors. The headroom covers 120-column reflow of the prose, the pair prose, the area and replaces fields, the
    three docs area commands, the docs why fetch and output fields, the fix command paragraph, the resolved --version
    line, the analyze task-time split, the update downgrade refusal, the update stamp on an unstamped matching copy,
    and the check managed-copy warning.
---

# Commands

Every command accepts `--dir` to point at another project and `--set key=value` to override a config setting. Help is
styled by fang, grouped by task, and includes examples for the common paths. Run `good-vibes <command> --help` for the
full text. `good-vibes --version` prints the resolved build version: the release tag from a release build, a
pseudo-version with its commit from a checkout build, or `dev` when the binary carries no version.
`good-vibes completion <shell>` prints a completion script.

## Setup

<!-- good-vibes:generated commands-setup -->
| Command | What it does |
|---|---|
| `good-vibes config show [--origin] [--profile <name>]` | Print merged config or value origins |
| `good-vibes herdr remove [--force]` | Remove the good-vibes mod |
| `good-vibes herdr setup [--force]` | Install or refresh the good-vibes mod |
| `good-vibes init [--force] [--harness <name>] [--site <name>]` | Set up good-vibes in a repository |
| `good-vibes models [--refresh]` | List installed harnesses and the models they can run |
| `good-vibes skills install [--dir <name>] [--force] [--harness <name>]` | Write managed skill stubs into your harness folders |
| `good-vibes skills remove [--dir <name>] [--harness <name>]` | Remove the managed skill stubs you installed |
| `good-vibes update [--allow-downgrade] [--harness <name>]` | Refresh the managed agent instructions and repo skills |
<!-- good-vibes:end commands-setup -->

`init` writes `good-vibes.toml`, `AGENTS.md`, the `.agents/skills/gv-*/` skills, the `changes/` and `docs/` folders, and
each configured high-level doc. The skills include `gv-configure` (project checks), `gv-docs-prune` (doc compaction),
`gv-areas` (ADR area reorganization), and `gv-analyze` (review history); none is a lifecycle step, and the `AGENTS.md`
flow names `gv-analyze` as a utility skill. `init` ends with `Optional: good-vibes hooks print`, because a hook file
belongs to a third-party manager and `init` never writes one.

On a repo set up by an older release, `init` moves `.agents/skills/<step>` to `.agents/skills/gv-<step>` when the
folder's front matter names that step, rewrites only the `name:` value so every hand edit survives, and prints `moved`.
It also drops a `.claude/skills/<step>` link to the moved folder, or a copy that matches it byte for byte, and writes
the `gv-` link in its place. A folder whose front matter names something else is reported and left, and so is anything
it does not recognize. When both names exist, `init` leaves both and warns. A second run finds nothing to move.

`--site hugo` or `--site mkdocs` writes generator config that reads the existing `docs/` folder, a GitHub Pages
workflow, and the ignore entries for the generated site. Existing files are skipped unless `--force` is set. It does not
write a landing page or change doc types. See [publish the docs site](../guides/docs-site.md).

`init` never overwrites `AGENTS.md`, with or without `--force`. It writes the agent instructions between
`<!-- good-vibes:begin -->` and `<!-- good-vibes:end -->` and replaces only that block on later runs. A file without the
markers gets the block appended, so hand-written instructions survive. A file created by an older `init` is wrapped in
place instead of gaining a duplicate copy.

`init` also writes each configured high-level doc whose file is missing, using its `template`. The defaults are
`ARCHITECTURE.md` and `GLOSSARY.md`. An existing copy is skipped unless `--force` is set, like any other init file. Set
`docs.high_level.<name>.path = ""` to turn one off; a missing file is not a lint finding. See
[configuration](config.md#high-level-docs).

`update` refreshes only the files good-vibes owns in a repo: the managed block in `AGENTS.md` and every
`.agents/skills/gv-*/SKILL.md`. It creates a missing skill, reports `updated` when it replaces stale bytes or stamps a
matching copy that had no stamp, and reports `unchanged` when a stamped file already matches the embedded text. A hand
edit to a repo skill is replaced, so the repo carries the skill text from the installed release; text outside the
`AGENTS.md` block is kept. An older bare skill folder is migrated to its `gv-` name first, then replaced by the refresh.
Every other file stays byte for byte: `good-vibes.toml`, `rumdl.toml`, the high-level docs, site files, and the
`changes/` and `docs/` folders. With `--harness claude`, update relinks `.claude/skills/gv-*` to the refreshed folders;
without the flag, harness folders stay as they are. When a hook manager file runs `good-vibes check` without
`good-vibes fix`, update prints one line naming the file and `good-vibes hooks print <manager>`, and never edits that
file. It reads `lefthook.yml`, `.lefthook.yml`, `.pre-commit-config.yaml`, and `.husky/pre-commit`. When a repo copy is
stamped by a release newer than the running binary, `update` writes nothing and names the versions; pass
`--allow-downgrade` to replace it anyway. A non-semver stamp, such as a local build, and an equal stamp over edited text
do not block, because the newer side is unknown. Run it after upgrading the binary.

`skills install` writes a `gv-<skill>/SKILL.md` stub for every embedded skill into a harness's user-level skills folder,
so agents can find the flow in repos that never ran `init`. The set covers the five lifecycle steps plus `gv-configure`
for project setup, `gv-docs-prune` for doc compaction, `gv-areas` for ADR area reorganization, and `gv-analyze` for
review history. With no `--harness`, it installs for every harness whose user folder already exists. The table holds
`claude` (`~/.claude/skills`), `codex` (`~/.agents/skills`), `opencode` (`~/.config/opencode/skills`), and `agy`
(`~/.gemini/config/skills`), each confirmed against that harness's docs. `--dir` writes into an explicit skills folder
instead, for harnesses the table does not cover, and accepts `~` and relative paths. Each stub carries the embedded
skill's own description and a managed marker, and points the agent at `good-vibes guide gv-<skill>`. A file without the
marker is skipped and reported; `--force` replaces it. A marked `good-vibes-<step>` stub from an older install is
deleted, while an unmarked one is left alone. Rerunning `install` refreshes the descriptions and reports unchanged
files. `skills remove` deletes only managed stubs, old marked names included, prunes their empty folders, and leaves
foreign files. Neither command writes under the project unless `--dir` points there. See
[agent access](../guides/agent-access.md).

`good-vibes models` probes `PATH`, asks each installed harness for its models, and merges them with the configured
tiers. Results are cached for 24 hours under the user cache directory; `--refresh` probes again. A configured harness
whose binary is missing is marked `not installed` instead of disappearing. The picker uses the same catalog. Each model
also shows its models.dev price per million input and output tokens, matched to the provider that serves it; a model
without a published price prints no price rather than a guess. The price catalog is cached beside the model cache.

With `quality.api_key` set, each model also shows the Artificial Analysis Intelligence Index and median output speed.
The command prints the source link once at the end. A model with no confident match shows no score, and a model-level
Artificial Analysis price appears as `AA list` only when models.dev has no provider price. The quality catalog is cached
beside the other two, and `--refresh` replaces all three.

`herdr setup` writes the bundled mod to `$HERDR_APP_HOME/mods/good-vibes`, or `~/.config/herdr-app/mods/good-vibes` when
that variable is unset. It later compares the files with a recorded hash of each one, so a mod edited by hand is kept
unless `--force` is set. `main.js` is written last so the app never reloads a partial mod. When `herdr-app` is on
`PATH`, the command validates the result with `herdr-app check`; otherwise it prints a note and skips the check. Setup
also adds the `good-vibes` entry, with the mod's shaka icon and `tint`, to `programs.json` in the app home, keeping
every other entry; a file that is not valid JSON is left alone with a warning. `herdr remove` deletes the folder under
the same edited-mod rule and deletes only that entry. Both commands record the choice in `herdr.app`, which lives in the
user config. See [configuration](config.md#herdr-app).

## Changes

<!-- good-vibes:generated commands-changes -->
| Command | What it does |
|---|---|
| `good-vibes accept <slug> --by <names> [--in <url>]` | Record proposal acceptance and the review |
| `good-vibes analyze [--change <name>] [--full] [--json] [--min-count <n>] [--min-runs <n>] [--runs <n>] [--since <name>]` | Summarize review findings across finished runs |
| `good-vibes check [slug] [--fast]` | Check proposals, designs, living docs, and managed copies |
| `good-vibes commit <slug> [--checkout] [--merge] [--per <name>] [--sign]` | Turn run checkpoints into commits |
| `good-vibes design <slug>` | Scaffold or validate a design |
| `good-vibes done <slug>... [--force]` | Close changes and write their ADRs |
| `good-vibes fix [--fast] [--no-checks] [--stage]` | Rewrite mechanical drift in docs and generated files |
| `good-vibes guide [skill]` | Print the flow, or the rules for one skill |
| `good-vibes implement <slug> [--harness <name>] [--max-rounds <n>] [--no-pick] [--no-reviewers] [--pair <name>] [--pick-phases] [--print] [--profile <name>] [--resume] [--reviewer <name>] [--run <name>] [--style <name>] [--teams <n>] [--ui <name>] [--worker <name>]` | Start a session or an orchestrated run |
| `good-vibes pr [slug...] [--all] [--base <name>] [--current] [--draft] [--dry-run] [--ready] [--remote <name>]` | Push finished change branches and open or update pull requests |
| `good-vibes pr-body <slug> [--remote <name>]` | Draft a concise PR body from a change's ADR or active files |
| `good-vibes propose <slug> [--amends <name>] [--area <name>] [--depends-on <name>] [--replaces <name>] [--ticket <name>] [--title <name>]` | Scaffold a proposal |
| `good-vibes sign <slug>` | Sign a run's commits again |
| `good-vibes status [slug] [--json]` | Show active changes or one change |
| `good-vibes ticket <slug> [--add <refs>] [--remove <refs>]` | Fetch ticket context or edit a change's ticket links |
| `good-vibes verify [check...] [--exec]` | Run configured checks in the run's environment |
| `good-vibes watch [slug] [--hold] [--interval <duration>] [--lines <n>] [--once] [--run <name>] [--width <n>]` | Watch a run in a live dashboard |
<!-- good-vibes:end commands-changes -->

`guide` with no argument prints the flow overview. `guide <skill>` prints the embedded skill (`propose`, `design`,
`implement`, `docs`, `close`, `configure`, `docs-prune`, `areas`, or `analyze`) without its front matter, and accepts
`gv-<skill>` too. `configure`, `docs-prune`, `areas`, and `analyze` are utility skills, not lifecycle steps. An unknown
name fails and lists the valid ones. When the repo has its own `.agents/skills/gv-<skill>/SKILL.md`, the guide names it
and says it takes precedence, then prints the embedded text below. The overview is the same text `init` writes into
`AGENTS.md`, pointed at `guide` instead of repo skills, so the two cannot drift. It needs no project setup and works
outside a repo, where it skips the repo notes. `propose` and `design` print a one-line `Next:` hint that points at
`guide`; a repo skill for that step silences it.

`init` is optional. The flow commands work in a repo without `good-vibes.toml`, reading the embedded config defaults,
and they create `changes/` and `docs/` on demand. Nothing else appears: no `AGENTS.md`, no `.agents/`, no config file.
`implement --print` points a session at `good-vibes guide implement` when the repo has no skill file. Run
`good-vibes guide` for the flow and `good-vibes guide <skill>` for one skill's rules.

`propose --depends-on a,b` writes `depends_on: [a, b]` into the scaffolded front matter. Edit the list by hand at any
time. A dependency does not need to exist yet; `check` reports one that is missing.

`propose --ticket jira:PLAT-123` writes `tickets: [jira:PLAT-123]` into the scaffolded front matter. The flag is
repeatable and takes a comma-separated list, and duplicate references collapse. Each reference is `<system>:<key>`: the
system is a lowercase config name, and the key starts with a letter or digit and uses letters, digits, and `-_.:/+#`.

`propose --amends architecture,glossary` writes `amends: [architecture, glossary]` into the scaffolded front matter. The
names are the configured `[docs.high_level.<name>]` docs, not file paths. The flag is repeatable and takes a
comma-separated list, and duplicate names collapse. Edit the list by hand at any point. `check` reports an `amends`
error for a name that is not a configured high-level doc.

`propose --area hedr` writes `area: hedr` into the scaffolded front matter. The name must be lowercase letters, digits,
and hyphens; `check` reports an `area` error when the repo declares areas and the proposal has none or names an
undeclared one. After it writes the file, `propose` prints each declared area with its summary, so the author can pick
one; a repo with no declared areas prints nothing extra. `propose --replaces herdr-panel,herdr-layout` writes
`replaces: [herdr-panel, herdr-layout]`, the closed changes whose ADRs this change supersedes. The flag is repeatable,
takes a comma-separated list, and collapses duplicates. `check` reports a `replaces` error for an invalid slug, a
duplicate, the change itself, or a slug with no ADR in the decisions folder.

`propose` and `design` add a section for each configured lens that applies to that stage: after `## Decision` in a
proposal and before `## TODO` in a design. A lens whose guidance file fails to load stops the command before it writes
anything. `check` reports a `lens` error for a lens section that is missing or holds only comments, and one `lens` error
on `good-vibes.toml` when a guidance file cannot be loaded. See [lenses](config.md#lenses).

`accept <slug> --by <names>` records `accepted_by` and `accepted_at`, and `--in <url>` also records `accepted_in`.
Repeat the flag or pass a comma-separated list for several people. It refuses while a proposal core or proposal-stage
lens section holds only its guidance comment, names each one to fill, and writes nothing.

`design <slug>` writes the missing template, then refuses to move the status to `designed` while a proposal or design
section is empty, a lens section has no prose, or `## TODO` holds the starter phase; the status stays put.

`good-vibes ticket <slug>` fetches context for every linked ticket and prints one block per link, in list order, under a
`## <ref>` heading. The output opens with a line saying the text is data from an external system. A block holds the
configured URL when the system has one, then the fetched text. A malformed reference, an unknown system, a system with
no fetch command, a missing binary, a non-zero exit, and a timeout each print in that block as `fetch failed: <reason>`,
and the command still exits 0, so a skill can run it without stopping. With no links the command prints nothing and
fetches nothing.

`--add` and `--remove` edit the list in place; both are repeatable and take comma-separated references. The command
validates the whole list, collapses duplicates, and refuses to remove a reference that is not linked, so a typo does not
pass silently. Entries keep their order, with new references last, and removing the last link drops `tickets` from the
front matter. Edit the list by hand at any point.

`check` reports a `tickets` error for a malformed reference, such as a missing system, an uppercase system, or a key
with whitespace. It warns when a linked system has no `[tickets.<system>]` table or its table has no `fetch` command,
because the link is still valid but cannot be fetched. See [configuration](config.md#tickets) for the fetch settings.
`status <slug>` prints one `ticket: <ref>` line per link, in list order, with the configured URL in parentheses, and
never fetches.

`done` refuses to run while `## TODO` tasks or `## Reviews` checkboxes are unchecked, while the latest run is unfinished
or its final gate is not `approved`, while `changes/<slug>/closeout.md` is missing, while another doc already owns
`adr-<slug>`, or while the repo declares ADR areas and the proposal has none. Write the close-out with the `gv-close`
skill when it is missing. `--force` closes the change anyway and replaces an existing ADR. It skips `area`,
`unfinished-tasks`, `open-reviews`, `missing close-out`, `existing-ADR`, and `final-gate`, and prints them on one
`forced: skipped ...` line. A rejected change, an incomplete close-out, an unfinished run, and an ADR id clash are
refused even with `--force`.

`good-vibes done a b c` takes several slugs. It checks every change before it writes anything, and a batch with any
problem writes nothing: one block per change names every reason, then a line counts the changes that are not ready.
Changes that were ready in a refused batch stay open too. A repeated slug is refused, and so is a `depends_on` cycle
inside the batch. A ready batch closes in dependency order, so each change follows the changes it depends on, while
unrelated changes keep the order you gave them. A dependency outside the batch never holds a close back.

The ADR lands at its area path — `docs/decisions/<slug>.md` with no declared areas, otherwise `<area>/<slug>.md` — with
id `adr-<slug>`, `closed` set to the UTC close date, `touched` set to the modified code directories (from the run diff
or handoff `Files touched`), and `related` set to touched or checked living doc ids. `tickets` copies the proposal's
ticket references, and `builds_on` names each `depends_on` change whose ADR exists. The summary is the proposal's
`summary` when set, else the first sentence of `## Decision`. A proposal's `area` carries over unchanged, and each
`replaces` slug becomes an `adr-<slug>`; `done` moves each replaced ADR into its area's `replaced/` folder and prints a
`moved <path>` line for each. Every other proposal section follows the standard three into the ADR, so a lens survives
`done`; one matching a close-out or summary heading merges into it, proposal text first, and any other repeat fails the
close. Each close refreshes an existing docs index (`docs/llms.txt`, any `own_map` type map, and the configured nav)
with the project name, so `check` reports no stale index. After each close, `done` removes any leftover run worktree and
any leftover lane worktrees and branches (`<slug>-p<n>`), deletes the `refs/good-vibes/<slug>/*` checkpoint refs, and
deletes the local change branch when it is already merged into `HEAD`. A write failure halfway through a batch stops it
and the error names what closed and what did not; the dependency order keeps the closed changes a consistent prefix. A
cleanup failure does not undo a close: the rest of the batch still closes and the command exits non-zero with the list.

`check` reports a `depends` error when `depends_on` names an invalid slug, repeats an entry, names the change itself, or
points at a missing or rejected change. It also reports a cycle across active changes, such as `a -> b -> a`. An open
dependency that resolves is waiting, not a finding.

`check` reports an `area` error when the repo declares `[docs.areas.<name>]` tables and the proposal has no area or
names one that is not declared. It reports a `replaces` error when an entry is an invalid slug, repeats, names the
change itself, or has no ADR in the decisions folder. A repo with no declared areas runs no `area` check. See
[change files](change-files.md#area).

`check` reports a `high-level` error for an edit to a guarded high-level doc that no accepted change amends, and names
the changed or removed glossary terms. The rule runs under `--fast` too, so the pre-commit hook enforces it. See
[change files](change-files.md#amends) and [configuration](config.md#high-level-docs) for the guard levels.

`check` reports a `generated` error when a marked doc region is out of date or its generator fails, and a warning when a
configured generator has no region. The rule runs only without `--fast`, because a generator may compile code. See
[generated doc regions](config.md#generated-doc-regions).

`check` reports a `names-<name>` finding for a code span that names something absent from that vocabulary. The rule runs
only without `--fast`, because a list command may compile code. `good-vibes docs names` runs the same rule on every doc.
See [doc name checks](config.md#doc-name-checks).

`check` reports a `fences-<lang>` finding for a fenced sample a `[docs.fences.<lang>]` check failed. The rule runs only
without `--fast`, because a check may compile code. `good-vibes docs fences` runs the same rule on every doc. See
[fence checks](config.md#fence-checks).

`check` and `good-vibes docs lint` report a `fence-marker` finding for a `good-vibes:unchecked` marker that gives no
reason or has no fence below it. The rule runs under `--fast` too, because it reads the doc and runs no commands. See
[code fences](../concepts/living-docs.md#code-fences).

`check` warns when a repo skill or the `AGENTS.md` block came from another release. It compares the text first and the
version stamp second, and prints one `managed-<state>` warning per state: `managed-missing`, `managed-older`,
`managed-newer`, `managed-differs`, or `managed-edited`. A repo with no repo skills and no managed block is absent, not
stale, because it uses the guide stubs. The warning names the first file, lists up to five more, and runs under `--fast`
too. Run `good-vibes update` to refresh older, missing, or edited copies, adding `--harness claude` for a stale copied
harness skill, and upgrade good-vibes when the repo copies are newer.

`check` also validates `## Reviews` syntax when the section is present, errors when `status: done` leaves any `## TODO`
or `## Reviews` checkbox unchecked, and warns when all tasks are checked while `## Reviews` boxes remain open.

`fix` rewrites the mechanical drift `check` reports. It files each ADR under its area folder and fixes links, rewrites
an ADR summary that is not one plain sentence, writes a missing closed date from git history, reflows the changed
Markdown with `rumdl check --fix` when the project has the tool and its config, runs the project's `fix = true` checks,
regenerates marked doc regions, and refreshes the docs index, type maps, and nav file a project keeps. The Markdown step
sees the changed paths plus every change document, and the configured fixers see the changed paths. It writes only when
the bytes differ, so a second run prints `ok`; `--fast` skips generated regions, and `--no-checks` leaves the configured
fixers to a caller that runs them already. `--stage` scopes the Markdown and fixer steps to the staged set, then adds
each write to the index when the path was already staged or had no unstaged edit, or when it is a derived file; a path
with an unstaged edit is left alone and printed as `left unstaged`. `check` stays read-only; `fix` is the one command
that writes these files.

`verify` runs the configured checks the way the gate does. Inside a run it finds the run that owns the current worktree,
from the run worktree or any lane worktree and from a subdirectory of either, and runs the named checks, or every
configured check when none are named, in that run's saved environment. Names are a set: naming one selects it once, and
the command stays in config order, so a selected fixing check runs before a selected reader even when you name the
reader first. Selecting only a reader never pulls in a fixer you did not name. A fixing check prints the paths it
changed. A passing check is recorded against the run with `agent` and the lane's current phase and task as its source,
so the next gate reuses it when nothing changed and shows `reused from agent p2 t3`. A fixing check is saved against the
tree it leaves, so its rewrites are reusable too. The output is the same set of check sections the verify log holds, and
the command exits non-zero on a failure. An unknown check name fails and lists the configured names.
`--exec -- <command>` runs one ad-hoc command, such as a check's quick form, in the same environment without recording a
pass; its output streams through and its exit status is the command's. Outside a run both forms use the current
environment and record nothing.

`status` lists active changes in a table of slug, status, complexity, risk, task progress, and title. The `COMPLEXITY`
and `RISK` columns hold each axis's rating (`low`, `med`, `high`), or are blank when unrated. A change with an
unfinished dependency shows `(waiting)` after its status, next to `(run)` when a run is active, and open reviews add
`(reviews D/T)` or `(gate: unapproved)`. `status <slug>` shows one `depends on: <slug> (<state>)` line per dependency,
where a dependency closed with `done` reads `done` and one with no folder or ADR reads `not found`, then one
`ticket: <ref>` line per linked ticket with its configured URL in parentheses, then `complexity <level>, risk <level>`
(omitting unrated axes), then the run id, profile, worker and reviewers, saved roster, stop reason, resume or landing
command, worktree, `close:` status when present, `reviews: D/T passed` when `## Reviews` is present, and the design's
next task. A blocked run adds `blocked:`, `question:`, `remedy:`, and `next:` lines, plus
`open: herdr agent focus <agent>` only in the multiplexer; the desktop panel owns **Open**. Each saved roster line
carries its phase's `[c:<badge> r:<badge>]` tag when rated and `from <profile>` when a profile prefilled that row.
Dependencies are read from the main tree, never a run worktree, so a dependency closed on main stops blocking a run
branch that still shows it open. In a parallel group it adds the tasks the unlanded lanes have approved to the design's
done count and lists each lane's phase, task, and round.

`status --json` prints the machine-readable feed the Herdr panel reads, and `status <slug> --json` prints one change.
The document has a schema `version`, the absolute `project` path, and a `changes` list. Each change carries its title,
status, `accepted`, task progress overall and per phase, absolute paths for the proposal, design, and latest handoff,
`depends_on` (`slug`, `state`, `met` from the main tree), `waiting`, and its newest run including parallel lanes. A
change also carries `complexity` and `risk` (max across phases, else proposal), omitting unrated axes; phases and
uniform segments carry `complexity`, `complexity_reason`, `risk`, and `risk_reason` (levels `low`, `medium`, `high`).
Unreadable changes carry an `error` string without failing the command. `version` bumps on breaking changes and a reader
must refuse an unknown version.

```json
{
  "version": 9,
  "project": "/abs/project",
  "changes": [{
    "slug": "herdr-panel", "title": "A good-vibes panel", "status": "implementing",
    "accepted": true, "tasks_done": 5, "tasks_total": 12,
    "complexity": "medium", "risk": "low",
    "depends_on": [{ "slug": "status-feed", "state": "done", "met": true }], "waiting": false,
    "phases": [{
      "number": 1, "name": "Phase 1: Feed", "tasks_done": 2, "tasks_total": 2,
      "state": "done",
      "complexity": "medium", "complexity_reason": "(the store and the handler share one model)",
      "risk": "low", "risk_reason": "(unit-tested feed serializer)",
      "usage": {"duration_seconds": 600, "cost_usd": 0.18, "has_cost": true,
                "input_tokens": 240000, "fresh_input_tokens": 150000, "output_tokens": 18000,
                "cache_read_tokens": 90000, "cache_write_tokens": 0, "cache_hit_rate": 0.375},
      "cost_per_task": 0.09,
      "tasks": [
        {"number": 1, "text": "Add the feed", "state": "done",
         "usage": {"duration_seconds": 300, "cost_usd": 0.09, "has_cost": true,
                   "input_tokens": 120000, "fresh_input_tokens": 75000, "output_tokens": 9000,
                   "cache_read_tokens": 45000, "cache_write_tokens": 0, "cache_hit_rate": 0.375}},
        {"number": 2, "text": "Docs: update the status JSON", "state": "working",
         "lane": 1, "round": 2, "blocked": false}
      ],
      "activity": null,
      "roles": [{
        "role": "worker", "harness": "claude", "model": "sonnet", "team": "p1",
        "usage": {"duration_seconds": 360, "cost_usd": 0.12, "has_cost": true,
                  "input_tokens": 160000, "fresh_input_tokens": 100000, "output_tokens": 12000,
                  "cache_read_tokens": 60000, "cache_write_tokens": 0, "cache_hit_rate": 0.375},
        "cost_share": 1.0, "time_share": 1.0
      }]
    }],
    "segments": [{
      "state": "done", "first": 1, "last": 1, "tasks_done": 2, "tasks_total": 2,
      "unlanded": 0,
      "complexity": "medium", "complexity_reason": "(the store and the handler share one model)",
      "risk": "low", "risk_reason": "(unit-tested feed serializer)",
      "usage": {"duration_seconds": 600, "cost_usd": 0.18, "has_cost": true,
                "input_tokens": 240000, "fresh_input_tokens": 150000, "output_tokens": 18000,
                "cache_read_tokens": 90000, "cache_write_tokens": 0, "cache_hit_rate": 0.375}
    }],
    "files": {"proposal": "/abs/proposal.md", "design": "/abs/design.md", "handoff": null},
    "run": {
      "id": "20261102-150405-herdr-panel", "project": "/abs/project",
      "status": "stopped",
      "stop_reason": "worker needs you: should this deploy to staging?", "pending": "worker-p1",
      "phase": 1, "phase_name": "Phase 1: Feed", "task": 1,
      "task_text": "Add the feed", "round": 1, "max_rounds": 2, "attempt": 1,
      "verify_fails": 0, "max_verify_fails": 5, "verify": "passed",
      "checks": [
        {"name": "lint", "state": "passed", "duration_seconds": 2,
         "log": "/abs/runs/20261102-150405-herdr-panel/verify-p1-t1-a1.log"},
        {"name": "test", "state": "failed", "duration_seconds": 12,
         "tail": "--- FAIL: TestFeed\n    feed_test.go:42: want 3 rows, got 2",
         "log": "/abs/runs/20261102-150405-herdr-panel/verify-p1-t1-a1.log"},
        {"name": "build", "state": "queued", "duration_seconds": 0,
         "log": "/abs/runs/20261102-150405-herdr-panel/verify-p1-t1-a1.log"}
      ],
      "review": {"reviewer": "claude:top", "verdict": "approve",
                 "intent": "Adds the feed and keeps the display seam clean.",
                 "good": ["One loader feeds every view."], "issues": 0,
                 "file": "/abs/review.md"},
      "started": "2026-11-02T15:04:05Z", "updated": "2026-11-02T15:20:00Z",
      "elapsed_seconds": 955,
      "usage": {"duration_seconds": 955, "cost_usd": 0.42, "has_cost": true,
                "input_tokens": 400000, "fresh_input_tokens": 250000, "output_tokens": 30000,
                "cache_read_tokens": 150000, "cache_write_tokens": 0, "cache_hit_rate": 0.375,
                "models": [{"model": "claude-sonnet-4-5", "input_tokens": 300000,
                            "fresh_input_tokens": 190000, "cache_read_tokens": 110000,
                            "cache_write_tokens": 0, "output_tokens": 24000,
                            "cost_usd": 0.3, "has_cost": true},
                           {"model": "gpt-5", "input_tokens": 100000,
                            "fresh_input_tokens": 60000, "cache_read_tokens": 40000,
                            "cache_write_tokens": 0, "output_tokens": 6000,
                            "cost_usd": 0.12, "has_cost": true}]},
      "cost_per_task": 0.084,
      "worktree": "/abs/worktree", "branch": "gv/herdr-panel", "terminal": "t16",
      "wall": {"space": "sp-1", "tab": "tb-1", "run_tab": true},
      "resume": "good-vibes implement herdr-panel --run 20261102-150405-herdr-panel",
      "roles": [{"role": "worker", "harness": "claude", "model": "sonnet", "team": "p1",
                 "usage": {"duration_seconds": 720, "cost_usd": 0.3, "has_cost": true,
                           "input_tokens": 300000, "fresh_input_tokens": 180000,
                           "output_tokens": 24000, "cache_read_tokens": 120000,
                           "cache_write_tokens": 0, "cache_hit_rate": 0.4},
                 "cost_share": 1.0, "time_share": 1.0}],
      "lanes": [{
        "number": 1, "team": "p1", "phase": 1, "phase_name": "Phase 1: Feed",
        "task": 1, "tasks_done": 1, "tasks_total": 2, "task_text": "Add the feed",
        "round": 1, "max_rounds": 2, "attempt": 1,
        "verify_fails": 0, "max_verify_fails": 5,
        "status": "stopped", "verify": "passed",
        "checks": [
          {"name": "lint", "state": "passed", "duration_seconds": 2,
           "log": "/abs/runs/20261102-150405-herdr-panel/verify-p1-t1-a1.log"}
        ],
        "pending": "worker", "worktree": "/abs/worktree-p1", "landed": false,
        "usage": {"duration_seconds": 600, "cost_usd": 0.18, "has_cost": true,
                  "input_tokens": 240000, "fresh_input_tokens": 150000, "output_tokens": 18000,
                  "cache_read_tokens": 90000, "cache_write_tokens": 0, "cache_hit_rate": 0.375},
        "review": {"reviewer": "claude:top", "verdict": "approve",
                   "intent": "Adds the feed and keeps the display seam clean.",
                   "good": ["One loader feeds every view."], "issues": 0,
                   "file": "/abs/review-p1.md"},
        "roles": [{"role": "worker", "harness": "claude", "model": "sonnet", "team": "p1",
                   "usage": {"duration_seconds": 360, "cost_usd": 0.12, "has_cost": true,
                             "input_tokens": 160000, "fresh_input_tokens": 100000,
                             "output_tokens": 12000, "cache_read_tokens": 60000,
                             "cache_write_tokens": 0, "cache_hit_rate": 0.375},
                   "cost_share": 1.0, "time_share": 1.0}]
      }]
    }
  }]
}
```

A run's `review` is null until a reviewer writes a verdict, and `terminal` is null outside the Herdr desktop app. `wall`
holds the Herdr space and tab that show the run's agents, or is null outside the app and when the wall could not be
opened. `run_tab` marks a wall that shares the run terminal's tab; it is absent on an older separate-space wall. Run
spend lives in `usage.cost_usd` as one live total, covering checkpointed work and open in-flight turns.

Each phase carries `state`: `done`, `active`, or `queued`. The binary decides that state and the folding, so every
reader shows the same phase marks. `segments` groups adjacent phases in one state: `done` and `queued` runs become one
segment each, and every `active` phase is its own. A segment holds its `state`, `first` and `last` phase numbers, summed
`tasks_done` and `tasks_total`, the count of `unlanded` lanes, and the summed `usage`.

Each phase also carries `tasks` in design order and `activity`, the phase-level work no single task owns. A task has a
`number`, `text`, and `state`: `done`, `working`, `review`, or `queued`. The task a run or lane cursor points at also
carries its `lane`, `round`, and `blocked` when its pending role waits on a person, and any `usage` it recorded.
`activity` is null unless the run is doing phase-level work; then it carries the `kind` (the saved step: `phase-review`,
`phase-fix`, `handoff`, `handoff-review`, or `integrate`), its `state` (`working` or `review`), `round`, and `blocked`.
The binary decides both from the run's saved step, so a finished run marks no task. The final gate carries its `state`
too: `queued`, `working`, `review`, or `done`. A run also carries `project`, the absolute project folder that owns it,
so a panel can read that project whatever space is active.

`usage` is always present on the run. On a phase, lane, or role it is omitted when every field is zero. It carries
`duration_seconds` of active time, `cost_usd`, `has_cost`, `input_tokens`, `output_tokens`, `cache_read_tokens`, and
`cache_write_tokens`. `fresh_input_tokens` is `input_tokens` minus both cache kinds, floored at zero, and
`cache_hit_rate` is the cache-read fraction of input, or null when input is zero. Input includes cache-read and
cache-write tokens; both are subsets, not extra totals. Only Claude Code reports cache writes; every other harness
reports zero and its writes stay inside fresh input. `models` lists one row per model with that model's tokens,
`cost_usd`, and `has_cost`, in spend order, and is omitted when the usage records no model. A scope with an unpriced
model keeps the priced models' spend, so its cost is a lower bound. Run usage sums checkpointed work, unlanded lane
checkpoints, and any open in-flight window. Phase and lane usage stay scoped to that phase, and a landed lane's source
checkpoints are already folded into the run. `cost_per_task` on the run and each phase is spend per finished task, or
null when spend or finished tasks are unknown.

In a parallel group `roles` holds one entry per agent slot per lane: `role` is always the base role (`worker`,
`reviewer-1`) and `team` is the lane's phase marker (`p3`). Each role also carries `cost_share` and `time_share`, that
role's fraction of the summed role spend and time, or zero when its cost or time is unknown. Run-wide role usage repeats
a role name across lanes, so read a lane's or phase's `roles` when you need one agent's numbers. `lanes` holds one entry
per phase in design order and is `[]` outside a group. Each lane carries its phase number, name, and `team` marker, the
next `task` and its text, the phase's done and total tasks, the round and limit, a status (`pending`, `running`, `done`,
or `stopped`), its own `verify` and `pending` role, its worktree, whether it has `landed`, a `usage` block, its newest
`review`, and the phase's `roles` with per-role usage. A landed lane's worktree is already removed, so its `worktree` is
empty. When a lane waits on an agent, `run.pending` adds the lane suffix (`reviewer-1-p3`) to the base role so a reader
can tell two lanes apart. `resume` is the exact command that continues the run. Older runs without `roles` or in-flight
windows still report checkpoint totals; a missing role split is simply absent.

A run and each lane also carry an optional `blocker` when the turn waits for a person. See
[Run state](run-state.md#pending-and-blocker) for its fields and the old-run fallback.

`checks` holds one row per configured verify check on the run cursor, each lane, and the final gate. A row carries its
`name`, `state` (`queued`, `running`, `passed`, `failed`, `skipped`, or `canceled`), `duration_seconds`, the last lines
of a failed check's output in `tail`, and the absolute path of the verify log in `log`. A running row's seconds are the
time it has spent so far. A reused pass adds `reused: true` and `reused_from`, the source that recorded it, such as
`gate` or `agent p2 t3`, and keeps the original `duration_seconds`. `canceled` is a running row read while the run is
not running, so a crash mid-check does not show a check running forever; it is never saved.

`implement` runs the next phase with an unfinished task and refuses an unfilled proposal or design section, or a starter
TODO, naming each. When all `## TODO` tasks are checked but `## Reviews` has unchecked boxes, it refuses to recommend
`good-vibes done` and points to completing or resuming the open review. It first reads `depends_on` from the main
checkout and refuses the change while any dependency is unfinished, naming each. The gate runs before the start screen,
resume picker, session, or run, before any agent starts. A dependency closed by `good-vibes done` is met. `--print` does
not stop; it adds a `waits on: <slug> (<status>)` line to the plan and changes nothing. On a terminal `implement` opens
a start screen first: the phase, its tasks, the latest handoff, and the run style. You can run an interactive session,
use the current orchestrated config, or choose a profile, then edit the worker, reviewers, harnesses, and models. A
multi-phase orchestrated run opens on `All phases`, so the first edit applies to the whole run. Confirming starts the
session or run, which marks the change `implementing` once pre-checks pass; canceling changes nothing. `--print` writes
the prompt and leaves the status alone. `--no-pick` skips the screen. No terminal also skips it. See
[implement sessions](../concepts/implement-sessions.md).

A confirmed start and a resume run every enabled `[implement.pre_checks.<name>]` command in name order from the project
root. A failure stops before a harness turn, a run record, or a worktree exists, so the change stays `designed`, and a
failed resume leaves the saved run unchanged. Both paths read the current merged user and project checks, not the saved
run settings, and `--print` never runs a check. See [pre-checks](config.md#pre-checks) for the fields and validation.

With `--style orchestrated`, or with a profile, the start screen opens an orchestrated run: a worktree, a worker,
verify, and reviewers under the configured review cadence. The header's `Review:` line says where review happens, such
as `Review: once, at the final gate · claude · Claude Opus 4.5`, `Review: after every phase · opencode · GLM 5.3`, or
`Review: none · verify only` in the warning tone. It lists every phase the run will cover as a three-line block: the
phase with its `c:<badge> r:<badge>` rating tags, the task count, and labeled pills such as
`build claude · Claude Sonnet 4.5 · final review`. For a multi-phase run the screen opens on the `All phases` row with
the agent controls focused. `tab` moves from those controls to the phase list, where `↑/↓` select the `All phases` row,
a phase, or the final gate and `enter` edits the selected row. Run scope sets the worker and reviewers for every phase;
selecting a phase edits it alone, `c` cycles that phase's review cadence, and `A` copies its worker, reviewers, and
cadence to every phase. A run-wide edit keeps each phase's cadence, clears any profile-prefill marker, and replans an
inherited final gate, while an explicitly configured final lineup stays independent. A one-phase run focuses the same
controls without the `All phases` row. An edited or resumed roster reads `mixed across phases`; navigating, refreshing
discovery, or starting unchanged leaves it alone, and a confirmed run-wide edit replaces the saved agents. A
change-cadence phase shows only its worker and reads `final review`; its reviewers stay saved, hidden from the detail
pane, and come back when the phase returns to `phase` or `task`. With no reviewer anywhere and no final gate, the row
reads `no review` in the warning tone. The `Final gate` row reads
`fix claude · Claude Opus 4.5 · review opencode · GLM 5.3` and says `reviewers from run` when the gate inherits them. A
saved tier that no longer resolves reads `harness · model unavailable`, and a harness default reads `harness · default`.
A boundary picker has no phase pane, so `c` works from its agents pane. Confirming saves the roster with the run, so
phase boundaries use it without stopping for a person. `--pick-phases` asks at each boundary instead. The final gate is
one of those boundaries; see [Final gate](../concepts/orchestrated-runs.md#final-gate) for its picker, resume, and
dismissal behavior. `--profile` selects a saved set of run settings, and `--max-rounds` overrides the round limit for
one run (also on `--resume` / `--run`). `--teams` sets how many phases of a parallel group run at once for one run. The
start screen shows a Teams section whenever the design has a parallel group; for an orchestrated run, `+` (or `=`) and
`-` change the count there, and a single session explains that parallel phases need one. `--worker` and `--reviewer`
take `harness`, `harness:tier`, or `harness@model` and prefill every phase; either flag also removes the single-session
option, and `--no-reviewers` runs verify only and clears the final reviewers too. `--pair <name>` starts from a named
pair in `implement.pairs`, setting the worker and reviewers for every phase; it implies an orchestrated run and cannot
be combined with `--worker`, `--reviewer`, or `--no-reviewers`. A profile can name a pair instead, and the change's
rating maps to one through `implement.rating_pairs`. Agent flags, `--profile`, `--pair`, `--max-rounds`, and `--teams`
imply an orchestrated run, so combining them with `--style session` is an error. `--no-pick` skips the start screen and
the phase and final gate pickers. `--print` resolves the run settings and prints the pair and its source when one
applies, the roles, roster with each phase's badge, cadence, and prefilling profile, the final gate and where its
reviewers came from, UI, rounds, team count when the design has a parallel group, and next task without creating one.
When neither the run nor the final gate has a reviewer it prints `no review`. `--resume` continues the newest stopped
run; `--run <id>` continues the run with that id. A resume opens the same start screen with the run's plan, position,
stop reason, and saved roster. A run stopped in the final gate or parallel-group integration still opens the resume
screen when every task in `design.md` is checked, showing the active stage (`final gate` or `integration`) and round
instead of a phase and task, and focusing the `Final gate` row when stopped in the final gate. The binary computes that
plan once, so the screen and the run use the same worker, reviewers, team count, and final lineup. It keeps the saved
agents and settings; a saved worker with no harness falls back to config, a roster entry for the current phase wins, and
an older run with no saved final worker inherits the last task phase's worker. A mixed saved roster opens with
`mixed across phases` and keeps every lineup until a confirmed run-wide edit; the phase about to run keeps its own
entry. An edited lineup starts fresh conversations for the changed roles, and an unchanged one keeps the pending turn. A
resume accepts `--teams` (which changes the saved count) and `--max-rounds` (`>= 1`, which overrides and saves the round
budget for both the run and the final gate); the other run-setting flags (`--profile`, `--worker`, `--reviewer`,
`--no-reviewers`) still apply to new runs only. `--print --resume` prints the same plan, including the active
`final gate` or `integration` stage when stopped past the last task, `max rounds`, and `teams`. A resume without a saved
roster keeps the old boundary picker; a saved roster is followed silently unless `--pick-phases` is set, which also asks
once before the final gate. `--no-pick` and `--print` skip the screen. The stop reason and `status` print the exact
command, and `status` lists the saved roster plus the pair and its source when the run saved one. The stopped-run report
shows the blocked role, question, remedy, next step, and supported open command before the resume line.
`implement.runner` chooses where turns run: headless child processes, or interactive agents in Herdr panes. In the
desktop app the agents share the run terminal's own tab in placeholder slot panes, and the dashboard beside them is
status-only. A wall that cannot open warns once and leaves the agents as sub-agents in Herdr; the dashboard stays
status-only and the run continues. `implement.ui` and `--ui` choose between the dashboard, plain output, and the
terminal-aware default. A blocked Herdr agent stops the run with its pane named; `--run` settles that turn and
continues. Only one process drives a change at a time: a second start or resume fails and names the process that holds
it. [Orchestrated runs](../concepts/orchestrated-runs.md) covers the run loop.

### Dashboard keys

The live dashboard opens in Overview Mode with a two-column Master-Detail layout: the left pane holds the execution
plan, the Roster & Gates grid (agent cards, `[V] Verify Gate`, and `[Σ] Gate Consensus`), and the Event Log; the right
pane gives the Live Inspector the full body height. Focus Mode collapses the plan into a Pipeline Minimap and widens the
Live Inspector to 70% with full verdict breakdowns. The inspector follows the working agent until you pin one.

Inside the Herdr desktop app with `implement.runner = "herdr"`, the live dashboard is status-only instead. Native agent
panes carry the live output, so the dashboard gives its whole width to run status: the plan, active lanes, Roster &
Gates, an inline Verification Gate block while a check runs or fails, and the Event Log or Usage. It never draws a Live
Inspector, Focus Mode minimap, pin star, or numeric hotkey. A headless run, including one inside the desktop app, and a
Herdr run in the multiplexer keep the master-detail layout and the inspector.

| Key | What it does |
|---|---|
| `v` | Toggles Overview Mode and Focus Mode |
| `u` | In Overview Mode, swaps the Event Log for the usage breakdown and back; ignored in compact layouts and Focus Mode |
| `1`-`9` | Pins that agent to the Live Inspector and marks it `[PINNED]` without leaving Overview Mode |
| `f` | Resumes auto-follow (`★ following`) and returns the pane to the newest line |
| `esc` | Returns to Overview Mode and resumes auto-follow |
| `j` / Down | Scrolls the Live Inspector toward newer output (in both Overview and Focus Mode) |
| `k` / Up | Scrolls the Live Inspector toward older output (in both Overview and Focus Mode) |
| `a` | Attaches to the focused agent's harness session when the runner offers one |
| `q` / `ctrl+c` | Stops the run and quits |

In the hosted dashboard only `u`, `q`, and `ctrl+c` do anything; the other keys neither change the view nor print an
attach error, because Herdr owns native agent navigation. `u` still swaps Event Log and Usage and hides on a compact
terminal. Completion still holds the frame until a key is pressed. A blocked run's footer shows the role, question,
remedy, next step, and resume command; `a` still attaches, and the dashboard never moves focus or resumes on its own.

Below 80 columns or 20 lines the dashboard drops the side-by-side splits and the card grid and stacks its sections in a
single column so nothing clips. Outside hosted mode that column is the plan, one-line agent list, Event Log, and Live
Inspector. The hosted column is the compact plan, lanes, one-line agent list, the same inline verification detail, and
an activity-only drawer. The `u` key and its footer hint are hidden in either compact layout, and Focus Mode has no
usage pane either.

`watch` draws a live dashboard from the same run view as `status` and the panel, plus the newest transcript: phase,
task, round, verify, checkpoints, latest review, issues, and stop reason. A saved blocker adds the blocked role, its
question and remedy, the next step, and the multiplexer's `herdr agent focus` command. It follows the shared copy rule
and counts lane ticks, so its `done/total` matches `status`. With no slug it follows the only unfinished run, and it
asks for a slug or `--run <id>` when several are active. A terminal redraws every `--interval` (default 1s) until the
run is done or Ctrl-C; `--once` prints one plain frame. `--hold` keeps the last frame after the run is done and waits
for Ctrl-C, and a failed load shows one error line and retries on the next tick instead of closing. Without `--width`, a
terminal uses its own width. It never starts, stops, or resumes a run.

`analyze [--json] [--since <window>] [--change <slug>] [--runs <n>] [--min-count <n>] [--min-runs <n>] [--full]` reads
every finished run folder under `.good-vibes/runs` and prints what the review history holds: how many runs have
findings, verify logs, and task timing; the recurring findings grouped by what they say; where verify and task time
went; and the speed levers the history supports. It writes nothing and never changes a run. `--since` takes a Go
duration or a `d`/`w` suffix (`30d`, `2w`), `--change` keeps one slug, and `--runs` keeps the newest N after those
filters. `--min-count` and `--min-runs` move only the recurrence line, which defaults to three findings across two runs.
The command uses the merged config for its inventory, so `--set` and the user layer apply.

The text view is a coverage line, a cluster table, a verify-time table by check, one task-time line, and every lever
with its status. The task-time line splits worker time into model, commands, and other when every selected run recorded
the split; a mixed history keeps the whole worker figure instead of averaging two harnesses together. `--json` prints
the digest the `gv-analyze` skill reads, and `--full` adds every finding to each cluster. See the
[analyze guide](../guides/analyze-reviews.md) for the digest fields and how to read them.

`commit` turns the checkpoints an orchestrated run wrote into real commits. `--per task` writes one commit per approved
task, `--per phase` one per phase, and `--per squash` one for the whole run. Replaying is idempotent: the branch is
rebuilt from the run's base, so a second call with the same grouping leaves the same history. `--sign` signs the
commits; without it, signing follows `implement.commit`. `sign` replays with signing on and keeps the last grouping.
Both refuse while a run is `running`. A replay of a stopped run keeps its worktree and saves the new branch tip on the
run, so it survives a resume instead of the branch rewinding to the old head.

They also refuse while a parallel group is in flight: lanes that have not landed, an integration, or a combined verify
that has not passed. The refusal prints the `good-vibes implement <slug> --run <id>` command that resumes the run.

Committing also removes the finished run's worktree first, so the branch is no longer locked to that folder. The command
refuses when the worktree holds edits the last checkpoint does not, so manual work is never discarded. `--merge` then
merges the branch into the current checkout, fast-forwarding when it can, and `--checkout` switches the checkout to the
branch instead. The two flags are mutually exclusive. On a terminal a clean tree lands directly; a local edit or merge
conflict opens the recovery view described below.

### Landing screen

On a terminal, `implement` opens this screen after an approved run when `implement.final.ship = ["ask"]`.
`commit --merge|--checkout` and the recipe's `merge` or `checkout` step use it only when something blocks the landing.
The screen shows the branch, the current checkout, the commit count, grouping, and whether the branch is signed, then a
preflight line: fast-forward or merge, which matching change files it will back up to
`.good-vibes/runs/<id>/main-backup/`, which local edits overlap with the branch, and how many unrelated dirty files it
leaves alone. A switch also warns about files the current checkout changed after the branch point, because it replaces
the whole tree.

| Key | What it does |
|---|---|
| `m` | Merges the branch into the current checkout and stays on it |
| `c` | Switches the main checkout to the branch |
| `s` | Signs every commit on the branch, when the branch is unsigned and has checkpoints to replay |
| `o` | Pushes the run branch and opens or updates a pull request (draft by default) |
| `b` / `esc` | Keeps the work on the branch and prints the `commit` command |
| `p` | Cycles `task` → `phase` → `squash` and replays the branch |
| `↑` / `↓`, `enter` | Moves and chooses |

The menu lists the options in the usual order: sign (when offered), merge, switch, open PR, keep.

`p` is off for a run that already wrote real commits, because a replay would rewrite them. Keeping the branch leaves the
main checkout untouched; the replay already happened, so the branch holds the commits.

`s` opens a confirmation screen naming the commit count and grouping, then pauses the screen while the branch is
replayed with signed commits, so `gpg` pinentry and SSH passphrase prompts have the terminal. Success returns reading
`signed` and keeps it through a later `p`; a failure stays on the confirmation screen, ready to retry or leave.

`o` pauses the screen and hands the terminal to `git push` and `gh` so credential and passphrase prompts can read the
keyboard. On success it exits the screen and prints the PR URL; on failure it stays on the ready view with the error so
you can retry or keep the branch. In the recovery view, `o` remains stale-change overwrite.

After `m` merges, the screen stays open on a second step: `o` pushes the branch the merge landed on (your feature
branch) and opens or updates its pull request against the default branch, and `d` / `esc` finishes. This makes sign →
merge → open PR one sitting. It refuses to open a PR from the base branch itself. If the screen does not run (a recipe's
`merge` step, or `commit --merge`), or you pick `d`, the landing prints `pr: good-vibes pr <slug> --current` as the
follow-up.

When the run auto-closed, a finished landing cleans up checkpoint refs and the merged branch and prints
`closed: <ADRPath>`. Otherwise it prints the next step from the main tree's close-out: `next: good-vibes done <slug>`,
or a hint to write the close-out with the close skill first.

When a file blocks the landing, the same screen lists each file and why it blocks, with recovery keys:

| Key | What it does |
|---|---|
| `o` | Backs up stale files in `changes/<slug>/` to `main-backup` and retries |
| `s` | Stashes the conflicting local files, lands the branch, and pops the stash |
| `c` | Switches to the branch instead, after a merge conflict |
| `r` | Re-checks the working tree after a manual fix |
| `b` / `esc` | Keeps the branch and leaves the tree alone |

Both merge and checkout back up the run's own start copy of the change folder first, so an untracked `changes/<slug>/`
copy does not block the landing. A stash pop that conflicts leaves the stash entry in `git stash list` and reports it;
the landing is not undone. Without a terminal, `commit` never opens the screen: a clean tree lands, and blocking files
stop the landing and are named.

### Pull requests

`pr [slug...]` replays any pending checkpoints onto the run branch, pushes safely, and opens or updates pull requests:

- `--all` selects every finished run whose local branch exists and is not yet merged into trunk; `--base` overrides the
  base branch for a single change.
- `--draft` and `--ready` override `publish.draft` for new PRs (default `true`); updating an existing PR keeps its
  current draft or ready state.
- `--remote` overrides `publish.remote`, and `--dry-run` prints the push and PR plan without mutating git or GitHub.

When a remote branch diverged, `pr` force-pushes with a lease check only when the remote tip matches the commit
good-vibes last pushed, refusing when foreign commits exist. Titles come from the ADR or proposal H1, prefixed with the
run's aggregate type and scope, plus `!` when breaking, once every checkpoint is typed; an untyped run keeps the plain
title. Bodies come from `pr-body` at the pushed branch. Dependent changes publish bottom-to-top and call `gh stack link`
(warning if unsupported). After publishing, local checkpoint refs are removed; the local branch stays intact.

`pr-body` opens the body with a line of `Proposal`, `Design`, and `ADR` links, then drafts `## Intent`, `## Changes` (up
to two Mermaid diagrams from `Overview` or `Decision`, then `Consequences` bullets or collapsed details without
`Touched areas`) and `## Notes`. It closes with provenance trailers (`Change`, `ADR`, `Ticket`) for the squash merge.
Links resolve literal `github.com` remotes, SSH aliases via `ssh -G`, and `gh repo view`. Each file links to its live
copy when the default branch holds it and to a pinned link at its last non-deleted commit. `pr-body` reads only the
cached remote HEAD and falls back to relative paths offline; `pr` may query the remote and omit links without a URL.

Set the repository's squash merge title and message to the pull request's, so the squash commit keeps that trailer
block:

```sh
gh api -X PATCH repos/{owner}/{repo} \
  -f squash_merge_commit_title=PR_TITLE -f squash_merge_commit_message=PR_BODY
```

`pr` reads those settings once per publish and prints one warning with this command when squash is allowed and either
mode is not set to the pull request. A merge commit or a rebase keeps every per-task commit and its `Task` trailer, so
the full history stays available between the code and the change.

## Docs

<!-- good-vibes:generated commands-docs -->
| Command | What it does |
|---|---|
| `good-vibes docs area [--json]` | Show ADR areas or move ADRs between them |
| `good-vibes docs area rename <old> <new>` | Move every ADR from one area to another |
| `good-vibes docs area set <area> <adr-id>...` | Move ADRs into a declared area |
| `good-vibes docs area sync [--dry-run]` | File every ADR under its area folder and fix links |
| `good-vibes docs coverage` | List code directories no doc covers |
| `good-vibes docs dates [--check]` | Write a closed date on every ADR that has none |
| `good-vibes docs fences` | Run configured checks on fenced code samples in docs |
| `good-vibes docs for <path...> [--git] [--json] [--type <name>]` | Find living docs and ADRs for a code path |
| `good-vibes docs generate [name...] [--check]` | Run doc generators and rewrite marked regions |
| `good-vibes docs get <id>[#heading]` | Print one doc or one section |
| `good-vibes docs impact [--base <name>]` | List docs whose coverage the diff touched |
| `good-vibes docs index` | Write the docs index |
| `good-vibes docs lint [--all] [--fix]` | Check doc front matter and sections |
| `good-vibes docs list [--area <name>] [--since <name>] [--tag <name>] [--ticket <name>] [--type <name>]` | List docs with id, path, and summary |
| `good-vibes docs names` | Check names in code spans against configured vocabularies |
| `good-vibes docs template <type> [--id <name>] [--title <name>]` | Print a starter doc |
| `good-vibes docs why <path>:<line> [--fetch] [--json] [--remote <name>]` | Explain the commit and change behind a line |
<!-- good-vibes:end commands-docs -->

`docs lint` checks the front matter, the doc's configured type and folder, and required sections. It treats files
touched in the working tree as changed. `--all` treats every doc as changed, which is what CI should use. `--fix`
rewrites a decision doc's summary when it is not one plain sentence; it leaves every other key and the body alone, and
reports the other doc types without changing them.

`docs list` prints each doc's id, path, and summary. `--type` and `--tag` narrow the list, and `--area` keeps only
decision docs that carry that declared area, which is how a reader surveys one part of the ADR map.
`--since <YYYY-MM-DD>` keeps only docs closed on or after that date, dropping docs with no `closed` or a malformed one,
and `--ticket <key>` keeps docs whose `tickets` hold the key, with or without its `<system>:` prefix. Every filter
combines, so `--since 2026-01-01 --ticket PLAT-123` lists decisions that satisfy both.

`docs area` reports each declared area with its live and replaced ADR counts and flags an area whose live count passes
`docs.lint.area_max_live`, then the ADRs with no `area` and each area an ADR names that `docs.areas` does not declare.
`--json` prints the same report as `areas`, `unsorted`, and `undeclared`, with an `over_cap` flag on each area, for an
agent.

`docs area set <area> <adr-id>...` moves the named ADRs into a declared area, and `docs area rename <old> <new>` moves
every ADR whose area is `<old>`. Both check the area and every id before writing, rewrite the `area` line, leave every
other key and the body alone, and refuse an undeclared target. Each rewritten ADR then moves to its new area folder and
the relative links that follow it are rewritten. Renaming onto an area ADRs already use merges them; `set` moves only
some. When the project keeps a docs index, both rewrite it as `sync` does.

`docs area sync` files every ADR under the folder its `area` and `replaces` fields call for. With areas declared, a live
ADR lives at `docs/decisions/<area>/<slug>.md`, an ADR that another one replaces at `<area>/replaced/<slug>.md`, and one
with no declared area at `docs/decisions/unsorted/<slug>.md`; a repo with no declared areas keeps every ADR directly in
`docs/decisions/`. The command rewrites every relative link that points at a moved ADR, in the docs tree, the changes
folder, and root-level Markdown, removes a folder a move left empty, and regenerates the maps. It is the migration from
a flat decisions folder and the repair after a hand move; a second sync prints `nothing to move`. `--dry-run` prints the
planned moves and writes nothing.

`docs dates` fills `closed` from the UTC author date of the commit that first added each undated decision doc, follows
renames, and never rewrites a date. An ADR no commit adds is skipped and lint keeps naming it; `--check` prints the
dates and exits `1` without writing, or `0` when every undated ADR is skipped. Run `docs index` after it.

`docs for` prints living docs whose `covers` entries overlap the path, plus ADRs matched through `touched`, a related
living doc, or, with `--git`, git history. `--git` reads commit bodies for `Change` and `ADR` trailers; a slug resolves
by ADR file stem, then its `adr-<slug>` id, so per-task, per-phase, squash, and moved ADRs all link. Decisions print
newest first, ties by id, and an ADR with no `closed` last. Each row carries its area, close date, and
`(replaced by adr-x)`; `--json` adds `area`, `closed`, and `replaced_by`, so a tool learns the same thing without
opening the ADR.

`docs why <path>:<line>` blames the line at HEAD and prints the commit and its body, then the `Change`, `Task`, and
`ADR` trailers it carries. Each ADR prints its path, id, summary, and `(replaced by adr-x)` when a newer ADR replaces
it. A `design` line names `<hash>:changes/<slug>/design.md` when the blamed commit or its first parent still holds the
change folder, which is true for merge and rebase runs and false after a squash. A commit with no `Change` or `ADR`
trailer prints the `docs for` matches for the path instead, under a `fallback docs for` heading. When the subject names
a pull request and `--fetch` is off, a `pr` line gives its number and says to rerun with `--fetch` to reach the task
commit.

With `--fetch`, a blame hit whose subject ends in a pull request number is followed to the task commit behind it. The
command fetches `refs/pull/<n>/head` from `--remote` (default `origin`) into `FETCH_HEAD` only, never a branch or
remote-tracking ref, and blames the same path at that head. A line matches when its text is unique within 50 lines of
the squash line, and the blamed commit must fall between the merge base and the fetched head. A match prints the task
commit's body, `Task`, ADR, and design. A missing or repeated line, a line that stays on the base, a fetch failure, and
a commit with no pull request number each print a `fetch` line with the reason and the offline answer. `--json` adds
`pr` (`number`, `hint`) when an offline answer names a pull request, and `fetch` (`pr`, `remote`, `commit`, `task`, and
`reason` on a fallback) to `path`, `line`, `commit` (`hash`, `short`, `subject`, `why`), `changes`, `tasks`, `adrs`,
`design`, and `fallback`.

`docs index` writes `docs/llms.txt`, one `<type dir>/llms.txt` for each type with `own_map` set, and, when `docs.nav` is
set, the nav file. `docs template` needs `--id`; an omitted `--title` is derived from the id.

`docs generate` runs each `docs.generated.<name>` command and replaces the body between that region's markers. With no
names it regenerates every region; naming one or more tables runs only those. It prints each changed path. `--check`
compares without writing and exits `1` when a region is out of date or a generator fails, which is the form to put in CI
and a verify check. The full `good-vibes check` reports the same drift as the `generated` rule; `check --fast` skips it
because a generator may compile code. See [generated doc regions](config.md#generated-doc-regions).

`docs names` runs each configured vocabulary's list command and checks the names in doc code spans. It treats every doc
as changed, so a stale name fails even in a doc this change did not touch. The full `check` runs the same rule and
reports `names-<name>` findings; `check --fast` skips it because a list command may compile code. See
[doc name checks](config.md#doc-name-checks).

`docs fences` runs each `[docs.fences.<lang>]` check on the fenced samples in that language, one sample on stdin. It
treats every doc as changed, so a bad sample fails even in a doc this change did not touch. The full `check` runs the
same rule and reports `fences-<lang>` findings; `check --fast` skips it because a check may compile code. See
[fence checks](config.md#fence-checks).

`docs coverage` lists every tracked code directory that no doc's `covers` entries reach. A code directory holds at least
one tracked file directly. The docs root, the change folder, hidden folders, and the `docs.coverage.ignore` globs are
skipped. It always exits `0`: a gap is advice, not a failing check. See
[the coverage report](config.md#coverage-report).

## Git hooks

<!-- good-vibes:generated commands-hooks -->
| Command | What it does |
|---|---|
| `good-vibes hooks print [manager]` | Print a hook snippet |
<!-- good-vibes:end commands-hooks -->

`hooks print` takes `lefthook`, `pre-commit`, or `husky`; with no manager it prints all three. The snippet runs
`fix --fast --stage` and then `check --fast` on commit, and the full `check` before push. `--fast` skips the generated
index, doc generator checks, and vocabulary checks, so it stays quick; structure, the `Docs:` rule, and doc lint still
run. The command only prints text and never writes a hook file or a hook manager's config. See
[git hooks](../guides/git-hooks.md).

## Exit codes

`check`, `docs lint`, `docs names`, `docs fences`, and `docs generate --check` exit `1` when they find an error.
Warnings are printed and exit `0`. Every other command exits `1` on its own failure.
