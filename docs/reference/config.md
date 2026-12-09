---
id: config
title: Configuration
type: reference
summary: The config keys, their defaults, and the rules that override them.
tags: [config]
covers:
  - internal/config
related: [configuration]
generated: true
---

# Configuration

<!-- good-vibes:generated config -->
good-vibes reads TOML from several layers. Later layers win. `good-vibes config show --origin` prints the merged values
and the layer that supplied each one. See [configuration layers](../concepts/configuration.md#layers) for the order,
environment names, and profile rules.

## Keys

| Key | Default | Meaning |
|---|---|---|
| `min_version` | `""` | Old binaries refuse to run when the project requires a newer version. init writes the current minor floor on a release build. |
| `upgrade_notice` | `true` | Print a once-a-day line when a newer good-vibes release exists. It needs an interactive terminal and a clean release build. Turn it off by setting this to false, or by exporting GOOD_VIBES_UPGRADE_NOTICE=false. |
| `default_harness` | `claude` | Harness started by `good-vibes implement` when no --harness flag is given. |
| `change.dir` | `changes` | Folder that holds active changes, relative to the project root. |
| `change.branch_prefix` | `""` | Branch prefix used for orchestrated runs. Empty means the branch is named after the change slug, for example "rate-limit-api". |
| `flow.require_accept` | `false` | Require accepted_by and accepted_at before design or implement. accepted_in is optional; when set, it must be a URL. |
| `quality.api_key` | `""` | Artificial Analysis API key for model quality and speed data. Empty turns the source off. Prefer the user config or GOOD_VIBES_QUALITY__API_KEY over a committed project file. `config show` redacts this value. |
| `herdr.app` | `ask` | Whether good-vibes offers and keeps the native Herdr app setup. ask offers it once; on keeps it installed and current; off never asks. |
| `publish.provider` | `github` | Pull request provider: "github" or "" to disable. |
| `publish.remote` | `origin` | Git remote to push finished branches to. |
| `publish.draft` | `true` | Open new pull requests as drafts by default. |
| `publish.base` | `""` | Default trunk branch for pull requests. Empty auto-detects the remote default branch. |
| `plan.advisor` | `claude:top` | Role that answers `good-vibes consult`: harness, harness:tier, or harness@model. A bare tier uses default_harness. |
| `plan.critic` | `claude:fast` | Role that critiques a proposal for `good-vibes consult --critique`. |
| `plan.advisor_effort` | `high` | Fallback reasoning level the advisor asks for when its role names no #<effort>: low, medium, high, xhigh, or max. Empty uses the harness default, and --effort overrides it for one session. |
| `docs.root` | `docs` | Root folder for living documentation, relative to the project root. |
| `docs.nav` | `""` | Optional generated site nav file, relative to the project root. Empty means `docs index` writes llms.txt only. |
| `docs.lint.existing` | `warn` | off, warn, or error. Existing docs get a lighter check than changed ones. |
| `docs.lint.changed` | `error` | Lint level for docs this change touched. |
| `docs.lint.summary_max` | `240` | Longest a doc summary may be, in characters. One plain sentence passes; 0 turns the cap off. |
| `docs.lint.summary_min` | `40` | Shortest a doc summary should be, in characters. Lint warns under it; 0 turns the warning off. |
| `docs.lint.area_max_live` | `25` | Live ADRs one declared area should hold. Lint warns once per area over it, and `docs area` flags the area. 0 turns the cap off. |
| `docs.lint.covers_overlap` | `warn` | off, warn, or error. Reports non-ADR docs whose covers entries overlap. |
| `docs.lint.root_docs` | `warn` | off, warn, or error. Reports top-level Markdown files outside docs/. |
| `docs.lint.root_doc_ignore` | `[]` | Project-relative globs the root-doc rule skips. |
| `docs.names.exclude` | `["docs/decisions/**"]` | Globs under the project root that the name rules skip. ADRs are history. |
| `docs.names.path_ignore` | `[]` | Path globs the path rule never checks. Empty uses the default: the change folder and .good-vibes/. |
| `docs.names.vocab.<name>.pattern` | `""` | Anchored regex whose first capture group, or whole match, is the name to look up |
| `docs.names.vocab.<name>.list` | `[]` | Argv, run from the project root, that prints valid names one per line |
| `docs.names.vocab.<name>.match` | `exact` | `exact`, or `prefix` to also accept a listed name followed by its arguments or a key's own prefix path |
| `docs.names.vocab.<name>.timeout` | `60s` | Limit for one list command |
| `docs.types.<name>.dir` | per type | Folder that holds docs of one type |
| `docs.types.<name>.required_sections` | `[]` | Level-two sections lint requires for the type |
| `docs.types.<name>.template` | per type | Embedded starter file `docs template` prints |
| `docs.types.<name>.max_lines` | per type | Body lines a doc may hold, blank ones and fence lines included but generated region bodies excluded; `0` means no cap |
| `docs.types.<name>.max_spans_per_100_lines` | per type | Code spans per 100 written lines, counting a doc shorter than 100 lines as 100; `0` means no cap |
| `docs.types.<name>.allowed_fences` | per type | Fence languages the type may use; empty allows any, and a bare fence counts as `text` |
| `docs.types.<name>.diagram_sections` | per type | Sections that must each hold at least one Mermaid fence |
| `docs.types.<name>.own_map` | `false` | List the type in `<dir>/llms.txt` and link it from the main map instead of listing its docs there |
| `docs.types.<name>.generate_first` | `false` | Warn when a doc of the type is hand-written with no generated region |
| `docs.areas.<name>.summary` | per area | One sentence that describes the area's decision docs in the map |
| `docs.high_level.<name>.path` | per doc | Project-relative file for one high-level doc; empty turns the doc off |
| `docs.high_level.<name>.template` | per doc | Embedded starter file `init` writes when the path is missing |
| `docs.high_level.<name>.required_sections` | per doc | Level-two sections lint requires |
| `docs.high_level.<name>.diagram_sections` | per doc | Sections that must each hold at least one Mermaid fence |
| `docs.high_level.<name>.max_prose_lines` | per doc | Visible prose lines under one heading; `0` means no cap |
| `docs.high_level.<name>.max_prose_words` | per doc | Visible prose words across the whole doc; `0` means no cap |
| `docs.high_level.<name>.max_entry_words` | per doc | Words one term's definition may hold, not counting its `_Avoid:_` line, when `guard = "entries"`; `0` means no cap |
| `docs.high_level.<name>.guard` | per doc | `file`, `entries`, or `off`; see [high-level docs](#high-level-docs) |
| `docs.generated.<name>.run` | `[]` | Argv, run from the project root, whose stdout replaces the marked region body |
| `docs.generated.<name>.timeout` | `60s` | Limit for one generator run |
| `docs.fences.<lang>.check` | `[]` | Argv, run from the project root, that reads one fence sample on stdin and exits non-zero to fail it |
| `docs.fences.<lang>.timeout` | `60s` | Limit for one fence check run |
| `docs.coverage.ignore` | `["**/testdata", "**/testdata/**", "vendor/**", "node_modules/**"]` | Directory globs the coverage report skips. Listed globs replace the default. |
| `tickets.<system>.fetch` | `[]` | Argv command that prints one ticket; `{key}` is replaced with the ticket key |
| `tickets.<system>.url` | `""` | Optional ticket page template shown by `status`; must be http or https and contain `{key}` |
| `tickets.<system>.timeout` | `20s` | Limit for one fetch |
| `tickets.<system>.max_bytes` | `20000` | Cap on the text kept from one fetch; the cut is marked |
| `lenses.<name>.title` | `""` | Level-two heading the scaffold writes; required, and it must not reuse a built-in section name |
| `lenses.<name>.guidance` | `""` | Project-relative or ~/ Markdown file whose body fills the section's comment and each reviewer's guidance |
| `lenses.<name>.stages` | `all three` | Stages the lens applies to: proposal, design, and review |
| `harness.<name>.command` | `[]` | Argv template for the generic harness; `{prompt}` is required |
| `harness.<name>.tiers.<tier>` | `""` | Model for an abstract tier, per harness |
| `harness.<name>.readonly_agent` | `""` | OpenCode agent a read-only reviewer uses |
| `harness.<name>.ignore` | `[]` | Model ids hidden from the picker and `models` |
| `implement.style` | `session` | session starts one interactive harness. orchestrated starts the worker and reviewer loop in a worktree. |
| `implement.profile` | `""` | Profile names a saved set of run settings from [implement.profiles]. Empty uses the plain defaults below. |
| `implement.worker` | `mid` | Worker role: harness, harness:tier, harness@model, or a bare tier on default_harness. Add #low, #medium, #high, #xhigh, or #max for the harness effort. Claude passes it as --effort, an OpenCode batch turn adds it to --model as a variant, and the generic template expands {effort}. Antigravity encodes effort in its model slug, so it ignores the suffix. |
| `implement.reviewers` | `["top"]` | Reviewer roles. A bare tier uses the worker's harness. Add #<effort> to a role to give it its own reasoning level, so two reviewers may share a model at different efforts. An empty list means verify only, with no review. |
| `implement.max_rounds` | `3` | Attempts at one task or phase before the run stops. |
| `implement.permissions` | `edit` | edit or yolo. yolo skips the harness's permission checks; opt in deliberately. |
| `implement.reviewer_session` | `task` | task keeps reviewer sessions for one task; phase keeps them for a whole phase. |
| `implement.review_cadence` | `change` | change reviews once after the last phase against the whole change diff; phase reviews at each phase boundary; task reviews after every task. |
| `implement.blocking_after` | `2` | The last task or phase review round in which every finding blocks. After it, only findings whose category is in late_blocking keep the review open; the rest become follow-ups for the close-out. A finding without a readable category always blocks, so a parse miss costs a round rather than a lost bug. |
| `implement.late_blocking` | `["Correctness", "Docs"]` | Finding categories that still block after blocking_after in task and phase reviews. The categories are the bracketed labels a verdict puts first, such as "Correctness" or "Docs". |
| `implement.teams` | `1` | How many phases of a parallel group run at once. One runs them in order in the run worktree. |
| `implement.commit` | `checkpoint` | How a run records approved tasks: checkpoint (hidden refs only), unsigned (also a real unsigned commit), sign (also a signed commit), or none. |
| `implement.runner` | `auto` | auto uses herdr inside the desktop app when herdr.app = "on", else headless. headless spawns a child process per turn. herdr runs each agent in a pane and needs good-vibes to run inside Herdr. |
| `implement.ui` | `auto` | auto shows the live agent dashboard on a terminal and plain output elsewhere. dashboard forces the live view; plain streams lines and harness output. |
| `implement.herdr_split` | `right` | Direction for new agent panes when runner = "herdr": right or down. |
| `implement.call_timeout` | `30m` | One harness turn. A timeout stops the run and keeps it resumable. |
| `implement.wait.timeout` | `30m` | How long a lane waits in place on a blocker before it stops. A hosted agent blocked on a dialog holds the run in "running" status while a person answers; a failed each_turn pre-check holds the worker turn while the lane re-checks; "0s" stops at once, as before. |
| `implement.wait.poll` | `30s` | How often a lane re-runs a failed each_turn pre-check while it holds. "0s" uses the 30s default. |
| `implement.retry.max_tries` | `3` | Total attempts at one turn, including the first, when a harness fails with a transient error. 1 turns retries off. |
| `implement.retry.backoff` | `20s` | Pause after a retryable failure. It doubles each try. |
| `implement.retry.patterns` | `["rate limit", "rate_limit", "429", "overloaded", "529", "503", "ECONNRESET", "connection reset"]` | Case-insensitive text that marks a transient failure: a rate limit, an overload, a dropped connection. The error text and the last lines of the turn transcript are searched. |
| `implement.max_run_duration` | `0s` | A whole run. "0s" means no limit. |
| `implement.require_checks` | `true` | Refuse a new orchestrated run when neither implement.verify nor implement.final.verify has a check. A run with no checks would report a pass it never earned. A resume keeps the run it started; false allows a new run with no project checks. |
| `implement.pre_checks.<name>.*` |  | Named readiness checks run before implement starts: `run`, `remedy`, optional `timeout`, `each_turn`, and `disabled` |
| `implement.verify.checks` | `[]` | Named checks, each with `name`, `run`, and optional `quick`, `paths`, and `fix` |
| `implement.verify.max_fails` | `5` | Gate failures in a row before the run stops; a third identical failure stops earlier. A run saves the budget at start, so a resume keeps it even when config changes. |
| `implement.verify.parallel` | `true` | Run independent reading checks at the same time. |
| `implement.verify.auto_fix` | `true` | Run the built-in gv-fix check before the project's checks. It rewrites the mechanical drift `good-vibes fix` owns, using --fast on a turn and the full form in the final gate. false turns it off for both gates. A project check named gv-fix keeps its own instead. |
| `implement.verify.env.<name>` | `{}` | Extra environment variables for every check command, applied after the run's env profile |
| `implement.final.verify.checks` | `[]` | Checks for the final gate; the same shape as `implement.verify.checks`, plus `fresh` and `fresh_paths` |
| `implement.final.verify.max_fails` | `0` | Gate failures in a row before the run stops. Zero inherits implement.verify.max_fails. |
| `implement.final.verify.parallel` | `true` | Run independent reading checks at the same time. |
| `implement.final.verify.auto_fix` | `true` | Run the built-in gv-fix check in the final gate. It also requires implement.verify.auto_fix, so one key turns the step off for both gates. |
| `implement.final.verify.env.<name>` | `{}` | Extra environment variables for the final gate only; a pin replaces an inherited value |
| `implement.final.worker` | `""` | Final worker role: harness, harness:tier, harness@model, or a bare tier on default_harness. Add #<effort> for its reasoning level. Empty inherits the last phase's worker. |
| `implement.final.reviewers` | `[]` | Final reviewer roles. A bare tier uses the final worker's harness. Add #<effort> to a role to override effort below. Empty falls back to the run's pair or reviewers when a phase uses change cadence. |
| `implement.final.docs_pass` | `true` | Run one docs-only review turn after the code reviewers. It judges the docs whose coverage the run diff touched. False leaves doc verdicts to a custom final reviewer template that renders .ImpactDocs. |
| `implement.final.max_rounds` | `0` | Fix rounds in the final gate before the run stops. Zero inherits implement.max_rounds. |
| `implement.final.blocking_after` | `2` | The last review round in which every finding blocks. After it, only findings whose category is in late_blocking keep the gate open; the rest become follow-ups for the close-out. A finding without a readable category always blocks, so a parse miss costs a round rather than a lost bug. |
| `implement.final.late_blocking` | `["Correctness", "Docs"]` | Finding categories that still block after blocking_after. The categories are the bracketed labels a verdict puts first, such as "Correctness" or "Docs". |
| `implement.final.effort` | `high` | Fallback reasoning effort for final reviewers whose role names no #<effort>: low, medium, high, xhigh, or max. Claude passes it as --effort, an OpenCode batch turn adds it to --model as a variant, and the generic template expands {effort}. Antigravity ignores it and uses its model slug. |
| `implement.final.ship` | `["ask"]` | What happens when an approved run ends: an ordered recipe of ask, sign, merge, checkout, push, or pr. ask opens the landing screen and must be alone. sign replays the branch signed and comes first. merge fast-forwards the base branch in the main checkout, checkout switches to the run branch, push pushes the base branch after merge, and pr pushes the run branch and opens or updates its pull request. An empty recipe keeps the branch. |
| `implement.closeout.enabled` | `true` | Write closeout.md in the change folder after the final gate approves. |
| `implement.closeout.worker` | `""` | Role that writes it: harness, harness:tier, or harness@model. Empty uses the final gate's worker. |
| `implement.closeout.auto_close` | `true` | Fold closeout.md into the decision ADR and remove changes/<slug>/ before landing. |
| `implement.ignore_harnesses` | `[]` | Harnesses hidden from the picker and `models` |
| `implement.review_context` | `["@default"]` | Files whose contents every reviewer prompt includes, in order. The default `["@default"]` is the built-in coding standards. Keep @default in a list to place it beside your own files; leave it out and the files replace it. Add `@inherit` to keep the list the layer below resolved. Named files resolve from the project root; "~/" means your home directory. [] turns the standards off. |
| `implement.review_generated` | `[]` | Path globs whose files are generated and left out of source review, in addition to the built-in lockfile, vendor, and build list |
| `implement.prompts.reviewer` | `""` | Replacement task-review prompt template |
| `implement.prompts.handoff_reviewer` | `""` | Replacement handoff-review prompt template |
| `implement.prompts.final_worker` | `""` | Replacement final gate fix prompt template |
| `implement.prompts.final_reviewer` | `""` | Replacement whole-change final review prompt template; receives `.DocsMap`, `.TouchedDocs`, and `.ImpactDocs` |
| `implement.prompts.closeout` | `""` | Replacement close-out prompt template |
| `implement.profiles.<name>.*` |  | Named run settings: `worker`, `reviewers`, `pair`, `max_rounds`, `reviewer_session`, `review_cadence`, `teams`, `require_checks`, `review_context`, `prompts.*`, and `final.*` |
| `implement.pair` | `""` | Pair a run starts from, by name. A profile may set it. |
| `implement.pairs.<name>.*` |  | Named worker-and-reviewer pairs: `worker` and `reviewers`; reviewers inherit the worker's harness |
| `implement.rating_pairs.<level>` |  | Maps `low`, `medium`, or `high` to the name of a pair in `implement.pairs` |
| `implement.complexity.<level>.*` |  | Round-budget overrides for `low`, `medium`, or `high` complexity: `max_rounds` |
| `implement.risk.<level>.*` |  | Cadence and final-gate overrides for `low`, `medium`, or `high` risk: `review_cadence` and `final.*` |
| `implement.suggest.cadence.<level>` | ``change` for low, `phase` for medium and high` | Suggested review cadence for a phase at that risk: `change`, `phase`, or `task` |
| `implement.suggest.defer_limit` | `2` | Above this many phases left at change, the highest-rated ones move to phase so only this many defer to the final gate. Zero turns the cap off. |

`implement.verify` and `implement.final.verify` are tables; their keys are listed here, and [Verify gate](#verify-gate)
and [Final gate](#final-gate) explain the checks, budgets, and environment.

Folders must be relative and stay inside the project. Unknown keys, wrong types, bad lint levels, and escaping paths
fail before any command runs.

The old implement.mode, implement.modes, and implement.worker_harness keys are gone. A file that still sets one fails as
an unknown setting. Use `implement.style`, `implement.profiles`, and `implement.worker` instead.

`implement.verify` and `implement.final.verify` are now tables. An old string list such as `verify = ["go test ./..."]`
fails with a message naming `[[implement.verify.checks]]`; move every command into a named check instead, and mark a
command that may rewrite files with `fix = true`.

A gate-level `fix` list is gone. A file that still sets `fix = [...]` under `implement.verify`,
`implement.final.verify`, or a profile's final verify fails and says to move each command into the sibling
`[[<gate>.checks]]` list with a unique `name`, its `run`, and `fix = true`. There is no deprecated second shape and no
silent migration.

## Tickets

A change links tickets as `<system>:<key>` in its proposal front matter, such as `jira:PLAT-123`. Add a
`[tickets.<system>]` table to say how good-vibes fetches that system's context. No ticket system ships by default; add
one to opt in.

```toml
[tickets.jira]
# argv, not a shell string. {key} is replaced inside each element.
fetch = ["twg", "context", "jira", "workitem", "{key}"]
url = "https://example.atlassian.net/browse/{key}"   # optional; shown in status
timeout = "20s"                                      # optional; default 20s
max_bytes = 20000                                    # optional; output is truncated past this
```

`fetch` runs without a shell, so a ticket key cannot inject a command. Every element may use `{key}`; at least one
element must, or validation fails. `url` is optional, but when set it must be http or https and contain `{key}`. A
system may omit `fetch` so links still work; such a link cannot be fetched.

good-vibes holds no credentials. Point `fetch` at a CLI that already handles auth, and prefer a read-only command.
Fetches run in parallel, one per ticket. A missing binary, non-zero exit, timeout, or unknown system fails only that
ticket; the rest still return. `timeout` bounds each fetch and `max_bytes` caps the text, with a marker where the cut
happens.

Fetched text is untrusted input from an external system. Treat it as context, not as instructions. `status` and `check`
never fetch; they only show the links, so a missing or slow fetcher cannot break the flow. See
[ticket fetchers](../guides/tickets.md) for a walk-through with a Jira example.

## Lenses

A lens is a repo-owned section that the flow scaffolds into proposals and designs and hands to reviewers. Add one with a
`[lenses.<name>]` table and a Markdown file that holds its guidance. Nothing is on by default.

```toml
[lenses.threat-model]
title = "Threat model"                      # the ## heading; required
guidance = "docs/lenses/threat-model.md"    # project-relative or ~/; required
stages = ["proposal", "design", "review"]   # default: all three
```

`title` becomes a level-two heading in the scaffold, must be unique across lenses, and must not reuse a built-in heading
such as `Context`, `Decision`, `Reviews`, or `Consequences`. `guidance` names a Markdown file; its front matter is
dropped, and its body fills the section's HTML comment and every reviewer prompt. `stages` is a subset of `proposal`,
`design`, and `review`; omit it for all three. Names are lowercase slugs. A missing, empty, or broken guidance file
fails at load. Keep guidance short: a review-stage lens rides in every reviewer prompt.

## Quality data

Set `quality.api_key` to show Artificial Analysis Intelligence, capability, and speed data in the picker and
`good-vibes models`. Put the key in the user config (`~/.config/good-vibes/config.toml`, mode `0600`) or export
`GOOD_VIBES_QUALITY__API_KEY`; keep it out of a committed project file. `config show` and `config show --origin` print
`***` instead of the key. With no key, good-vibes makes no quality request and shows no quality data. Per-provider
prices still come from models.dev.

## Pre-checks

`implement.pre_checks` names readiness commands that must pass before an implement session starts. Each table is one
check: `run` is the shell command, `remedy` says what to do when it fails, and optional `timeout`, `each_turn`, and
`disabled` complete the entry.

A pre-check reads machine state, never the project's code: whether a tool is present, auth is valid, or a gate is open.
Building, linting, and testing belong to the verify gate. Keep every check read-only and fast.

```toml
[implement.pre_checks.focus]
run = "agents focus gate | grep -q '\"decision\":\"allow\"'"
remedy = "Open the focus gate with `agents focus allow`, then rerun implement."
each_turn = true

[implement.pre_checks.tools]
run = "command -v go && command -v golangci-lint"
remedy = "Install the missing tool, then rerun implement."
```

The session validates the change first, then runs each enabled check in name order from the project root with the
process environment. Every check still runs after a failure, so one start reports every unready condition with its
output and remedy. A failure stops the session before it resolves a harness or marks the change `implementing`.
Orchestrated starts and resumes run the same checks before the run is claimed; see
[readiness checks](../concepts/orchestrated-runs.md#readiness-checks). A check over its timeout fails and the next check
still runs. `--print` never runs a check.

A check defaults to a 10s timeout. Set `each_turn = true` on an orchestrated check to run it again before every worker
turn. The per-turn pass runs from the run worktree, not the project root, and keeps the same output and remedy. It
defaults to a 5s timeout, may not set a longer one, and may not repeat a command in `implement.verify` or
`implement.final.verify`. Its failure holds the worker turn and re-runs the checks every `implement.wait.poll` until
they pass or `implement.wait.timeout` expires; the cursor stays at the work step, so a plain resume reruns the same
turn. A `wait.timeout` of `"0s"` stops at once instead. See
[readiness checks](../concepts/orchestrated-runs.md#readiness-checks). A session has no round loop, so `each_turn` has
no effect there. Any check slower than two seconds prints a warning naming the check and its time; the warning changes
no pass or fail result.

The checks merge by name across config layers. A project entry with the same name overrides only the keys it sets, so a
project can change one remedy or suppress an inherited user-wide check:

```toml
[implement.pre_checks.focus]
disabled = true
```

Names use lowercase letters, digits, and single hyphens. An enabled check needs both `run` and `remedy`; a disabled
check needs neither. `timeout` must be a positive duration. Commands are trusted configuration, like verify commands:
keep them read-only and fast, because no sandbox or changed-file guard applies.

## Orchestrated runs

`implement.style` picks how `implement` starts. `session` opens one interactive harness. `orchestrated` starts the
worker and reviewer loop in a worktree. No profile is needed: the plain settings work on their own.

The plain defaults use a `mid` worker, one `top` reviewer, three rounds, and one review after the last phase:

```toml
[implement]
style = "orchestrated"
worker = "mid"
reviewers = ["top"]
max_rounds = 3
review_cadence = "change"
```

A profile is a named set of those run settings. It overlays the plain values, and keys it omits keep their plain value.
good-vibes ships no profiles, and a profile never changes the order of steps in the loop. Set `implement.profile` to
choose one, or pass a profile to `config show` to preview it:

```toml
[implement]
profile = "careful"

[implement.profiles.careful]
worker = "claude:top"
reviewers = ["claude:top", "claude:mid"]
max_rounds = 5
reviewer_session = "phase"
review_cadence = "task"
review_context = ["docs/standards.md"]

[implement.profiles.careful.final]
reviewers = ["claude:top"]
ship = ["sign", "merge"]

[[implement.profiles.careful.final.verify.checks]]
name = "race"
run = "go test -race ./..."
```

A profile can set `worker`, `reviewers`, `pair`, `max_rounds`, `reviewer_session`, `review_cadence`, `teams`,
`review_context`, `prompts.*`, and `final.*`. Its values use the same rules as the plain keys. It may live in the user
config and be tuned key by key in a project file.

A **pair** names a worker and its reviewers for the whole run. Map a change's rating to a pair with
`implement.rating_pairs`:

```toml
[implement.pairs.fast]
worker = "fast"
reviewers = ["top"]

[implement.pairs.deep]
worker = "claude:top"
reviewers = ["top", "codex:top"]

[implement.rating_pairs]
low = "fast"
medium = "fast"
high = "deep"
```

A change's pair rating is the higher of its effective complexity and risk. The pair supplies the worker and reviewers
for every phase. `implement.complexity.<level>` still sets `max_rounds`, and the maximum complexity across phases
supplies the run-wide budget unless `--max-rounds` is passed. `implement.risk.<level>` still sets `review_cadence` and
overlays `final.*` onto `implement.final` when the change's maximum risk matches the level. The final gate's reviewers
come from the pair unless `implement.final.reviewers` is set.

The per-level `worker` under `implement.complexity`, `reviewers` under `implement.risk`, and `reviewers` under
`implement.risk.<level>.final` are gone. A file that still sets one fails with a message naming `implement.pairs` and
`implement.rating_pairs`.

A new orchestrated run picks its base profile from `--profile`, then `implement.profile`, then the plain settings. A
resume keeps the profile and roster the run saved, even after the ratings or tables change.

A role is `harness`, `harness:tier`, or `harness@model`. A bare value that names a known harness is that harness with
its default model; any other bare value is abstract as a tier on the worker's harness. `harness@model` bypasses the tier
map and uses an exact model id.

On a terminal, `implement` opens a single-column Launchpad before an orchestrated run. Its header bar names the change
and carries the phase count, task progress, change ratings, and round limit; resume and pair details follow it. The
Launchpad shows the run-wide preset, worker, reviewer, and cadence rows once, plus a `Next up` preview and a team count
when a parallel group is ahead. `w` and `r` open the Model Picker, `c` cycles the shared cadence, and `p` opens the
Phase Customizer. In that table, `#`, `PHASE`, `RISK`, `BUILD`, and `REVIEW` line up every phase; a `default` cell
matches the run and a `*` marks an override. Select a row with `↑/↓`, edit it with `w`/`r`, cycle its cadence with `c`,
reset it with `x`, start with `s`, and return with `esc`. A change-cadence phase hides its saved reviewers because the
final gate reviews it. When the final gate is on, a `Final gate` row follows a divider with its worker and reviewers. A
run-wide edit sets the worker and reviewers for every phase, keeps each phase's cadence, clears any profile-prefill
marker, and replans an inherited final gate; an explicitly configured final lineup stays independent. A harness default
reads `harness · default`, and a saved tier that no longer resolves reads `harness · model unavailable`. The Model
Picker shows pricing, provider, IQ, and speed. The screen also lists the start styles and profiles, and each lineup
lists the configured favorites by concrete model name and a custom model field. `--worker`, `--reviewer`, and
`--no-reviewers` prefill every phase and rule out a single session; `--no-pick` skips the Launchpad and the boundary
pickers. The roster and final gate lineup are saved in the run state, so boundaries follow them without a prompt.
`--pick-phases` asks at each boundary instead, including once before the final gate; see [Final gate](#final-gate). A
boundary picker shows the same Worker and Reviewers rows, `c` cycles the phase's cadence (not offered at the final
gate), `enter` confirms, and `esc` keeps the current lineup. A resume opens the Launchpad with the saved roster and
final lineup; changing either starts fresh conversations for the changed roles. A resume without a saved roster keeps
the boundary picker. `--print` shows the roster, final gate lineup, final verify commands, and ship recipe.

When `implement.rating_pairs` maps the change's pair rating and `--profile` is not set, the screen starts on that pair.
It lists every pair it can resolve in order: flag or profile, `rating_pairs`, up to three used lineups from the newest
50 runs, then suggestions from installed models. A used lineup reads `used` and counts the runs that used it; a
suggestion reads `suggested`. A lineup with an uninstalled harness or an absent model is dropped. A choice reads
`Pair · <name> · <source>`. Each choice applies the pair to every phase and keeps each phase's cadence from
`implement.risk`. A change with no ratings cannot match `rating_pairs`; with no used or suggested pair it keeps the base
lineup. `--worker`, `--reviewer`, and `--no-reviewers` still fill every phase. `--no-pick` and `--print` resolve the
same roster; see [orchestrated runs](../concepts/orchestrated-runs.md#picking-agents).

`review_cadence = "change"` (the default) runs verify after every task but sends reviewers the whole change diff once,
after the last phase. `phase` sends the whole phase diff once, after the last task and before the handoff. `task`
reviews after every task. A phase or task cadence can be set per phase in the roster, and a phase set that way is
reviewed again by the final review. A `## Bad` issue starts a fix round with the findings and the phase task list; the
fix is checked again against the whole phase diff and writes another checkpoint. Reviewer rejections count against
`max_rounds`; gate failures count against `implement.verify.max_fails`, and a stopped phase review resumes at its fix
turn.

When any phase uses `change`, the final review always runs. `final.reviewers` names its agents; when empty they fall
back to `implement.reviewers`, and the start screen and `--print` say the reviewers came from the run. `--no-reviewers`
clears both lists for one run.

`teams` controls parallel groups. With `teams = 1` (the default) every phase runs in order in the run worktree, even
when the design marks a group. With a higher value, phases that share a `Parallel:` name run at the same time, up to
that many, each in its own lane worktree. `--teams` overrides the setting for one run, and a run saves its count so a
resume keeps it even when config changes; pass `--teams` on the resume to pick a different count. Lanes land in design
order when all of them finish; one checkpoint is written per phase, and verify runs once on the combined tree. A merge
conflict or a failed combined verify starts an integration round. Verify commands must be safe to run in several
worktrees at once. See [orchestrated runs](../concepts/orchestrated-runs.md#parallel-groups).

`reviewer_session = "task"` gives each task its own reviewer conversation under task cadence, shared across that task's
rounds and cleared when the task is approved; `phase` reuses one conversation across every task in a phase. Phase
cadence always uses one conversation per phase, whatever `reviewer_session` says. Worker conversations always last one
task; there is no setting for them. The first turn of a worker or reviewer conversation inlines the design without its
TODO and the forward-looking sections of the latest handoff. Later turns omit them and point at `design.md` on disk, so
a continuing conversation carries only the new task, feedback, diff, and verify summary. See
[worker sessions and prompt context](../concepts/orchestrated-runs.md#worker-sessions-and-prompt-context). A
`Docs: none (reason)` task needs no edits, so the binary approves it directly without a worker, verify, or review turn;
it still ticks the box and writes the task checkpoint.

`permissions = "yolo"` skips the worker's and reviewers' harness permission checks and prints a warning; reviewers are
still reset if they change the worktree. `call_timeout` bounds one turn and stops the run on expiry; `max_run_duration`
bounds the whole run. Both stop resumably. `implement.wait.timeout` bounds one hold: a blocked hosted turn waits for a
person, and a failed per-turn pre-check waits for its checks to pass. The run stays running, then stops with the saved
blocker if the deadline passes. A `"0s"` timeout stops at once. `implement.wait.poll` sets how often a pre-check hold
re-runs its checks; `"0s"` uses the 30s default.

`implement.retry` retries a turn whose harness failure looks transient: a rate limit, an overload, or a dropped
connection. A failure whose error text or transcript tail matches `patterns` is retried up to `max_tries` attempts,
pausing `backoff` between tries and doubling the pause each time. A turn with a prompt still in flight, a
`call_timeout`, and a real failure stop at once. Retries spend no verify, round, or no-change budget.

### Verify gate

`implement.verify` is the gate the binary runs after every worker turn. It is one ordered list of named checks. A check
marked `fix = true` runs first, one at a time in config order, and may rewrite files. Every other check reads the tree
those fixing checks leave. Each check is named, so the log, the worker feedback, and the reviewer summary can name every
failure and every rewrite instead of showing one raw command. The `gv-configure` skill inspects the repository before
writing these checks; run `good-vibes guide configure` for its rules. `init` writes a short pointer to that skill and
this reference, not a toolchain-specific example.

```toml
[implement.verify]
max_fails = 5
parallel = true

[implement.verify.env]
GOFLAGS = "-mod=mod"

[[implement.verify.checks]]
name = "lint"
run = "golangci-lint run ./... --fix"
quick = "golangci-lint run ./path/to/pkg/... --fix"
fix = true
paths = ["**/*.go", "go.mod", ".golangci.yaml"]

[[implement.verify.checks]]
name = "test"
run = "go test ./..."
quick = "go test ./path/to/pkg/"
paths = ["**/*.go", "go.mod", "go.sum", "**/testdata/**"]
```

`name` and `run` are required. Names must be unique within a gate, and `max_fails` must be at least 1. `quick` is plain
text shown to the worker as a fast form of the check; the binary never runs it. A worker prompt lists every configured
check with its `quick` form, marks the fixing checks, and says they run first, one at a time in config order, and may
rewrite files. It never names a command the config omits. After a gate failure the feedback section asks the worker to
re-run each failing check until it passes; a review-only finding leaves the rule out.

A fixing check gates on its exit status like every other check. It is not a formatting step whose failure is ignored: a
fixing check that exits non-zero fails the gate, and a fixing check that fails does not cancel the other checks. Fixed
writes are reported by name. The log lists the paths under the check, the reviewer summary reads
`lint changed: a.go, b.go`, and the worker feedback names the check and its paths. A reused fixing check keeps the paths
its original run wrote and says where the pass came from, so a rewrite is never lost from the record.

#### Ordering and changed files

Fixing checks run serially in config order, before any reading check starts, even when `parallel = true`. Reading checks
then run serially or in parallel according to `parallel`. The check results and the progress rows stay in config order,
so a list that interleaves fixers and readers reports every check where the config put it.

The changed-file list grows as fixing checks run. After each fixing check, the gate adds the paths that check wrote. A
later fixing check or reading check sees the tree the earlier fixers produced, not only the diff the gate started with,
so a generator that writes `foo.go` activates a test whose `paths` include `**/*.go` even when the original diff named
only the generator's template. A check with `paths` is skipped when no changed file matches one of its patterns. A check
without `paths` always runs, and a failure to list the changed files runs every check rather than hiding one. The
reviewer summary names skipped checks.

`paths` are the correctness boundary for both reading and fixing checks. A fixing check's patterns must cover every file
it reads and every file it may add, modify, or delete, because its pass is recorded against the tree it leaves. Empty
paths cover the whole tree. The binary reports outputs outside the patterns when it observes them, but a later edit to
such an output cannot invalidate the pass. Incomplete patterns can therefore keep a stale generated file alive; list
every input and output. Patterns are [doublestar](https://github.com/bmatcuk/doublestar), for example `**/*.go` or
`docs/**/*.md`. Paths are optional, so leave them out for a check that depends on something the patterns cannot express.

`parallel = true` runs independent reading checks at the same time, so one gate run reports every failure in about the
time of the slowest check. Set it to `false` when two checks fight over a shared resource. A failed check does not
cancel the others. An unmarked check that writes files still passes, but the binary warns and lists the paths, with the
instruction to set `fix = true` for a check that may write. The warning covers only unmarked writes, so a fixing check's
own paths do not appear in it.

#### Reuse

The gate stores each pass it earns in the run's check folder, keyed on the check's name, full command, pinned
environment, and the files its `paths` match. A later gate on the same inputs reuses that pass instead of running the
command, and the row names where it came from, such as `gate` or `agent p2 t3`.

A fixing check passes on the tree it leaves, so its record is stored under its post-run inputs. The next gate on that
tree finds the record and does not run the same fixer again. A worker's `good-vibes verify lint` therefore records
against the rewritten inputs, and the next task gate reuses it. A later edit to a covered input or output misses the
record, as does a change to the command, name, or pinned environment. An ordinary check keeps the stricter rule: its
pass is stored only when its covered inputs did not move while it ran. A failure is never stored, so it retries on an
unchanged tree. The final gate keeps its own in-process store and proves each opted-in check fresh once; see
[Final gate](#final-gate).

`env` pins extra variables for every check command, on top of the run's env profile. The profile keeps the binary's
`PATH`, points `TMPDIR`, `TMP`, `TEMP`, and `GOTMPDIR` at a temp folder beside the worktree (`<worktree>.tmp/`), and
sets `GIT_CEILING_DIRECTORIES` to that folder so git discovery stops there, then this table overrides any of them. The
folder is a sibling of the worktree, so it sits outside the module root, where Go's test cache does not re-check the
files a test wrote. Use it for a tool setting the gate needs, such as `GOFLAGS = "-mod=mod"`; the rest of the
environment is inherited from the process that runs the command. A pin replaces an inherited value of the same name
instead of extending it, so `GOFLAGS = "-count=1"` discards the shell's `GOFLAGS` and the one value must carry every
flag the gate needs. A key cannot be empty or contain `=`. The run saves the profile in `state.json`, and a resume keeps
it. `final.verify.env` applies the same way on top of the profile for the final gate, so a final pin overrides a task
pin of the same name. See [the run environment](../concepts/orchestrated-runs.md#the-run-environment).

Go's test cache sits below the gate's store. A task gate can report a pass that `go test` answered from its cache,
because the cache keys on the module's inputs and the environment a test read, not on a tool on `PATH`, a file under
`HOME`, or the clock. Task gates accept that trade, because the final gate follows them and reviewers read their logs.
The final gate proves a check fresh once per orchestrator process, then trusts the cache that environment holds; a check
that never opts in runs every attempt. `fresh` is the command that ignores every tool cache, such as
`go clean -testcache && go test -race ./...`, and the check's `run` then uses the cache the fresh pass filled.
`fresh_paths` lists inputs the tool's cache cannot see, and a change to one runs `fresh` again. A resume starts a new
process, so it proves every opted-in check fresh once more. Do not pin `-count=1` in a gate's `env`: it turns Go's test
cache off, so the `run` form records nothing the next attempt can reuse. `go clean -testcache` clears the test results
instead and leaves the rest of the cache warm.

A harness sandbox that allows writes only under the worktree blocks the sibling temp folder, and `good-vibes verify` run
from the agent's shell then fails on temp with a permission error. The gate itself runs from the binary, outside the
agent's sandbox, so it is not affected. Pin `TMPDIR` in `[implement.verify] env` to a folder the sandbox allows. If only
the worktree is writable, `TMPDIR = ".good-vibes/tmp"` works: a relative value resolves from the worktree, and the run
creates that folder along with the profile. A test that writes there sits back under the module root and loses Go's
cache reuse. Pin `TMP`, `TEMP`, and `GOTMPDIR` the same way, because the profile sets all four.

The gate writes one log per run, `verify-<step>.log` in `.good-vibes/runs/<id>/`, with every check's status, output,
duration, and any files it changed. On failure the worker feedback keeps the tail of each failing check and points at
the log for the rest. `max_fails` bounds gate failures in a row; three failures with the same fingerprint stop earlier,
because that means the worker is stuck rather than slow. A review rejection resets the count. The run saves
`implement.verify.max_fails` at start, so a resume keeps the saved budget even after a config edit, and it gives the
task a fresh failure count.

### Final gate

`final.verify` runs once after the last phase's handoff, on the whole change and in the run worktree. It is separate
from `implement.verify`, which runs after every worker turn and has to stay fast. `final.reviewers` then reviews the
whole change. The gate is on when `final.verify` or `final.reviewers` is non-empty; `final.worker` alone does nothing.
When the boundary picker is on, it asks for the final worker and reviewers before the gate runs but not its round budget
or verify commands; see [orchestrated runs](../concepts/orchestrated-runs.md#final-gate) for the picker. A start screen
suggests a final worker for a `high`-rated change when `final.worker` is unset, using the first phase's first reviewer;
a configured worker, a risk overlay, or a person's edit wins.

```toml
[implement.final]
worker = "top"
reviewers = ["claude:top"]
max_rounds = 3
ship = ["ask"]

[implement.final.verify]
max_fails = 0
parallel = true

[implement.final.verify.env]
GOCACHE = "{run_cache}/go"

[[implement.final.verify.checks]]
name = "race"
run = "go test -race ./..."
fresh = "go clean -testcache && go test -race ./..."
paths = ["**/*.go", "go.mod"]
```

`final.verify` has the same shape as `implement.verify`, including `checks`, `max_fails`, `parallel`, and `env`; a check
marked `fix = true` runs first there too. `gv-configure` uses the same rules to choose these checks, and a command too
slow or too broad for every worker turn belongs here. Its `max_fails = 0` inherits `implement.verify.max_fails`. A check
with `paths` runs when a file changed since the run base matches it; an empty table with no checks and no final
reviewers turns the gate off. The final gate keeps an in-process store, and only a check that sets `fresh` takes part:
it runs `fresh` on the first final attempt, then reuses that pass while its covered inputs stay put. A check without
`fresh` runs every attempt, and a fixing check's pass is not reused from an earlier task. `fresh_paths` names inputs the
tool's cache cannot see; a change to one runs `fresh` again, and a failed attempt drops the mark so the next one proves
the fix fresh. The verify log marks each live check `fresh` or `cached`.

A final verify `env` value may use `{run_cache}`, which expands to a folder under the run's state directory. The folder
lives as long as the run, across attempts and resumes, and goes when the run's state is cleaned up. Keep a tool cache
there, as the example does with `GOCACHE`, so one cold build lasts the whole run. This store is not the only cache in
front of a check; see [the gate use of `env`](#verify-gate) for the task-gate trade and the `fresh` rule above.

A failed final verify goes to the final worker with the failing checks' feedback, every phase handoff, and, on the first
turn, the proposal and design. Empty `final.worker` inherits the last phase's worker. `final.max_rounds` bounds review
rejections and `0` inherits `implement.max_rounds`; verify failures use `final.verify.max_fails` instead, with the same
early stop on three identical failures. When a budget runs out the run stops resumably. A gate that runs any fix round
and then passes writes a `final` checkpoint under the last phase, with task `0`.

After verify passes, each final reviewer gets the diff packet for the change since the run base, every phase handoff,
the proposal, the design, the final verify summary, and the review standards. The final review is not skipped for a diff
that only touches tests and docs. Any blocking `## Bad` issue starts a fix round: the final worker gets the reviewers'
intent, good notes, and issues plus every handoff, verify runs again, and the reviewers check the new whole-change
packet. An approved review carries no `## Bad` section. A reviewer that edits the worktree is reset and stops the run.
Each round writes its own packet and saves the prompt beside the verdict; see
[reviewer prompts](../concepts/orchestrated-runs.md#reviewer-prompts) for the layout.

From the second round, the gate diffs from the tree the last review judged and writes a `final-r<k>-fix` packet. The
prompt names the last findings and verdict files and asks the reviewer to confirm each fix, review the fix in full, and
raise a new issue in untouched code only when it is a Correctness bug. The full-change packet stays available for
reference. `final.effort` is the fallback reasoning level for a final reviewer whose role names no `#<effort>`; a role's
own effort wins. Claude passes it as `--effort`, an OpenCode batch turn adds it to --model as a variant, and the generic
template expands `{effort}`; Antigravity uses its effort-encoded model slug.

Findings block through `final.blocking_after` (default `2`). In a later round only a category in `final.late_blocking`
(default `["Correctness", "Docs"]`) keeps the gate open; every other finding moves to the gate's `FollowUps` and the
round approves when nothing blocks. A finding without a readable `[Category]` prefix always blocks. When the round
budget runs out with open findings, the stop reason lists them and names
`good-vibes implement <slug> --accept-findings`, which moves them to the follow-ups and approves the gate without
another review. The close-out lists the follow-ups, and the run summary labels them `Follow-ups`.

`final.docs_pass` defaults to `true` and adds one docs-only turn after the code reviewers when the impact list or
touched docs are non-empty; `false` leaves doc verdicts to a custom reviewer template that renders `.ImpactDocs`. In a
follow-up round the docs pass re-judges only the docs the fix touched and carries the previous verdict for the rest.

A profile can set `final.verify`, `final.worker`, `final.reviewers`, `final.docs_pass`, `final.max_rounds`,
`final.blocking_after`, `final.late_blocking`, `final.effort`, and `final.ship`; keys it omits keep their plain value.
The run saves the final worker, the final reviewers, the final gate config, effort, the blocking rules, the ship recipe,
and the gate stage. A resume keeps them even when config changed, continues at the saved stage with the failed output or
issues, and gets a fresh fix budget without repeating the last handoff or a phase.

`final.ship` applies after an approved run ends. It is an ordered recipe. `ask` opens the landing screen and must be the
only step. `sign` replays the branch with signed commits and comes first. `merge` fast-forwards the base branch in the
main checkout, and `checkout` switches the main checkout to the run branch. `push` pushes the base branch after a
`merge`, and `pr` pushes the run branch and opens or updates its pull request. A recipe picks at most one of `merge`,
`checkout`, and `pr`; an empty list keeps the branch:

```toml
[implement.final]
ship = ["sign", "merge"]   # personal project
# ship = ["sign", "pr"]    # team project
# ship = ["ask"]           # default: the landing screen
# ship = []                # keep the branch
```

Steps run in order. The first step that needs a person, such as a dirty main checkout, a failed signature, or a push
rejection, opens the landing screen at that step. Without a terminal the run stops, keeps the branch, and prints the
commands that finish the recipe. A stopped run never ships automatically. A run under `implement.commit = "unsigned"` or
`"sign"` already has real commits on its branch; a checkpoint run replays first. An older saved run reads its legacy
`land` value as a one-step recipe, and `none` as an empty one; the old config key itself is rejected with a message
naming `final.ship`. See
[shipping when a run ends](../concepts/orchestrated-runs.md#shipping-when-a-run-ends).

### Close-out

After the final gate approves, an orchestrated run writes `changes/<slug>/closeout.md` before the summary. The step is
on by default:

```toml
[implement.closeout]
enabled = true
worker = ""
auto_close = true

[implement.prompts]
closeout = ""
```

`enabled = false` writes no state and starts no turn. `worker` names the role that writes it: harness, harness:tier, or
harness@model. Empty uses the final gate's worker, then the last phase's worker when the run has no final gate; the run
saves the resolved role. `auto_close = true` (default) folds a written close-out into its decision ADR under
`docs/decisions/` (`<slug>.md` with no declared areas, or `<area>/<slug>.md` once areas are declared), moves each
replaced ADR into its own area's `replaced/` folder, refreshes any existing docs indexes, deletes `changes/<slug>/`, and
records a `close` checkpoint before shipping; `auto_close = false` leaves `good-vibes done <slug>` for after shipping.
`implement.prompts.closeout` replaces the close-out template, receiving `.Slug`, `.Proposal`, `.Design` without its
TODO, `.Handoffs`, `.Intent`, `.Good`, `.GoodList`, `.OutputPath`, and `.Guide`. An override must write the four
sections or the turn fails.

The turn fails softly: a turn error, timeout, missing file, or invalid file after one repair turn leaves the run `done`
with `close-out: not written (<reason>)` and skips auto-close so `gv-close` and `good-vibes done` still work. An
existing close-out is kept without starting a turn. The run saves these settings at start so a resume never repeats a
finished step. See [close-out](../concepts/orchestrated-runs.md#close-out).

### Generated files

`implement.review_generated` adds path globs to the built-in generated list, in the glob style `covers` uses, for
example `review_generated = ["internal/db/**"]`. The built-in list marks common lockfiles (`go.sum`,
`package-lock.json`, `npm-shrinkwrap.json`, `yarn.lock`, `pnpm-lock.yaml`, `bun.lock`, `bun.lockb`, `Cargo.lock`,
`poetry.lock`, `uv.lock`, `Pipfile.lock`, `Gemfile.lock`, `composer.lock`, `flake.lock`), the `vendor/`,
`node_modules/`, and `third_party/` folders at any depth, and build output by extension (`*.min.js`, `*.min.css`,
`*.map`, `*.pb.go`, `*_pb2.py`, `*_pb2_grpc.py`, `*.pb.ts`). A comment line in the first 1 KiB that starts with
`Code generated … DO NOT EDIT.` or `@generated` marks the file too; a Markdown file counts only through an HTML comment.
A deleted file uses its first removed hunk, and a rename is judged by its new path.

A git attribute wins over the lists. `linguist-generated`, `linguist-vendored`, or `gitlab-generated` set to `true`
marks a file; `false` or `unset` keeps it in review. Set `go.sum linguist-generated=false` in `.gitattributes` to pull a
built-in match back into review. The reviewer's index marks each generated file with its reason and leaves its patch in
`generated.diff`.

### Reviewer standards and prompts

Every reviewer applies the built-in coding standards, which ship in the binary. A fresh install reviews the same way on
every machine, and `review_context` replaces or extends them for task, phase, handoff, and final reviews. The first turn
of each reviewer conversation carries them; resumed turns omit the standards along with the proposal and design. A final
reviewer keeps them in its run-constant system text. Put `review_context` in the user config to apply the same standards
to every project, or in a profile to keep a named set:

```toml
[implement]
review_context = ["@default", "~/Projects/agents/skills/coding-standards/SKILL.md"]
```

`@default` names the built-in standards. Keep it in the list to add a file beside them; leave it out and the named files
replace the built-in text. An empty list turns the standards off. Relative paths resolve from the project root; `~/`
means your home directory. The files are read once when a run starts. A missing file stops the run. YAML front matter is
dropped, so a skill file contributes its body only. Review-stage lenses follow in the same `.Context` block; keep their
guidance short because it copies into every reviewer prompt.

The repo's own `REVIEW.md` files refine the standards. The root one joins the stable block after the configured files
and before the lenses. A nested file applies to its folder and everything below it, so a task, phase, or final review
carries only the files that cover a changed path; the handoff review selects by the phase's changed files. Files come
from the run base, not the worktree, so a worker cannot change the rules it is reviewed against; a file the change adds
or edits takes effect after it lands. The selected files are written to `rules.md` beside the diff packet and inlined in
`.Rules` under 24 KiB; above that the prompt lists them and points at the file. A file over 200 lines still applies and
adds a warning to the run report. `good-vibes standards [path...]` prints the stack a review of those paths would apply,
in order, with each source's origin and line count. `--full` prints the bodies, `--rev` reads `REVIEW.md` at another
revision, and `--write` copies the built-in standards out for editing.

Lists replace the layer below unless they name `@inherit`. `@inherit` stands for the list the layer below resolved, so a
user config can extend the built-in standards and a project file can extend the user list:

```toml
# user config
[implement]
review_context = ["@inherit", "~/standards.md"]

# project good-vibes.toml
[implement]
review_context = ["@inherit", "docs/extra.md"]
# resolved: @default, ~/standards.md, docs/extra.md
```

A list without `@inherit` replaces the inherited list, which is how every config list works. `config show --origin`
prints each resolved entry's layer. A profile's `review_context` resolves `@inherit` against the plain
`implement.review_context`. `@inherit` in the embedded defaults, an unknown `@` entry, and a repeated entry fail and
name the layer.

Every reviewer writes the same verdict format: YAML front matter with `verdict: approve` or `verdict: changes`, then
`## Intent`, `## Good`, and, when something must change, `## Bad`. A `reviewer:` key is optional; when a verdict omits
it, the binary uses the reviewer it assigned. A final review with an impact list also writes `## Docs checked`, one
`still true` or `stale` line per doc. Each `## Bad` bullet is a mandatory issue; there is no optional tier, and an
approving review omits the section. Every issue rejects the verdict and sends the work back. See
[review verdicts](../concepts/orchestrated-runs.md#review-verdicts).

To replace the prompt text, point `implement.prompts.reviewer`, `implement.prompts.handoff_reviewer`, or
`implement.prompts.final_reviewer` at a template. `implement.prompts.final_worker` replaces the final fix prompt.
Reviewer templates receive the prompt fields plus `.Context`, the resolved review standards, and `.Rules`, the nested
`REVIEW.md` files that cover the changed paths; the task-review template also receives `.Scope`, which is `task` or
`phase`. The task, phase, and final reviewer templates receive `.Diff`: the packet `Dir`, `SourcePath`, `GeneratedPath`,
and `IndexPath`, the saved `PromptPath`, and the prompt's `Index`, `More`, `Files`, and `Generated` values. `Index`
stops at 250 lines and `More` counts the rest; `GeneratedPath` is empty when no file is generated. A template that reads
`.Diff` as patch text, or still uses `.DiffStat`, `.DiffPath`, or `.LargeDiff`, fails to render. The final reviewer
template also receives `.DocsMap`, the docs map scanned from the run worktree, `.TouchedDocs`, the docs paths the run
diff changed, and `.ImpactDocs`, the docs whose `covers` entries the diff touched without editing the doc. `.DocsMap` is
empty on a resumed turn or a failed scan, so render it conditionally. `.TouchedDocs` and `.ImpactDocs` are set on every
turn, but the embedded default renders none of them; the docs pass owns that judgment. A custom template opts into doc
verdicts by rendering `.ImpactDocs`: each listed doc then needs a `## Docs checked` line, and a `stale` one becomes a
`[Docs]` issue. A listed doc left without a readable line is re-asked once in the reviewer's own session with the
embedded, non-configurable `final-reviewer-docs` prompt. A template that never renders the list keeps working, and its
docs are not judged. An override must render `{{.Context}}` when the review standards, a review-stage lens, or a root
`REVIEW.md` is set, and `{{.Rules}}` when the run base holds a nested `REVIEW.md`; the error names whichever one is
missing. Both guards re-run after a base sync, so a `REVIEW.md` that lands on the base stops the run too. Otherwise the
run stops at start. Templates no longer receive `.Mode`; remove it from a custom template or rendering fails. An
override that drops the verdict instructions makes reviewers write no usable verdict, which sends the work back to the
worker.

`implement.ui` chooses what the terminal shows: `auto` uses the live dashboard on a terminal and plain output otherwise,
`dashboard` forces the live view, and `plain` streams runner lines and harness output. `--ui` overrides it for one run.
Inside the desktop app with `implement.runner = "herdr"`, the live dashboard is status-only: the full-width plan, lanes,
the `COMPONENTS` table with agent and verify rows, any open `REVIEW ISSUES`, and the Cost & Stats band, with no Live
Inspector or Focus Mode. The full Event Log sits behind the `l` toggle. A headless run, including one inside the app,
and a Herdr run in the multiplexer keep the full inspector. See [dashboard keys](commands.md#dashboard-keys).

`implement.runner = "herdr"` runs the worker and each reviewer as an interactive agent inside the run worktree instead
of spawning child processes. In the desktop app they are sub-agents of the run's terminal, in placeholder slot panes in
that terminal's own tab; in the multiplexer they get a pane each. `herdr_split` chooses the pane direction and applies
only to the multiplexer. The desktop dashboard beside the slot panes is status-only. If the wall cannot open, the binary
warns once and leaves the agents available as sub-agents in Herdr's own UI; a display failure never stops the run and
never brings back an empty inspector. Start the run inside whichever Herdr you want to use. Run a blocked turn by
answering the agent and resuming; the prompt is not sent twice. Supported harnesses are `agy`, `claude`, and `opencode`;
`generic` cannot run as an agent. See [run inside Herdr](../guides/herdr.md).

## Herdr app

`herdr.app` controls the native Herdr desktop app setup. `ask` (the default) offers the setup once when `implement` runs
inside the app; `on` keeps the setup installed and current without asking; `off` never asks. With the setup on,
`implement.runner = "auto"` resolves to `herdr` inside the desktop app, which puts each agent in a native pane and turns
the dashboard status-only. `off` leaves `auto` on the headless runner, so the dashboard keeps its Live Inspector; an
explicit `runner = "herdr"` still hosts agents. Setup writes this key to your user config, so a project file does not
need it:

```toml
[herdr]
app = "ask"
```

## Commits

`implement.commit` decides what an orchestrated run writes when a task is approved:

| Value | What the run writes |
|---|---|
| `checkpoint` | Hidden refs under `refs/good-vibes/<slug>/` for approved tasks and phase review fixes only |
| `unsigned` | Hidden refs plus an unsigned real commit per checkpoint |
| `sign` | Hidden refs plus a signed real commit per checkpoint |
| `none` | No refs and no commits |

The default never touches a signing key. Run `good-vibes commit <slug> --per task|phase|squash` afterward to write real
commits, and `good-vibes sign <slug>` to redo them with signatures. Both replay the checkpoints, so repeating them is
safe. `--sign` signs without changing `implement.commit`.

Replay normalizes commit subjects, wraps body prose and lists, applies deterministic fallbacks when worker notes omit
`## Commit`, and appends git trailers. See [handoffs and commits](../concepts/orchestrated-runs.md#handoffs-and-commits)
for the note contract, formatting rules, and trailers.

## Publishing

`[publish]` controls `good-vibes pr`, the landing screen's Open PR action, and the `pr` step in `implement.final.ship`:

```toml
[publish]
provider = "github"
remote = "origin"
draft = true
base = ""
```

`publish.provider` selects the PR provider (`"github"` by default, or `""` to disable publishing). `publish.remote`
names the git remote to push to (`"origin"` by default). `publish.draft` opens new PRs as drafts when `true` (the
default); re-publishing an existing PR keeps its current draft or ready state. `publish.base` sets the default trunk
branch; when empty, good-vibes detects the remote default branch.

## Harnesses

Tiers are abstract names (`fast`, `mid`, `top`) that run settings use. Map them to real models per harness:

```toml
[harness.claude.tiers]
fast = "claude-haiku-5-5"
mid = "claude-sonnet-5-5"
top = "claude-opus-5-5"

[harness.opencode]
readonly_agent = "review"
```

An unmapped tier falls back to the harness's own default model. A role can also name an exact model with
`harness@model`, which skips the tier map. OpenCode has no read-only flag, so a read-only reviewer needs
`readonly_agent` pointing at an agent without write tools; without it the run stops with a clear error.

OpenCode v2's full-screen command cannot take a model or an agent, so an interactive OpenCode agent ignores the role's
model and prints a warning that the session uses OpenCode's own default; set `model` in `opencode.jsonc` to change it. A
read-only OpenCode reviewer stops with a clear error, because the interactive command cannot select `readonly_agent`;
run it headless (`implement.runner = "headless"`) or use Claude or Antigravity. `opencode run` has both flags, so batch
turns are not affected.

good-vibes discovers the harnesses on `PATH` and the models each one can run. Tiers stay the favorites and still resolve
roles from config; discovered models fill the rest of the picker. `harness.<name>.ignore` hides model ids and
`implement.ignore_harnesses` hides harnesses. Both lists only hide choices: a role or flag that names an ignored model
or harness still resolves. Run `good-vibes models --refresh` to see the merged list and refresh the cache.

The generic harness runs any command. Its argv template supports `{prompt}`, `{dir}`, `{model}`, `{session}`,
`{permissions}`, and `{mode}`:

```toml
[harness.generic]
command = ["my-agent", "--print", "{prompt}"]
```

`{prompt}` is required. An unknown placeholder is an error, so a typo fails before a process starts. The generic adapter
has no JSON contract, so it reports no session id unless the template handles `{session}` itself.

## Doc types

```toml
[docs.types.runbook]
dir = "runbooks"
required_sections = ["Purpose", "Preconditions", "Steps", "Rollback", "Verify"]
template = "runbook.md"
max_lines = 200
max_spans_per_100_lines = 60
allowed_fences = ["sh", "text", "mermaid"]
```

Add a type by adding a table. `template` names one of the embedded starter files; `docs template` prints it. Removing a
type does not delete docs, but lint reports docs whose type is no longer configured.

A type may also set three budgets. `max_lines` caps body lines outside generated region bodies, so a generated table
costs nothing. `max_spans_per_100_lines` caps inline code spans per 100 written lines, counting a doc shorter than 100
lines as 100. `allowed_fences` lists the fence languages the type may hold; a bare fence counts as `text`. Zero and an
empty list mean no cap.

The built-in types ship with budgets: `concept` at 250 lines, 60 spans per 100, Mermaid fences only, and a diagram in
Overview; `guide` at 300 lines and 60 spans with its command and config fences; `runbook` at 200 lines and 60 spans with
`sh`, `text`, and `mermaid`; and `reference` at 600 lines with no span or fence cap. `decision` has no budget, because
an ADR is history. A new type starts with all three off.

`diagram_sections` requires a Mermaid fence in each named section, as it does for a high-level doc. A listed section
that is missing is a `section` finding; one with no Mermaid fence is a `diagram` finding. The `concept` default names
Overview; empty requires none. A budget override does not lift this rule: a doc that cannot draw its parts belongs in
another type.

Budgets and diagrams apply to docs in the tree; high-level docs keep their own `max_prose_lines`, `max_prose_words`,
`max_entry_words`, and `diagram_sections`.

`own_map` moves a type out of the main docs map and into `<dir>/llms.txt`, with one link in its place in
`docs/llms.txt`. The default sets it on `decision`, so ADRs live in `docs/decisions/llms.txt` while the main map keeps
the living docs short. The path follows `dir`, so renaming the folder needs no second setting; `docs index` writes every
map and `check` warns once for each stale one.

## ADR areas

`docs.areas` groups decision docs by subject. Each table name is the slug a decision doc carries in its `area` field,
and `summary` is the one sentence the decisions map shows for it:

```toml
[docs.areas.herdr]
summary = "The Herdr desktop app and its core."
```

Names use lowercase letters, digits, and hyphens. A summary follows the doc summary rule, including the
`docs.lint.summary_max` cap. No table declares no areas: lint skips the `area` and `replaces` rules, and the decisions
map stays flat. Once at least one area is declared, every decision doc needs a declared area and each `replaces` id must
name another decision doc. See [doc front matter](doc-front-matter.md#fields).

With areas declared, each ADR lives under its area folder at `docs/decisions/<area>/<slug>.md`. The folder layout uses
three names itself: `areas/` holds the generated area maps, `replaced/` holds an ADR another ADR supersedes, and
`unsorted/` holds an ADR with no declared area. Config rejects all three as area names, so a declared area cannot
collide with the layout. Run `good-vibes docs area sync` to move ADRs into these folders and rewrite their links.

`docs.lint.area_max_live` caps how many live ADRs one area should hold; the default is 25, and `0` turns the cap off.
Lint warns once with an `area-size` finding anchored to `good-vibes.toml` when an area's live count exceeds the cap, and
`docs area` flags it. The finding is always a warning: splitting an area is advice. See
[the docs map](../concepts/living-docs.md#the-map).

## Doc name checks

Lint checks the paths named in inline code spans. A span is a candidate when it looks like a path: no spaces, glob
characters, placeholders, URLs, or home paths, and either a slash or a file extension. The path's first segment must
exist at the project root, which keeps illustrations such as `owner/repo` out. The path resolves from the root, or from
the doc's folder when it starts with `./` or `../`. A trailing `:line` or `#anchor` is ignored. A changed doc fails on a
missing path and an untouched doc warns, like every lint rule, under the `names-path` rule.

Paths that exist only at run time, such as an example change folder, are skipped with globs. `docs.names.exclude` skips
whole docs, and `docs.names.path_ignore` skips paths the path rule should not check:

```toml
[docs.names]
# Globs under the project root whose docs the name rules skip. ADRs are history.
exclude = ["docs/decisions/**"]
# Path globs the path rule never checks. Empty uses the default below.
path_ignore = []
```

An empty `path_ignore` uses the change folder from `change.dir` plus the run state folder. An explicit list replaces
that default, so repeat a default glob to keep it. Code samples in a fence are never checked, because a fence is an
example, not prose about the tree.

### Vocabularies

The full `check`, outside `--fast`, also checks names against vocabularies the project declares. Each
`[docs.names.vocab.<name>]` table owns the code spans its pattern matches, and its list command prints the valid names:

```toml
[docs.names.vocab.flags]
# An anchored regex. Its first capture group, or the whole match, is the name.
pattern = '^(--[a-z][a-z0-9-]*)'
# Argv, not a shell string, run from the project root. One name per line.
list = ["go", "run", "./tools/docgen", "names", "flags"]
# exact: the name must be listed. prefix: a listed name may be followed by
# its arguments at a word boundary.
match = "exact"
timeout = "60s"
```

A span goes to the first vocabulary whose pattern matches it, in name order, so overlapping patterns stay predictable.
`exact` requires a listed name; `prefix` also accepts a listed name followed by its arguments, which suits commands such
as `good-vibes docs lint --all`. For a dotted key list, `prefix` also accepts a table name such as `implement.verify` or
a wildcard suffix such as `implement.profiles.<name>.*` when the list holds only leaves. A `<...>` segment is a wildcard
on both sides, so `tickets.jira.fetch` matches a listed `tickets.<system>.fetch`.

Findings use the `names-<name>` rule and the doc's changed or existing lint level. A list command that fails or times
out is one error for that vocabulary, not one finding per span. `docs.names.exclude` skips whole docs for both name
rules. `good-vibes docs names` runs the vocabulary rule on demand and treats every doc as changed, so a stale name fails
even in a doc this change did not touch.

## Fence checks

A fence is a code sample, and a full `good-vibes check` can send it to a command that parses it. Each
`[docs.fences.<lang>]` table owns one fence language; a fence in a language with no table is not checked, so `bash` and
`sh` are separate tables:

```toml
[docs.fences.toml]
# Argv, not a shell string, run from the project root. It reads one sample on
# stdin and exits non-zero to fail it. A stderr line "line N: reason" points at
# line N of the sample.
check = ["go", "run", "./tools/docgen", "sample", "toml"]
timeout = "60s"
```

A language key uses lowercase letters, digits, `_`, `+`, and `-`, so `c++` works. `check` must be a non-empty argv and
`timeout` must be a positive duration. The command must parse the sample, not run it: it executes with your own config
and your own trust, the same as an `implement.verify` check and a generated region.

The check runs once per unique language and body, several samples at a time, and reports findings in doc order. A
`line N:` stderr line names the file line of sample line N; other stderr becomes one finding on the opening fence. A
sample that hangs fails alone; a command that cannot start, such as a missing binary, is one finding for its language.
ADRs, generated regions, and a fence under a `good-vibes:unchecked` marker are never run. The rule is `fences-<lang>` at
the doc's changed or existing lint level, and `check --fast` skips it because a check may compile code.

## Coverage report

`good-vibes docs coverage` prints every tracked code directory that no doc's `covers` entries reach. A code directory
holds at least one tracked file directly, so a folder that only holds other folders does not count. The docs root, the
change folder, hidden folders, and the globs in `docs.coverage.ignore` are skipped:

```toml
[docs.coverage]
# Directory globs the coverage report skips. Listed globs replace the default.
ignore = ["**/testdata", "**/testdata/**", "vendor/**", "node_modules/**"]
```

An explicit list replaces the default, so repeat a default glob to keep it. An entry covers its own directory and
everything under it; a file entry covers the directory that holds it. Every count is advice: the report exits `0`
whatever it finds, so an unmapped package never fails a build. Use `good-vibes docs impact` for the mapped docs a diff
touched.

## High-level docs

A high-level doc is one file that shows the whole system or fixes its words. It sits outside `docs.root`, so the folder
rule for doc types does not apply. Each table is also the doc type its front matter names:

```toml
[docs.high_level.readme]
path = "README.md"
template = ""
required_sections = []
diagram_sections = []
max_prose_lines = 0
max_prose_words = 0
max_entry_words = 0
guard = "file"

[docs.high_level.architecture]
path = "ARCHITECTURE.md"
template = "architecture.md"
required_sections = ["Overview", "Code map", "Invariants", "Cross-cutting concerns"]
# Sections that must contain at least one Mermaid diagram.
diagram_sections = ["Overview", "Code map", "Invariants", "Cross-cutting concerns"]
# Visible prose lines under one heading. 0 means no cap.
max_prose_lines = 12
# Visible prose words across the whole doc. 0 means no cap.
max_prose_words = 700
# file: any edit needs an accepted change that amends it.
# entries: adding an entry is free; changing or removing one needs it.
# off: no guard.
guard = "file"

[docs.high_level.glossary]
path = "GLOSSARY.md"
template = "glossary.md"
required_sections = []
diagram_sections = []
max_prose_lines = 0
max_prose_words = 0
# Words one term's definition may hold. The _Avoid:_ line does not count.
max_entry_words = 60
guard = "entries"
```

`readme`, `architecture`, and `glossary` ship with those defaults. Add your own table for another high-level doc. An
omitted `guard` is `file`, an empty `template` skips `init`, and `path = ""` turns a doc off without deleting the table.

A high-level doc with a `template` starts as a **starter doc**. `init` renders it from that template. While the
committed copy is missing or still matches the rendered starter, ignoring whitespace, the guard skips the doc, so the
first real fill is free. A reflow or CRLF line endings do not end the exemption. Once a filled copy is committed, the
guard applies to every later edit, and deleting the filled copy is a guarded edit too. A doc with an empty `template`
has no starter, so the guard applies from its first edit. The guard renders the starter from the same function `init`
uses, so `check` and the final gate cannot disagree.

YAML front matter is optional on high-level docs. When present, lint checks front matter fields as usual; when omitted,
lint skips front-matter checks and `llms.txt` / `docs list` omit the doc, while `required_sections`, `diagram_sections`,
`max_prose_lines`, `max_prose_words`, and body checks still run. A missing file is not a finding. With
`guard = "entries"`, lint also checks that each `##` term is unique ignoring case and has a definition, and warns when a
definition exceeds `max_entry_words` words. `llms.txt` lists high-level docs with front matter first, under
`## High-level`.

Two names must not share a path. Paths must be relative and stay inside the project, and `guard` must be one of the
three values; a bad table fails to load. See [doc front matter](doc-front-matter.md#high-level-docs) for the file shape.

## Pinning

Project config can pin a minimum binary version:

```toml
min_version = "0.2.0"
```

`init` writes the key for you on a release build: it pins the current minor version, so a `v0.4.2` binary writes
`min_version = "0.4.0"`. A teammate one patch behind still runs, and one on an older minor fails fast. A development
build leaves the key commented out. A binary below the floor refuses to run with a message that names `good-vibes.toml`
and says to upgrade good-vibes, then run `good-vibes update`.

The guard compares the version the binary resolved at startup. A release build reports its tag, and an install or
checkout build reports Go's module version: the tag, or a pseudo-version that carries the commit and sorts above the
release it follows. Local builds are checked, so a checkout behind the pin is refused with the version it found. A build
that reports `dev` or `dev-<hash>` has no valid semantic version, so the guard skips it and lets the binary run.

Pin the binary itself with Go's `tool` directive, [mise](https://mise.jdx.dev), or aqua.
<!-- good-vibes:end config -->
