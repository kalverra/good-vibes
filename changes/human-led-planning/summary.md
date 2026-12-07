---
slug: human-led-planning
run: 20261207-192948-human-led-planning
outcome: done
generated: 2026-12-07T20:38:11Z
---

# Run summary: human-led-planning

## Outcome

- Status: done
- Branch: human-led-planning
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)
- Final verdict: docs:claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 8 of 8
- Phases: 4
- Checkpoints: 9
- Duration: 1h3m
- Cost: $2.43
- Fresh input tokens: 1342084
- Cache read tokens: 69665222
- Cache write tokens: 203247
- Output tokens: 320584

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-sonnet-5-5 | 2977342 | $1.26 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 68553795 | $1.17 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 30m41s | 48% |
| Worker commands | 17m13s | 27% |
| Worker other | 1m49s | 3% |
| Gate checks | 11m3s | 17% |
| Review | 1m35s | 2% |
| Other | 1m37s | 3% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `go test -short ./...` | test | 9 | 2m48s |
| `go test ./internal/orchestrate/ ./internal/cli/` | test | 2 | 1m58s |
| `go test ./... -count=1` | test | 2 | 1m56s |
| `go test ./internal/orchestrate/ ./internal/cli/ -count=1` | test | 2 | 1m51s |
| `go test -race ./... -count=1` | test | 1 | 1m39s |

Duplicate work:

- `go test -short ./...`: 9 runs, 2m48s; the gate ran `test` 6 times, 6m36s.
- `go test ./internal/orchestrate/ ./internal/cli/`: 2 runs, 1m58s; the gate ran `test-runs` 6 times, 10m37s.
- `go run ./cmd/good-vibes docs lint`: 15 runs, 34s; the gate ran `docs` 4 times, 1s.
- `go run ./cmd/good-vibes fix --fast --no-checks`: 6 runs, 6s; the gate ran `gv-fix` 9 times, 14s.
- `GOOD_VIBES_HERDR_CHECK=1 go test -count=1 -run '^TestCheckEmbeddedMod$' ./internal/herdr/`: 2 runs, 4s; the gate recorded no `mod` run.
## Phases

### Phase 1: Human-first templates and the Key decisions section

Tasks:

- [x] Add the `interview` package with the proposal and Key decisions question tables, `Pending`, and `Fill` (whole and labeled answers, hint removal, front matter picks through the existing normalizers). Render each proposal and design hint from it so the template shows the plain question and example. Move agent-only guidance (Mermaid pair, ratings rubric) out of the template and into `gv-propose` and `gv-design`. Update the golden files. Fix the stale "Why, Problem, and Decision" text in `propose --help`. Update the change-lifecycle concept and `docs/reference/change-files.md` for the new hint wording.
- [x] Add `docshape.KeyDecisions` as the first entry in `DesignSections`, and scaffold it in `design.md`. Add a filled Key decisions section to each active design under `changes/`. Add the `Key decisions` term to `GLOSSARY.md`, document the section in the change-lifecycle concept and the change-files reference, and add `interview` to the code map in `ARCHITECTURE.md`.

Phase totals: 2 checkpoints, 15m56s, $0.25, 13651717 input / 69101 output / 13369734 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add the `interview` package with the proposal and Key decisions question tables…

- Added `internal/interview` with `ProposalQuestions`, `KeyDecisionQuestions`, `QuestionHints`, `Pending`, and `Fill`.
  `Fill` replaces whole sections, writes labeled paragraphs in shared sections, drops hints, and rewrites front matter
  picks through the normalizers.
- Added `change.NormalizeAmends` and `change.NormalizeDependsOn` and made `cli` call them, so `interview` shares the
  command's rules.
- Rendered the proposal hints and the design's Key decisions hint from the interview questions. The design template now
  scaffolds `## Key decisions`.
- Removed the Mermaid Before/After pair and the ratings rubric from the scaffold comments; both skills already carry
  that agent guidance.
- Updated the golden files, the stale `propose --help` wording, the generated commands reference, the change-lifecycle
  concept, and the change-files reference.

### Task 2: Add `docshape.KeyDecisions` as the first entry in `DesignSections`, and scaffold it in…

- Added `docshape.KeyDecisions` as the first entry in `DesignSections`, so `check` reports a missing or comment-only Key
  decisions section, `design` and `implement` refuse to advance past it, and `IsLensReserved` keeps a lens from taking
  the heading.
- Filled a Key decisions section in every active design: `converge-phase-reviews`, `first-change-tutorial`,
  `human-led-planning`, `release-cadence`, and `trial-mode`. Each one states the chosen approach, what it touches, and
  how we will know it works.
- Added the `Key decisions` glossary term, documented the section in the change-lifecycle concept and the change-files
  reference, and added `interview` to the architecture code map.
- Updated the docshape, change, check, and CLI tests and fixtures for the new required section.

### Phase 2: Guided propose and design in the terminal

Tasks:

- [x] Add the tui question form: multi-line text area, skip, quit, `$EDITOR` handoff, the area, amends, and depends-on pickers, and the footer hints. It returns an outcome and never writes. Wire `propose` to run it after scaffolding on a terminal, write each answer through `interview.Fill` before the next question, resume on an existing `proposed` change, and honor `--no-prompt`. End with a next-step line naming `check`, `consult --critique`, and `accept`. Add `docs/guides/write-a-proposal.md` as the person's how-to (`good-vibes docs index` after) and point the getting-started guide at it.
- [x] Wire `design` to ask the Key decisions questions on first scaffold and before validation when they are pending, with the same `--no-prompt` rule. Update the change-lifecycle steps for both commands.

Phase totals: 2 checkpoints, 15m30s, $0.32, 21045265 input / 74240 output / 20700628 cache read / 0 cache write tokens

Checkpoints: task-3, task-4 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add the tui question form: multi-line text area, skip, quit, `$EDITOR` handoff, the…

- Added `internal/tui/question.go`, a question form with a multi-line text area, save, skip, quit, `$EDITOR` handoff,
  single- and multi-select pickers, and footer hints. It returns an outcome and never writes the document.
- Wired `propose` to run the form after scaffolding on a terminal, write each answer through `interview.Fill` before
  the next question shows, resume an existing `proposed` change, and skip the flow on `--no-prompt`.
- Offered the area, amends, and depends-on pickers only when a value is unset and the repo has choices. The text
  questions use the same `interview.Pending` rule, so hand-written prose counts as answered.
- Ended the guided flow with a next step naming `check`, `consult --critique`, and `accept`. The non-guided path keeps
  today's `Next:` hint.
- Added `docs/guides/write-a-proposal.md`, pointed the getting-started guide and the commands reference at it, and ran
  `good-vibes docs index`.

### Task 4: Wire `design` to ask the Key decisions questions on first scaffold and before…

- `design` still scaffolds the template, then on a terminal asks the three Key decisions questions and writes each
  answer through `interview.Fill` before the next question shows. Design lens questions follow in name order.
- Re-running `design` asks any labeled Key decisions question still open before TODO validation. Any prose in the
  section counts as answered, so a person or agent who wrote Key decisions by hand is never asked again.
- Added `--no-prompt` to `design`; it scaffolds or validates only, keeping the old behavior for scripts and agents.
- Ended the guided scaffold with a `Next:` line naming the remaining design sections and the rerun, and kept the old
  hint on the non-guided path.
- Updated the change-lifecycle Propose and Design steps and the commands reference for the new flag.

### Phase 3: Consult and critique

Tasks:

- [x] Add the `consult` package: brief builder in the stable-first order, notes path numbering under `changes/<slug>/consults/`, and the git-status guard. Add `good-vibes consult <slug> [question]` with `--critique`, `--role`, `--effort`, `--path`, and `--print`, running the session like `runSingle`. Add the `[plan]` config table (`advisor`, `critic`, `advisor_effort`) to `defaults.toml` with its comments. Add the `Consult` term to `GLOSSARY.md` and `consult` to the code map in `ARCHITECTURE.md`. Add the consult and critique steps to the write-a-proposal guide.
- [x] Connect the form's consult outcome: save the draft, run the consult with the asked question, restore the terminal, and reopen the form on the same question with the notes path shown. Teach `gv-close` to read `consults/` for Alternatives considered.

Phase totals: 2 checkpoints, 13m29s, $0.29, 17824696 input / 70639 output / 17506936 cache read / 0 cache write tokens

Checkpoints: task-5, task-6 Review fixes: 0 Integration checks: 0

#### Done

### Task 5: Add the `consult` package: brief builder in the stable-first order, notes path…

- Added `internal/consult` with the stable-first brief, numbered `changes/<slug>/consults/NN-<topic>.md` paths, and a
  git-status guard that reports new files other than the notes file.
- Added `good-vibes consult <slug> [question]` with `--critique`, `--role`, `--effort`, repeatable `--path`, and
  `--print`. It resolves `[plan] advisor`, `critic`, and `advisor_effort` through the existing role rules and runs one
  interactive harness session with `harness.Edit`.
- Added the `[plan]` defaults table, its config validation, the generated config and command references, the `Consult`
  glossary term, the `consult` code-map node, and the consult and critique steps in the write-a-proposal guide.
- Added package tests for brief ordering and hint stripping, notes numbering, and the edit guard, plus CLI tests for
  `--print`, numbered notes, stray warnings, critique resolution, and a missing question off a terminal.

### Task 6: Connect the form's consult outcome: save the draft, run the consult with the asked…

- `ctrl+o` in both guided flows now saves any typed draft, runs one consult on the question's plain `Ask`, and reopens
  the same form with a new `Notes` line naming `changes/<slug>/consults/NN-<topic>.md`.
- `runConsult` returns the project-relative notes path, including in `--print`, so the form can show it; the standalone
  command ignores the return value.
- `gv-close`'s skill and the shared close-out guide now read `changes/<slug>/consults/` and distill Alternatives
  considered from the notes.
- Added tests for the notes line, the proposal draft saved before the consult, the reopened proposal question, and the
  reopened Key decisions question.

### Phase 4: Skills and the person-or-agent split

Tasks:

- [x] Rewrite `gv-propose` with the critique, draft (`--no-prompt`), and consult-brief paths. Rewrite `gv-design` to treat a person's Key decisions as settled, read `consults/` first, and scope exploration to `good-vibes docs for` on the named parts. Refresh the managed copies with `good-vibes fix`.
- [x] Amend `ARCHITECTURE.md`: the Invariants paragraph and ownership diagram say people write the proposal and Key decisions and agents write the design's mechanics, handoffs, close-outs, and living docs. Amend `GLOSSARY.md`: redefine Planner as the person or agent that writes a proposal or design. Amend `README.md`: the flow diagram's Propose and Design steps, the Propose and Design sections, and the quickstart line for `propose`.

Phase totals: 3 checkpoints, 17m22s, $1.53, 17338982 input / 91542 output / 16803790 cache read / 203247 cache write tokens

Checkpoints: task-7, task-8, final Review fixes: 0 Integration checks: 0

#### Done

### Task 7: Rewrite `gv-propose` with the critique, draft (`--no-prompt`), and consult-brief paths.…

- `gv-propose` now names its three paths: critique a proposal that already holds a person's prose without rewriting it,
  draft one on request with `--no-prompt`, or answer a consult brief's role rules. The drafting steps and agent guidance
  (Mermaid Before/After pair, ratings rubric, front matter rules) stay in the skill.
- `gv-design` treats prose in Key decisions as settled, fills the section itself only when it is empty and says so in its
  reply, reads `changes/<slug>/consults/` before exploring, and limits exploration to `good-vibes docs for` on the parts
  Key decisions names.
- Refreshed `.agents/skills/gv-propose/SKILL.md` and `.agents/skills/gv-design/SKILL.md` from the embedded templates.

### Task 8: Amend `ARCHITECTURE.md`: the Invariants paragraph and ownership diagram say people…

- `ARCHITECTURE.md` now says people write the proposal and the design's Key decisions, and agents write the design's
  mechanics, handoffs, close-outs, and living docs. The Invariants paragraph names the split, and the ownership diagram
  gives people the proposal, Key decisions, and acceptance fields.
- `GLOSSARY.md` redefines **Planner** as the person or agent that writes a proposal or design.
- `README.md` shows the split in the flow diagram (a person answers the proposal's questions and sets Key decisions, an
  agent fills in the design), in the Propose and Design sections, and in the quickstart's `propose` line.

## Final gate

- Rounds used: 2; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask

## Docs checked

- docs/concepts/configuration.md — still true: it describes config layers, env mapping, and profiles. The new `[plan]` table is an ordinary key in the same layers, and the key table lives in `reference/config.md`, which the diff updated. (docs:claude@claude-sonnet-5-5)
- docs/guides/agent-access.md — still true: it covers the `Next:` hint after `propose`/`design`, which agents see unchanged under `--no-prompt` or off a terminal (the new guided `Next:` lines print only on a terminal). The skill stubs and `guide` output work as described, and the doc names no skill text that changed. (docs:claude@claude-sonnet-5-5)
- docs/guides/git-hooks.md — still true: the diff touches `check_test.go` only, to fit the new `## Key decisions` design section. The doc describes `check` generically (proposals, designs, TODO grammar) and holds either way. (docs:claude@claude-sonnet-5-5)
- docs/guides/herdr.md — still true: the fix only makes the plain-terminal question form return `tea.Quit` and reorders a focus call in `internal/tui/question.go`. The Herdr panel, run card, and run wall behavior in the guide is untouched. (docs:claude@claude-sonnet-5-5)
