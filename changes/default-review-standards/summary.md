---
slug: default-review-standards
run: 20261206-123537-default-review-standards
outcome: done
generated: 2026-12-07T18:26:26Z
---

# Run summary: default-review-standards

## Outcome

- Status: done
- Branch: default-review-standards
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)
- Final verdict: docs:claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 5 of 5
- Phases: 3
- Checkpoints: 16
- Duration: 1h56m
- Cost: $6.21
- Fresh input tokens: 1439493
- Cache read tokens: 65096327
- Cache write tokens: 822846
- Output tokens: 357309

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-sonnet-5-5 | 10861000 | $5.12 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 56854975 | $1.09 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 32m20s | 28% |
| Worker commands | 23m55s | 21% |
| Worker other | 22m49s | 20% |
| Gate checks | 21m27s | 18% |
| Review | 13m12s | 11% |
| Other | 2m18s | 2% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `go run ./cmd/good-vibes verify` | other | 2 | 4m8s |
| `go test ./internal/orchestrate/ ./internal/cli/ -count=1` | test | 2 | 1m58s |
| `go test -short ./...` | test | 6 | 1m56s |
| `go test ./internal/orchestrate/ ./internal/cli/` | test | 2 | 1m40s |
| `go run ./cmd/good-vibes verify test-runs` | other | 1 | 1m25s |

Duplicate work:

- `go test -short ./...`: 6 runs, 1m56s; the gate ran `test` 14 times, 12m41s.
- `go test ./internal/orchestrate/ ./internal/cli/`: 2 runs, 1m40s; the gate ran `test-runs` 11 times, 19m21s.
- `golangci-lint run ./... --fix`: 1 run, 8s; the gate ran `lint` 11 times, 1m25s.
## Phases

### Phase 1: Ship the built-in standards and extend the stack

Tasks:

- [x] Ship the built-in standards: add `internal/review` with `Source`, `Stack`, `Builtin`, and the standards-only part of `Load` and `Stable`, embed `templates/files/review/standards.md` adapted from the coding-standards skill body, make the default `review_context = ["@default"]`, and build `prompts.context` from `Stack.Stable()` plus review lenses in place of `loadReviewContext`. Update the prompt goldens for task, phase, handoff, and final reviewers. Rewrite the "Reviewer standards and prompts" prose in `internal/config/defaults.toml` and the "Reviewer prompts" section of `docs/concepts/orchestrated-runs.md`. Add **Review standards** to `GLOSSARY.md`. Amend `ARCHITECTURE.md`: under Lenses, show that reviewers get the review standards stack, then lens guidance.
- [x] Extend instead of replace: resolve `@inherit` in `config.merge` for `implement.review_context` and profile `review_context`, add `Loaded.ListOrigins` and print per-entry origins in `config show --origin`, and validate `@inherit` in the lowest layer, unknown `@` entries, and repeats. Replace the "A project-level `review_context` replaces the user-level list" paragraph in `internal/config/defaults.toml` with the `@inherit` rule and examples.

Phase totals: 5 checkpoints, 38m32s, $1.69, 36170408 input / 139950 output / 35410295 cache read / 190671 cache write tokens

Checkpoints: task-1, task-2, phase-1-review-2, phase-1-review-1, phase-1-review-2 Review fixes: 3 Integration checks: 0

#### Done

### Task 1: Ship the built-in standards: add `internal/review` with `Source`, `Stack`, `Builtin`…

- Added `internal/review` with `Source`, `Stack`, `Builtin`, `Load`, and `Stable`. `@default` resolves to the embedded
  standards, configured paths read from the project root or `~/`, front matter is dropped, and empty bodies are skipped.
- Embedded `internal/templates/files/review/standards.md`, adapted from the coding-standards skill body with the
  `REVIEW.md` precedence line on top; added `templates.File` and `TemplateReviewStandards` to read it without rendering.
- Changed the default `implement.review_context` to `["@default"]` and built `prompts.context` from `stack.Stable()` plus
  review-stage lenses in place of `loadReviewContext`. Old runs that saved no list keep reviewing without standards.
- Updated the reviewer prompt tests (task, phase, handoff, and final system text), the config defaults test, and the
  policy tests for the new default.
- Rewrote the "Reviewer standards and prompts" prose, the "Reviewer prompts" concept section, the Lenses architecture
  diagram, and added **Review standards** to the glossary, then regenerated the config reference.

### Task 2: Extend instead of replace: resolve `@inherit` in `config.merge` for…

- `config.merge` expands `@inherit` in `implement.review_context` against the list the layers below resolved, so a user
  config can extend the built-in standards and a project file can extend the user list. A list without `@inherit` still
  replaces the layer below, and `[]` still turns the standards off.
- `@inherit` with no lower list, an unknown `@` entry, an empty entry, and a repeated entry fail at merge time with the
  layer and key named. Profile lists are validated the same way and keep their `@inherit` token until they overlay the
  plain list.
- `Loaded` gained `ListOrigins`, one origin per resolved entry, and `config show --origin` prints an indented line for
  each entry under the list key.
- Updated the `implement.review_context` key comment and the "Reviewer standards and prompts" prose in
  `internal/config/defaults.toml`, then regenerated `docs/reference/config.md`.
- Added config tests for replace, extend, empty-list inheritance, off, profile inheritance, unknown entries, and
  repeats, a merge test for `@inherit` with nothing below, and a CLI test for the per-entry origins.

### Phase review fix

- `config show --origin` now reads entries with `config.StringList`, which accepts both `[]string` and the
  TOML-decoded `[]any`, so a profile's `implement.profiles.<name>.review_context` prints its per-entry origins. Added a
  CLI test with a careful profile's `["@inherit", "x.md"]`.
- `review.ResolvePath` is now the one path rule: it trims, rejects an empty entry, expands `~` and `~\`, resolves other
  relative paths from the project root, and leaves absolute paths alone.
- `review.readBody` calls it, and `orchestrate.promptSource` calls it in place of `resolvePromptPath`. Deleted
  `internal/orchestrate/promptdata.go` and moved `TestResolvePromptPath`'s cases to `TestResolvePath` in `review_test.go`.

### Phase 2: Read root and nested REVIEW.md files from the base

Tasks:

- [x] Read `REVIEW.md` files at the run's base: list and read them in `review.Load` with `gitx` (cache per base commit), add the root file to `Stable()`, add `Scoped(paths)`, write the selected files to `rules.md` in each packet, render them as `.Rules` on every task, phase, handoff, and final reviewer turn (inline under 24 KiB, otherwise a list and the file path), extend the override guard to `.Rules`, and warn on a file over 200 lines. Describe `REVIEW.md` selection and the base rule in "Reviewer prompts" in `docs/concepts/orchestrated-runs.md` and the template fields in `internal/config/defaults.toml`. Amend `ARCHITECTURE.md`: the Lenses flow gains root `REVIEW.md` in the stable block and nested files in the turn.
- [x] Scaffold and lint `REVIEW.md`: `init` writes a starter root `REVIEW.md` from `templates/files/review/REVIEW.md` when none exists, `review.md` joins `standardRootMetaFiles`, and the docs tree skips a nested `REVIEW.md`. Amend `README.md`: add `REVIEW.md` to the files `init` scaffolds for a new repo.

Phase totals: 9 checkpoints, 1h4m, $3.34, 25691772 input / 173746 output / 24518624 cache read / 457662 cache write tokens

Checkpoints: task-3, task-4, phase-2-review-2, phase-2-review-1, phase-2-review-2, phase-2-review-1, phase-2-review-2, phase-2-review-1, phase-2-review-2 Review fixes: 7 Integration checks: 0

#### Done

### Task 3: Read `REVIEW.md` files at the run's base: list and read them in `review.Load` with…

- `review.Load` now takes per-entry origins, a `*gitx.Repo`, and a revision, and reads the root and nested
  `REVIEW.md` files at that revision. The root joins `Stable()`; nested files sort by folder depth then path.
- Added `Stack.Scoped(paths)` and `RulesBlock`, with tests for folder matching, root exclusion, long-file warnings, and
  reading the revision instead of the worktree.
- The lane caches the stack per base commit and reloads it when a base sync moves the base, so the final review reads
  rules that landed on the base branch.
- Every task, phase, handoff, and final reviewer turn gets `.Rules`; each packet gets `rules.md`. The block inlines
  under 24 KiB and otherwise lists the files with the saved path. Handoff reviews save under `handoff-p<N>/rules.md`.
- Override validation rejects a custom reviewer, handoff, or final template that omits `.Rules` while the base holds a
  nested file. Docs updated in `ARCHITECTURE.md`, `docs/concepts/orchestrated-runs.md`, and `defaults.toml` (regenerated
  into `docs/reference/config.md`).

### Task 4: Scaffold and lint `REVIEW.md`: `init` writes a starter root `REVIEW.md` from…

- `init` writes a starter root `REVIEW.md` from `internal/templates/files/review/REVIEW.md`, skipping an existing file
  unless `--force` is set, and `uninstall` removes the unedited starter so its round trip still leaves a clean repo.
- Root `REVIEW.md` joins `standardRootMetaFiles`, so `docs lint` reports no root-doc finding for it.
- The docs tree skips any nested `REVIEW.md` by exact base name, so it needs no front matter and is not reported as a
  broken doc.
- `README.md` lists `REVIEW.md` among the files `init` scaffolds for a new repo.
- Tests cover the starter content, the skip on a second `init`, the kept hand-edited file, the root-doc exemption, the
  nested docs-tree skip, and the uninstall plan.

### Phase review fix

- A base-sync reload now keeps the standards read at start and replaces only the repo files: `review.Stack.AtRev`
  clears and rereads `Root`, `Nested`, and `Warnings`, and `loadReviewStack` calls it instead of `review.Load`. A
  standards file deleted after start no longer changes the prompt or fails the final review, and a new test deletes one
  across a sync.
- Staged diffs and changed-path lists are now project-relative: `Worktree.DiffSince` and `ChangedSince` pass
  `--relative`. A project in a repo subfolder matches its nested `REVIEW.md` for task, phase, and final reviews, and a
  new task-review test covers it.
- The `.Context` guard recomputes its remedy from the stack it checks and names the root `REVIEW.md` as a source. The
  reload test asserts the error points at the file and no longer suggests clearing `review_context`.
- Setup still resolves and validates prompts before `EnsureWorktree`, and a reused branch that moves the base reloads
  them before the change copy. The `.Context` and `.Rules` guards re-run there, and both loads share
  `runner.loadPrompts`.
- `review.ReviewFileName` remains the one definition of the file name; `Stack.Scoped` keeps its simplified matching, and
  tests pin that a bad prompt leaves no worktree or branch and that project-list origins stay project-relative.

### Phase 3: Show the stack a review will apply

Tasks:

- [x] Add `good-vibes standards [path...]` with `--rev`, `--full`, `--write`, and `--force`: list each source in order with its origin, line count, and the path it matched, and write the built-in standards out on `--write`. Point to it from the "Reviewer standards and prompts" prose in `internal/config/defaults.toml` and from "Reviewer prompts" in `docs/concepts/orchestrated-runs.md`.

Phase totals: 2 checkpoints, 12m19s, $1.16, 5095709 input / 35110 output / 4799412 cache read / 174513 cache write tokens

Checkpoints: task-5, final Review fixes: 0 Integration checks: 0

#### Done

### Task 5: Add `good-vibes standards [path...]` with `--rev`, `--full`, `--write`, and `--force`…

- Added `good-vibes standards [path...]`, which lists the configured standards, the root `REVIEW.md`, and the nested
  `REVIEW.md` files that cover the named paths, in prompt order. Each row carries the source label, its origin, the
  path it matched, and its line count, and a standards entry inherited from a non-default layer reads
  `embedded (via @default in <origin>)`.
- `--rev` reads `REVIEW.md` at another revision and adds the resolved short hash to the header. An explicit `--rev`
  outside a repo, or one that names no revision, fails; the default `HEAD` on an unborn branch still lists the
  configured standards.
- `--full` prints each body under a heading instead of the table. `--write <path>` copies the built-in standards out,
  refuses an existing file, and overwrites only with `--force`. Paths go through `review.ResolvePath`, so `~/` works.
- Long `REVIEW.md` files print the same warning the run report uses. Added `review.LineCount` so the command and the
  warning share one count.
- Pointed at the command from "Reviewer standards and prompts" in `defaults.toml` (and regenerated
  `docs/reference/config.md`) and from "Reviewer prompts" in `docs/concepts/orchestrated-runs.md`. Regenerated
  `docs/reference/commands.md`. Tests cover path selection, the no-path listing, `--full`, `--rev`, `--write`/`--force`,
  the inherited built-in origin, and an unborn `HEAD`.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: main a996b9e → 3a2a9a4
- Recipe: ask

## Docs checked

- docs/concepts/configuration.md — still true: it states layer order and the "later layers win" rule. The diff adds `@inherit` list splicing for `implement.review_context`, but `docs/reference/config.md` already owns that rule, and the concept doc does not claim lists always replace. (docs:claude@claude-sonnet-5-5)
- docs/concepts/living-docs.md — still true: its root-doc paragraph points to the front matter reference for the meta-file list instead of naming files, so adding `REVIEW.md` to that list does not make it wrong. The scan now skips `REVIEW.md` files under `docs/`, which no sentence in it contradicts. (docs:claude@claude-sonnet-5-5)
- docs/guides/docs-site.md — still true: the fix only edits the `init` and `update` help text in `internal/cli/init.go` to name `REVIEW.md`. The guide covers `--site` output, the Pages workflow, and the generator mapping, and none of that changed. (docs:claude@claude-sonnet-5-5)
