# Design: Living docs and the change archive

## Context

Milestone 1 built config, the change store, and the check command. `config.DocType` currently holds only `Dir`, and `init` creates the docs folders but never reads a file inside them. `change.Store` lists and creates change folders but has no way to close one. Everything that reads git shells out today does not exist yet; `internal/gitx` is the planned home for those helpers.

The flow rules that constrain this work:

- The binary owns deterministic work: parsing, linting, generating, moving files.
- Agents write docs and ADRs' source prose. `done` assembles the ADR from the proposal, so nothing is re-typed.
- Docs lint is forgiving by default: warn on files that were already there, error on files this change touched.

## Approach

### Doc model

`internal/docs` gets three layers:

- `Doc`: front matter plus body, loaded from one Markdown file. Front matter is strict YAML (`id`, `title`, `type`, `summary`, `tags`, `related`, `sources`, `last_verified`), so a typo fails loudly.
- `Tree`: the docs root plus the configured types. `Scan` walks every `.md` file and returns the parsed docs and the files that failed to parse, so one bad doc does not hide the rest.
- Findings: `Lint` returns typed findings. Existing docs use `docs.lint.existing` (default `warn`); changed docs use `docs.lint.changed` (default `error`). A severity of `off` skips the rule.

Rules: required front matter, known type, valid `last_verified` date, unique ids, required sections per type, `related` ids that resolve, and `sources` globs that match at least one file.

### Git facts

`internal/gitx` gets the minimum the docs features need: `ChangedFiles` from `git status --porcelain -z`, and `LastChangeDate` from `git log -1 --format=%cs`. The stale check expands `sources` with `doublestar` over the project root, then asks git for the newest commit date across the matched files. It only warns. Outside a git repo, it reports one warning and leaves the docs alone.

### Commands

- `docs list --type --tag`: id, path, summary.
- `docs get <id>[#heading]`: a whole doc body or one section.
- `docs lint [--all]`: changed files come from git; `--all` treats every doc as changed for CI.
- `docs index`: writes `docs/llms.txt` and, when `docs.nav` is set, a JSON nav file. Both are generated from front matter, so they cannot drift by hand.
- `docs stale`: warn-only stale report.
- `docs template <type>`: prints the configured starter with front matter filled. This gives `docs.types.*.template` a real use and keeps doc scaffolding deterministic.
- `check`: runs change checks plus doc lint on changed docs, stale warnings, and an out-of-date `llms.txt` warning.

### Done

`change.SectionBody` extracts one `##` section from a body. `Store.Done` validates the design TODO (all tasks done unless `--force`), renders the ADR with front matter and the proposal's Why, Problem, and Decision sections, sets the proposal status to `done`, writes `docs/<decision-dir>/<slug>.md`, then renames the change folder into `changes/archive/`. The ADR summary is the first sentence of Decision, so it passes lint without extra input.

### Failure ordering

`Done` checks everything it can before writing: the change exists, the design parses, the decision doc type is configured, the archive target is free, and the ADR target is free unless `--force`. Writes then go status, ADR, move. A partial failure is recoverable with `--force` and never loses the proposal.

## Risks

- Glob expansion over a large repo could be slow. Sources are few and `doublestar` skips `.git`; acceptable for a docs command.
- `git status` misses changes made in a different worktree or already committed on a branch. Documented as best effort; `--all` is the CI answer.
- strict front matter will reject docs written before this release. That is the point: lint warns for existing files and the fix is mechanical.
- ADR bodies copy proposal prose verbatim, so a weak proposal makes a weak ADR. The acceptance step is where that gets caught.

## TODO

### Phase 1: Doc model and starters

- [x] Extend config with doc type templates and required sections, plus docs lint severity and nav settings
- [x] Add `internal/docs` with doc front matter, tree scan, and section extraction
- [x] Add embedded doc type templates and `good-vibes docs template`
- [x] Docs: add docs/reference/config.md and docs/reference/doc-front-matter.md

### Phase 2: Lint, list, and get

- [x] Add `internal/gitx` with changed files and last change date
- [x] Add docs lint rules with per-file severity
- [x] Add `good-vibes docs list`, `docs get`, and `docs lint`
- [x] Docs: add docs/reference/commands.md

### Phase 3: Index and stale

- [x] Generate llms.txt and the optional nav file
- [x] Add stale detection over sources and git history
- [x] Wire doc lint, stale, and llms.txt freshness into `good-vibes check`
- [x] Docs: add docs/concepts/living-docs.md and docs/guides/getting-started.md

### Phase 4: Done

- [x] Add proposal section extraction and ADR rendering
- [x] Add `Store.Done` with the archive move and guard rails
- [x] Add `good-vibes done`
- [x] Docs: add docs/concepts/change-lifecycle.md

### Phase 5: Close the change

- [x] Run `docs index`, a full `check`, and update the README
- [x] Finish this change with `good-vibes done living-docs`
- [x] Docs: regenerate docs/llms.txt and review the generated ADR
